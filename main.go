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
			NextIntervalMin: nextMin,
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

	// BUTTON-WAKE DEEP-SLEEP MODE (ultra-long battery life: 1-2+ months!)
	if cfg.ButtonSleep {
		runButtonSleepLoop(ctx, cfg, runUpdate)
		return
	}

	// Fallback: scheduled auto-update loop
	log.Printf("Daemon running in scheduled mode")
	nextInterval := time.Duration(cfg.UpdateIntervalMinutes) * time.Minute
	for {
		if !sleepContext(ctx, nextInterval) {
			return
		}
		if iv, err := runUpdate(); err == nil {
			nextInterval = iv
		}
	}
}

func runButtonSleepLoop(ctx context.Context, cfg config.Config, runUpdate func() (time.Duration, error)) {
	log.Printf("Daemon running in button-refresh power-save mode (Wi-Fi off on battery, no mem deep sleep)")
	btnCh := input.WatchRefreshButton(ctx)
	firstSleep := true

	for {
		bat := sysinfo.ReadBattery()
		onBattery := bat.Available && bat.Discharging

		if onBattery {
			if firstSleep {
				firstSleep = false
				log.Printf("Startup grace period (15s) before turning Wi-Fi off")
				if !sleepContext(ctx, 15*time.Second) {
					return
				}
				if b := sysinfo.ReadBattery(); b.Available && !b.Discharging {
					continue
				}
			}

			// Turn Wi-Fi off and wait idly (NO mem deep sleep!) for middle button press or USB power
			log.Printf("On battery (%d%%): Wi-Fi off, waiting for middle button press", bat.Percent)
			power.WifiDown()

			plugPoll := time.NewTicker(10 * time.Second)
			waiting := true
			for waiting {
				select {
				case <-ctx.Done():
					plugPoll.Stop()
					_ = power.WifiUp(context.Background(), 15*time.Second)
					return
				case <-btnCh:
					log.Printf("Middle button pressed on battery; bringing Wi-Fi up and refreshing")
					waiting = false
				case <-plugPoll.C:
					if b := sysinfo.ReadBattery(); b.Available && !b.Discharging {
						log.Printf("USB power plugged in; bringing Wi-Fi back up")
						waiting = false
					}
				}
			}
			plugPoll.Stop()
			drainButton(btnCh)

			if err := power.WifiUp(ctx, 30*time.Second); err != nil {
				log.Printf("Wi-Fi reconnect warning: %v", err)
			}
			if _, err := runUpdate(); err != nil {
				log.Printf("refresh error: %v", err)
			}
		} else {
			// Plugged into USB power: stay awake with Wi-Fi ON (SSH always reachable!)
			// Refresh immediately if middle button is pressed, or every 15 min while charging,
			// or switch to Wi-Fi-off power-save within 10s when unplugged.
			chargeTick := time.NewTicker(15 * time.Minute)
			unplugPoll := time.NewTicker(10 * time.Second)
			waiting := true
			for waiting {
				select {
				case <-ctx.Done():
					chargeTick.Stop()
					unplugPoll.Stop()
					return
				case <-btnCh:
					log.Printf("Middle button pressed while plugged in; refreshing")
					if _, err := runUpdate(); err != nil {
						log.Printf("manual refresh error: %v", err)
					}
					chargeTick.Reset(15 * time.Minute)
				case <-chargeTick.C:
					if _, err := runUpdate(); err != nil {
						log.Printf("charging refresh error: %v", err)
					}
				case <-unplugPoll.C:
					if b := sysinfo.ReadBattery(); b.Available && b.Discharging {
						log.Printf("USB unplugged; entering Wi-Fi-off button-refresh mode")
						waiting = false
					}
				}
			}
			chargeTick.Stop()
			unplugPoll.Stop()
		}
	}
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
