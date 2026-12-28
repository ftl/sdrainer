package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCompare(t *testing.T) {
	// "AN TE": .- -. / - .
	tx := transmission{
		Text: "AN TE",
		Chars: [][]any{
			{"A", 0.0, 0.4}, {"N", 0.7, 1.1}, {"T", 1.8, 2.1}, {"E", 2.4, 2.5},
		},
		Keydown: [][]float64{
			{0.0, 0.1}, {0.2, 0.5}, {0.7, 1.0}, {1.1, 1.2}, {1.8, 2.1}, {2.4, 2.5},
		},
	}
	unit := func(m mark) mark { m.MarkUnit, m.GapUnit = 0.1, 0.1; return m }
	decoded := []mark{
		unit(mark{Start: 0.01, End: 0.11}), // dit
		unit(mark{Start: 0.21, End: 0.51}), // dah, the element gap is right
		unit(mark{Start: 0.71, End: 1.21}), // merges the dah and the dit of N
		unit(mark{Start: 1.5, End: 1.55}),  // spurious
		unit(mark{Start: 1.81, End: 1.95}), // T as a dit: wrong kind
		unit(mark{Start: 2.11, End: 2.13}), // spurious
		unit(mark{Start: 2.45, End: 2.46}), // splits the E
		unit(mark{Start: 2.48, End: 2.5}),
	}

	c := compare(tx, decoded)

	assert.Equal(t, 6, c.marks)
	assert.Equal(t, 0, c.missed)
	assert.Equal(t, 1, c.split)
	assert.Equal(t, 2, c.merged)
	assert.Equal(t, 2, c.spurious)
	assert.Equal(t, 3, c.matched)
	assert.Equal(t, 1, c.kind)
	assert.Equal(t, 1, c.gaps)
	assert.Equal(t, 0, c.gapClass)
}

func TestCompareFindsAWrongGapClass(t *testing.T) {
	tx := transmission{
		Text:    "E E",
		Chars:   [][]any{{"E", 0.0, 0.1}, {"E", 0.8, 0.9}},
		Keydown: [][]float64{{0.0, 0.1}, {0.8, 0.9}},
	}
	decoded := []mark{
		{Start: 0.0, End: 0.1, MarkUnit: 0.1, GapUnit: 0.1},
		{Start: 0.8, End: 0.9, MarkUnit: 0.1, GapUnit: 0.2}, // 0.7 s is 3.5 units: a character gap
	}

	c := compare(tx, decoded)

	assert.Equal(t, 1, c.gaps)
	assert.Equal(t, 1, c.gapClass)
}

func TestCompareWithoutAChannel(t *testing.T) {
	tx := transmission{Keydown: [][]float64{{0, 0.1}, {0.2, 0.3}}}

	c := compare(tx, nil)

	assert.Equal(t, 2, c.uncovered)
}
