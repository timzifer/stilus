//go:build goexperiment.simd && go1.27

package stilus

import "simd/archsimd"

// lookup returns the bytes of table at the places in idx.
func lookup(table archsimd.Uint8x16, idx archsimd.Int8x16) archsimd.Uint8x16 {
	return table.BitsToInt8().LookupOrZero(idx).ToBits()
}

// mulWiden returns the 16-bit products of the bytes of a and b.
func mulWiden(a, b archsimd.Uint8x16) (lo, hi archsimd.Uint16x8) {
	return a.MulWidenLo(b), a.MulWidenHi(b)
}

var lowIdx = [16]int8{0, 2, 4, 6, 8, 10, 12, 14, -1, -1, -1, -1, -1, -1, -1, -1}

// lowBytes returns what div255Lanes needs, to be loaded once before a loop.
func lowBytes() archsimd.Int8x16 { return archsimd.LoadInt8x16(lowIdx[:]) }

// div255Lanes divides 16-bit lanes (≤ 255·255) by 255 with rounding, as div255x,
// and returns them as bytes.
func div255Lanes(lo, hi, k128 archsimd.Uint16x8, low archsimd.Int8x16) archsimd.Uint8x16 {
	lo, hi = lo.Add(k128), hi.Add(k128)
	lo = lo.Add(lo.ShiftAllRight(8)).ShiftAllRight(8)
	hi = hi.Add(hi.ShiftAllRight(8)).ShiftAllRight(8)
	a, b := lookup(lo.ReshapeToUint8s(), low), lookup(hi.ReshapeToUint8s(), low)
	return a.ReshapeToUint64s().SetElem(1, b.ReshapeToUint64s().GetElem(0)).ReshapeToUint8s()
}
