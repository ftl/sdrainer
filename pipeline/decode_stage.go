package pipeline

import (
	"math"
	"slices"

	"github.com/ftl/sdrainer/core"
	"github.com/ftl/sdrainer/cw"
	"github.com/ftl/sdrainer/dsp"
)

// envelopeBins is the number of bins around the frequency of a channel that make its envelope when
// a frame has no complex values, as a test makes it; a frame of the pipeline goes through the filter
// of the channel, see channelFilter. The main lobe of a Hann window is 1.5 bins wide, so 3 bins hold
// the complete energy of one tone.
const envelopeBins = 3

// characterReporter has an unexported method, so only this package can implement it. The pipeline
// implements it and sends the event to the listeners, and the test implements it to collect the
// characters.
type characterReporter[F dsp.Number] interface {
	emitChannelCharacterReceived(core.Channel[F], rune, int64)
	emitChannelMarkReceived(core.Channel[F], Mark)
}

type Mark struct { // one mark of the keying, as the demodulator decided it, for tools/markscore
	Start    int64   `json:"start"` // offset in samples, like the offset of a character
	End      int64   `json:"end"`
	MarkUnit float64 `json:"mark_unit"` // in samples; the decoder takes a mark of 2 units or more as a dah
	GapUnit  float64 `json:"gap_unit"`  // in samples; the decoder took the gap before this mark with this unit: 2 units or more end a character
	WordGap  float64 `json:"word_gap"`  // in samples; the decoder took the gap before this mark as a word gap from this length on
}

type DecodeStage[S, F dsp.Number] struct {
	mapping    *dsp.FrequencyMapping[F]
	blockSize  int
	sampleRate int
	hop        int
	reporter   characterReporter[F]

	// the first and the last frequency that a channel can use. They keep a distance of one bin from
	// the edge of the spectrum, so that the 3 bins of an envelope are all inside it.
	fromFrequency F
	toFrequency   F

	channels map[core.ChannelID]*channelDecoder[S, F]
	order    []*channelDecoder[S, F] // the decoders in the order of their creation, so that the events of one frame come in the same order in each run

	past      []pastFrame[S] // the last frames, which a new decoder reads first, see start
	pastNext  int
	pastCount int
}

type pastFrame[S dsp.Number] struct {
	offset   int64
	spectrum dsp.Block[S]
	values   []complex64
}

// channelSource gives the current data of a channel. The tracker implements it. The method is
// unexported, so only this package can implement it.
type channelSource[F dsp.Number] interface {
	channelOf(core.ChannelID) (core.Channel[F], bool)
}

// channelDecoder holds the state of the decode of one channel.
type channelDecoder[S, F dsp.Number] struct {
	channel  core.Channel[F]
	bin      int
	reporter characterReporter[F]
	hop      int64

	demodulator *cw.SpectralDemodulator[S]
	envelope    S

	// base is the offset of the first frame that this decoder saw. A tick of the decoder is one
	// frame, and the ticks are zero-based, so the character at the tick t begins at base+t*hop.
	base    int64
	started bool
	from    int64 // the first offset of the past frames that this decoder reads, see DecodeFrom

	ticks     int64
	marking   bool
	markStart int64

	filter channelFilter
}

func (d *channelDecoder[S, F]) tick(envelope S) {
	d.envelope = envelope
	state := d.demodulator.Tick(envelope)
	switch {
	case state && !d.marking:
		d.markStart = d.ticks
	case !state && d.marking:
		// after the tick, so that the units hold this mark, as the decoder used them
		markUnit, gapUnit, wordGap := d.demodulator.Units()
		delay := int64(d.demodulator.Delay())
		d.reporter.emitChannelMarkReceived(d.channel, Mark{
			Start:    d.base + (d.markStart-delay)*d.hop,
			End:      d.base + (d.ticks-delay)*d.hop,
			MarkUnit: markUnit * float64(d.hop),
			GapUnit:  gapUnit * float64(d.hop),
			WordGap:  wordGap * float64(d.hop),
		})
	}
	d.marking = state
	d.ticks++
}

// CharacterDecoded takes each character of the decoder of this channel and makes the event. The
// speed comes with the character, so it is the speed at the moment of the character and not the
// speed of now.
func (d *channelDecoder[S, F]) CharacterDecoded(character cw.Character) {
	d.channel.WPM = int(math.Round(character.WPM))
	d.reporter.emitChannelCharacterReceived(d.channel, character.Rune, d.base+character.Start*d.hop)
}

