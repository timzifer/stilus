package stilus

import (
	"image"
	"image/color"
	"math/rand"
	"testing"
)

// square appends a rectangle, clockwise or the other way round.
func square(p *Path, x0, y0, x1, y1 float32, reversed bool) {
	p.MoveTo(x0, y0)
	if reversed {
		p.LineTo(x0, y1)
		p.LineTo(x1, y1)
		p.LineTo(x1, y0)
	} else {
		p.LineTo(x1, y0)
		p.LineTo(x1, y1)
		p.LineTo(x0, y1)
	}
	p.Close()
}

// fillers draws p with every way to fill a path.
var fillers = []struct {
	name string
	draw func(c *Canvas, p *Path, m Matrix, rule FillRule, paint *Paint)
}{
	{"Fill", func(c *Canvas, p *Path, m Matrix, rule FillRule, paint *Paint) { c.Fill(p, m, rule, paint) }},
	{"FillShape", func(c *Canvas, p *Path, m Matrix, rule FillRule, paint *Paint) {
		var s Shape
		s.SetFill(p, m, rule)
		c.FillShape(&s, paint)
	}},
	{"FillUnion", func(c *Canvas, p *Path, m Matrix, rule FillRule, paint *Paint) {
		var u Union
		u.Fill(p, m, rule)
		c.FillUnion(&u, paint)
	}},
	{"ClipPath", func(c *Canvas, p *Path, m Matrix, rule FillRule, paint *Paint) {
		c.ClipPath(p, m, rule)
		var all Path
		all.Rect(-100, -100, 1000, 1000)
		c.Fill(&all, Identity, NonZero, paint)
	}},
}

func fillAlpha(draw func(*Canvas, *Path, Matrix, FillRule, *Paint), p *Path, m Matrix, rule FillRule, b image.Rectangle) *image.RGBA {
	img := image.NewRGBA(b)
	draw(NewCanvas(img), p, m, rule, &Paint{Color: color.RGBA{255, 255, 255, 255}})
	return img
}

// Contours that share an edge inside a pixel cover it whichever way they
// wind (#84).
func TestAbuttingContoursOppositeWinding(t *testing.T) {
	for _, f := range fillers {
		for _, rule := range []FillRule{NonZero, EvenOdd} {
			for _, m := range []Matrix{Identity, {-1, 0, 0, 1, 9, 0}} {
				for _, first := range []bool{false, true} {
					var p Path
					square(&p, 0, 0, 4.5, 4, first)
					square(&p, 4.5, 0, 9, 4, !first)
					img := fillAlpha(f.draw, &p, m, rule, image.Rect(0, 0, 9, 4))
					for x := 0; x < 9; x++ {
						if a := img.RGBAAt(x, 2).A; a != 255 {
							t.Errorf("%s rule %d m %v first %v: alpha %d at x=%d", f.name, rule, m, first, a, x)
						}
					}
				}
			}
		}
	}
}

// A disc of four quarters winding alternately (circle_r350 of the COLRv1
// test font) is the disc of quarters winding alike.
func TestQuarteredDisc(t *testing.T) {
	disc := func(alternate bool) *Path {
		var p Path
		const c, r, k = 10.5, 8, 8 * kappa
		for i, s := range [4][2]float32{{1, 1}, {-1, 1}, {-1, -1}, {1, -1}} {
			ax, ay, bx, by := c+s[0]*r, float32(c), float32(c), c+s[1]*r
			c1x, c1y, c2x, c2y := ax, c+s[1]*k, c+s[0]*k, by
			// Mirrored in one axis, every other quarter winds against its
			// neighbours; it is turned round to wind like them.
			if !alternate && i%2 == 1 {
				ax, ay, bx, by = bx, by, ax, ay
				c1x, c1y, c2x, c2y = c2x, c2y, c1x, c1y
			}
			p.MoveTo(c, c)
			p.LineTo(ax, ay)
			p.CubicTo(c1x, c1y, c2x, c2y, bx, by)
			p.Close()
		}
		return &p
	}
	alike, alternate := disc(false), disc(true)
	signs := func(p *Path) (pos int) {
		for vi, pi := 0, 0; vi < len(p.Verbs); {
			var a float64
			if a, vi, pi = contourArea(p, vi, pi); a > 0 {
				pos++
			}
		}
		return pos
	}
	if n, k := signs(alike), signs(alternate); n%4 != 0 || k != 2 {
		t.Fatalf("test paths: %d and %d of 4 quarters wind forward", n, k)
	}
	b := image.Rect(0, 0, 21, 21)
	for _, f := range fillers {
		want := fillAlpha(f.draw, alike, Identity, NonZero, b)
		got := fillAlpha(f.draw, alternate, Identity, NonZero, b)
		if string(want.Pix) != string(got.Pix) {
			t.Errorf("%s: quarters winding alternately differ from quarters winding alike", f.name)
		}
		if a := got.RGBAAt(10, 5).A; a != 255 {
			t.Errorf("%s: alpha %d on the seam", f.name, a)
		}
	}
}

