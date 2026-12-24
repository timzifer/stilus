//go:build goexperiment.simd && go1.27

package stilus

import "simd/archsimd"

// lookup returns the bytes of table at the places in idx.
func lookup(table archsimd.Uint8x16, idx archsimd.Int8x16) archsimd.Uint8x16 {
	return table.LookupOrZero(idx.ToBits())
}

// mulWiden returns the 16-bit products of the bytes of a and b.
func mulWiden(a, b archsimd.Uint8x16) (lo, hi archsimd.Uint16x8) {
	return a.MulWidenLo(b), a.HiToLo().MulWidenLo(b.HiToLo())
}

// lowBytes returns what div255Lanes needs: nothing here.
func lowBytes() (low archsimd.Int8x16) { return low }

// div255Lanes divides 16-bit lanes (≤ 255·255) by 255 with rounding, as div255x,
// and returns them as bytes. The lanes' high bytes are picked out instead
// of shifted down: Go 1.27 loads the count of a shift from a general
// register each time, which made these kernels slower than the scalar ones.
func div255Lanes(lo, hi, k128 archsimd.Uint16x8, _ archsimd.Int8x16) archsimd.Uint8x16 {
	lo, hi = lo.Add(k128), hi.Add(k128)
	h := highBytes(lo, hi)
	return highBytes(lo.Add(h.ExtendLo8ToUint16()), hi.Add(h.HiToLo().ExtendLo8ToUint16()))
}

func highBytes(lo, hi archsimd.Uint16x8) archsimd.Uint8x16 {
	return lo.ReshapeToUint8s().ConcatOdd(hi.ReshapeToUint8s())
}
