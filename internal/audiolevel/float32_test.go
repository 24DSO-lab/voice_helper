package audiolevel

import (
	"encoding/binary"
	"math"
	"testing"
)

func encode(samples ...float32) []byte {
	pcm := make([]byte, len(samples)*4)
	for i, sample := range samples {
		binary.LittleEndian.PutUint32(pcm[i*4:], math.Float32bits(sample))
	}

	return pcm
}

func TestFloat32(t *testing.T) {
	tests := []struct {
		name       string
		pcm        []byte
		wantRMS    float64
		wantPeak   float64
		wantSample int
	}{
		{name: "empty"},
		{name: "silence", pcm: encode(0, 0), wantSample: 2},
		{name: "known amplitudes", pcm: encode(0.5, -0.5, 1), wantRMS: math.Sqrt(0.5), wantPeak: 1, wantSample: 3},
		{name: "ignore incomplete sample", pcm: append(encode(0.25), 1, 2), wantRMS: 0.25, wantPeak: 0.25, wantSample: 1},
		{name: "ignore non-finite samples", pcm: encode(float32(math.NaN()), float32(math.Inf(1)), -0.5), wantRMS: 0.5, wantPeak: 0.5, wantSample: 1},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			rms, peak, samples := Float32(test.pcm)
			if math.Abs(rms-test.wantRMS) > 1e-6 {
				t.Fatalf("rms = %v, want %v", rms, test.wantRMS)
			}
			if math.Abs(peak-test.wantPeak) > 1e-6 {
				t.Fatalf("peak = %v, want %v", peak, test.wantPeak)
			}
			if samples != test.wantSample {
				t.Fatalf("samples = %d, want %d", samples, test.wantSample)
			}
		})
	}
}
