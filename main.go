package main

import (
	"context"
	"flag"
	"image/png"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata"

	"eink-weather-display/internal/config"
	"eink-weather-display/internal/fb"
	"eink-weather-display/internal/input"
	"eink-weather-display/internal/power"
	"eink-weather-display/internal/render"
	"eink-weather-display/internal/sysinfo"
	"eink-weather-display/internal/weather"
)

func main() {
	cfgPath := flag.String("config", "config.json", "Path to config.json")
	previewPath := flag.String("preview", "", "Save rendered screen to PNG instead of writing to /dev/fb0")
	once := flag.Bool("once", false, "Render once and exit (default runs continuously)")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("config load failed: %v", err)
	}

	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		log.Printf("warning: failed to load timezone %q (%v), falling back to UTC+2", cfg.Timezone, err)
		loc = time.FixedZone("EET", 2*3600)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	runUpdate := func() (time.Duration, error) {
		defaultInterval := time.Duration(cfg.UpdateIntervalMinutes) * time.Minute
		reqCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
		defer cancel()

		var (
			fc       *weather.Forecast
			fcErr    error
			warnings []weather.Warning
			warnErr  error
			wg       sync.WaitGroup
		)
		wg.Add(2)
		go func() {
			defer wg.Done()
			fc, fcErr = weather.FetchFMI(reqCtx, cfg.Latitude, cfg.Longitude, cfg.FMIStationID, loc)
		}()
		go func() {
			defer wg.Done()
			warnings, warnErr = weather.FetchFMIWarnings(reqCtx, cfg.Latitude, cfg.Longitude, cfg.WarningAreas, loc)
		}()
		wg.Wait()

		if fcErr != nil {
			return defaultInterval, fcErr
		}
		if warnErr != nil {
			log.Printf("FMI warnings fetch warning: %v", warnErr)
		}

		nextMin := chooseIntervalMinutes(cfg, fc, warnings)
		bat := sysinfo.ReadBattery()
		canvas, err := render.RenderDashboard(render.DashboardData{
			Config:          cfg,
			Forecast:        fc,
			Warnings:        warnings,
			WarnErr:         warnErr,
			Battery:         bat,
			NextIntervalMin: cfg.UpdateIntervalMinutes,
		})
		if err != nil {
			return time.Duration(nextMin) * time.Minute, err
		}

		if *previewPath != "" {
			f, err := os.Create(*previewPath)
			if err != nil {
				return time.Duration(nextMin) * time.Minute, err
			}
			defer f.Close()
			if err := png.Encode(f, canvas.Img); err != nil {
				return time.Duration(nextMin) * time.Minute, err
			}
			log.Printf("Saved preview PNG to %s", *previewPath)
			return time.Duration(nextMin) * time.Minute, nil
		}

		if err := fb.WriteImage(canvas.Img, cfg.Rotation); err != nil {
			return time.Duration(nextMin) * time.Minute, err
		}
		log.Printf("Updated e-Ink display for %s (temp=%.1f°C, warnings=%d, bat=%d%%, charging=%v)",
			cfg.LocationName, fc.Current.TempC, len(warnings), bat.Percent, bat.Charging)
		return time.Duration(nextMin) * time.Minute, nil
	}

	if *previewPath == "" {
		if err := power.WaitForWifi(ctx, 30*time.Second); err != nil {
			log.Printf("startup Wi-Fi wait: %v (attempting WifiUp)", err)
			_ = power.WifiUp(ctx, 20*time.Second)
		}
	}

	for attempt := 1; attempt <= 3; attempt++ {
		_, err := runUpdate()
		if err == nil {
			break
		}
		if *once || *previewPath != "" {
			log.Fatalf("update failed: %v", err)
		}
		log.Printf("initial update attempt %d failed (%v), retrying in 15s", attempt, err)
		if !sleepContext(ctx, 15*time.Second) {
			return
		}
	}

	if *once || *previewPath != "" {
		return
	}

	// Main daemon loop: daytime auto-refresh (06:00-22:00) + night Wi-Fi off (22:00-06:00) + instant middle-button refresh
	runDaemonLoop(ctx, cfg, loc, runUpdate)
}

