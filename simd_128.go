//go:build goexperiment.simd && go1.27 && (arm64 || wasm)

package stilus

import (
	"encoding/binary"
	"os"
	"simd/archsimd"
	"strconv"
)

// The span kernels in 128-bit vectors, four pixels at a time, for NEON and
// WebAssembly's simd128. The operations archsimd names differently on the
// two are in simd_arm64.go and simd_wasm.go. The constants are plain
// values, loaded once before a loop: vectors in a struct are copied slowly.
//
// What does not fill a vector is left to the scalar kernels. A last block
// reaching back over pixels just written would wait for their store.

// minSIMDSpan is the span length below which the scalar kernels are used.
var minSIMDSpan = 8

// useSIMD selects the vector kernels: every arm64 has NEON, and a module
// built with them loads only where there is simd128. STILUS_SIMD=0
// disables them (for comparisons).
var useSIMD = os.Getenv("STILUS_SIMD") != "0"

func init() {
	if v, err := strconv.Atoi(os.Getenv("STILUS_SIMD_MIN")); err == nil && v >= 4 {
		minSIMDSpan = v
	}
}

// SIMD reports whether vectorized span kernels are in use. They require
// GOEXPERIMENT=simd: Go 1.26+ on amd64 with AVX2, Go 1.27+ on arm64 and
// WebAssembly.
func SIMD() bool { return useSIMD }

var (
	// repIdx replicates coverage byte k into the four channel bytes of pixel k.
	repIdx = [16]int8{0, 0, 0, 0, 1, 1, 1, 1, 2, 2, 2, 2, 3, 3, 3, 3}
	// alphaIdx replicates each pixel's alpha into its four channel bytes.
	alphaIdx = [16]int8{3, 3, 3, 3, 7, 7, 7, 7, 11, 11, 11, 11, 15, 15, 15, 15}
)

func loadPixels(s []uint32) archsimd.Uint8x16 {
	return archsimd.LoadUint32x4(s).ReshapeToUint8s()
}

func storePixels(v archsimd.Uint8x16, d []uint32) { v.ReshapeToUint32s().Store(d) }

func broadcastPixel(c uint32) archsimd.Uint8x16 {
	return archsimd.BroadcastUint32x4(c).ReshapeToUint8s()
}

// scale returns v·a/255 for each byte, rounded as div255x does.
func scale(v, a archsimd.Uint8x16, k128 archsimd.Uint16x8, low archsimd.Int8x16) archsimd.Uint8x16 {
	lo, hi := mulWiden(v, a)
	return div255Lanes(lo, hi, k128, low)
}

func covOpaque(d []uint32, cov []uint8, c uint32, cx uint64) {
	if !useSIMD || len(cov) < minSIMDSpan {
		covOpaqueScalar(d, cov, c, cx)
		return
	}
	d = d[:len(cov)]
	k128 := archsimd.BroadcastUint16x8(128)
	k255 := archsimd.BroadcastUint8x16(255)
	rep := archsimd.LoadInt8x16(repIdx[:])
	low := lowBytes()
	cv := broadcastPixel(c)
	i := 0
	for ; i+4 <= len(cov); i += 4 {
		w := binary.LittleEndian.Uint32(cov[i : i+4])
		if w == 0 {
			continue
		}
		px := d[i : i+4]
		if w == 0xffffffff {
			storePixels(cv, px)
			continue
		}
		a := lookup(broadcastPixel(w), rep)
		clo, chi := mulWiden(cv, a)
		dlo, dhi := mulWiden(loadPixels(px), k255.Sub(a))
		storePixels(div255Lanes(dlo.Add(clo), dhi.Add(chi), k128, low), px)
	}
	covOpaqueScalar(d[i:], cov[i:], c, cx)
}

func covOver(d []uint32, cov []uint8, cx uint64) {
	if !useSIMD || len(cov) < minSIMDSpan {
		covOverScalar(d, cov, cx)
		return
	}
	d = d[:len(cov)]
	k128 := archsimd.BroadcastUint16x8(128)
	k255 := archsimd.BroadcastUint8x16(255)
	rep, alpha := archsimd.LoadInt8x16(repIdx[:]), archsimd.LoadInt8x16(alphaIdx[:])
	low := lowBytes()
	cv := broadcastPixel(compact(cx))
	i := 0
	for ; i+4 <= len(cov); i += 4 {
		w := binary.LittleEndian.Uint32(cov[i : i+4])
		if w == 0 {
			continue
		}
		px := d[i : i+4]
		s := cv
		if w != 0xffffffff {
			s = scale(cv, lookup(broadcastPixel(w), rep), k128, low)
		}
		storePixels(scale(loadPixels(px), k255.Sub(lookup(s, alpha)), k128, low).Add(s), px)
	}
	covOverScalar(d[i:], cov[i:], cx)
}

