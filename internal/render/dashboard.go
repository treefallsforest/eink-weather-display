package render

import (
	"fmt"
	"math"
	"strings"
	"time"

	"eink-weather-display/internal/config"
	"eink-weather-display/internal/sysinfo"
	"eink-weather-display/internal/weather"
)

type DashboardData struct {
	Config          config.Config
	Forecast        *weather.Forecast
	Warnings        []weather.Warning
	WarnErr         error
	Battery         sysinfo.BatteryInfo
	NextIntervalMin int
}

var weekdaysFI = []string{
	"Sunnuntai", "Maanantai", "Tiistai", "Keskiviikko", "Torstai", "Perjantai", "Lauantai",
}

func RenderDashboard(data DashboardData) (*Canvas, error) {
	if data.Config.Rotation == 90 || data.Config.Rotation == 270 {
		return RenderDashboardLandscape(data)
	}
	c, err := NewCanvas(ScreenWidth, ScreenHeight)
	if err != nil {
		return nil, err
	}

	const marginX = 56
	const usableW = ScreenWidth - 2*marginX

	now := data.Forecast.FetchedAt
	cur := data.Forecast.Current
	dog := weather.EvaluateDogWalk(data.Forecast, data.Warnings)

	// 1. HEADER BAR (compact)
	y := 86
	c.DrawText(marginX, y, strings.ToUpper(data.Config.LocationName), FontBold, 42, ColBlack)
	dateStr := fmt.Sprintf("%s %d.%d.%d", weekdaysFI[now.Weekday()], now.Day(), int(now.Month()), now.Year())
	c.DrawText(marginX, y+38, dateStr, FontRegular, 26, ColDarkGray)

	c.DrawTextRight(ScreenWidth-marginX, y, now.Format("15:04"), FontBold, 52, ColBlack)
	c.DrawTextRight(ScreenWidth-marginX, y+38, "Päivitetty "+now.Format("15:04"), FontRegular, 23, ColMedGray)
	if data.Battery.Available {
		drawBatteryBadge(c, ScreenWidth-marginX-190, y-22, data.Battery)
	}

	c.FillRect(marginX, 144, usableW, 3, ColBlack)

	// 2. KOIRANULKOILUTUSSÄÄ — TOP ~25% OF SCREEN (y: 164..632, height = 468px)
	curY := 164
	dogH := 468
	c.DrawCard(marginX, curY, usableW, dogH, 20, 4, ColWhite, ColBlack)

	// Top banner inside dog-walk card
	bannerH := 74
	if dog.Level == weather.LevelAlert {
		c.FillRoundedRect(marginX+4, curY+4, usableW-8, bannerH, 16, ColBlack)
		c.FillRect(marginX+4, curY+bannerH-12, usableW-8, 16, ColBlack)
		c.DrawWarningTriangle(marginX+46, curY+4+bannerH/2, 38, ColWhite, ColBlack)
		c.DrawText(marginX+84, curY+52, "KOIRANULKOILUTUSSÄÄ (1 H)  —  "+dog.BannerTitle, FontBold, 28, ColWhite)
	} else if dog.Level == weather.LevelCaution {
		c.FillRoundedRect(marginX+4, curY+4, usableW-8, bannerH, 16, ColBlack)
		c.FillRect(marginX+4, curY+bannerH-12, usableW-8, 16, ColBlack)
		c.DrawText(marginX+28, curY+52, "KOIRANULKOILUTUSSÄÄ (1 H)  —  "+dog.BannerTitle, FontBold, 28, ColWhite)
	} else {
		c.FillRoundedRect(marginX+4, curY+4, usableW-8, bannerH, 16, ColCardBG)
		c.FillRect(marginX+4, curY+bannerH-12, usableW-8, 16, ColCardBG)
		c.FillRect(marginX+4, curY+bannerH+4, usableW-8, 2, ColBlack)
		c.DrawText(marginX+28, curY+52, "KOIRANULKOILUTUSSÄÄ (1 H)  —  "+dog.BannerTitle, FontBold, 28, ColBlack)
	}

	// 2x2 Grid of 1-second-glance tiles
	tilePad := 20
	tileW := (usableW - 3*tilePad) / 2
	tileH := 142
	gridTop := curY + bannerH + 22

	drawGlanceTile(c, marginX+tilePad, gridTop, tileW, tileH, dog.Rain)
	drawGlanceTile(c, marginX+tilePad*2+tileW, gridTop, tileW, tileH, dog.Slippery)
	drawGlanceTile(c, marginX+tilePad, gridTop+tileH+16, tileW, tileH, dog.TempWind)
	drawGlanceTile(c, marginX+tilePad*2+tileW, gridTop+tileH+16, tileW, tileH, dog.Warnings)

	// Bottom 1-line practical preparation takeaway
	adviceY := curY + dogH - 22
	c.DrawText(marginX+24, adviceY, "Varautuminen: "+dog.Advice, FontBold, 24, ColDarkGray)

	curY += dogH + 28

	// 3. NYKYSÄÄ + SEURAAVA TUNTI (15 MIN TARKKUUDELLA)
	// Compact current-weather info strip
	stripH := 78
	c.DrawCard(marginX, curY, usableW, stripH, 14, 2, ColVeryLight, ColLightGray)
	c.DrawWeatherIcon(marginX+48, curY+stripH/2, 54, weather.IconForWMO(cur.WeatherCode))
	nowSummary := fmt.Sprintf("Nyt %.1f°  %s   •   Tänään %.0f° / %.0f°",
		cur.TempC, weather.DescriptionFI(cur.WeatherCode), data.Forecast.Today.TempMin, data.Forecast.Today.TempMax)
	c.DrawText(marginX+92, curY+49, nowSummary, FontBold, 28, ColBlack)
	if data.Forecast.Today.Sunrise != "" && data.Forecast.Today.Sunset != "" {
		c.DrawTextRight(ScreenWidth-marginX-24, curY+49,
			fmt.Sprintf("Aurinko %s – %s", data.Forecast.Today.Sunrise, data.Forecast.Today.Sunset),
			FontRegular, 24, ColDarkGray)
	}
	curY += stripH + 26

	// 15-min cards section
	c.DrawText(marginX, curY+28, "SEURAAVA TUNTI  (15 min tarkkuudella)", FontBold, 30, ColBlack)
	nextHourSummary := summarizeNextHour(data.Forecast.Next15Min)
	c.DrawTextRight(ScreenWidth-marginX, curY+28, nextHourSummary, FontBold, 25, ColDarkGray)

	curY += 44
	sec1H := 365
	c.DrawCard(marginX, curY, usableW, sec1H, 18, 2, ColVeryLight, ColBlack)

	pts15 := data.Forecast.Next15Min
	if len(pts15) > 0 {
		cols := len(pts15)
		pad := 16
		colW := (usableW - pad*(cols+1)) / cols

		maxRain15 := 2.0
		for _, p := range pts15 {
			if p.Precipitation > maxRain15 {
				maxRain15 = p.Precipitation
			}
		}

		for i, p := range pts15 {
			cx := marginX + pad + i*(colW+pad)
			border := ColLightGray
			if i == 0 {
				border = ColBlack
			}
			c.DrawCard(cx, curY+16, colW, sec1H-32, 12, 2, ColWhite, border)

			midX := cx + colW/2
			timeLbl := p.Time.Format("15:04")
			if i == 0 {
				timeLbl = "Nyt"
			}
			c.DrawTextCentered(midX, curY+52, timeLbl, FontBold, 28, ColBlack)
			c.DrawWeatherIcon(midX, curY+98, 56, weather.IconForWMO(p.WeatherCode))

			barMaxH := 64
			barBottom := curY + 206
			barW := 42
			c.FillRect(midX-barW/2, barBottom-barMaxH, barW, barMaxH, ColCardBG)
			if p.Precipitation >= 0.05 {
				bh := int(math.Round((p.Precipitation / maxRain15) * float64(barMaxH)))
				if bh < 8 {
					bh = 8
				}
				if bh > barMaxH {
					bh = barMaxH
				}
				c.FillRect(midX-barW/2, barBottom-bh, barW, bh, ColBlack)
			}
			rainLbl := fmt.Sprintf("%.1f mm/h", p.Precipitation)
			rainCol := ColMedGray
			rainStyle := FontRegular
			if p.Precipitation >= 0.05 {
				rainCol = ColBlack
				rainStyle = FontBold
			}
			c.DrawTextCentered(midX, barBottom+28, rainLbl, rainStyle, 22, rainCol)

			c.FillRect(cx+16, barBottom+40, colW-32, 2, ColLightGray)

			c.DrawTextCentered(midX, barBottom+72, fmt.Sprintf("%.1f m/s", p.WindSpeedMS), FontBold, 26, ColBlack)
			c.DrawTextCentered(midX, barBottom+100, fmt.Sprintf("puuskat %.0f", p.WindGustsMS), FontRegular, 21, ColDarkGray)
			c.DrawTextCentered(midX, barBottom+128, fmt.Sprintf("%.1f°", p.TempC), FontRegular, 22, ColMedGray)
		}
	}

	curY += sec1H + 34

	// 4. SECTION: NEXT 12 HOURS — RAIN CHART + PROBABILITY + TEMP + WIND
	c.DrawText(marginX, curY+28, "TÄNÄÄN — SEURAAVAT 12 TUNTIA (Sade mm/h & %)", FontBold, 30, ColBlack)
	curY += 44

	footerTop := ScreenHeight - 74
	sec2H := footerTop - curY - 16
	c.DrawCard(marginX, curY, usableW, sec2H, 18, 2, ColWhite, ColBlack)

	hoursSummary := summarizeNext12Hours(data.Forecast.NextHours)
	c.DrawText(marginX+28, curY+42, hoursSummary, FontBold, 25, ColDarkGray)

	hrs := data.Forecast.NextHours
	if len(hrs) > 0 {
		chartLeft := marginX + 78
		chartRight := ScreenWidth - marginX - 28
		chartW := chartRight - chartLeft
		chartTop := curY + 86
		chartBottom := curY + sec2H - 165
		chartH := chartBottom - chartTop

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
				c.DrawDashedHLine(chartLeft, chartRight, gy, 8, 8, 2, ColLightGray)
			}
			val := maxRain * frac
			c.DrawTextRight(chartLeft-12, gy+8, fmt.Sprintf("%.1f", val), FontMono, 20, ColMedGray)
		}
		c.DrawText(marginX+16, chartTop-14, "mm/h", FontMono, 18, ColMedGray)

		slotW := chartW / len(hrs)
		barW := int(float64(slotW) * 0.56)

		for i, h := range hrs {
			midX := chartLeft + i*slotW + slotW/2

			if h.Precipitation >= 0.05 {
				bh := int(math.Round((h.Precipitation / maxRain) * float64(chartH)))
				if bh < 8 {
					bh = 8
				}
				if bh > chartH {
					bh = chartH
				}
				c.FillRoundedRect(midX-barW/2, chartBottom-bh, barW, bh, 6, ColBlack)
				c.DrawTextCentered(midX, chartBottom-bh-10, fmt.Sprintf("%.1f", h.Precipitation), FontBold, 21, ColBlack)
			} else if h.PrecipProb >= 20 {
				c.FillRect(midX-barW/2, chartBottom-6, barW, 6, ColLightGray)
			}

			c.DrawTextCentered(midX, chartBottom+32, h.Time.Format("15"), FontBold, 27, ColBlack)

			probStyle := FontRegular
			probCol := ColMedGray
			if h.PrecipProb >= 40 {
				probStyle = FontBold
				probCol = ColBlack
			}
			c.DrawTextCentered(midX, chartBottom+64, fmt.Sprintf("%d%%", h.PrecipProb), probStyle, 23, probCol)
			c.DrawTextCentered(midX, chartBottom+98, fmt.Sprintf("%.0f°", h.TempC), FontBold, 25, ColDarkGray)
			c.DrawTextCentered(midX, chartBottom+130, fmt.Sprintf("%.0f m/s", h.WindSpeedMS), FontRegular, 21, ColMedGray)
		}

		c.DrawTextRight(chartLeft-12, chartBottom+32, "Klo", FontRegular, 20, ColMedGray)
		c.DrawTextRight(chartLeft-12, chartBottom+64, "Sade", FontRegular, 20, ColMedGray)
		c.DrawTextRight(chartLeft-12, chartBottom+98, "Lämp.", FontRegular, 20, ColMedGray)
		c.DrawTextRight(chartLeft-12, chartBottom+130, "Tuuli", FontRegular, 20, ColMedGray)
	}

	// 5. FOOTER
	c.FillRect(marginX, footerTop, usableW, 2, ColLightGray)
	c.DrawText(marginX, footerTop+34, fmt.Sprintf("Lähde: FMI • %s", data.Config.FMIStationName), FontRegular, 21, ColMedGray)
	quietHint := fmt.Sprintf("Virransäästö • Yötauko %02d–%02d", data.Config.QuietStartHour, data.Config.QuietEndHour)
	c.DrawTextCentered(ScreenWidth/2, footerTop+34, quietHint, FontRegular, 21, ColMedGray)
	intervalMin := data.NextIntervalMin
	if intervalMin <= 0 {
		intervalMin = data.Config.UpdateIntervalMinutes
	}
	c.DrawTextRight(ScreenWidth-marginX, footerTop+34, fmt.Sprintf("Auto %d min", intervalMin), FontRegular, 21, ColMedGray)

	return c, nil
}

