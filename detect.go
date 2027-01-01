package main

import (
	"bytes"
	"image"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"math"
	"os"
	"time"
)

type Frame struct {
	W, H int
	P    []byte // RGBA
}

func toFrame(im image.Image) *Frame {
	b := im.Bounds()
	r := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(r, r.Bounds(), im, b.Min, draw.Src)
	return &Frame{b.Dx(), b.Dy(), r.Pix}
}

func decodeFrame(b []byte) (*Frame, error) {
	im, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return toFrame(im), nil
}

func loadFrame(path string) (*Frame, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return decodeFrame(b)
}

func (f *Frame) crop(x, y, w, h int) *image.RGBA {
	src := &image.RGBA{Pix: f.P, Stride: f.W * 4, Rect: image.Rect(0, 0, f.W, f.H)}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Bounds(), src, image.Pt(x, y), draw.Src)
	return out
}

func savePNG(path string, im image.Image) error {
	var b bytes.Buffer
	if err := png.Encode(&b, im); err != nil {
		return err
	}
	return os.WriteFile(path, b.Bytes(), 0o644)
}

func luma(p []byte) float64 {
	return .299*float64(p[0]) + .587*float64(p[1]) + .114*float64(p[2])
}

// contrast : écart-type de la luminosité. Trop bas, l'image ressemble à un simple fondu.
func contrast(t *Frame) float64 {
	var s, s2 float64
	n := float64(t.W * t.H)
	for i := 0; i < len(t.P); i += 4 {
		v := luma(t.P[i:])
		s += v
		s2 += v * v
	}
	return math.Sqrt(math.Max(0, s2/n-(s/n)*(s/n)))
}

const (
	flatContrast = 6.0
	tolerance    = 40
	maxShift     = 2
)

// score (0 à 100). On cale d'abord l'image (à 2 pixels près), puis on retient le plus faible de :
//   - la part des pixels dont la couleur est proche ;
//   - la ressemblance des détails, bloc par bloc. Sans elle, deux textes différents
//     dans la même boîte de dialogue se ressemblent à 90 %.
func score(f, t *Frame, x0, y0 int) float64 {
	step := 1
	for t.W*t.H/(step*step) > 12000 {
		step++
	}
	best, bx, by := -1.0, 0, 0
	for dy := -maxShift; dy <= maxShift; dy++ {
		for dx := -maxShift; dx <= maxShift; dx++ {
			x1, y1 := x0+dx, y0+dy
			if x1 < 0 || y1 < 0 || x1+t.W > f.W || y1+t.H > f.H {
				continue
			}
			n, close := 0, 0
			for y := 0; y < t.H; y += step {
				ti, fi := y*t.W*4, ((y1+y)*f.W+x1)*4
				for x := 0; x < t.W; x += step {
					a, b := t.P[ti+x*4:ti+x*4+4], f.P[fi+x*4:fi+x*4+4]
					n++
					if diff(a[0], b[0]) <= tolerance && diff(a[1], b[1]) <= tolerance && diff(a[2], b[2]) <= tolerance {
						close++
					}
				}
			}
			s := float64(close) / float64(n)
			// à égalité, on préfère le décalage le plus faible
			s -= float64(dx*dx+dy*dy) * 1e-6
			if s > best {
				best, bx, by = s, x1, y1
			}
		}
	}
	if best < 0.5 {
		return math.Max(0, best) * 100
	}
	sum, blocks := 0.0, 0
	const size = 14
	for y := 0; y+size/2 <= t.H; y += size {
		for x := 0; x+size/2 <= t.W; x += size {
			if c, ok := blockMatch(f, t, bx, by, x, y, min(x+size, t.W), min(y+size, t.H)); ok {
				sum += c
				blocks++
			}
		}
	}
	if blocks > 0 {
		best = math.Min(best, sum/float64(blocks))
	}
	return math.Max(0, best) * 100
}

// blockMatch compare un petit bloc ; les blocs unis (sans détail) sont ignorés.
func blockMatch(f, t *Frame, fx, fy, x0, y0, x1, y1 int) (float64, bool) {
	var n, sa, sb, saa, sbb, sab float64
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			la, lb := luma(t.P[(y*t.W+x)*4:]), luma(f.P[((fy+y)*f.W+fx+x)*4:])
			n++
			sa += la
			sb += lb
			saa += la * la
			sbb += lb * lb
			sab += la * lb
		}
	}
	va, vb := saa-sa*sa/n, sbb-sb*sb/n
	if math.Sqrt(va/n) < 15 {
		return 0, false
	}
	if vb/n < 4 {
		return 0, true
	}
	return math.Max(0, (sab-sa*sb/n)/math.Sqrt(va*vb)), true
}

func diff(a, b byte) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

// Trigger décide quand une image vue devient une rencontre.
// Une rencontre n'est comptée qu'une fois tant que l'image reste affichée.
type Trigger struct {
	armed bool
	low   int
	next  time.Time
}

func (g *Trigger) Feed(s, threshold float64, now time.Time, pause time.Duration) bool {
	if s >= threshold {
		g.low = 0
		if g.armed {
			g.armed = false
			g.next = now.Add(pause)
			return true
		}
		return false
	}
	if s < threshold-8 {
		g.low++
	} else {
		g.low = 0
	}
	if !g.armed && g.low >= 2 && !now.Before(g.next) {
		g.armed = true
	}
	return false
}