// Turning contours keeps holes, whichever contour comes first and whether
// other parts of the path wind the other way.
func TestOppositeWindingKeepsHoles(t *testing.T) {
	for _, holeFirst := range []bool{false, true} {
		var p Path
		add := func(x float32, rev bool) {
			if holeFirst {
				square(&p, x+2, 2, x+6, 6, !rev)
				square(&p, x, 0, x+8.5, 8, rev)
			} else {
				square(&p, x, 0, x+8.5, 8, rev)
				square(&p, x+2, 2, x+6, 6, !rev)
			}
		}
		add(0, false)
		add(8.5, true)
		for _, f := range fillers {
			img := fillAlpha(f.draw, &p, Identity, NonZero, image.Rect(0, 0, 17, 8))
			for _, c := range []struct {
				x, y int
				a    uint8
			}{{1, 4, 255}, {4, 4, 0}, {7, 4, 255}, {8, 4, 255}, {9, 4, 255}, {12, 4, 0}, {16, 4, 255}} {
				if a := img.RGBAAt(c.x, c.y).A; a != c.a {
					t.Errorf("%s holeFirst %v: alpha %d at (%d,%d), want %d", f.name, holeFirst, a, c.x, c.y, c.a)
				}
			}
		}
	}
}

// Whatever is turned, the fill rule's result is kept: on whole pixels a
// path of rectangles winding at random has the winding numbers of its
// rectangles.
func TestTurnedContoursKeepFillRule(t *testing.T) {
	rng := rand.New(rand.NewSource(84))
	const n = 24
	for i := 0; i < 400; i++ {
		var p Path
		var wind [n][n]int
		for k := 2 + rng.Intn(12); k > 0; k-- {
			x0, y0 := rng.Intn(n-1), rng.Intn(n-1)
			x1, y1 := min(n, x0+1+rng.Intn(9)), min(n, y0+1+rng.Intn(9))
			rev := rng.Intn(2) == 0
			square(&p, float32(x0), float32(y0), float32(x1), float32(y1), rev)
			for y := y0; y < y1; y++ {
				for x := x0; x < x1; x++ {
					if rev {
						wind[y][x]--
					} else {
						wind[y][x]++
					}
				}
			}
		}
		for _, rule := range []FillRule{NonZero, EvenOdd} {
			for _, f := range fillers {
				img := fillAlpha(f.draw, &p, Identity, rule, image.Rect(0, 0, n, n))
				for y := range wind {
					for x, w := range wind[y] {
						in := w != 0
						if rule == EvenOdd {
							in = w&1 != 0
						}
						if a := img.RGBAAt(x, y).A; (a == 255) != in || (a == 0) == in {
							t.Fatalf("path %d %s rule %d: alpha %d at (%d,%d), winding %d", i, f.name, rule, a, x, y, w)
						}
					}
				}
			}
		}
	}
}

// In a union, parts of one path that wind in both directions add to the
// other elements' coverage.
func TestUnionMixedWinding(t *testing.T) {
	for _, m := range []Matrix{Identity, {1, 0, 0, -1, 0, 4}} {
		var p, q Path
		square(&p, 0, 0, 4.5, 4, false)
		square(&p, 9.5, 0, 14, 4, true)
		square(&q, 4.5, 0, 9.5, 4, false)
		var u Union
		u.Fill(&p, m, NonZero)
		u.Fill(&q, m, NonZero)
		img := image.NewRGBA(image.Rect(0, 0, 14, 4))
		NewCanvas(img).FillUnion(&u, &Paint{Color: color.RGBA{255, 255, 255, 255}})
		for x := 0; x < 14; x++ {
			if a := img.RGBAAt(x, 2).A; a != 255 {
				t.Errorf("m %v: alpha %d at x=%d", m, a, x)
			}
		}
	}
}

func TestMixedWindingAllocs(t *testing.T) {
	var p Path
	for i := 0; i < 40; i++ {
		square(&p, float32(i)*4.5, 0, float32(i+1)*4.5, 20, i%2 == 0)
	}
	c := NewCanvas(image.NewRGBA(image.Rect(0, 0, 200, 20)))
	paint := &Paint{Color: color.RGBA{10, 20, 30, 255}}
	c.Fill(&p, Identity, NonZero, paint)
	if n := testing.AllocsPerRun(50, func() { c.Fill(&p, Identity, NonZero, paint) }); n != 0 {
		t.Errorf("%v allocations per fill", n)
	}
}

// BenchmarkFillContours fills a page of glyph-like rings, whose holes wind
// against them, and of tiles winding alternately.
func BenchmarkFillContours(b *testing.B) {
	var rings, tiles Path
	for y := 0; y < 50; y++ {
		for x := 0; x < 80; x++ {
			fx, fy := float32(x)*8, float32(y)*12
			rings.Ellipse(fx+4, fy+5, 3, 4)
			n := len(rings.Points)
			rings.Ellipse(fx+4, fy+5, 2, 3)
			hole := rings.Points[n:]
			for i, j := 0, len(hole)-1; i < j; i, j = i+1, j-1 {
				hole[i], hole[j] = hole[j], hole[i]
			}
			square(&tiles, fx*1.01, fy, fx*1.01+8.08, fy+12, (x+y)%2 == 0)
		}
	}
	for _, bc := range []struct {
		name string
		p    *Path
	}{{"rings", &rings}, {"tiles", &tiles}} {
		b.Run(bc.name, func(b *testing.B) {
			c := NewCanvas(image.NewRGBA(image.Rect(0, 0, 640, 600)))
			paint := &Paint{Color: color.RGBA{10, 20, 30, 255}}
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				c.Fill(bc.p, Identity, NonZero, paint)
			}
		})
	}
}
