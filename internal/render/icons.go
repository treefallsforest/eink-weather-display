package render

import (
	"image/color"
	"math"

	"eink-weather-display/internal/weather"
)

// DrawWeatherIcon draws a crisp, high-contrast vector weather icon centered at (cx, cy) with size s.
func (c *Canvas) DrawWeatherIcon(cx, cy, s int, kind weather.IconKind) {
	switch kind {
	case weather.IconClear:
		c.drawSun(cx, cy, s)
	case weather.IconPartlyCloudy:
		c.drawSun(cx-s/6, cy-s/6, int(float64(s)*0.65))
		c.drawCloud(cx+s/10, cy+s/10, int(float64(s)*0.8), ColWhite, ColBlack)
	case weather.IconCloudy:
		c.drawCloud(cx, cy+s/14, s, ColWhite, ColBlack)
	case weather.IconFog:
		c.drawCloud(cx, cy-s/10, int(float64(s)*0.82), ColWhite, ColBlack)
		c.drawFogLines(cx, cy+s/4, s)
	case weather.IconDrizzle:
		c.drawCloud(cx, cy-s/8, int(float64(s)*0.85), ColWhite, ColBlack)
		c.drawRainDrops(cx, cy+s/5, s, 2, false)
	case weather.IconRain:
		c.drawCloud(cx, cy-s/8, int(float64(s)*0.85), ColCardBG, ColBlack)
		c.drawRainDrops(cx, cy+s/5, s, 3, false)
	case weather.IconHeavyRain:
		c.drawCloud(cx, cy-s/8, int(float64(s)*0.85), ColLightGray, ColBlack)
		c.drawRainDrops(cx, cy+s/5, s, 4, true)
	case weather.IconSnow:
		c.drawCloud(cx, cy-s/8, int(float64(s)*0.85), ColWhite, ColBlack)
		c.drawSnowFlakes(cx, cy+s/4, s)
	case weather.IconThunder:
		c.drawCloud(cx, cy-s/8, int(float64(s)*0.85), ColLightGray, ColBlack)
		c.drawLightning(cx, cy+s/6, s)
	default:
		c.drawCloud(cx, cy, s, ColWhite, ColBlack)
	}
}

func (c *Canvas) drawSun(cx, cy, s int) {
	r := s / 4
	stroke := maxInt(3, s/28)
	c.FillCircle(cx, cy, r, ColWhite)
	c.StrokeCircle(cx, cy, r, stroke, ColBlack)
	inner := float64(r) * 1.38
	outer := float64(r) * 1.85
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi / 4.0
		x1 := cx + int(math.Round(math.Cos(ang)*inner))
		y1 := cy + int(math.Round(math.Sin(ang)*inner))
		x2 := cx + int(math.Round(math.Cos(ang)*outer))
		y2 := cy + int(math.Round(math.Sin(ang)*outer))
		c.DrawLine(x1, y1, x2, y2, stroke, ColBlack)
	}
}

func (c *Canvas) drawCloud(cx, cy, s int, fill, strokeCol color.Gray) {
	st := maxInt(3, s/28)
	w := int(float64(s) * 0.78)
	r1 := int(float64(s) * 0.20)
	r2 := int(float64(s) * 0.25)
	r3 := int(float64(s) * 0.17)
	baseY := cy + int(float64(s)*0.12)

	// Outer black silhouette
	c.FillCircle(cx-w/4, baseY-r1/2, r1+st, strokeCol)
	c.FillCircle(cx+w/20, baseY-r2+r1/4, r2+st, strokeCol)
	c.FillCircle(cx+w/3, baseY-r3/2, r3+st, strokeCol)
	c.FillRect(cx-w/4, baseY-r1-st, w*7/12, r1+st*2, strokeCol)
	c.FillRect(cx-w/4, baseY-r3, w*7/12, r3+st, strokeCol)

	// Inner fill
	c.FillCircle(cx-w/4, baseY-r1/2, r1, fill)
	c.FillCircle(cx+w/20, baseY-r2+r1/4, r2, fill)
	c.FillCircle(cx+w/3, baseY-r3/2, r3, fill)
	c.FillRect(cx-w/4, baseY-r1+2, w*7/12, r1-2, fill)
	c.FillRect(cx-w/4, baseY-r3, w*7/12, r3, fill)
}