func NewDecodeStage[S, F dsp.Number](mapping *dsp.FrequencyMapping[F], blockSize int, sampleRate int, hop int, pastFrames int, reporter characterReporter[F]) *DecodeStage[S, F] {
	result := &DecodeStage[S, F]{
		mapping:    mapping,
		blockSize:  blockSize,
		sampleRate: sampleRate,
		hop:        hop,
		reporter:   reporter,

		channels: make(map[core.ChannelID]*channelDecoder[S, F]),
		past:     make([]pastFrame[S], max(0, pastFrames)),
	}
	for i := range result.past {
		result.past[i].spectrum = make(dsp.Block[S], blockSize)
		result.past[i].values = make([]complex64, blockSize)
	}
	result.updateLimits()

	return result
}

// SetCenterFrequency moves the spectrum of the decode tier to a new center frequency. The caller
// must use the goroutine of the worker, because the stages of the pipeline are not safe for
// concurrent use.
func (d *DecodeStage[S, F]) SetCenterFrequency(frequency F) {
	d.mapping.SetCenterFrequency(frequency)
	d.updateLimits()

	// FollowChannels calculates the bin again for each frame of the detection tier, but the decode
	// tier makes four frames in that time. The bins must therefore be correct now.
	for _, decoder := range d.channels {
		decoder.bin = d.mapping.FrequencyToBin(decoder.channel.Frequency)
	}
}

func (d *DecodeStage[S, F]) updateLimits() {
	if d.blockSize < 3 {
		return
	}
	d.fromFrequency = d.mapping.BinToFrequency(1, dsp.BinFrom)
	d.toFrequency = d.mapping.BinToFrequency(d.blockSize-2, dsp.BinTo)
}

// inSpectrum tells if a channel is inside the spectrum of the decode tier. FrequencyToBin limits its
// result to the bins that exist, so a channel outside the spectrum would get the first or the last
// bin and it would decode the noise of that bin.
func (d *DecodeStage[S, F]) inSpectrum(frequency F) bool {
	return frequency >= d.fromFrequency && frequency <= d.toFrequency
}

func (d *DecodeStage[S, F]) ChannelCreated(channel core.Channel[F]) {
	decoder := &channelDecoder[S, F]{
		channel:  channel,
		bin:      d.mapping.FrequencyToBin(channel.Frequency),
		reporter: d.reporter,
		hop:      int64(d.hop),
		from:     math.MaxInt64,
	}
	// the demodulator needs its sink at the construction, so the decoder of the channel must exist
	// before it
	decoder.demodulator = cw.NewSpectralDemodulator[S](decoder, d.sampleRate, d.hop)

	d.channels[channel.ID] = decoder
	d.order = append(d.order, decoder)
}

func (d *DecodeStage[S, F]) DecodeFrom(id core.ChannelID, offset int64) {
	// the offset in the stream at which the signal of a new channel began, see start
	if decoder, ok := d.channels[id]; ok && !decoder.started {
		decoder.from = offset
	}
}

// WPMOf gives the speed of the given channel, or 0 while the decoder of that channel did not
// decode a character yet. The decode stage owns the speed of a channel.
func (d *DecodeStage[S, F]) WPMOf(id core.ChannelID) int {
	decoder, ok := d.channels[id]
	if !ok {
		return 0
	}
	return decoder.channel.WPM
}

func (d *DecodeStage[S, F]) ChannelDestroyed(channel core.Channel[F]) {
	if decoder, ok := d.channels[channel.ID]; ok {
		d.order = slices.DeleteFunc(d.order, func(other *channelDecoder[S, F]) bool { return other == decoder })
	}
	delete(d.channels, channel.ID)
}

// FollowChannels takes the current data of each channel from the source. The tracker follows
// the drift of a signal, but it reports no event for it, so the bins of the envelope would stay at
// the frequency of the moment of the creation. The 3 bins are 141 Hz at a decode tier of 1024 bins,
// so a signal leaves them at a drift of approximately 70 Hz: a measurement with `sdrainer test`
// before this method showed the wall, because the signal at 7032000 drifts with 2 Hz for each
// second and its text became noise after approximately 42 s.
//
// The caller must use the frames of the detection tier for this, and not the frames of the decode
// tier: the tracker changes a frequency only with a detection frame, and the decode tier makes four
// times more frames.
func (d *DecodeStage[S, F]) FollowChannels(source channelSource[F]) {
	for id, decoder := range d.channels {
		current, ok := source.channelOf(id)
		if !ok {
			continue
		}

		// The tracker owns the frequency, the SNR and the state, and it changes all three over the
		// life of a channel. A copy that is not refreshed here stays at the values of the creation:
		// the event of a character would always give the state CONFIRMED. The decode stage owns the
		// speed, so that value stays.
		wpm := decoder.channel.WPM
		decoder.channel = current
		decoder.channel.WPM = wpm

		decoder.bin = d.mapping.FrequencyToBin(current.Frequency)
	}
}

