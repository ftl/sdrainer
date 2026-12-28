package replay

import (
	"encoding/json"
	"io"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/ftl/sdrainer/core"
	"github.com/ftl/sdrainer/cw"
	"github.com/ftl/sdrainer/pipeline"
)

type jsonLine struct {
	Time      float64 `json:"time"` // seconds from the start of the recording, as tools/iqscore.py of vail-decoder reads it
	End       float64 `json:"end"`  // the start of the last character
	Frequency float64 `json:"frequency"`
	Channel   string  `json:"channel"`
	WPM       int     `json:"wpm"`
	Text      string  `json:"text"`
}

type jsonSpot struct {
	Time      float64 `json:"time"` // the start of the character that completed the callsign
	Frequency float64 `json:"frequency"`
	Channel   string  `json:"channel"`
	Spot      string  `json:"spot"` // no text field, so tools/iqscore.py ignores the line
	Quality   string  `json:"quality"`
	SNR       float64 `json:"snr"`
}

type jsonMark struct {
	Mark      float64 `json:"mark"` // the start of the mark, as seconds like time
	End       float64 `json:"end"`
	Frequency float64 `json:"frequency"`
	Channel   string  `json:"channel"`
	MarkUnit  float64 `json:"mark_unit"`
	GapUnit   float64 `json:"gap_unit"`
	WordGap   float64 `json:"word_gap"`
}

type jsonLines struct {
	mutex      sync.Mutex
	encoder    *json.Encoder
	sampleRate float64
	open       map[core.ChannelID]*jsonLine
	lastChar   map[core.ChannelID]float64
	marks      bool
}

func newJSONLines(out io.Writer, sampleRate int) *jsonLines {
	return &jsonLines{
		encoder:    json.NewEncoder(out),
		sampleRate: float64(sampleRate),
		open:       make(map[core.ChannelID]*jsonLine),
		lastChar:   make(map[core.ChannelID]float64),
	}
}

func (l *jsonLines) ChannelCharacterReceived(channel core.Channel[float64], character rune, offset int64) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	if character == cw.OverMarker {
		l.flush(channel.ID)
		return
	}

	seconds := float64(offset) / l.sampleRate
	l.lastChar[channel.ID] = seconds
	line, ok := l.open[channel.ID]
	if !ok {
		line = &jsonLine{Time: seconds, Frequency: channel.Frequency, Channel: string(channel.ID)}
		l.open[channel.ID] = line
	}
	line.End = seconds
	line.WPM = channel.WPM
	if character == cw.UnknownCharacter {
		// tools/iqscore.py makes a space of each character that is not ASCII, and the character
		// error rate then does not count it
		character = '*'
	}
	line.Text += string(character)
}

func (l *jsonLines) ChannelRunningCallsignDetected(channel core.Channel[float64]) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	// the pipeline spots each callsign that this event gives, right after the character that
	// completed it
	l.encoder.Encode(jsonSpot{
		Time:      l.lastChar[channel.ID],
		Frequency: channel.Frequency,
		Channel:   string(channel.ID),
		Spot:      channel.Callsign.String(),
		Quality:   string(channel.Quality),
		SNR:       channel.SNR,
	})
}

func (l *jsonLines) ChannelMarkReceived(channel core.Channel[float64], mark pipeline.Mark) {
	if !l.marks {
		return
	}
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.encoder.Encode(jsonMark{
		Mark:      float64(mark.Start) / l.sampleRate,
		End:       float64(mark.End) / l.sampleRate,
		Frequency: channel.Frequency,
		Channel:   string(channel.ID),
		MarkUnit:  mark.MarkUnit / l.sampleRate,
		GapUnit:   mark.GapUnit / l.sampleRate,
		WordGap:   mark.WordGap / l.sampleRate,
	})
}

func (l *jsonLines) ChannelDestroyed(channel core.Channel[float64]) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.flush(channel.ID)
	delete(l.lastChar, channel.ID)
}

func (l *jsonLines) close() {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	// in a fixed order, so that a replay gives the same output each time
	for _, id := range slices.Sorted(maps.Keys(l.open)) {
		l.flush(id)
	}
}

func (l *jsonLines) flush(id core.ChannelID) {
	line, ok := l.open[id]
	delete(l.open, id)
	if !ok {
		return
	}
	line.Text = strings.TrimSpace(line.Text)
	if line.Text == "" {
		return
	}
	l.encoder.Encode(line)
}
