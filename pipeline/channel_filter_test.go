package pipeline

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
)

const (
	filterSampleRate = 48000
	filterBlockSize  = 1024
	filterHop        = 256
)

// filterPower gives the power of the filter after a steady tone. The channel stands at channel Hz
// and moves to the second value 2 frames before the end, thus inside the sum of 4 frames; the tone
// stands at tone Hz.
func filterPower(channel float64, moved float64, tone float64, frames int) float64 {
	pool := NewValueFramePool[float32, float64](filterBlockSize)
	stft := NewSTFTStage[float32, float64](pool, filterSampleRate, filterHop)
	out := make(chan *SpectralFrame[float32, float64], frames+8)
	stft.Process(out, toneSamples(filterBlockSize+frames*filterHop, tone))
	close(out)

	bin := filterBlockSize/2 + int(math.Round(channel/(float64(filterSampleRate)/filterBlockSize)))
	var filter channelFilter
	var result float64
	i := 0
	for frame := range out {
		frequency := channel
		if i >= frames-2 {
			frequency = moved
		}
		filter.put(frame.Values[bin], frequency, frame.Offset, filterSampleRate)
		result = filter.power(4)
		i++
	}
	return result
}

func toneSamples(count int, frequency float64) []float32 {
	return tone(count, filterSampleRate, frequency, 1)
}

func TestChannelFilterKeepsTheToneOfTheChannel(t *testing.T) {
	alone := filterPower(1013, 1013, 1013, 40)

	assert.InDelta(t, 1, alone/rawPower(1013), 0.05, "the filter must not change the power of its own tone")
}

func TestChannelFilterSuppressesAToneBeside(t *testing.T) {
	beside := filterPower(1013, 1013, 1013+50, 40)

	assert.Less(t, 10*math.Log10(beside/rawPower(1013+50)), -15.0, "a tone 50 Hz beside must lose more than 15 dB against the plain bin")
}

func TestChannelFilterKeepsThePhaseWhenTheChannelMoves(t *testing.T) {
	// The tracker moves the frequency of a channel in small steps. A phase from the absolute
	// offset would jump by many turns with each step, and the values of the filter would cancel.
	moved := filterPower(1013, 1014, 1013, 40)

	assert.InDelta(t, 1, moved/rawPower(1013), 0.05)
}

func rawPower(frequency float64) float64 {
	pool := NewFramePool[float32, float64](filterBlockSize)
	stft := NewSTFTStage[float32, float64](pool, filterSampleRate, filterHop)
	out := make(chan *SpectralFrame[float32, float64], 2)
	stft.Process(out, toneSamples(filterBlockSize, frequency))
	close(out)
	frame := <-out
	return float64(frame.Spectrum[filterBlockSize/2+int(math.Round(1013/(float64(filterSampleRate)/filterBlockSize)))])
}

func TestFilterFramesFollowTheSpeed(t *testing.T) {
	assert.Equal(t, 1, filterFrames(0, 0), "no speed yet")
	assert.Equal(t, 4, filterFrames(11.25, 11.25), "20 WPM at 5.33 ms for each frame")
	assert.Equal(t, 2, filterFrames(6.4, 6.4), "35 WPM")
	assert.Equal(t, maxFilterFrames, filterFrames(60, 60), "5 WPM")
}
