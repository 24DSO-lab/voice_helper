package transcription

import (
	"encoding/binary"
	"math"
	"testing"
)

func float32PCM(samples []float32) []byte {
	pcm := make([]byte, len(samples)*4)
	for i, sample := range samples {
		binary.LittleEndian.PutUint32(pcm[i*4:], math.Float32bits(sample))
	}
	return pcm
}

func stereoPCM(left, right []float32) []byte {
	pcm := make([]byte, len(left)*8)
	for i := range left {
		binary.LittleEndian.PutUint32(pcm[i*8:], math.Float32bits(left[i]))
		binary.LittleEndian.PutUint32(pcm[i*8+4:], math.Float32bits(right[i]))
	}
	return pcm
}

func decodePCM16(pcm []byte) []int16 {
	result := make([]int16, len(pcm)/2)
	for i := range result {
		result[i] = int16(binary.LittleEndian.Uint16(pcm[i*2:]))
	}
	return result
}

func TestPCMConverterRejectsInvalidConfiguration(t *testing.T) {
	tests := []struct {
		name                 string
		inputRate, channels int
		outputRate           int
	}{
		{name: "zero input rate", inputRate: 0, channels: 1, outputRate: 16000},
		{name: "zero output rate", inputRate: 48000, channels: 1, outputRate: 0},
		{name: "zero channels", inputRate: 48000, channels: 0, outputRate: 16000},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := NewPCMConverter(test.inputRate, test.channels, test.outputRate); err == nil {
				t.Fatal("NewPCMConverter() error = nil, want error")
			}
		})
	}
}

func TestPCMConverterRejectsIncompleteInterleavedFrame(t *testing.T) {
	converter, err := NewPCMConverter(48000, 2, 16000)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := converter.Convert(make([]byte, 7)); err == nil {
		t.Fatal("Convert() error = nil, want incomplete-frame error")
	}
}

func TestPCMConverterDownmixesStereo(t *testing.T) {
	const sampleCount = 4800
	left := make([]float32, sampleCount)
	right := make([]float32, sampleCount)
	for i := range left {
		left[i] = 0.25
		right[i] = 0.75
	}

	converter, err := NewPCMConverter(48000, 2, 16000)
	if err != nil {
		t.Fatal(err)
	}
	output, err := converter.Convert(stereoPCM(left, right))
	if err != nil {
		t.Fatal(err)
	}
	samples := decodePCM16(output)
	if len(samples) < 100 {
		t.Fatalf("got only %d output samples", len(samples))
	}
	var sum float64
	for _, sample := range samples[len(samples)/2:] {
		sum += float64(sample)
	}
	average := sum / float64(len(samples)-len(samples)/2)
	if math.Abs(average/32767-0.5) > 0.01 {
		t.Fatalf("downmixed average = %.4f, want approximately 0.5", average/32767)
	}
}

func TestPCMConverterDownsamplesAndSuppressesAliasing(t *testing.T) {
	const inputRate = 48000
	const sampleCount = inputRate
	makeTone := func(frequency float64) []byte {
		samples := make([]float32, sampleCount)
		for i := range samples {
			samples[i] = float32(0.7 * math.Sin(2*math.Pi*frequency*float64(i)/inputRate))
		}
		return float32PCM(samples)
	}
	measure := func(input []byte) float64 {
		converter, err := NewPCMConverter(inputRate, 1, 16000)
		if err != nil {
			t.Fatal(err)
		}
		output, err := converter.Convert(input)
		if err != nil {
			t.Fatal(err)
		}
		samples := decodePCM16(output)
		if len(samples) < 1000 {
			t.Fatalf("got only %d output samples", len(samples))
		}
		var sumSquares float64
		// Ignore startup transient and measure the latter half of the signal.
		for _, sample := range samples[len(samples)/2:] {
			value := float64(sample) / 32768
			sumSquares += value * value
		}
		return math.Sqrt(sumSquares / float64(len(samples)-len(samples)/2))
	}

	passbandRMS := measure(makeTone(1000))
	stopbandRMS := measure(makeTone(12000))
	if passbandRMS < 0.4 || passbandRMS > 0.55 {
		t.Fatalf("1 kHz passband RMS = %.3f, want approximately 0.495", passbandRMS)
	}
	if stopbandRMS > 0.03 {
		t.Fatalf("12 kHz alias RMS = %.3f, want below 0.03", stopbandRMS)
	}
}

