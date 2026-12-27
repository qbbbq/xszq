package game

import (
	"os"
	"strconv"
	"testing"

	"football/internal/cards"
	"football/internal/match"
)

// ENHANCE_SEEDS=25 go test ./internal/game -run '^TestEnhancementFinishing$' -v
// The opponents are mirror lineups (the same versions on both sides). No skills,
// equipment or bonds. Per-position mid-rating picks from the built-in catalog.
func TestEnhancementFinishing(t *testing.T) {
	raw := os.Getenv("ENHANCE_SEEDS")
	if raw == "" {
		t.Skip("set ENHANCE_SEEDS to compare ordinary saves")
	}
	seeds, err := strconv.Atoi(raw)
	if err != nil || seeds < 1 || seeds > 1000 {
		t.Fatal("ENHANCE_SEEDS must be 1..1000")
	}
	var x Snapshot
	check(t, x.loadPlayerStats(database(t), nil))
	versions := map[uint64]gameVersion{}
	for _, v := range x.Versions {
		versions[v.ID] = v
	}
	for _, sample := range []struct {
		quality cards.Quality
		ids     [7]uint64
	}{
		{cards.Orange, [7]uint64{1000155, 1000865, 1000279, 1000229, 1000403, 1000718, 1000819}},
		{cards.Legend, [7]uint64{1000058, 301, 1000013, 1000041, 1000061, 1000067, 1000595}},
		{cards.Red, [7]uint64{1000326, 1000526, 1000701, 1000183, 1000018, 1000022, 1000107}},
		{cards.Supreme, [7]uint64{1000037, 1000695, 1000871, 1000036, 1000140, 1000190, 1000593}},
	} {
		for _, enhance := range []int{1, 5, 9} {
			var team [14]match.Player
			for i := range team {
				id := sample.ids[i%7]
				v, p := versions[id], x.VersionProfiles[id]
				if v.Quality != sample.quality || v.Position != [7]string{"GK", "DF", "DF", "MF", "MF", "MF", "FW"}[i%7] {
					t.Fatal("catalog changed", id)
				}
				a := p.BaseAttributes.Growth(30, enhance, p.GrowthFactor)
				team[i] = match.Player{ID: uint64(i + 1), VersionID: id, Position: v.Position, Name: v.Name, Stats: a.Summary(), Attributes: a, Resistance: 10000}
			}
			for model, play := range []func([2]string, [14]match.Player, uint32, *match.Shape, match.ConflictPolicy, [2]match.SetPieces) match.Report{match.SimulateWithRuns, match.SimulateWithFinishing} {
				var shots, saves, goals, scoreless, peak int
				for n := 0; n < seeds; n++ {
					r := play([2]string{"A", "B"}, team, uint32(501+n), nil, match.ConflictPolicy{}, [2]match.SetPieces{})
					total := r.Score[0] + r.Score[1]
					shots += r.Shots[0] + r.Shots[1]
					saves += r.Saves[0] + r.Saves[1]
					goals += total
					peak = max(peak, total)
					if total == 0 {
						scoreless++
					}
					if r.Motion == nil || len(r.Events) == 0 || r.Events[len(r.Events)-1].Kind != "end" {
						t.Fatal("incomplete match", n)
					}
				}
				t.Logf("quality=%d enhance=%d model=%d matches=%d shots=%d saves=%d goals=%d scoreless=%d peak=%d", sample.quality, enhance, 3+model, seeds, shots, saves, goals, scoreless, peak)
			}
		}
	}
}
