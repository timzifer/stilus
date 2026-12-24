//go:build goexperiment.simd && go1.27 && (arm64 || wasm)

package stilus

func kernelModes() []kernelMode {
	simd := useSIMD
	return []kernelMode{
		{"scalar", func() { useSIMD = false }},
		{"simd128", func() { useSIMD = simd }}, // the state found: last
	}
}
