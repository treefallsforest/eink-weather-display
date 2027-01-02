package render

import (
	"fmt"
	"math"
	"strings"
	"time"

	"eink-weather-display/internal/weather"
)

const (
	LandscapeWidth  = 1872
	LandscapeHeight = 1404
)

func RenderDashboardLandscape(data DashboardData) (*Canvas, error) {
	c, err := NewCanvas(LandscapeWidth, LandscapeHeight)
	if err != nil {
		return nil, err
	}

	const marginX = 48
	const usableW = LandscapeWidth - 2*marginX

	now := data.Forecast.FetchedAt
	cur := data.Forecast.Current
	dog := weather.EvaluateDogWalk(data.Forecast, data.Warnings)

	// 1. HEADER BAR (y: 34..122)
	y := 74
	locText := strings.ToUpper(data.Config.LocationName)
	c.DrawText(marginX, 66, locText, FontBold, 24, ColBlack)
	dateStr := fmt.Sprintf("%s %d.%d.%d", weekdaysFI[now.Weekday()], now.Day(), int(now.Month()), now.Year())
	c.DrawText(marginX, 98, dateStr, FontRegular, 24, ColDarkGray)

	// Center compact current-weather summary pill (clamped cleanly between title and battery/clock)
	titleW := c.MeasureText(locText, FontBold, 24)
	if dw := c.MeasureText(dateStr, FontRegular, 24); dw > titleW {
		titleW = dw
	}
	leftBound := marginX + titleW + 28
	rightBound := LandscapeWidth - marginX - 380 // leaves room for battery badge + clock
	maxPillW := rightBound - leftBound
	nowSummary := fmt.Sprintf("Nyt %.1f° %s  •  Tänään %.0f°/%.0f°",
		cur.TempC, weather.DescriptionFI(cur.WeatherCode), data.Forecast.Today.TempMin, data.Forecast.Today.TempMax)
	if data.Forecast.Today.Sunrise != "" && data.Forecast.Today.Sunset != "" {
		nowSummary += fmt.Sprintf("  •  Aurinko %s–%s", data.Forecast.Today.Sunrise, data.Forecast.Today.Sunset)
	}
	pillFontSize := 23.0
	for pillFontSize > 17.0 && c.MeasureText(nowSummary, FontBold, pillFontSize)+110 > maxPillW {
		pillFontSize -= 1.0
	}
	pillW := c.MeasureText(nowSummary, FontBold, pillFontSize) + 110
	if pillW > maxPillW {
		pillW = maxPillW
	}
	pillX := leftBound + (maxPillW-pillW)/2
	c.DrawCard(pillX, 34, pillW, 74, 14, 2, ColVeryLight, ColLightGray)
	c.DrawWeatherIcon(pillX+42, 71, 48, weather.IconForWMO(cur.WeatherCode))
	c.DrawText(pillX+80, 79, nowSummary, FontBold, pillFontSize, ColBlack)

	c.DrawTextRight(LandscapeWidth-marginX, y, now.Format("15:04"), FontBold, 48, ColBlack)
	c.DrawTextRight(LandscapeWidth-marginX, y+34, "Päivitetty "+now.Format("15:04"), FontRegular, 21, ColMedGray)
	if data.Battery.Available {
		drawBatteryBadge(c, LandscapeWidth-marginX-165, y-22, data.Battery)
	}

	c.FillRect(marginX, 124, usableW, 3, ColBlack)

	// 2. FULL-WIDTH LARGE HERO: DOG-WALK WEATHER (1 H) (y: 140..734, height = 594px)
	topY := 140
	dogH := 594
	c.DrawCard(marginX, topY, usableW, dogH, 20, 4, ColWhite, ColBlack)

	bannerH := 80
	bannerText := "KOIRALENKKISÄÄ (1 H)  —  " + dog.BannerTitle
	tx := marginX + 28
	if dog.Level == weather.LevelAlert {
		tx = marginX + 82
	}
	maxBannerW := (marginX + usableW - 28) - tx
	bannerSize := 34.0
	for bannerSize > 22.0 && c.MeasureText(bannerText, FontBold, bannerSize) > maxBannerW {
		bannerSize -= 1.0
	}
	if dog.Level == weather.LevelAlert || dog.Level == weather.LevelCaution {
		c.FillRoundedRect(marginX+4, topY+4, usableW-8, bannerH, 16, ColBlack)
		c.FillRect(marginX+4, topY+bannerH-12, usableW-8, 16, ColBlack)
		if dog.Level == weather.LevelAlert {
			c.DrawWarningTriangle(marginX+46, topY+4+bannerH/2, 40, ColWhite, ColBlack)
		}
		c.DrawText(tx, topY+55, bannerText, FontBold, bannerSize, ColWhite)
	} else {
		c.FillRoundedRect(marginX+4, topY+4, usableW-8, bannerH, 16, ColCardBG)
		c.FillRect(marginX+4, topY+bannerH-12, usableW-8, 16, ColCardBG)
		c.FillRect(marginX+4, topY+bannerH+4, usableW-8, 2, ColBlack)
		c.DrawText(tx, topY+55, bannerText, FontBold, bannerSize, ColBlack)
	}

	// Giant 2x2 Grid of distance-readable tiles with icons filling full tile area
	tilePad := 20
	tileW := (usableW - 3*tilePad) / 2
	tileH := 204
	gridTop := topY + bannerH + 20

	rainIcon := weather.IconClear
	if dog.Rain.Level == weather.LevelAlert {
		rainIcon = weather.IconHeavyRain
	} else if dog.Rain.Level == weather.LevelCaution {
		rainIcon = weather.IconDrizzle
	}

	drawGlanceTileLarge(c, marginX+tilePad, gridTop, tileW, tileH, dog.Rain, func(cx, cy int, inverted bool) {
		if inverted {
			c.DrawWarningTriangle(cx, cy, 78, ColWhite, ColBlack)
		} else {
			c.DrawWeatherIcon(cx, cy, 118, rainIcon)
		}
	})
	drawGlanceTileLarge(c, marginX+tilePad*2+tileW, gridTop, tileW, tileH, dog.Slippery, func(cx, cy int, inverted bool) {
		if inverted {
			c.DrawWarningTriangle(cx, cy, 78, ColWhite, ColBlack)
		} else if dog.Slippery.Level == weather.LevelCaution {
			c.DrawSnowCrystal(cx, cy, 46, ColBlack)
		} else {
			c.DrawCheckCircle(cx, cy, 42, ColMedGray)
		}
	})
	drawGlanceTileLarge(c, marginX+tilePad, gridTop+tileH+16, tileW, tileH, dog.TempWind, func(cx, cy int, inverted bool) {
		if inverted {
			c.DrawWindArrow(cx, cy, 44, cur.WindDirDeg, ColWhite)
		} else {
			c.DrawWeatherIcon(cx, cy, 128, weather.IconForWMO(cur.WeatherCode))
		}
	})
	drawGlanceTileLarge(c, marginX+tilePad*2+tileW, gridTop+tileH+16, tileW, tileH, dog.Warnings, func(cx, cy int, inverted bool) {
		if inverted {
			c.DrawWarningTriangle(cx, cy, 78, ColWhite, ColBlack)
		} else if dog.Warnings.Level == weather.LevelCaution {
			c.DrawWarningTriangle(cx, cy, 72, ColBlack, ColCardBG)
		} else {
			c.DrawCheckCircle(cx, cy, 42, ColMedGray)
		}
	})

	adviceY := topY + dogH - 20
	adviceText := "Varautuminen: " + dog.Advice
	adviceSize := 28.0
	for adviceSize > 20.0 && c.MeasureText(adviceText, FontBold, adviceSize) > usableW-52 {
		adviceSize -= 1.0
	}
	c.DrawText(marginX+26, adviceY, adviceText, FontBold, adviceSize, ColDarkGray)

	// 3. BOTTOM SECTION: TODAY — NEXT 12 HOURS (y: 756..1316)
	sec2TitleY := 774
	c.DrawText(marginX, sec2TitleY, "TÄNÄÄN — SEURAAVAT 12 TUNTIA (Sade mm/h & %)", FontBold, 31, ColBlack)
	c.DrawTextRight(LandscapeWidth-marginX, sec2TitleY, summarizeNext12Hours(data.Forecast.NextHours), FontBold, 26, ColDarkGray)

	chartCardTop := 792
	footerTop := LandscapeHeight - 74
	sec2H := footerTop - chartCardTop - 16
	c.DrawCard(marginX, chartCardTop, usableW, sec2H, 18, 2, ColWhite, ColBlack)

	hrs := data.Forecast.NextHours
	if len(hrs) > 0 {
		chartLeft := marginX + 90
		chartRight := LandscapeWidth - marginX - 32
		chartW := chartRight - chartLeft
		slotW := chartW / len(hrs)

		// Check if any FMI warning overlaps the 12-hour window
		chartStart := hrs[0].Time
		chartEnd := hrs[len(hrs)-1].Time.Add(time.Hour)
		var timelineWarn *weather.Warning
		for i := range data.Warnings {
			w := &data.Warnings[i]
			wStart := w.Onset
			if wStart.IsZero() {
				wStart = chartStart
			}
			wEnd := w.Expires
			if wEnd.IsZero() {
				wEnd = chartEnd
			}
			if wStart.Before(chartEnd) && wEnd.After(chartStart) {
				timelineWarn = w
				break
			}
		}

		chartTop := chartCardTop + 44
		if timelineWarn != nil {
			chartTop = chartCardTop + 66
		}
		chartBottom := chartCardTop + sec2H - 178
		chartH := chartBottom - chartTop

		// Draw 12-hour warning timeline bar starting at the exact onset hour column
		if timelineWarn != nil {
			startIdx := 0
			for i, h := range hrs {
				if !h.Time.Before(timelineWarn.Onset) {
					startIdx = i
					break
				}
				if h.Time.Add(time.Hour).After(timelineWarn.Onset) {
					startIdx = i
					break
				}
			}
			endIdx := len(hrs) - 1
			if !timelineWarn.Expires.IsZero() {
				for i := len(hrs) - 1; i >= startIdx; i-- {
					if hrs[i].Time.Before(timelineWarn.Expires) {
						endIdx = i
						break
					}
				}
			}

			barLeft := chartLeft + startIdx*slotW
			barRight := chartLeft + (endIdx+1)*slotW
			if barRight > chartRight {
				barRight = chartRight
			}
			barY := chartCardTop + 14
			barH := 36

			// Subtle vertical dashed line dropping from warning start to baseline
			if startIdx > 0 {
				for dy := barY + barH; dy < chartBottom; dy += 12 {
					segEnd := dy + 6
					if segEnd > chartBottom {
						segEnd = chartBottom
					}
					c.FillRect(barLeft, dy, 2, segEnd-dy, ColDarkGray)
				}
			}

			// Solid high-contrast black warning bar spanning the active hours
			c.FillRoundedRect(barLeft, barY, barRight-barLeft, barH, 8, ColBlack)
			ev := timelineWarn.Event
			if ev == "" {
				ev = "Säävaroitus"
			}
			lbl := fmt.Sprintf("! %s (alk. %s)", ev, timelineWarn.Onset.Format("15:04"))
			if !timelineWarn.Onset.After(now) {
				lbl = fmt.Sprintf("! %s (voimassa)", ev)
			}
			lblSize := 21.0
			availW := (barRight - barLeft) - 24
			for lblSize > 15.0 && c.MeasureText(lbl, FontBold, lblSize) > availW {
				lblSize -= 1.0
			}
			if c.MeasureText(lbl, FontBold, lblSize) <= availW {
				c.DrawText(barLeft+14, barY+25, lbl, FontBold, lblSize, ColWhite)
			} else {
				// If only 1-2 columns wide, put short event label inside and/or right-aligned above
				shortLbl := "! " + ev
				if c.MeasureText(shortLbl, FontBold, 18) <= availW {
					c.DrawText(barLeft+10, barY+25, shortLbl, FontBold, 18, ColWhite)
				} else {
					c.DrawTextRight(barRight-10, barY+25, "!", FontBold, 22, ColWhite)
				}
			}
		}

		maxRain := 2.0
		for _, h := range hrs {
			if h.Precipitation > maxRain {
				maxRain = math.Ceil(h.Precipitation)
			}
		}

		for _, frac := range []float64{0, 0.5, 1.0} {
			gy := chartBottom - int(math.Round(frac*float64(chartH)))
			if frac == 0 {
				c.FillRect(chartLeft, gy, chartW, 3, ColBlack)
			} else {
				c.DrawDashedHLine(chartLeft, chartRight, gy, 10, 10, 2, ColLightGray)
			}
			val := maxRain * frac
			c.DrawTextRight(chartLeft-14, gy+8, fmt.Sprintf("%.1f", val), FontMono, 22, ColMedGray)
		}
		c.DrawText(marginX+18, chartTop-12, "mm/h", FontMono, 19, ColMedGray)

		barW := int(float64(slotW) * 0.50)

		for i, h := range hrs {
			midX := chartLeft + i*slotW + slotW/2

			if h.Precipitation >= 0.05 {
				bh := int(math.Round((h.Precipitation / maxRain) * float64(chartH)))
				if bh < 10 {
					bh = 10
				}
				if bh > chartH {
					bh = chartH
				}
				c.FillRoundedRect(midX-barW/2, chartBottom-bh, barW, bh, 8, ColBlack)
				c.DrawTextCentered(midX, chartBottom-bh-12, fmt.Sprintf("%.1f", h.Precipitation), FontBold, 25, ColBlack)
			} else if h.PrecipProb >= 20 {
				c.FillRect(midX-barW/2, chartBottom-6, barW, 6, ColLightGray)
			}

			c.DrawTextCentered(midX, chartBottom+36, h.Time.Format("15:00"), FontBold, 28, ColBlack)

			probStyle := FontRegular
			probCol := ColMedGray
			if h.PrecipProb >= 40 {
				probStyle = FontBold
				probCol = ColBlack
			}
			c.DrawTextCentered(midX, chartBottom+72, fmt.Sprintf("%d%%", h.PrecipProb), probStyle, 26, probCol)
			c.DrawTextCentered(midX, chartBottom+110, fmt.Sprintf("%.0f°", h.TempC), FontBold, 29, ColDarkGray)
			c.DrawTextCentered(midX, chartBottom+146, fmt.Sprintf("%.0f m/s", h.WindSpeedMS), FontRegular, 24, ColMedGray)
		}

		c.DrawTextRight(chartLeft-14, chartBottom+36, "Klo", FontRegular, 22, ColMedGray)
		c.DrawTextRight(chartLeft-14, chartBottom+72, "Sade", FontRegular, 22, ColMedGray)
		c.DrawTextRight(chartLeft-14, chartBottom+110, "Lämp.", FontRegular, 22, ColMedGray)
		c.DrawTextRight(chartLeft-14, chartBottom+146, "Tuuli", FontRegular, 22, ColMedGray)
	}

	// 4. FOOTER (slightly lifted above bottom stand lip)
	c.FillRect(marginX, footerTop, usableW, 2, ColLightGray)
	c.DrawText(marginX, footerTop+32, fmt.Sprintf("Lähde: Ilmatieteen laitos (FMI) • Havainnot: %s", data.Config.FMIStationName), FontRegular, 21, ColMedGray)
	c.DrawTextCentered(LandscapeWidth/2, footerTop+32, "Päivitä painamalla keskinappia →", FontBold, 22, ColDarkGray)
	intervalMin := data.NextIntervalMin
	if intervalMin <= 0 {
		intervalMin = data.Config.UpdateIntervalMinutes
	}
	c.DrawTextRight(LandscapeWidth-marginX, footerTop+32, fmt.Sprintf("Auto %d min • Yö %02d–%02d", intervalMin, data.Config.QuietStartHour, data.Config.QuietEndHour), FontRegular, 21, ColMedGray)

	return c, nil
}

