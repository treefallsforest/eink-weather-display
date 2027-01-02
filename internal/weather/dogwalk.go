package weather

import (
	"fmt"
	"strings"
	"time"
)

type AlertLevel int

const (
	LevelOK AlertLevel = iota
	LevelCaution
	LevelAlert
)

type StatusTile struct {
	Title    string
	Value    string
	Subtext  string
	Level    AlertLevel
}

type DogWalkSummary struct {
	Level       AlertLevel
	BannerTitle string
	Advice      string
	Rain        StatusTile
	Slippery    StatusTile
	TempWind    StatusTile
	Warnings    StatusTile
}

// EvaluateDogWalk produces a 1-second-glance assessment for the next 60 minutes.
func EvaluateDogWalk(fc *Forecast, warnings []Warning) DogWalkSummary {
	cur := fc.Current

	// Inspect next 60 minutes (first 4 x 15-min points + current obs)
	maxRain := cur.Precipitation
	var firstRain time.Time
	if cur.Precipitation >= 0.05 {
		firstRain = cur.Time
	}
	maxWind := cur.WindSpeedMS
	maxGust := cur.WindGustsMS
	minTemp := cur.TempC
	maxTemp := cur.TempC
	hasFreezingRain := cur.WeatherCode == 56 || cur.WeatherCode == 57 || cur.WeatherCode == 66 || cur.WeatherCode == 67

	for i, p := range fc.Next15Min {
		if i >= 4 {
			break
		}
		if p.Precipitation > maxRain {
			maxRain = p.Precipitation
		}
		if p.Precipitation >= 0.05 && firstRain.IsZero() {
			firstRain = p.Time
		}
		if p.WindSpeedMS > maxWind {
			maxWind = p.WindSpeedMS
		}
		if p.WindGustsMS > maxGust {
			maxGust = p.WindGustsMS
		}
		if p.TempC < minTemp {
			minTemp = p.TempC
		}
		if p.TempC > maxTemp {
			maxTemp = p.TempC
		}
		if p.WeatherCode == 56 || p.WeatherCode == 57 || p.WeatherCode == 66 || p.WeatherCode == 67 {
			hasFreezingRain = true
		}
	}

	// 1. RAIN TILE
	rainTile := StatusTile{Title: "SADE (SEURAAVA 1 H)"}
	switch {
	case maxRain >= 1.0:
		rainTile.Level = LevelAlert
		rainTile.Value = fmt.Sprintf("Sataa (%.1f mm/h)", maxRain)
		if cur.Precipitation >= 0.05 {
			rainTile.Subtext = "Sataa parhaillaan — sadetakki mukaan"
		} else {
			rainTile.Subtext = fmt.Sprintf("Alkaa klo %s — sadetakki mukaan", firstRain.Format("15:04"))
		}
	case maxRain >= 0.1:
		rainTile.Level = LevelCaution
		rainTile.Value = fmt.Sprintf("Heikkoa sadetta (%.1f mm/h)", maxRain)
		if cur.Precipitation >= 0.05 {
			rainTile.Subtext = "Tihkua / kevyttä sadetta nyt"
		} else {
			rainTile.Subtext = fmt.Sprintf("Alkaa n. klo %s", firstRain.Format("15:04"))
		}
	default:
		rainTile.Level = LevelOK
		rainTile.Value = "Poutaa (0.0 mm/h)"
		rainTile.Subtext = "Ei sadetta seuraavaan tuntiin"
	}

	// 2. WARNINGS TILE (distinguish active/imminent <= 2h warnings from later upcoming warnings)
	warnTile := StatusTile{Title: "SÄÄVAROITUKSET (FMI)"}
	hasSlipperyWarning := false
	now := fc.FetchedAt
	var activeWarnings []Warning
	var upcomingWarnings []Warning
	for _, w := range warnings {
		if w.Onset.IsZero() || !w.Onset.After(now.Add(2*time.Hour)) {
			activeWarnings = append(activeWarnings, w)
			low := strings.ToLower(w.Event + " " + w.Headline + " " + w.Description)
			if strings.Contains(low, "jalankulku") || strings.Contains(low, "liukas") || strings.Contains(low, "jäätäv") || strings.Contains(low, "liikennesää") {
				hasSlipperyWarning = true
			}
		} else {
			upcomingWarnings = append(upcomingWarnings, w)
		}
	}
	if len(activeWarnings) > 0 {
		w := activeWarnings[0]
		warnTile.Level = LevelAlert
		ev := w.Event
		if ev == "" {
			ev = "Säävaroitus"
		}
		warnTile.Value = "! " + ev
		sub := w.Headline
		if len(sub) > 46 {
			sub = sub[:43] + "..."
		}
		warnTile.Subtext = sub
	} else if len(upcomingWarnings) > 0 {
		w := upcomingWarnings[0]
		warnTile.Level = LevelCaution
		ev := w.Event
		if ev == "" {
			ev = "Säävaroitus"
		}
		warnTile.Value = "Tulossa: " + ev
		warnTile.Subtext = fmt.Sprintf("Alk. %s %s", shortWeekdayFI(w.Onset.Weekday()), w.Onset.Format("15:04"))
	} else {
		warnTile.Level = LevelOK
		warnTile.Value = "Ei varoituksia"
		warnTile.Subtext = "Helsinki / Uusimaa"
	}

	// 3. SLIPPERINESS TILE
	slipTile := StatusTile{Title: "LIUKKAUS / KELI"}
	switch {
	case hasSlipperyWarning || hasFreezingRain:
		slipTile.Level = LevelAlert
		slipTile.Value = "ERITTÄIN LIUKASTA"
		if hasFreezingRain {
			slipTile.Subtext = "Jäätävää sadetta / tihkua!"
		} else {
			slipTile.Subtext = "Ilmatieteen laitoksen varoitus"
		}
	case minTemp <= 1.5 && maxTemp >= -3.0 && (maxRain >= 0.05 || cur.SnowDepthCM >= 1.0 || cur.Humidity >= 85):
		slipTile.Level = LevelCaution
		slipTile.Value = "Mahdollisesti liukasta"
		if cur.SnowDepthCM >= 1.0 {
			slipTile.Subtext = fmt.Sprintf("Nollakeli (%.1f°C) + lunta %.0f cm", cur.TempC, cur.SnowDepthCM)
		} else if maxRain >= 0.05 {
			slipTile.Subtext = fmt.Sprintf("Nollakeli (%.1f°C) + sade", cur.TempC)
		} else {
			slipTile.Subtext = fmt.Sprintf("Nollakeli (%.1f°C), kosteat pinnat", cur.TempC)
		}
	case minTemp < -3.0:
		slipTile.Level = LevelOK
		slipTile.Value = "Pakkaskeli"
		if cur.SnowDepthCM >= 1.0 {
			slipTile.Subtext = fmt.Sprintf("Lunta %.0f cm — paikoin liukkaita kohtia", cur.SnowDepthCM)
		} else {
			slipTile.Subtext = "Kuiva pakkaspinta"
		}
	default:
		slipTile.Level = LevelOK
		slipTile.Value = "Ei liukkautta"
		slipTile.Subtext = fmt.Sprintf("Plussakeli (%.1f°C)", cur.TempC)
	}

	// 4. TEMP & WIND TILE
	twTile := StatusTile{Title: "LÄMPÖ & TUULI (1 H)"}
	twTile.Value = fmt.Sprintf("%.1f°  •  %.1f m/s", cur.TempC, maxWind)
	twTile.Subtext = fmt.Sprintf("Tuntuu %.1f°  •  Puuskat %.0f m/s (%s)", cur.FeelsLikeC, maxGust, WindDirectionShort(cur.WindDirDeg))
	switch {
	case maxGust >= 14.0 || cur.FeelsLikeC <= -15.0 || cur.TempC >= 26.0:
		twTile.Level = LevelAlert
	case maxGust >= 10.0 || cur.FeelsLikeC <= -10.0 || cur.TempC >= 23.0:
		twTile.Level = LevelCaution
	default:
		twTile.Level = LevelOK
	}

	// OVERALL LEVEL + BANNER + 1-LINE ADVICE
	overall := maxLevel(rainTile.Level, slipTile.Level, twTile.Level, warnTile.Level)

	var reasons []string
	var tips []string
	if warnTile.Level == LevelAlert {
		reasons = append(reasons, "SÄÄVAROITUS")
		tips = append(tips, "Tarkista FMI-varoitus")
	}
	if rainTile.Level == LevelAlert {
		reasons = append(reasons, "SADETTA")
		tips = append(tips, fmt.Sprintf("Sadetakki mukaan (%.1f mm/h)", maxRain))
	} else if rainTile.Level == LevelCaution {
		reasons = append(reasons, "HEIKKOA SADETTA")
		tips = append(tips, fmt.Sprintf("Kevyt sadesuoja (alk. %s)", firstRain.Format("15:04")))
	}
	if slipTile.Level == LevelAlert {
		reasons = append(reasons, "LIUKASTA")
		tips = append(tips, "Liukuesteet / varovainen askel")
	} else if slipTile.Level == LevelCaution {
		reasons = append(reasons, "LIUKKAUSRISKI")
		tips = append(tips, "Varo paikoin liukkaita kohtia")
	}
	if maxGust >= 10.0 {
		reasons = append(reasons, "TUULISTA")
		tips = append(tips, fmt.Sprintf("Puuskaista tuulta (%.0f m/s)", maxGust))
	}
	if cur.FeelsLikeC <= -12.0 {
		reasons = append(reasons, "KYLMÄÄ")
		tips = append(tips, "Lämmin vaatetus, suojaa tassut")
	} else if cur.TempC >= 24.0 {
		reasons = append(reasons, "LÄMMINTÄ")
		tips = append(tips, "Varjoisa reitti, vettä mukaan")
	}

	banner := "HYVÄ ULKOILUSÄÄ — Ei erityistä varautumista"
	advice := "Normaali ulkoiluvarustus riittää seuraavalle tunnille."
	if len(reasons) > 0 {
		banner = "VARAUDU: " + strings.Join(reasons, " • ")
		advice = strings.Join(tips, " • ") + "."
	}

	return DogWalkSummary{
		Level:       overall,
		BannerTitle: banner,
		Advice:      advice,
		Rain:        rainTile,
		Slippery:    slipTile,
		TempWind:    twTile,
		Warnings:    warnTile,
	}
}

func maxLevel(levels ...AlertLevel) AlertLevel {
	m := LevelOK
	for _, l := range levels {
		if l > m {
			m = l
		}
	}
	return m
}

func shortWeekdayFI(d time.Weekday) string {
	days := []string{"su", "ma", "ti", "ke", "to", "pe", "la"}
	return days[d]
}
