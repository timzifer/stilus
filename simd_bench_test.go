//go:build goexperiment.simd && (amd64 || (go1.27 && (arm64 || wasm)))

package stilus

import (
	"fmt"
	"testing"
)

// kernelMode is a set of kernels the build can use. kernelModes lists them,
// the ones in use when it is called last.
type kernelMode struct {
	name string
	set  func()
}

// BenchmarkSpanKernels compares the scalar and the vector span kernels per
// span length (ns per span; divide by the length for ns per pixel).
func BenchmarkSpanKernels(b *testing.B) {
	modes, minSpan := kernelModes(), minSIMDSpan
	minSIMDSpan = 4
	defer func() {
		modes[len(modes)-1].set()
		minSIMDSpan = minSpan
	}()
	for _, n := range []int{4, 8, 16, 64, 256, 1024} {
		d, s := make([]uint32, n), make([]uint32, n)
		cov := make([]uint8, n)
		c := PackRGBA(rgba(20, 40, 60, 255))
		t := PackRGBA(rgba(10, 20, 30, 128))
		for i := range cov {
			cov[i] = uint8(37 + i*13)
			s[i] = t
		}
		for _, k := range []struct {
			name string
			draw func()
		}{
			{"covOpaque", func() { covOpaque(d, cov, c, expand(c)) }},
			{"covOver", func() { covOver(d, cov, expand(t)) }},
			{"runOver", func() { runOver(d, t) }},
			{"runLerp", func() { runLerp(d, c, 100) }},
			{"spanOver", func() { spanOver(d, s, 255, 255) }},
			{"spanOverAlpha", func() { spanOver(d, s, 200, 100) }},
			{"spanOverCov", func() { spanOverCov(d, s, 255, cov) }},
		} {
			for _, m := range modes {
				m.set()
				b.Run(fmt.Sprintf("%s/%d/%s", k.name, n, m.name), func(b *testing.B) {
					for i := 0; i < b.N; i++ {
						k.draw()
					}
				})
			}
		}
	}
}