func runOver(d []uint32, s uint32) {
	if !useSIMD || len(d) < minSIMDSpan {
		runOverScalar(d, s)
		return
	}
	k128 := archsimd.BroadcastUint16x8(128)
	inv := archsimd.BroadcastUint8x16(uint8(255 - (s>>alphaShift)&0xff))
	low := lowBytes()
	sv := broadcastPixel(s)
	i := 0
	for ; i+4 <= len(d); i += 4 {
		px := d[i : i+4]
		storePixels(scale(loadPixels(px), inv, k128, low).Add(sv), px)
	}
	runOverScalar(d[i:], s)
}

func runLerp(d []uint32, c, a uint32) {
	if !useSIMD || len(d) < minSIMDSpan {
		runLerpScalar(d, c, a)
		return
	}
	k128 := archsimd.BroadcastUint16x8(128)
	inv := archsimd.BroadcastUint8x16(uint8(255 - a))
	low := lowBytes()
	ca, _ := mulWiden(broadcastPixel(c), archsimd.BroadcastUint8x16(uint8(a))) // both halves alike
	i := 0
	for ; i+4 <= len(d); i += 4 {
		px := d[i : i+4]
		lo, hi := mulWiden(loadPixels(px), inv)
		storePixels(div255Lanes(lo.Add(ca), hi.Add(ca), k128, low), px)
	}
	runLerpScalar(d[i:], c, a)
}

func spanOver(d, s []uint32, k, a uint32) {
	if !useSIMD || len(s) < minSIMDSpan {
		spanOverScalar(d, s, k, a)
		return
	}
	d = d[:len(s)]
	k128 := archsimd.BroadcastUint16x8(128)
	k255 := archsimd.BroadcastUint8x16(255)
	kk, aa := archsimd.BroadcastUint8x16(uint8(k)), archsimd.BroadcastUint8x16(uint8(a))
	alpha := archsimd.LoadInt8x16(alphaIdx[:])
	low := lowBytes()
	i := 0
	for ; i+4 <= len(s); i += 4 {
		sv, px := loadPixels(s[i:i+4]), d[i:i+4]
		if k != 255 {
			sv = scale(sv, kk, k128, low)
		}
		if a != 255 {
			sv = scale(sv, aa, k128, low)
		}
		storePixels(scale(loadPixels(px), k255.Sub(lookup(sv, alpha)), k128, low).Add(sv), px)
	}
	spanOverScalar(d[i:], s[i:], k, a)
}

func spanOverCov(d, s []uint32, k uint32, cov []uint8) {
	if !useSIMD || len(cov) < minSIMDSpan {
		spanOverCovScalar(d, s, k, cov)
		return
	}
	d, s = d[:len(cov)], s[:len(cov)]
	k128 := archsimd.BroadcastUint16x8(128)
	k255 := archsimd.BroadcastUint8x16(255)
	kk := archsimd.BroadcastUint8x16(uint8(k))
	rep, alpha := archsimd.LoadInt8x16(repIdx[:]), archsimd.LoadInt8x16(alphaIdx[:])
	low := lowBytes()
	i := 0
	for ; i+4 <= len(cov); i += 4 {
		w := binary.LittleEndian.Uint32(cov[i : i+4])
		if w == 0 {
			continue
		}
		sv, px := loadPixels(s[i:i+4]), d[i:i+4]
		if k != 255 {
			sv = scale(sv, kk, k128, low)
		}
		if w != 0xffffffff {
			sv = scale(sv, lookup(broadcastPixel(w), rep), k128, low)
		}
		storePixels(scale(loadPixels(px), k255.Sub(lookup(sv, alpha)), k128, low).Add(sv), px)
	}
	spanOverCovScalar(d[i:], s[i:], k, cov[i:])
}