func (d *DecodeStage[S, F]) Process(frame *SpectralFrame[S, F]) {
	for _, decoder := range d.order {
		if !decoder.started {
			d.start(decoder, frame.Offset)
		}

		// A channel that is not active has no signal, and the bins of its envelope hold only noise.
		// The demodulator would take that noise as its two levels, and the decoder would make
		// characters from it: a channel that is idle gave text until it was dead, thus for the
		// whole DeadTimeout. The stage gives it a gap instead.
		//
		// The tick must still happen, because the position of a character comes from the count of
		// the ticks of the decoder. A tick that does not happen would move each later character
		// forwards in the stream.
		//
		// The state CONFIRMED is not active, but it lasts only until the first detection of the
		// tracker, thus at most one gap of a character.
		//
		// A channel outside the spectrum comes from a change of the center frequency. The tracker
		// finds no peak for it and it goes to IDLE, but that needs the idle timeout. Until then the
		// channel would decode the bin at the edge of the spectrum.
		if decoder.channel.State != core.ActiveChannel || !d.inSpectrum(decoder.channel.Frequency) {
			decoder.tick(0)
			continue
		}

		decoder.tick(d.envelope(frame.Spectrum, frame.Values, frame.Offset, decoder))
	}
	d.remember(frame)
}

func (d *DecodeStage[S, F]) start(decoder *channelDecoder[S, F], offset int64) {
	// The tracker confirms a channel one CW window after the first peak of its signal, so a decoder
	// that begins at the confirmation loses the beginning of the transmission, and that is the "cq"
	// of a call. The new decoder therefore reads the past frames from the offset of DecodeFrom on,
	// before it takes the frame of now. The signal was there in those frames, because the tracker
	// saw its peaks, so the state of the channel does not matter here. See doc/architecture.md,
	// section 6.4.
	decoder.started = true
	decoder.base = offset
	first := true
	for i := range d.pastCount {
		past := &d.past[(d.pastNext-d.pastCount+i+len(d.past))%len(d.past)]
		if past.offset < decoder.from {
			continue
		}
		if first {
			decoder.base = past.offset
			first = false
		}
		var envelope S
		if d.inSpectrum(decoder.channel.Frequency) {
			envelope = d.envelope(past.spectrum, past.values, past.offset, decoder)
		}
		decoder.tick(envelope)
	}
}

func (d *DecodeStage[S, F]) remember(frame *SpectralFrame[S, F]) {
	if len(d.past) == 0 {
		return
	}
	past := &d.past[d.pastNext]
	past.offset = frame.Offset
	copy(past.spectrum, frame.Spectrum)
	past.values = past.values[:copy(past.values[:cap(past.values)], frame.Values)]
	d.pastNext = (d.pastNext + 1) % len(d.past)
	d.pastCount = min(d.pastCount+1, len(d.past))
}

func (d *DecodeStage[S, F]) envelope(spectrum dsp.Block[S], values []complex64, offset int64, decoder *channelDecoder[S, F]) S {
	if len(values) != len(spectrum) {
		// a frame without the complex values, as a test makes it
		return envelopeOf(spectrum, decoder.bin)
	}
	baseband := float64(decoder.channel.Frequency - d.mapping.BinToFrequency(d.blockSize/2, dsp.BinCenter))
	decoder.filter.put(values[decoder.bin], baseband, offset, d.sampleRate)
	markUnit, gapUnit, _ := decoder.demodulator.Units()
	return S(decoder.filter.power(filterFrames(markUnit, gapUnit)))
}

// envelopeOf sums the bins around the given center bin. The spectrum holds linear power, and a sum
// is correct in that domain. See the domain of STFTStage.Process.
func envelopeOf[S dsp.Number](spectrum dsp.Block[S], center int) S {
	var result S
	for bin := center - envelopeBins/2; bin <= center+envelopeBins/2; bin++ {
		if bin < 0 || bin >= len(spectrum) {
			continue
		}
		result += spectrum[bin]
	}
	return result
}