func drawGlanceTile(c *Canvas, x, y, w, h int, tile weather.StatusTile) {
	switch tile.Level {
	case weather.LevelAlert:
		c.FillRoundedRect(x, y, w, h, 14, ColBlack)
		c.DrawText(x+22, y+34, tile.Title, FontBold, 20, ColLightGray)
		c.DrawText(x+22, y+82, tile.Value, FontBold, 36, ColWhite)
		c.DrawText(x+22, y+118, tile.Subtext, FontRegular, 22, ColLightGray)
	case weather.LevelCaution:
		c.DrawCard(x, y, w, h, 14, 4, ColCardBG, ColBlack)
		// Bold left accent bar
		c.FillRect(x+4, y+14, 10, h-28, ColBlack)
		c.DrawText(x+28, y+34, tile.Title, FontBold, 20, ColDarkGray)
		c.DrawText(x+28, y+82, tile.Value, FontBold, 35, ColBlack)
		c.DrawText(x+28, y+118, tile.Subtext, FontRegular, 22, ColDarkGray)
	default:
		c.DrawCard(x, y, w, h, 14, 2, ColVeryLight, ColLightGray)
		c.DrawText(x+22, y+34, tile.Title, FontBold, 20, ColMedGray)
		c.DrawText(x+22, y+82, tile.Value, FontBold, 35, ColBlack)
		c.DrawText(x+22, y+118, tile.Subtext, FontRegular, 22, ColDarkGray)
	}
}

