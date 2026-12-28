package pipeline

import (
	"math"
	"math/cmplx"
)

const (
	// The filter of a channel adds the complex values of the bin of the channel over the last frames.
	// Each value is turned back by the phase of the frequency of the channel, so the signal of the
	// channel stands still and adds up, and a signal beside it turns and cancels: the sum of n
	// frames has its nulls at the multiples of 1/(n·hop), thus at 47 Hz for 4 frames of 5.33 ms.
	// The sum also smears an edge over n frames, so n follows the speed: filterDits of one dit.
	// See section 6.4 of doc/architecture.md.
	filterDits      = 0.33
	maxFilterFrames = 8
)

type channelFilter struct {
	values     [maxFilterFrames]complex128
	next       int
	phase      float64 // in cycles
	lastOffset int64
}

func filterFrames(markUnit float64, gapUnit float64) int {
	// the units in frames; the mean of the two is the dit, see cw.Decoder
	dit := (markUnit + gapUnit) / 2
	return max(1, min(maxFilterFrames, int(math.Round(filterDits*dit))))
}

func (f *channelFilter) put(value complex64, baseband float64, offset int64, sampleRate int) {
	// The phase goes on from frame to frame with the current frequency. A phase from the absolute
	// offset would jump by many turns when the tracker moves the frequency of the channel by a
	// small step, and the values inside the filter would then cancel.
	_, f.phase = math.Modf(f.phase + baseband*float64(offset-f.lastOffset)/float64(sampleRate))
	f.lastOffset = offset

	f.values[f.next] = complex128(value) * cmplx.Exp(complex(0, -2*math.Pi*f.phase))
	f.next = (f.next + 1) % maxFilterFrames
}

func (f *channelFilter) power(frames int) float64 {
	var sum complex128
	for i := range frames {
		sum += f.values[(f.next-1-i+2*maxFilterFrames)%maxFilterFrames]
	}
	sum /= complex(float64(frames), 0)
	return real(sum)*real(sum) + imag(sum)*imag(sum)
}
