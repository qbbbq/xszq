package match

import (
	"bytes"
	"encoding/json"
	"flag"
	"testing"
	"time"

	"football/internal/attributes"
)

var balanceSeeds = flag.Int("balance-seeds", 2, "paired seeds per match configuration starting at 23")

func TestAttributeBalance(t *testing.T) {
	checkBalance(t, Simulate)
}

func TestDefenseBalance(t *testing.T) {
	var total, kept, keys, keptKeys, attempts, late, points int
	var elapsed, control time.Duration
	checkBalance(t, func(clubs [2]string, p [14]Player, seed uint32) Report {
		tr := &defenseTrace{}
		start := time.Now()
		r := simulateMatch(clubs, p, seed, nil, ConflictPolicy{}, [2]SetPieces{}, &defenseUnit{trace: tr})
		elapsed += time.Since(start)
		checkTrace(t, r)
		plain := r
		plain.Motion = nil
		start = time.Now()
		off := defenseMatch(clubs, p, seed)
		control += time.Since(start)
		if !bytes.Equal(traceJSON(t, plain), traceJSON(t, off)) {
			t.Fatalf("seed %d: motion changed match facts", seed)
		}
		var times [14][]int
		for _, a := range tr.attempts {
			times[a.Actor] = append(times[a.Actor], a.MS)
			if a.Kind == "late" {
				late++
			}
		}
		if len(r.Motion.Attempts) != len(tr.attempts) || len(r.Motion.Segments) == 0 {
			t.Fatal(seed, "lost attempts or all movement")
		}
		attempts += len(r.Motion.Attempts)
		total += len(tr.runs)
		kept += len(r.Motion.Segments)
		var count, saved, samples int
		for _, seg := range tr.runs {
			if keyRun(seg, times[seg.Actor]) {
				count++
			}
		}
		for _, seg := range r.Motion.Segments {
			samples += len(seg.Points)
			if keyRun(seg, times[seg.Actor]) {
				saved++
			}
		}
		if saved == 0 || samples == 0 {
			t.Fatal(seed, "no surviving critical motion")
		}
		points += samples
		keys += count
		keptKeys += saved
		return r
	})
	t.Logf("matches=%d segments=%d/%d key=%d/%d (%.2f%%) points=%d attempts=%d late=%d recording=%v control=%v", 3*(*balanceSeeds), kept, total, keptKeys, keys, 100*float64(keptKeys)/float64(keys), points, attempts, late, elapsed, control)
}

func checkBalance(t *testing.T, play func([2]string, [14]Player, uint32) Report) {
	n := *balanceSeeds
	if n < 1 {
		t.Fatal("positive seed count required")
	}
	for _, levels := range [][2]int{{150, 150}, {300, 100}, {100, 300}} {
		p := detailedLineup()
		for i := range p {
			v := levels[i/7]
			p[i].Stats = [5]int{v, v, v, v, v}
			p[i].Attributes = attributes.Uniform(p[i].Stats)
		}
		counts := map[string]int{}
		var win, goals [2]int
		peak, maxSize := 0, 0
		for seed := 23; seed < 23+n; seed++ {
			r := play(clubs, p, uint32(seed))
			b, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			counts["bytes"] += len(b)
			maxSize = max(maxSize, len(b))
			counts["events"] += len(r.Events)
			peak = max(peak, r.Score[0]+r.Score[1])
			for i, g := range r.Score {
				goals[i] += g
				if g > r.Score[1-i] {
					win[i]++
				}
			}
			if seed == 23 {
				t.Log(levels, "seed23", r.Score, r.Shots)
			}
			dead, turnover, acquired := -1, -10000, -1
			prev := ""
			for _, e := range r.Events {
				counts[e.Kind]++
				switch e.Kind {
				case "kickoff", "goal_kick", "corner", "direct_free_kick", "indirect_free_kick", "throw_in", "penalty", "halftime", "end":
					if dead >= 0 {
						counts["deadMS"] += e.MS - dead
						dead = -1
					}
					turnover = -10000
					acquired = -1
				case "out", "miss", "foul", "goal":
					dead = e.MS
				case "shot":
					if e.Rebound {
						counts["rebound"]++
					} else if prev == "penalty" || prev == "direct_free_kick" {
						counts["setShot"]++
					} else if e.MS-turnover <= 5000 {
						counts["quick"]++
					}
				case "save":
					if e.Detail == "spill" {
						counts["spill"]++
					}
				case "intercept":
					counts["cut_"+e.Detail]++
					turnover = e.MS
				}
				if acquired >= 0 {
					switch e.Kind {
					case "pass_start", "shot", "intercept", "foul", "collision", "end", "halftime":
						counts["holds"]++
						counts["holdMS"] += e.MS - acquired
						acquired = -1
					}
				}
				if e.Kind == "pass" || e.Kind == "intercept" || e.Kind == "recover" {
					acquired = e.MS
				}
				if prev == "shot" && (e.Kind == "goal" || e.Kind == "save") {
					counts["onTarget"]++
				}
				prev = e.Kind
			}
			for _, inc := range r.Incidents {
				counts[inc.Kind]++
			}
		}
		t.Logf("%v W/D/L=%d/%d/%d goals=%v peak=%d maxBytes=%d totals=%v", levels, win[0], n-win[0]-win[1], win[1], goals, peak, maxSize, counts)
		if counts["shot"] > 55*n || goals[0]+goals[1] > 25*n || counts["events"] > 1100*n || maxSize > 600000 {
			t.Error(levels, "excessive tempo")
		}
		if n >= 30 {
			if levels[0] == levels[1] {
				if counts["shot"] < 8*n || goals[0]+goals[1] > 10*n || win[0] < n/5 || win[1] < n/5 {
					t.Error("equal strength balance")
				}
			} else if (levels[0] > levels[1] && win[0]*10 < 9*n) || (levels[1] > levels[0] && win[1]*10 < 9*n) {
				t.Error("strength ordering")
			}
		}
	}
}
