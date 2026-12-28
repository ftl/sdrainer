// Markscore compares the marks of `sdrainer replay --json --marks` with the true key-down intervals
// of the synthetic I/Q bands of vail-decoder. It shows if the errors come from the keying decision
// or from the decision between dit and dah and between the gaps. See doc/architecture.md, section
// 8.5.
//
//	markscore [-tol 100] [-snr 0] SUITE_DIR LINES_DIR
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// the limits of cw.Decoder, in units
const (
	ditDaRatio   = 2
	charGapDits  = 2
	wordGapDits  = 5
	maxMarkDits  = 6
	truthPercent = 0.2 // the percentile of the true marks that gives the true unit, like cw.UnitEstimator
)

type truth struct {
	Stations []struct {
		ID  string  `json:"id"`
		SNR float64 `json:"snr_local_db"`
	} `json:"stations"`
	Transmissions []transmission `json:"transmissions"`
}

type transmission struct {
	Station     string      `json:"station"`
	Kind        string      `json:"kind"`
	Frequency   float64     `json:"freq_hz"`
	Start       float64     `json:"start_s"`
	End         float64     `json:"end_s"`
	Text        string      `json:"text"`
	Chars       [][]any     `json:"chars"`   // [symbol, start, end] for each symbol of text
	Keydown     [][]float64 `json:"keydown"` // [start, end] for each mark
	WPM         float64     `json:"wpm"`
	Impairments []string    `json:"impairments"`
}

type mark struct {
	Start     float64 `json:"mark"`
	End       float64 `json:"end"`
	Frequency float64 `json:"frequency"`
	Channel   string  `json:"channel"`
	MarkUnit  float64 `json:"mark_unit"`
	GapUnit   float64 `json:"gap_unit"`
	WordGap   float64 `json:"word_gap"` // 0 in the lines of an older replay, which used 5 units
}

type gapClass int

const (
	elementGap gapClass = iota
	charGap
	wordGap
)

type counts struct {
	marks     int // the true marks
	uncovered int // the true marks of a transmission without a channel
	missed    int
	split     int
	merged    int // the true marks inside a decoded mark that covers more than one
	spurious  int
	matched   int
	kind      int // a matched mark on the wrong side of the dit/dah limit, or too long for a mark
	gaps      int // the gaps between two matched marks
	gapClass  int
	early     []float64 // the start of each matched mark minus the true start
	late      []float64 // the end of each matched mark minus the true end
}

func (c *counts) add(o counts) {
	c.marks += o.marks
	c.uncovered += o.uncovered
	c.missed += o.missed
	c.split += o.split
	c.merged += o.merged
	c.spurious += o.spurious
	c.matched += o.matched
	c.kind += o.kind
	c.gaps += o.gaps
	c.gapClass += o.gapClass
	c.early = append(c.early, o.early...)
	c.late = append(c.late, o.late...)
}

var symbol = regexp.MustCompile(`<[A-Z]{2}>|[^ ]`)

func trueGaps(tx transmission) []gapClass {
	// the class of the gap after each mark, from the characters and the words of the text
	var words []int // the word of each character
	for w, word := range strings.Fields(tx.Text) {
		for range symbol.FindAllString(word, -1) {
			words = append(words, w)
		}
	}
	charOf := func(t float64) int {
		for i, c := range tx.Chars {
			end, _ := c[2].(float64)
			if t <= end+0.001 {
				return i
			}
		}
		return len(tx.Chars) - 1
	}

	result := make([]gapClass, len(tx.Keydown))
	for i := 0; i+1 < len(tx.Keydown); i++ {
		a, b := charOf(tx.Keydown[i][0]), charOf(tx.Keydown[i+1][0])
		switch {
		case a == b:
			result[i] = elementGap
		case a < len(words) && b < len(words) && words[a] != words[b]:
			result[i] = wordGap
		default:
			result[i] = charGap
		}
	}
	return result
}