func (c *Canvas) drawFogLines(cx, cy, s int) {
	st := maxInt(3, s/28)
	w := int(float64(s) * 0.65)
	gap := maxInt(8, s/10)
	for i := 0; i < 3; i++ {
		y := cy + i*gap
		off := 0
		if i == 1 {
			off = s / 16
		}
		c.FillRoundedRect(cx-w/2+off, y, w-off, st, st/2, ColDarkGray)
	}
}

func (c *Canvas) drawRainDrops(cx, cy, s, count int, heavy bool) {
	st := maxInt(3, s/28)
	if heavy {
		st = maxInt(4, s/22)
	}
	span := int(float64(s) * 0.50)
	lenY := int(float64(s) * 0.22)
	if heavy {
		lenY = int(float64(s) * 0.27)
	}
	for i := 0; i < count; i++ {
		frac := 0.5
		if count > 1 {
			frac = float64(i) / float64(count-1)
		}
		x := cx - span/2 + int(frac*float64(span))
		yOff := 0
		if i%2 == 1 {
			yOff = s / 16
		}
		c.DrawLine(x+lenY/4, cy+yOff, x-lenY/4, cy+yOff+lenY, st, ColBlack)
	}
}

func (c *Canvas) drawSnowFlakes(cx, cy, s int) {
	r := maxInt(4, s/20)
	span := int(float64(s) * 0.48)
	for i := 0; i < 3; i++ {
		x := cx - span/2 + i*(span/2)
		y := cy + (i%2)*(s/12)
		c.FillCircle(x, y, r, ColBlack)
	}
}

func (c *Canvas) drawLightning(cx, cy, s int) {
	st := maxInt(4, s/22)
	h := int(float64(s) * 0.32)
	w := int(float64(s) * 0.14)
	c.DrawLine(cx+w/3, cy-h/4, cx-w/2, cy+h/4, st, ColBlack)
	c.DrawLine(cx-w/2, cy+h/4, cx+w/2, cy+h/4, st, ColBlack)
	c.DrawLine(cx+w/2, cy+h/4, cx-w/3, cy+h*3/4, st, ColBlack)
}

// DrawWindArrow draws a directional arrow pointing in the direction the wind is blowing TO
// (meteorological wind_direction_10m is where wind comes FROM, so arrow points deg + 180).
func (c *Canvas) DrawWindArrow(cx, cy, r int, fromDeg float64, col color.Gray) {
	c.StrokeCircle(cx, cy, r, 3, col)
	toRad := (fromDeg + 180.0 - 90.0) * math.Pi / 180.0
	lenA := float64(r) * 0.62
	x1 := cx - int(math.Round(math.Cos(toRad)*lenA*0.7))
	y1 := cy - int(math.Round(math.Sin(toRad)*lenA*0.7))
	x2 := cx + int(math.Round(math.Cos(toRad)*lenA))
	y2 := cy + int(math.Round(math.Sin(toRad)*lenA))
	c.DrawLine(x1, y1, x2, y2, 4, col)

	headLen := float64(r) * 0.38
	for _, da := range []float64{2.5, -2.5} {
		hx := x2 + int(math.Round(math.Cos(toRad+da)*headLen))
		hy := y2 + int(math.Round(math.Sin(toRad+da)*headLen))
		c.DrawLine(x2, y2, hx, hy, 4, col)
	}
}