func runDaemonLoop(ctx context.Context, cfg config.Config, loc *time.Location, runUpdate func() (time.Duration, error)) {
	interval := time.Duration(cfg.UpdateIntervalMinutes) * time.Minute
	if interval <= 0 {
		interval = 15 * time.Minute
	}
	log.Printf("Daemon running: daytime auto-refresh every %v, night Wi-Fi off %02d:00-%02d:00, middle button always active",
		interval, cfg.QuietStartHour, cfg.QuietEndHour)

	btnCh := input.WatchRefreshButton(ctx)

	for {
		now := time.Now().In(loc)

		// Night quiet hours (e.g. 22:00 - 06:00): turn Wi-Fi off to save battery until morning (or button press)
		if cfg.PowerSave && isQuietHour(now, cfg.QuietStartHour, cfg.QuietEndHour) {
			morning := nextMorningTime(now, cfg.QuietEndHour, loc)
			sleepDur := time.Until(morning)
			log.Printf("Night quiet hours (%s): turning Wi-Fi off until %s (%v)",
				now.Format("15:04"), morning.Format("15:04"), sleepDur.Round(time.Second))
			power.WifiDown()

			timer := time.NewTimer(sleepDur)
			select {
			case <-ctx.Done():
				timer.Stop()
				_ = power.WifiUp(context.Background(), 15*time.Second)
				return
			case <-btnCh:
				timer.Stop()
				log.Printf("Middle button pressed during night; bringing Wi-Fi up for manual refresh")
			case <-timer.C:
				log.Printf("Morning (%s); bringing Wi-Fi back up", time.Now().In(loc).Format("15:04"))
			}
			drainButton(btnCh)

			if err := power.WifiUp(ctx, 30*time.Second); err != nil {
				log.Printf("Wi-Fi reconnect warning: %v", err)
			}
			if _, err := runUpdate(); err != nil {
				log.Printf("refresh error: %v", err)
			}
			continue
		}

		// Daytime: keep Wi-Fi on and refresh automatically every interval (or immediately on middle button press)
		nextTick := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			nextTick.Stop()
			return
		case <-btnCh:
			nextTick.Stop()
			drainButton(btnCh)
			log.Printf("Middle button pressed; refreshing immediately")
			if _, err := runUpdate(); err != nil {
				log.Printf("manual refresh error: %v", err)
			}
		case <-nextTick.C:
			if isQuietHour(time.Now().In(loc), cfg.QuietStartHour, cfg.QuietEndHour) {
				continue
			}
			if _, err := runUpdate(); err != nil {
				log.Printf("scheduled refresh error: %v", err)
			}
		}
	}
}

func isQuietHour(t time.Time, startH, endH int) bool {
	if startH == endH {
		return false
	}
	h := t.Hour()
	if startH > endH {
		return h >= startH || h < endH
	}
	return h >= startH && h < endH
}

func nextMorningTime(now time.Time, endH int, loc *time.Location) time.Time {
	wake := time.Date(now.Year(), now.Month(), now.Day(), endH, 0, 0, 0, loc)
	if !wake.After(now) {
		wake = wake.AddDate(0, 0, 1)
	}
	return wake
}

func drainButton(ch <-chan struct{}) {
	for {
		select {
		case <-ch:
		default:
			return
		}
	}
}

func chooseIntervalMinutes(cfg config.Config, fc *weather.Forecast, warnings []weather.Warning) int {
	if len(warnings) > 0 {
		return cfg.ActiveIntervalMinutes
	}
	if fc.Current.Precipitation >= 0.05 {
		return cfg.ActiveIntervalMinutes
	}
	for _, p := range fc.Next15Min {
		if p.Precipitation >= 0.05 {
			return cfg.ActiveIntervalMinutes
		}
	}
	for i, h := range fc.NextHours {
		if i >= 2 {
			break
		}
		if h.Precipitation >= 0.05 || h.PrecipProb >= 50 {
			return cfg.ActiveIntervalMinutes
		}
	}
	return cfg.UpdateIntervalMinutes
}

func sleepContext(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