func trueUnit(tx transmission) float64 {
	lengths := make([]float64, len(tx.Keydown))
	for i, k := range tx.Keydown {
		lengths[i] = k[1] - k[0]
	}
	slices.Sort(lengths)
	return lengths[int(truthPercent*float64(len(lengths)-1))]
}

func overlaps(a0, a1, b0, b1 float64) bool {
	return a0 < b1 && b0 < a1
}

func channelOf(tx transmission, marks []mark, tolerance float64) []mark {
	// the channel within the tolerance that has the most marks inside the time of the transmission
	byChannel := make(map[string][]mark)
	for _, m := range marks {
		if abs(m.Frequency-tx.Frequency) <= tolerance && overlaps(m.Start, m.End, tx.Start, tx.End) {
			byChannel[m.Channel] = append(byChannel[m.Channel], m)
		}
	}
	var result []mark
	for _, id := range slices.Sorted(maps.Keys(byChannel)) {
		if len(byChannel[id]) > len(result) {
			result = byChannel[id]
		}
	}
	return result
}

func compare(tx transmission, decoded []mark) counts {
	truth := tx.Keydown
	result := counts{marks: len(truth)}
	if len(decoded) == 0 {
		result.uncovered = len(truth)
		return result
	}

	byTruth := make([][]int, len(truth))
	byDecoded := make([][]int, len(decoded))
	for i, k := range truth {
		for j, m := range decoded {
			if overlaps(k[0], k[1], m.Start, m.End) {
				byTruth[i] = append(byTruth[i], j)
				byDecoded[j] = append(byDecoded[j], i)
			}
		}
	}
	for _, d := range byDecoded {
		switch {
		case len(d) == 0:
			result.spurious++
		case len(d) > 1:
			result.merged += len(d)
		}
	}

	unit := trueUnit(tx)
	gaps := trueGaps(tx)
	match := make([]int, len(truth)) // the decoded mark of each true mark that has exactly one, or -1
	for i, d := range byTruth {
		match[i] = -1
		switch {
		case len(d) == 0:
			result.missed++
		case len(d) > 1:
			result.split++
		case len(byDecoded[d[0]]) == 1:
			match[i] = d[0]
			result.matched++
			m := decoded[d[0]]
			result.early = append(result.early, m.Start-truth[i][0])
			result.late = append(result.late, m.End-truth[i][1])
			trueDah := truth[i][1]-truth[i][0] >= ditDaRatio*unit
			length := m.End - m.Start
			if length >= maxMarkDits*m.MarkUnit || trueDah != (length >= ditDaRatio*m.MarkUnit) {
				result.kind++
			}
		}
	}

	for i := 0; i+1 < len(truth); i++ {
		a, b := match[i], match[i+1]
		if a < 0 || b != a+1 {
			continue
		}
		result.gaps++
		if decodedGap(decoded[a], decoded[b]) != gaps[i] {
			result.gapClass++
		}
	}
	return result
}

func wordGapOf(m mark) float64 {
	if m.WordGap > 0 {
		return m.WordGap
	}
	return wordGapDits * m.GapUnit
}

func decodedGap(before, after mark) gapClass {
	gap := after.Start - before.End
	switch {
	case gap >= wordGapOf(after):
		return wordGap
	case gap >= charGapDits*after.GapUnit:
		return charGap
	default:
		return elementGap
	}
}

func score(t truth, marks []mark, tolerance, minSNR float64) map[string]*counts {
	snr := make(map[string]float64)
	for _, s := range t.Stations {
		snr[s.ID] = s.SNR
	}
	result := make(map[string]*counts)
	for _, tx := range t.Transmissions {
		if tx.Kind != "cw" || len(tx.Keydown) == 0 || snr[tx.Station] < minSNR {
			continue
		}
		c := compare(tx, channelOf(tx, marks, tolerance))
		for _, group := range append([]string{"all", speedGroup(tx.WPM)}, tx.Impairments...) {
			if result[group] == nil {
				result[group] = &counts{}
			}
			result[group].add(c)
		}
	}
	return result
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}