// DrawWarningTriangle draws a high-contrast exclamation triangle for weather warnings.
func (c *Canvas) DrawWarningTriangle(cx, cy, s int, stroke, bg color.Gray) {
	topX, topY := cx, cy-s/2
	leftX, leftY := cx-s/2, cy+s/2
	rightX, rightY := cx+s/2, cy+s/2
	c.DrawLine(topX, topY, leftX, leftY, 5, stroke)
	c.DrawLine(leftX, leftY, rightX, rightY, 5, stroke)
	c.DrawLine(rightX, rightY, topX, topY, 5, stroke)
	_ = bg
	// Exclamation mark
	c.FillRect(cx-3, cy-s/6, 6, s/3, stroke)
	c.FillCircle(cx, cy+s/3, 4, stroke)
}

// DrawBatteryIcon draws a crisp small battery icon at (x, y) with size (w, h).
func (c *Canvas) DrawBatteryIcon(x, y, w, h, percent int, charging bool) {
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	// Outer casing
	c.DrawCard(x, y, w, h, 4, 2, ColWhite, ColBlack)
	// Positive terminal nub on right
	nubH := h / 2
	c.FillRect(x+w, y+(h-nubH)/2, 4, nubH, ColBlack)
	// Inner charge fill
	pad := 4
	innerW := w - 2*pad
	innerH := h - 2*pad
	fillW := int(math.Round(float64(innerW) * float64(percent) / 100.0))
	if percent > 0 && fillW < 3 {
		fillW = 3
	}
	// Fill bar
	if fillW > 0 {
		c.FillRect(x+pad, y+pad, fillW, innerH, ColBlack)
	}
	_ = charging
}

// DrawBoltIcon draws a crisp, high-contrast charging lightning bolt centered at (cx, cy) with height h.
func (c *Canvas) DrawBoltIcon(cx, cy, h int, col color.Gray) {
	w := h / 2
	c.DrawLine(cx+w/3, cy-h/2, cx-w/2, cy+1, 3, col)
	c.DrawLine(cx-w/2, cy+1, cx+w/2, cy+1, 3, col)
	c.DrawLine(cx+w/2, cy+1, cx-w/3, cy+h/2, 3, col)
}

// DrawCheckCircle draws a clean checkmark inside a circle centered at (cx, cy) with radius r.
func (c *Canvas) DrawCheckCircle(cx, cy, r int, col color.Gray) {
	st := maxInt(4, r/9)
	c.StrokeCircle(cx, cy, r, st, col)
	c.DrawLine(cx-r/2+4, cy+2, cx-r/8, cy+r/3+2, st+1, col)
	c.DrawLine(cx-r/8, cy+r/3+2, cx+r/2-2, cy-r/3, st+1, col)
}

// DrawSnowCrystal draws a crisp 6-pointed ice/frost crystal centered at (cx, cy) with radius r.
func (c *Canvas) DrawSnowCrystal(cx, cy, r int, col color.Gray) {
	st := maxInt(4, r/10)
	for i := 0; i < 3; i++ {
		ang := float64(i) * math.Pi / 3.0
		dx := int(math.Round(math.Cos(ang) * float64(r)))
		dy := int(math.Round(math.Sin(ang) * float64(r)))
		c.DrawLine(cx-dx, cy-dy, cx+dx, cy+dy, st, col)
		// Small branches near each tip
		for _, sign := range []float64{-1, 1} {
			bx := cx + int(math.Round(math.Cos(ang)*float64(r)*0.65*sign))
			by := cy + int(math.Round(math.Sin(ang)*float64(r)*0.65*sign))
			for _, branchAng := range []float64{ang + 0.7, ang - 0.7} {
				ex := bx + int(math.Round(math.Cos(branchAng)*float64(r)*0.28*sign))
				ey := by + int(math.Round(math.Sin(branchAng)*float64(r)*0.28*sign))
				c.DrawLine(bx, by, ex, ey, maxInt(3, st-1), col)
			}
		}
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
