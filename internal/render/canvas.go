package render

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	ScreenWidth  = 1404
	ScreenHeight = 1872
)

var (
	ColBlack      = color.Gray{Y: 0}
	ColDarkGray   = color.Gray{Y: 55}
	ColMedGray    = color.Gray{Y: 120}
	ColLightGray  = color.Gray{Y: 210}
	ColCardBG     = color.Gray{Y: 242}
	ColVeryLight  = color.Gray{Y: 248}
	ColWhite      = color.Gray{Y: 255}
)

type FontStyle int

const (
	FontRegular FontStyle = iota
	FontBold
	FontMono
)

type Canvas struct {
	Img        *image.Gray
	regularTTF *opentype.Font
	boldTTF    *opentype.Font
	monoTTF    *opentype.Font
	faces      map[faceKey]font.Face
}

type faceKey struct {
	style FontStyle
	size  float64
}

func NewCanvas(w, h int) (*Canvas, error) {
	reg, err := opentype.Parse(goregular.TTF)
	if err != nil {
		return nil, err
	}
	bld, err := opentype.Parse(gobold.TTF)
	if err != nil {
		return nil, err
	}
	mon, err := opentype.Parse(gomono.TTF)
	if err != nil {
		return nil, err
	}
	img := image.NewGray(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), &image.Uniform{ColWhite}, image.Point{}, draw.Src)
	return &Canvas{
		Img:        img,
		regularTTF: reg,
		boldTTF:    bld,
		monoTTF:    mon,
		faces:      make(map[faceKey]font.Face),
	}, nil
}