func speedGroup(wpm float64) string {
	switch {
	case wpm < 20:
		return "wpm <20"
	case wpm < 30:
		return "wpm 20-29"
	default:
		return "wpm >=30"
	}
}

func median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	return sorted[len(sorted)/2]
}

func readMarks(filename string) ([]mark, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var result []mark
	scanner := bufio.NewScanner(file)
	scanner.Buffer(nil, 1024*1024)
	for scanner.Scan() {
		if !strings.Contains(scanner.Text(), `"mark":`) {
			continue
		}
		var m mark
		if json.Unmarshal(scanner.Bytes(), &m) == nil {
			result = append(result, m)
		}
	}
	return result, scanner.Err()
}

func readTruth(filename string) (truth, error) {
	var result truth
	data, err := os.ReadFile(filename)
	if err != nil {
		return result, err
	}
	return result, json.Unmarshal(data, &result)
}

func percent(n, of int) string {
	if of == 0 {
		return "-"
	}
	return fmt.Sprintf("%.1f", 100*float64(n)/float64(of))
}

func printTable(title string, groups map[string]*counts) {
	fmt.Println(title)
	fmt.Printf("  %-11s %6s %6s | %% of the covered marks: %6s %6s %6s %6s | %% of matched: %5s | %% of gaps: %5s | median ms: %6s %6s\n",
		"", "marks", "uncov%", "missed", "split", "merged", "spur.", "kind", "class", "start", "end")
	names := slices.Sorted(maps.Keys(groups))
	names = slices.DeleteFunc(names, func(n string) bool { return n == "all" })
	for _, name := range append([]string{"all"}, names...) {
		c := groups[name]
		if c == nil {
			continue
		}
		covered := c.marks - c.uncovered
		fmt.Printf("  %-11s %6d %6s | %22s %6s %6s %6s %6s | %13s %5s | %10s %5s | %10s %6.0f %6.0f\n",
			name, c.marks, percent(c.uncovered, c.marks), "",
			percent(c.missed, covered), percent(c.split, covered), percent(c.merged, covered), percent(c.spurious, covered),
			"", percent(c.kind, c.matched), "", percent(c.gapClass, c.gaps), "",
			1000*median(c.early), 1000*median(c.late))
	}
}

func main() {
	tolerance := flag.Float64("tol", 100, "the largest distance in Hz between a channel and the station")
	minSNR := flag.Float64("snr", 0, "use only the stations with at least this local SNR in dB")
	flag.Parse()
	if flag.NArg() != 2 {
		fmt.Fprintln(os.Stderr, "usage: markscore [-tol HZ] [-snr DB] SUITE_DIR LINES_DIR")
		os.Exit(2)
	}

	truths, _ := filepath.Glob(filepath.Join(flag.Arg(0), "*.truth.json"))
	all := make(map[string]*counts)
	for _, truthFile := range truths {
		name := strings.TrimSuffix(filepath.Base(truthFile), ".truth.json")
		t, err := readTruth(truthFile)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		marks, err := readMarks(filepath.Join(flag.Arg(1), name+".jsonl"))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		groups := score(t, marks, *tolerance, *minSNR)
		fmt.Printf("%s: %s\n", name, summary(groups["all"]))
		for group, c := range groups {
			if all[group] == nil {
				all[group] = &counts{}
			}
			all[group].add(*c)
		}
	}
	printTable(fmt.Sprintf("all %d files, stations >= %.0f dB, by impairment", len(truths), *minSNR), all)
}

func summary(c *counts) string {
	if c == nil {
		return "-"
	}
	covered := c.marks - c.uncovered
	return fmt.Sprintf("%d marks, %s %% uncovered, %s %% missed, %s %% split, %s %% merged, %s %% spurious, %s %% kind, %s %% gap class",
		c.marks, percent(c.uncovered, c.marks), percent(c.missed, covered), percent(c.split, covered),
		percent(c.merged, covered), percent(c.spurious, covered), percent(c.kind, c.matched), percent(c.gapClass, c.gaps))
}
