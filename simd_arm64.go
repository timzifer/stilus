//go:build goexperiment.simd && go1.27

package stilus

import "simd/archsimd"

// lookup returns the bytes of table at the places in idx.
func lookup(table archsimd.Uint8x16, idx archsimd.Int8x16) archsimd.Uint8x16 {
	return table.LookupOrZero(idx.ToBits())
}

// widen extends the bytes of the first and last two pixels to 16 bits.
func widen(v archsimd.Uint8x16) (lo, hi archsimd.Uint16x8) {
	return v.ExtendLo8ToUint16(), v.HiToLo().ExtendLo8ToUint16()
}

// lowBytes returns what narrow needs: nothing here.
func lowBytes() (low archsimd.Int8x16) { return low }

// narrow is the inverse of widen: the low bytes of all lanes.
func narrow(lo, hi archsimd.Uint16x8, _ archsimd.Int8x16) archsimd.Uint8x16 {
	return lo.ReshapeToUint8s().ConcatEven(hi.ReshapeToUint8s())
}
