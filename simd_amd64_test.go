//go:build goexperiment.simd && amd64

package stilus

func kernelModes() []kernelMode {
	simd, w512 := useSIMD, use512
	return []kernelMode{
		{"scalar", func() { useSIMD, use512 = false, false }},
		{"avx2", func() { useSIMD, use512 = simd, false }},
		{"avx512", func() { useSIMD, use512 = simd, w512 }}, // the state found: last
	}
}