func drawGlanceTileLarge(c *Canvas, x, y, w, h int, tile weather.StatusTile, drawIcon func(cx, cy int, inverted bool)) {
	leftPad := 28
	if tile.Level == weather.LevelCaution {
		leftPad = 34
	}
	iconReserve := 156
	maxValW := w - leftPad - iconReserve

	titleCol := ColMedGray
	valCol := ColBlack
	subCol := ColDarkGray
	inverted := false

	switch tile.Level {
	case weather.LevelAlert:
		inverted = true
		c.FillRoundedRect(x, y, w, h, 16, ColBlack)
		titleCol = ColLightGray
		valCol = ColWhite
		subCol = ColLightGray
	case weather.LevelCaution:
		c.DrawCard(x, y, w, h, 16, 4, ColCardBG, ColBlack)
		c.FillRect(x+4, y+16, 12, h-32, ColBlack)
		titleCol = ColDarkGray
	default:
		c.DrawCard(x, y, w, h, 16, 2, ColVeryLight, ColLightGray)
	}

	// Title
	c.DrawText(x+leftPad, y+38, tile.Title, FontBold, 22, titleCol)

	// Auto-maximize main value font (68px down to 40px single-line; if still wider, wrap cleanly to 2 lines at 38px)
	valSize := 68.0
	for valSize > 40.0 && c.MeasureText(tile.Value, FontBold, valSize) > maxValW {
		valSize -= 2.0
	}
	subY := y + 174
	if c.MeasureText(tile.Value, FontBold, valSize) <= maxValW {
		c.DrawText(x+leftPad, y+118, tile.Value, FontBold, valSize, valCol)
	} else {
		wrapSize := 38.0
		for wrapSize > 26.0 && c.MeasureText(tile.Value, FontBold, wrapSize) > int(float64(maxValW)*1.9) {
			wrapSize -= 2.0
		}
		c.DrawWrappedText(x+leftPad, y+86, maxValW, int(wrapSize)+8, tile.Value, FontBold, wrapSize, valCol, 2)
		subY = y + 182
	}

	// Auto-maximize subtext font (34px down to 22px)
	subSize := 34.0
	for subSize > 22.0 && c.MeasureText(tile.Subtext, FontRegular, subSize) > maxValW {
		subSize -= 1.0
	}
	if c.MeasureText(tile.Subtext, FontRegular, subSize) <= maxValW {
		c.DrawText(x+leftPad, subY, tile.Subtext, FontRegular, subSize, subCol)
	} else {
		c.DrawWrappedText(x+leftPad, subY-12, maxValW, int(subSize)+4, tile.Subtext, FontRegular, 22, subCol, 2)
	}

	// Right-side visual icon utilizing the full tile area
	if drawIcon != nil {
		drawIcon(x+w-78, y+h/2, inverted)
	}
}
