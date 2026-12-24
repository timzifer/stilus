//go:build goexperiment.simd && go1.27

package stilus

import "simd/archsimd"

// lookup returns the bytes of table at the places in idx.
func lookup(table archsimd.Uint8x16, idx archsimd.Int8x16) archsimd.Uint8x16 {
	return table.BitsToInt8().LookupOrZero(idx).ToBits()
}

// widen extends the bytes of the first and last two pixels to 16 bits.
func widen(v archsimd.Uint8x16) (lo, hi archsimd.Uint16x8) {
	return v.ExtendLo8ToUint16(), v.ExtendHi8ToUint16()
}

var lowIdx = [16]int8{0, 2, 4, 6, 8, 10, 12, 14, -1, -1, -1, -1, -1, -1, -1, -1}

// lowBytes returns what narrow needs, to be loaded once before a loop.
func lowBytes() archsimd.Int8x16 { return archsimd.LoadInt8x16(lowIdx[:]) }

// narrow is the inverse of widen: the low bytes of all lanes.
func narrow(lo, hi archsimd.Uint16x8, low archsimd.Int8x16) archsimd.Uint8x16 {
	a, b := lookup(lo.ReshapeToUint8s(), low), lookup(hi.ReshapeToUint8s(), low)
	return a.ReshapeToUint64s().SetElem(1, b.ReshapeToUint64s().GetElem(0)).ReshapeToUint8s()
}