func (c *Canvas) face(style FontStyle, size float64) font.Face {
	key := faceKey{style: style, size: size}
	if f, ok := c.faces[key]; ok {
		return f
	}
	ttf := c.regularTTF
	if style == FontBold {
		ttf = c.boldTTF
	} else if style == FontMono {
		ttf = c.monoTTF
	}
	f, err := opentype.NewFace(ttf, &opentype.FaceOptions{
		Size:    size,
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		panic(err)
	}
	c.faces[key] = f
	return f
}

func (c *Canvas) MeasureText(text string, style FontStyle, size float64) int {
	f := c.face(style, size)
	d := &font.Drawer{Face: f}
	return d.MeasureString(text).Ceil()
}

func (c *Canvas) DrawText(x, y int, text string, style FontStyle, size float64, col color.Gray) {
	f := c.face(style, size)
	d := &font.Drawer{
		Dst:  c.Img,
		Src:  image.NewUniform(col),
		Face: f,
		Dot:  fixed.P(x, y),
	}
	d.DrawString(text)
}

func (c *Canvas) DrawTextCentered(cx, y int, text string, style FontStyle, size float64, col color.Gray) {
	w := c.MeasureText(text, style, size)
	c.DrawText(cx-w/2, y, text, style, size, col)
}

func (c *Canvas) DrawTextRight(rx, y int, text string, style FontStyle, size float64, col color.Gray) {
	w := c.MeasureText(text, style, size)
	c.DrawText(rx-w, y, text, style, size, col)
}

func (c *Canvas) DrawWrappedText(x, y, maxWidth, lineHeight int, text string, style FontStyle, size float64, col color.Gray, maxLines int) int {
	words := strings.Fields(text)
	if len(words) == 0 {
		return y
	}
	line := words[0]
	lines := 0
	for _, w := range words[1:] {
		cand := line + " " + w
		if c.MeasureText(cand, style, size) <= maxWidth {
			line = cand
		} else {
			c.DrawText(x, y, line, style, size, col)
			y += lineHeight
			lines++
			if maxLines > 0 && lines >= maxLines {
				return y
			}
			line = w
		}
	}
	if maxLines == 0 || lines < maxLines {
		c.DrawText(x, y, line, style, size, col)
		y += lineHeight
	}
	return y
}

func (c *Canvas) FillRect(x, y, w, h int, col color.Gray) {
	r := image.Rect(x, y, x+w, y+h).Intersect(c.Img.Bounds())
	draw.Draw(c.Img, r, &image.Uniform{col}, image.Point{}, draw.Src)
}

func (c *Canvas) StrokeRect(x, y, w, h, thickness int, col color.Gray) {
	c.FillRect(x, y, w, thickness, col)
	c.FillRect(x, y+h-thickness, w, thickness, col)
	c.FillRect(x, y, thickness, h, col)
	c.FillRect(x+w-thickness, y, thickness, h, col)
}

func (c *Canvas) FillRoundedRect(x, y, w, h, r int, col color.Gray) {
	if r <= 0 {
		c.FillRect(x, y, w, h, col)
		return
	}
	if r*2 > w {
		r = w / 2
	}
	if r*2 > h {
		r = h / 2
	}
	for py := y; py < y+h; py++ {
		for px := x; px < x+w; px++ {
			dx, dy := 0, 0
			if px < x+r {
				dx = (x + r) - px
			} else if px >= x+w-r {
				dx = px - (x + w - r - 1)
			}
			if py < y+r {
				dy = (y + r) - py
			} else if py >= y+h-r {
				dy = py - (y + h - r - 1)
			}
			if dx == 0 || dy == 0 || dx*dx+dy*dy <= r*r {
				c.SetPixel(px, py, col)
			}
		}
	}
}

func (c *Canvas) StrokeRoundedRect(x, y, w, h, r, thickness int, col color.Gray) {
	c.FillRoundedRect(x, y, w, h, r, col)
	innerR := r - thickness
	if innerR < 0 {
		innerR = 0
	}
	// Note: caller fills inner background if needed; for clean border on arbitrary bg:
	_ = innerR
}

func (c *Canvas) DrawCard(x, y, w, h, r, borderWidth int, bg, border color.Gray) {
	if borderWidth > 0 {
		c.FillRoundedRect(x, y, w, h, r, border)
		ir := r - borderWidth
		if ir < 0 {
			ir = 0
		}
		c.FillRoundedRect(x+borderWidth, y+borderWidth, w-2*borderWidth, h-2*borderWidth, ir, bg)
	} else {
		c.FillRoundedRect(x, y, w, h, r, bg)
	}
}

func (c *Canvas) SetPixel(x, y int, col color.Gray) {
	if x >= 0 && y >= 0 && x < c.Img.Bounds().Dx() && y < c.Img.Bounds().Dy() {
		c.Img.SetGray(x, y, col)
	}
}

func (c *Canvas) FillCircle(cx, cy, r int, col color.Gray) {
	r2 := r * r
	for dy := -r; dy <= r; dy++ {
		for dx := -r; dx <= r; dx++ {
			if dx*dx+dy*dy <= r2 {
				c.SetPixel(cx+dx, cy+dy, col)
			}
		}
	}
}

func (c *Canvas) StrokeCircle(cx, cy, r, thickness int, col color.Gray) {
	outer := float64(r)
	inner := float64(r - thickness)
	if inner < 0 {
		inner = 0
	}
	for dy := -r - 1; dy <= r+1; dy++ {
		for dx := -r - 1; dx <= r+1; dx++ {
			d := math.Hypot(float64(dx), float64(dy))
			if d <= outer && d >= inner {
				c.SetPixel(cx+dx, cy+dy, col)
			}
		}
	}
}

func (c *Canvas) DrawLine(x1, y1, x2, y2, thickness int, col color.Gray) {
	dx := float64(x2 - x1)
	dy := float64(y2 - y1)
	steps := int(math.Max(math.Abs(dx), math.Abs(dy)))
	if steps == 0 {
		c.FillCircle(x1, y1, thickness/2, col)
		return
	}
	rad := thickness / 2
	if rad < 1 {
		rad = 1
	}
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		px := int(math.Round(float64(x1) + dx*t))
		py := int(math.Round(float64(y1) + dy*t))
		if thickness <= 1 {
			c.SetPixel(px, py, col)
		} else {
			c.FillCircle(px, py, rad, col)
		}
	}
}

func (c *Canvas) DrawDashedHLine(x1, x2, y, dash, gap, thickness int, col color.Gray) {
	for x := x1; x < x2; x += dash + gap {
		end := x + dash
		if end > x2 {
			end = x2
		}
		c.FillRect(x, y, end-x, thickness, col)
	}
}
