// Spotscore scores the spots of `sdrainer replay --json` on the synthetic I/Q bands of vail-decoder.
// See doc/architecture.md, section 8.5.
//
//	spotscore [-tol 100] SUITE_DIR LINES_DIR
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/ftl/hamradio/callsign"
)

type truth struct {
	Stations []struct {
		ID        string  `json:"id"`
		Call      string  `json:"call"`
		Frequency float64 `json:"f0_hz"`
		SNR       float64 `json:"snr_local_db"`
	} `json:"stations"`
	Transmissions []struct {
		Station string  `json:"station"`
		Kind    string  `json:"kind"`
		Text    string  `json:"text"`
		Chars   [][]any `json:"chars"` // [symbol, start, end] for each symbol of text
	} `json:"transmissions"`
}

type spot struct {
	Time      float64 `json:"time"`
	Frequency float64 `json:"frequency"`
	Channel   string  `json:"channel"`
	Call      string  `json:"spot"`
	Quality   string  `json:"quality"`
}

type station struct {
	call      string
	frequency float64
	snr       float64
	heard     float64 // the end of the first own transmission of the call
	runs      bool    // it calls CQ, TEST or QRZ, so it is the running station of its frequency
	spotted   bool
	latency   float64
}

type result struct {
	stations      []*station
	correct       int
	wrongPlace    []string
	busted        []string
	bustedChecked int // busted spots with the quality V or Q
}

var symbol = regexp.MustCompile(`<[A-Z]{2}>|[^ ]`)

func baseCall(s string) string {
	call, err := callsign.Parse(s)
	if err != nil {
		return strings.ToUpper(s)
	}
	return call.BaseCall
}

func spottableStations(t truth) map[string]*station {
	result := make(map[string]*station)
	for _, s := range t.Stations {
		result[s.ID] = &station{call: baseCall(s.Call), frequency: s.Frequency, snr: s.SNR, heard: -1}
	}
	for _, tx := range t.Transmissions {
		s, ok := result[tx.Station]
		if !ok || tx.Kind != "cw" {
			continue
		}
		index := -1
		for _, word := range strings.Fields(tx.Text) {
			if word == "CQ" || word == "TEST" || word == "QRZ" {
				s.runs = true
			}
			index += len(symbol.FindAllString(word, -1))
			if baseCall(word) != s.call || index >= len(tx.Chars) || len(tx.Chars[index]) < 3 {
				continue
			}
			end, _ := tx.Chars[index][2].(float64)
			if s.heard < 0 || end < s.heard {
				s.heard = end
			}
		}
	}
	for id, s := range result {
		if s.heard < 0 {
			delete(result, id)
		}
	}
	return result
}

func score(t truth, spots []spot, tolerance float64) result {
	stations := spottableStations(t)
	known := make(map[string]bool)
	for _, s := range t.Stations {
		known[baseCall(s.Call)] = true
	}

	var r result
	seen := make(map[string]bool)
	for _, sp := range spots {
		call := baseCall(sp.Call)
		key := call + " " + sp.Channel
		matched := false
		for _, s := range stations {
			if s.call != call || abs(s.frequency-sp.Frequency) > tolerance {
				continue
			}
			matched = true
			if !s.spotted || sp.Time-s.heard < s.latency {
				s.latency = sp.Time - s.heard
			}
			s.spotted = true
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		switch {
		case matched:
			r.correct++
		case known[call]:
			r.wrongPlace = append(r.wrongPlace, fmt.Sprintf("%s@%.0f", sp.Call, sp.Frequency))
		default:
			r.busted = append(r.busted, sp.Call+"("+sp.Quality+")")
			if sp.Quality == "V" || sp.Quality == "Q" {
				r.bustedChecked++
			}
		}
	}
	for _, s := range stations {
		r.stations = append(r.stations, s)
	}
	return r
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}

func readSpots(filename string) ([]spot, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var result []spot
	scanner := bufio.NewScanner(file)
	scanner.Buffer(nil, 1024*1024)
	for scanner.Scan() {
		var s spot
		if json.Unmarshal(scanner.Bytes(), &s) == nil && s.Call != "" {
			result = append(result, s)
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

func (r result) print(name string, details bool) {
	running := func(s *station) bool { return s.runs }
	strongRunning := func(s *station) bool { return s.runs && s.snr >= 0 }
	fmt.Printf("%s\n", name)
	fmt.Printf("  spotted stations: %s, running: %s, running >= 0 dB: %s; latency median %s\n",
		r.spotted(nil), r.spotted(running), r.spotted(strongRunning), r.medianLatency())
	fmt.Printf("  spots (call and channel): %d correct, %d on the wrong frequency, %d busted (%d of them V or Q)\n",
		r.correct, len(r.wrongPlace), len(r.busted), r.bustedChecked)
	if details && len(r.busted) > 0 {
		fmt.Printf("  busted: %s\n", strings.Join(r.busted, " "))
	}
	if details && len(r.wrongPlace) > 0 {
		fmt.Printf("  wrong frequency: %s\n", strings.Join(r.wrongPlace, " "))
	}
}

func (r result) spotted(filter func(*station) bool) string {
	count, spotted := 0, 0
	for _, s := range r.stations {
		if filter != nil && !filter(s) {
			continue
		}
		count++
		if s.spotted {
			spotted++
		}
	}
	if count == 0 {
		return "-"
	}
	return fmt.Sprintf("%d/%d (%.0f %%)", spotted, count, 100*float64(spotted)/float64(count))
}

func (r result) medianLatency() string {
	var latencies []float64
	for _, s := range r.stations {
		if s.spotted {
			latencies = append(latencies, s.latency)
		}
	}
	if len(latencies) == 0 {
		return "-"
	}
	slices.Sort(latencies)
	return fmt.Sprintf("%.1f s", latencies[len(latencies)/2])
}

func main() {
	tolerance := flag.Float64("tol", 100, "the largest distance in Hz between a spot and the station")
	flag.Parse()
	if flag.NArg() != 2 {
		fmt.Fprintln(os.Stderr, "usage: spotscore [-tol HZ] SUITE_DIR LINES_DIR")
		os.Exit(2)
	}

	truths, _ := filepath.Glob(filepath.Join(flag.Arg(0), "*.truth.json"))
	var all result
	for _, truthFile := range truths {
		name := strings.TrimSuffix(filepath.Base(truthFile), ".truth.json")
		t, err := readTruth(truthFile)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		spots, err := readSpots(filepath.Join(flag.Arg(1), name+".jsonl"))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		r := score(t, spots, *tolerance)
		r.print(name, true)

		all.stations = append(all.stations, r.stations...)
		all.correct += r.correct
		all.wrongPlace = append(all.wrongPlace, r.wrongPlace...)
		all.busted = append(all.busted, r.busted...)
		all.bustedChecked += r.bustedChecked
	}
	all.print(fmt.Sprintf("all %d files", len(truths)), false)
}
