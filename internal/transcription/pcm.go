package transcription

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

const (
	float32Bytes       = 4
	resamplerHalfWidth = 16
)

// PCMConverter converts interleaved little-endian float32 audio into mono,
// signed 16-bit little-endian PCM at the requested sample rate. It keeps its
// filter history between calls so callers can pass consecutive audio frames.
type PCMConverter struct {
	inputRate  int
	outputRate int
	channels   int

	samples    []float64
	baseIndex  int64
	totalInput int64
	nextOutput float64
	cutoff     float64
	flushed    bool
}

func NewPCMConverter(inputRate, channels, outputRate int) (*PCMConverter, error) {
	if inputRate <= 0 || outputRate <= 0 {
		return nil, errors.New("sample rates must be positive")
	}
	if channels <= 0 {
		return nil, errors.New("channel count must be positive")
	}

	cutoff := 0.45 * math.Min(1, float64(outputRate)/float64(inputRate))
	return &PCMConverter{
		inputRate:  inputRate,
		outputRate: outputRate,
		channels:   channels,
		cutoff:     cutoff,
	}, nil
}

// Convert accepts complete interleaved float32 frames. Incomplete samples or
// channel frames are rejected rather than silently shifting channel alignment.
func (c *PCMConverter) Convert(input []byte) ([]byte, error) {
	if c.flushed {
		return nil, errors.New("PCM converter has been flushed")
	}
	frameBytes := c.channels * float32Bytes
	if len(input)%frameBytes != 0 {
		return nil, fmt.Errorf("PCM input length %d is not a multiple of frame size %d", len(input), frameBytes)
	}
	if len(input) == 0 {
		return nil, nil
	}

	frameCount := len(input) / frameBytes
	for frame := 0; frame < frameCount; frame++ {
		var mono float64
		for channel := 0; channel < c.channels; channel++ {
			offset := frame*frameBytes + channel*float32Bytes
			value := float64(math.Float32frombits(binary.LittleEndian.Uint32(input[offset : offset+float32Bytes])))
			if !math.IsNaN(value) && !math.IsInf(value, 0) {
				mono += value
			}
		}
		c.samples = append(c.samples, mono/float64(c.channels))
		c.totalInput++
	}

	ratio := float64(c.inputRate) / float64(c.outputRate)
	output := make([]byte, 0, int(float64(frameCount)/ratio+2)*2)
	for c.nextOutput+resamplerHalfWidth < float64(c.totalInput) {
		value := c.filteredSample(c.nextOutput)
		output = appendInt16(output, value)
		c.nextOutput += ratio
	}

	// Retain only the history needed by the next FIR window. This keeps memory
	// bounded regardless of how long the transcription session runs.
	keepFrom := int64(math.Floor(c.nextOutput)) - resamplerHalfWidth - 1
	if discard := keepFrom - c.baseIndex; discard > 0 {
		if discard > int64(len(c.samples)) {
			discard = int64(len(c.samples))
		}
		remaining := len(c.samples) - int(discard)
		retained := make([]float64, remaining)
		copy(retained, c.samples[discard:])
		c.samples = retained
		c.baseIndex += discard
	}
	return output, nil
}


// Flush emits the samples delayed by the FIR filter's look-ahead window.
// Call it once when the source stream ends; subsequent Convert calls are rejected.
func (c *PCMConverter) Flush() ([]byte, error) {
	if c.flushed {
		return nil, nil
	}
	c.flushed = true

	ratio := float64(c.inputRate) / float64(c.outputRate)
	output := make([]byte, 0, int(math.Ceil(float64(c.totalInput)/ratio-c.nextOutput/ratio))*2)
	for c.nextOutput < float64(c.totalInput) {
		output = appendInt16(output, c.filteredSample(c.nextOutput))
		c.nextOutput += ratio
	}
	c.samples = nil
	c.baseIndex = c.totalInput
	return output, nil
}

func (c *PCMConverter) filteredSample(position float64) float64 {
	var weighted, weightSum float64
	center := int64(math.Floor(position))
	for index := center - resamplerHalfWidth + 1; index <= center+resamplerHalfWidth; index++ {
		distance := float64(index) - position
		absolute := math.Abs(distance)
		if absolute >= resamplerHalfWidth {
			continue
		}

		window := 0.5 + 0.5*math.Cos(math.Pi*distance/resamplerHalfWidth)
		argument := 2 * c.cutoff * distance
		sinc := 1.0
		if argument != 0 {
			sinc = math.Sin(math.Pi*argument) / (math.Pi * argument)
		}
		weight := 2 * c.cutoff * sinc * window
		weightSum += weight

		if index >= c.baseIndex && index < c.totalInput {
			weighted += c.samples[index-c.baseIndex] * weight
		}
	}
	if weightSum == 0 {
		return 0
	}
	return weighted / weightSum
}

func appendInt16(output []byte, sample float64) []byte {
	if math.IsNaN(sample) || math.IsInf(sample, 0) {
		sample = 0
	}
	if sample > 1 {
		sample = 1
	} else if sample < -1 {
		sample = -1
	}

	var value int16
	if sample < 0 {
		value = int16(math.Round(sample * 32768))
	} else {
		value = int16(math.Round(sample * 32767))
	}
	var encoded [2]byte
	binary.LittleEndian.PutUint16(encoded[:], uint16(value))
	return append(output, encoded[:]...)
}
