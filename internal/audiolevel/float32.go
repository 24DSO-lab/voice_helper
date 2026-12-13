package audiolevel

import (
	"encoding/binary"
	"math"
)

// Float32 measures RMS and peak amplitude for little-endian float32 PCM.
// Incomplete trailing bytes and non-finite samples are ignored.
func Float32(pcm []byte) (rms, peak float64, samples int) {
	const sampleSize = 4

	var sumSquares float64
	for offset := 0; offset+sampleSize <= len(pcm); offset += sampleSize {
		value := float64(math.Float32frombits(binary.LittleEndian.Uint32(pcm[offset : offset+sampleSize])))
		if math.IsNaN(value) || math.IsInf(value, 0) {
			continue
		}

		absolute := math.Abs(value)
		if absolute > peak {
			peak = absolute
		}

		sumSquares += value * value
		samples++
	}

	if samples == 0 {
		return 0, peak, 0
	}

	return math.Sqrt(sumSquares / float64(samples)), peak, samples
}
