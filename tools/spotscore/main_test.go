package main

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestScore(t *testing.T) {
	var tr truth
	require.NoError(t, json.Unmarshal([]byte(`{
		"stations": [
			{"id": "S1", "call": "DL1ABC/P", "f0_hz": 7020000, "snr_local_db": 10},
			{"id": "S2", "call": "F5XY", "f0_hz": 7021000, "snr_local_db": -3},
			{"id": "S3", "call": "K1AA", "f0_hz": 7022000, "snr_local_db": 5}
		],
		"transmissions": [
			{"station": "S1", "kind": "cw", "text": "CQ DE DL1ABC/P <AR>",
			 "chars": [["C",0,1],["Q",1,2],["D",3,4],["E",4,5],["D",6,7],["L",7,8],["1",8,9],["A",9,10],["B",10,11],["C",11,12],["/",12,13],["P",13,14],["<AR>",15,16]]},
			{"station": "S2", "kind": "cw", "text": "F5XY",
			 "chars": [["F",20,21],["5",21,22],["X",22,23],["Y",23,24]]},
			{"station": "S3", "kind": "cw", "text": "TU",
			 "chars": [["T",30,31],["U",31,32]]}
		]}`), &tr))
	spots := []spot{
		{Time: 15, Frequency: 7020040, Channel: "1", Call: "DL1ABC", Quality: "?"},
		{Time: 16, Frequency: 7020040, Channel: "1", Call: "DL1ABC", Quality: "V"},
		{Time: 25, Frequency: 7030000, Channel: "2", Call: "F5XY", Quality: "?"},
		{Time: 26, Frequency: 7022000, Channel: "3", Call: "K1XX", Quality: "V"},
	}

	r := score(tr, spots, 100)

	assert.Equal(t, "1/2 (50 %)", r.spotted(nil), "K1AA never sends its call, so it cannot be spotted")
	assert.Equal(t, "1/1 (100 %)", r.spotted(func(s *station) bool { return s.runs }), "only DL1ABC calls CQ")
	assert.Equal(t, "1.0 s", r.medianLatency(), "the call of DL1ABC ends at 14 s")
	assert.Equal(t, 1, r.correct, "one spot for each call and channel")
	assert.Equal(t, []string{"F5XY@7030000"}, r.wrongPlace)
	assert.Equal(t, []string{"K1XX(V)"}, r.busted)
	assert.Equal(t, 1, r.bustedChecked)
}
