//go:build goexperiment.simd && amd64

package stilus

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math/rand"
	"testing"
)

// BenchmarkSpanKernels compares scalar, AVX2 and AVX-512 span kernels per
// span length (ns per span; divide by the length for ns per pixel).
func BenchmarkSpanKernels(b *testing.B) {
	simd, w512 := useSIMD, use512
	defer func() { useSIMD, use512 = simd, w512 }()
	modes := []struct {
		name       string
		simd, w512 bool
	}{{"scalar", false, false}, {"avx2", simd, false}, {"avx512", simd, w512}}
	for _, n := range []int{4, 16, 64, 256, 1024} {
		d := make([]uint32, n)
		cov := make([]uint8, n)
		for i := range cov {
			cov[i] = uint8(37 + i*13)
		}
		c := PackRGBA(rgba(20, 40, 60, 255))
		t := PackRGBA(rgba(10, 20, 30, 128))
		for _, m := range modes {
			useSIMD, use512 = m.simd, m.w512
			minSIMDSpan = 4
			b.Run(fmt.Sprintf("covOpaque/%d/%s", n, m.name), func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					covOpaque(d, cov, c, expand(c))
				}
			})
			b.Run(fmt.Sprintf("covOver/%d/%s", n, m.name), func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					covOver(d, cov, expand(t))
				}
			})
			b.Run(fmt.Sprintf("runOver/%d/%s", n, m.name), func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					runOver(d, t)
				}
			})
		}
	}
	minSIMDSpan = 16
}

// TestMaskOver compares the blending of masks with and without vectors, for
// every coverage and for widths around a block.
func TestMaskOver(t *testing.T) {
	if !useSIMD {
		t.Skip("no AVX2")
	}
	defer func() { useSIMD = true }()
	var c Canvas
	rnd := rand.New(rand.NewSource(1))
	for w := 1; w <= 37; w++ {
		mask := image.NewAlpha(image.Rect(-3, -2, w+2, 40))
		for i := range mask.Pix {
			if v := rnd.Intn(4); v == 1 {
				mask.Pix[i] = 255
			} else if v > 1 {
				mask.Pix[i] = uint8(rnd.Intn(256))
			}
		}
		origin := image.Pt(7, 5)
		r := image.Rect(6, 4, 6+w, 44)
		for _, col := range []color.RGBA{{0, 0, 0, 255}, {200, 30, 90, 255}, {60, 0, 120, 130}, {1, 1, 1, 1}} {
			var got [2]*image.RGBA
			for i := range got {
				got[i] = image.NewRGBA(image.Rect(2, 1, 60, 50))
				seed := rand.New(rand.NewSource(int64(w)))
				for k := 0; k < len(got[i].Pix); k += 4 {
					a := seed.Intn(256)
					got[i].Pix[k], got[i].Pix[k+1], got[i].Pix[k+2], got[i].Pix[k+3] = uint8(seed.Intn(a+1)), uint8(seed.Intn(a+1)), uint8(seed.Intn(a+1)), uint8(a)
				}
				var tg target
				tg.set(got[i])
				useSIMD = i == 1
				c.blitMask(&tg, mask, origin, PackRGBA(col), r)
			}
			if !bytes.Equal(got[0].Pix, got[1].Pix) {
				t.Fatalf("width %d, colour %v: not the same bytes", w, col)
			}
		}
	}
}
