package core

import (
	"testing"
	"time"

	"github.com/ftl/hamradio/callsign"
	"github.com/ftl/hamradio/dxcc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recordingSpotter struct {
	spots []string
}

func (s *recordingSpotter) Spot(call string, _ int, _ string, _ time.Time) {
	s.spots = append(s.spots, call)
}

func (s *recordingSpotter) RemoveSpot(string) {}

type recordingChannelService struct {
	NullChannelService[int]
	events []string
}

func (s *recordingChannelService) record(event string, channel Channel[int]) {
	s.events = append(s.events, event+" "+string(channel.ID)+" "+channel.Callsign.String())
}

func (s *recordingChannelService) ChannelCreated(c Channel[int])      { s.record("created", c) }
func (s *recordingChannelService) ChannelDestroyed(c Channel[int])    { s.record("destroyed", c) }
func (s *recordingChannelService) ChannelStateChanged(c Channel[int]) { s.record("state", c) }
func (s *recordingChannelService) ChannelQualityChanged(c Channel[int]) {
	s.record("quality", c)
}
func (s *recordingChannelService) ChannelCharacterReceived(c Channel[int], _ rune, _ int64) {
	s.record("character", c)
}
func (s *recordingChannelService) ChannelRunningCallsignDetected(c Channel[int]) {
	s.record("callsign", c)
}

var testParser = CallsignParserFunc(callsign.Parse)

func testPrefixes() *dxcc.Prefixes {
	result := dxcc.NewPrefixes()
	result.Add(
		dxcc.Prefix{Prefix: "UA", PrimaryPrefix: "UA"},
		dxcc.Prefix{Prefix: "R", PrimaryPrefix: "UA"},
		dxcc.Prefix{Prefix: "EU", PrimaryPrefix: "EU"},
		dxcc.Prefix{Prefix: "DL", PrimaryPrefix: "DL"},
		dxcc.Prefix{Prefix: "F", PrimaryPrefix: "F"},
		dxcc.Prefix{Prefix: "GM", PrimaryPrefix: "GM"},
		dxcc.Prefix{Prefix: "GS", PrimaryPrefix: "GM"},
		dxcc.Prefix{Prefix: "GS", PrimaryPrefix: "GM/s", NotARRLCompliant: true},
	)
	return result
}

func TestParseIgnoreList(t *testing.T) {
	_, err := ParseIgnoreList([]string{"DL1ABC", "no call"}, nil, nil, testParser)
	assert.Error(t, err)
}

func TestIgnoreListContainsDXCC(t *testing.T) {
	ignored, err := ParseIgnoreList(nil, []string{"ua", " EU", "GM"}, callsign.NewParser(testPrefixes()), testParser)
	require.NoError(t, err)

	for _, call := range []string{"UA3ABC", "R1ABC", "EU1ABC", "UA/DL1ABC", "DL1ABC/UA", "GS3ABC"} {
		assert.True(t, ignored.containsString(call), call)
	}
	for _, call := range []string{"DL1ABC", "F/DL1ABC", "F/UA3ABC"} {
		assert.False(t, ignored.containsString(call), call)
	}
}

func TestIgnoreListWithoutPrefixesIgnoresNoDXCC(t *testing.T) {
	ignored, err := ParseIgnoreList(nil, []string{"UA"}, nil, testParser)
	require.NoError(t, err)

	assert.False(t, ignored.containsString("UA3ABC"))
}

func TestIgnoreListUsesTheCallsignParser(t *testing.T) {
	parser := CallsignParserFunc(func(string) (callsign.Callsign, error) {
		return callsign.MustParse("DL1ABC"), nil
	})

	ignored, err := ParseIgnoreList([]string{"no call"}, nil, nil, parser)
	require.NoError(t, err)

	assert.True(t, ignored.containsString("another word"))
}

func TestIgnoringSpotter(t *testing.T) {
	ignored, err := ParseIgnoreList([]string{" dl1abc "}, nil, nil, testParser)
	require.NoError(t, err)
	next := &recordingSpotter{}
	spotter := IgnoringSpotter[int](ignored, next)

	spotter.Spot("DL1ABC", 7020000, "", time.Now())
	spotter.Spot("DL1ABC/P", 7020000, "", time.Now())
	spotter.Spot("F/DL1ABC", 7020000, "", time.Now())
	spotter.Spot("DL2XYZ", 7021000, "", time.Now())

	assert.Equal(t, []string{"DL2XYZ"}, next.spots)
}

func TestIgnoringChannelService(t *testing.T) {
	ignoreList, err := ParseIgnoreList([]string{"DL1ABC"}, nil, nil, testParser)
	require.NoError(t, err)
	next := &recordingChannelService{}
	service := IgnoringChannelService[int](ignoreList, next)
	plain := Channel[int]{ID: "1"}
	ignored := plain
	ignored.Callsign = callsign.MustParse("DL1ABC/P")
	other := plain
	other.Callsign = callsign.MustParse("DL2XYZ")

	service.ChannelCreated(plain)
	service.ChannelCharacterReceived(plain, 'd', 0)
	service.ChannelRunningCallsignDetected(ignored)
	service.ChannelQualityChanged(ignored)
	service.ChannelCharacterReceived(ignored, 'd', 0)
	service.ChannelStateChanged(ignored)
	service.ChannelRunningCallsignDetected(other)
	service.ChannelRunningCallsignDetected(ignored)
	service.ChannelDestroyed(ignored)

	assert.Equal(t, []string{
		"created 1 ",
		"character 1 ",
		"destroyed 1 ",
		"created 1 DL2XYZ",
		"callsign 1 DL2XYZ",
		"destroyed 1 ",
	}, next.events)
}