func summarizeNextHour(pts []weather.QuarterHourPoint) string {
	var maxRain float64
	var maxWind float64
	var firstRainTime time.Time
	for _, p := range pts {
		if p.Precipitation > maxRain {
			maxRain = p.Precipitation
		}
		if p.Precipitation >= 0.05 && firstRainTime.IsZero() {
			firstRainTime = p.Time
		}
		if p.WindGustsMS > maxWind {
			maxWind = p.WindGustsMS
		}
	}
	if maxRain < 0.05 {
		if maxWind >= 10 {
			return fmt.Sprintf("Poutaa, puuskaista tuulta (%.0f m/s)", maxWind)
		}
		return "Poutaa seuraavan 1,5 tunnin ajan"
	}
	return fmt.Sprintf("Sadetta alk. %s (max %.1f mm/h)", firstRainTime.Format("15:04"), maxRain)
}

func summarizeNext12Hours(hrs []weather.HourlyPoint) string {
	var maxRain float64
	var maxProb int
	var firstRainHour time.Time
	var peakHour time.Time
	for _, h := range hrs {
		if h.Precipitation > maxRain {
			maxRain = h.Precipitation
			peakHour = h.Time
		}
		if h.PrecipProb > maxProb {
			maxProb = h.PrecipProb
		}
		if (h.Precipitation >= 0.1 || h.PrecipProb >= 50) && firstRainHour.IsZero() {
			firstRainHour = h.Time
		}
	}
	if maxRain < 0.1 && maxProb < 35 {
		return "Ei merkittävää sadetta seuraavaan 12 tuntiin."
	}
	if maxRain >= 0.1 {
		return fmt.Sprintf("Sadetta klo %s alkaen — voimakkainta klo %s (%.1f mm/h, max %d%%).",
			firstRainHour.Format("15:04"), peakHour.Format("15:04"), maxRain, maxProb)
	}
	return fmt.Sprintf("Sateen mahdollisuus kasvaa klo %s alkaen (korkeimmillaan %d%%).",
		firstRainHour.Format("15:04"), maxProb)
}

func drawBatteryBadge(c *Canvas, rightX, topY int, bat sysinfo.BatteryInfo) {
	pctText := fmt.Sprintf("%d%%", bat.Percent)
	if bat.Charging {
		pctText = fmt.Sprintf("Lataa %d%%", bat.Percent)
	}
	textW := c.MeasureText(pctText, FontBold, 22)
	iconW, iconH := 38, 20
	gap := 10
	boltSpace := 0
	if bat.Charging {
		boltSpace = 22
	}
	iconX := rightX - textW - gap - iconW - 4 - boltSpace
	if bat.Charging {
		c.DrawBoltIcon(iconX+8, topY+iconH/2, 22, ColBlack)
		iconX += boltSpace
	}
	c.DrawBatteryIcon(iconX, topY, iconW, iconH, bat.Percent, bat.Charging)
	textCol := ColDarkGray
	if bat.Charging {
		textCol = ColBlack
	}
	c.DrawText(iconX+iconW+gap, topY+18, pctText, FontBold, 22, textCol)
}