func TestPCMConverterIsContinuousAcrossInputChunks(t *testing.T) {
	const sampleCount = 48000
	samples := make([]float32, sampleCount)
	for i := range samples {
		samples[i] = float32(0.6 * math.Sin(2*math.Pi*700*float64(i)/48000))
	}
	input := float32PCM(samples)

	wholeConverter, err := NewPCMConverter(48000, 1, 16000)
	if err != nil {
		t.Fatal(err)
	}
	whole, err := wholeConverter.Convert(input)
	if err != nil {
		t.Fatal(err)
	}

	chunkedConverter, err := NewPCMConverter(48000, 1, 16000)
	if err != nil {
		t.Fatal(err)
	}
	var chunked []byte
	const chunkBytes = 480 * 4 // 10 ms at 48 kHz.
	for offset := 0; offset < len(input); offset += chunkBytes {
		end := offset + chunkBytes
		if end > len(input) {
			end = len(input)
		}
		part, err := chunkedConverter.Convert(input[offset:end])
		if err != nil {
			t.Fatal(err)
		}
		chunked = append(chunked, part...)
	}
	if len(chunked) != len(whole) {
		t.Fatalf("chunked output length = %d, whole output length = %d", len(chunked), len(whole))
	}
	for i := range whole {
		if chunked[i] != whole[i] {
			t.Fatalf("chunked output differs at byte %d", i)
		}
	}
}

func TestAppendInt16ClipsAndHandlesNonFiniteValues(t *testing.T) {
	var output []byte
	for _, value := range []float64{-2, -1, 0, 1, 2, math.NaN(), math.Inf(1)} {
		output = appendInt16(output, value)
	}
	got := decodePCM16(output)
	want := []int16{-32768, -32768, 0, 32767, 32767, 0, 0}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("sample %d = %d, want %d", i, got[i], want[i])
		}
	}
}


func TestPCMConverterFlushEmitsDelayedTail(t *testing.T) {
	converter, err := NewPCMConverter(48000, 1, 16000)
	if err != nil {
		t.Fatal(err)
	}
	input := float32PCM(make([]float32, 48000)) // one second at 48 kHz.
	first, err := converter.Convert(input)
	if err != nil {
		t.Fatal(err)
	}
	tail, err := converter.Flush()
	if err != nil {
		t.Fatal(err)
	}
	if got := (len(first) + len(tail)) / 2; got != 16000 {
		t.Fatalf("total output samples = %d, want 16000", got)
	}
	secondFlush, err := converter.Flush()
	if err != nil {
		t.Fatal(err)
	}
	if len(secondFlush) != 0 {
		t.Fatalf("second Flush() returned %d bytes, want none", len(secondFlush))
	}
	if _, err := converter.Convert(float32PCM([]float32{0})); err == nil {
		t.Fatal("Convert() after Flush() error = nil, want error")
	}
}

func TestPCMConverterRetainsOnlyBoundedFilterHistory(t *testing.T) {
	converter, err := NewPCMConverter(48000, 1, 16000)
	if err != nil {
		t.Fatal(err)
	}
	chunk := float32PCM(make([]float32, 480))
	for i := 0; i < 100; i++ {
		if _, err := converter.Convert(chunk); err != nil {
			t.Fatal(err)
		}
	}
	if len(converter.samples) > 2*resamplerHalfWidth+4 {
		t.Fatalf("retained %d samples, want bounded filter history", len(converter.samples))
	}
	if cap(converter.samples) > 2*resamplerHalfWidth+4 {
		t.Fatalf("sample buffer capacity = %d, want bounded backing storage", cap(converter.samples))
	}
}
