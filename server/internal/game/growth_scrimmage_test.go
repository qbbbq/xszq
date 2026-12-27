package game

import (
	"os"
	"slices"
	"strconv"
	"testing"

	"football/internal/cards"
	"football/internal/match"
)

// Opt-in diagnostic: GROWTH_SEEDS=50 go test ./internal/game -run '^TestGrowthScrimmage$' -v
// Use only the migrated in-memory catalog. No gear, skills, bonds or home advantage
// assumptions: each seed is replayed with the teams swapped. Do not assert win rates.
func TestGrowthScrimmage(t *testing.T) {
	raw := os.Getenv("GROWTH_SEEDS")
	if raw == "" {
		t.Skip("set GROWTH_SEEDS for paired scrimmages")
	}
	seeds, err := strconv.Atoi(raw)
	if err != nil || seeds < 1 || seeds > 1000 {
		t.Fatal("GROWTH_SEEDS must be 1..1000")
	}
	var x Snapshot
	check(t, x.loadPlayerStats(database(t), nil))
	versions := map[uint64]gameVersion{}
	identities := map[uint64]int{}
	order := []cards.Quality{cards.Green, cards.Blue, cards.Purple, cards.Orange, cards.Veteran, cards.Legend, cards.Red, cards.Supreme}
	old := map[cards.Quality]int{cards.Green: 100, cards.Blue: 105, cards.Purple: 110, cards.Orange: 120, cards.Veteran: 120, cards.Legend: 100, cards.Red: 100, cards.Supreme: 100}
	for _, v := range x.Versions {
		versions[v.ID] = v
		identities[v.PlayerID]++
	}
	multi := 0
	for _, n := range identities {
		if n > 1 {
			multi++
		}
	}
	t.Logf("versions=%d multi-version identities=%d", len(versions), multi)
	type squad [7]match.Player
	type roster [7]uint64
	positions := [7]string{"GK", "DF", "DF", "MF", "MF", "MF", "FW"}
	medians := map[cards.Quality]roster{}
	for _, q := range order {
		pool := map[string][]uint64{}
		count, base, prior, current := 0, 0, 0, 0
		for _, v := range x.Versions {
			if v.Quality != q {
				continue
			}
			pool[v.Position] = append(pool[v.Position], v.ID)
			p := x.VersionProfiles[v.ID]
			a := p.BaseAttributes.Growth(30, 1, old[q])
			b := p.BaseAttributes.Growth(30, 1, p.GrowthFactor)
			for j, n := range b.Summary() {
				base += p.BaseStats[j]
				prior += a.Summary()[j]
				current += n
			}
			count++
			if identities[v.PlayerID] > 1 {
				t.Logf("player=%d v=%d q=%d %s old=%v new=%v", v.PlayerID, v.ID, q, v.SourceID, a.Summary(), b.Summary())
			}
		}
		var ids roster
		for start := 0; start < len(ids); {
			pos := positions[start]
			n := 1
			for start+n < len(ids) && positions[start+n] == pos {
				n++
			}
			list := pool[pos]
			if len(list) < n {
				t.Fatal(q, pos)
			}
			slices.SortStableFunc(list, func(i, j uint64) int { return x.VersionProfiles[i].Rating - x.VersionProfiles[j].Rating })
			mid := (len(list) - n) / 2
			copy(ids[start:start+n], list[mid:mid+n])
			start += n
		}
		medians[q] = ids
		denom := float64(5 * count)
		t.Logf("q=%d count=%d base=%.2f LV30+1 old=%.2f new=%.2f ids=%v", q, count, float64(base)/denom, float64(prior)/denom, float64(current)/denom, ids)
	}
	build := func(ids roster, legacy bool) (team squad) {
		for i, id := range ids {
			v, p := versions[id], x.VersionProfiles[id]
			if v.Position != positions[i] {
				t.Fatal(id, v.Position)
			}
			f := p.GrowthFactor
			if legacy {
				f = old[v.Quality]
			}
			a := p.BaseAttributes.Growth(30, 1, f)
			team[i] = match.Player{VersionID: id, Name: v.Name, Position: v.Position, Stats: a.Summary(), Attributes: a, Resistance: 10000}
		}
		return
	}
	play := func(label string, a, b squad) {
		var wins, draws, forGoals, against, shots, conceded int
		for n := 0; n < seeds; n++ {
			for side := 0; side < 2; side++ {
				var p [14]match.Player
				copy(p[7*side:], a[:])
				copy(p[7*(1-side):], b[:])
				for i := range p {
					p[i].ID = uint64(i + 1)
				}
				r := match.SimulateWithRuns([2]string{"A", "B"}, p, uint32(23+n), nil, match.ConflictPolicy{}, [2]match.SetPieces{})
				gf, ga := r.Score[side], r.Score[1-side]
				if gf > ga {
					wins++
				} else if gf == ga {
					draws++
				}
				forGoals += gf
				against += ga
				shots += r.Shots[side]
				conceded += r.Shots[1-side]
			}
		}
		t.Logf("%s W/D/L=%d/%d/%d goals=%d:%d shots=%d:%d", label, wins, draws, 2*seeds-wins-draws, forGoals, against, shots, conceded)
	}
	for _, pair := range [][2]cards.Quality{{cards.Orange, cards.Purple}, {cards.Veteran, cards.Orange}, {cards.Legend, cards.Veteran}, {cards.Supreme, cards.Red}} {
		a, b := medians[pair[0]], medians[pair[1]]
		label := strconv.Itoa(int(pair[0])) + " vs " + strconv.Itoa(int(pair[1]))
		if pair[0] == cards.Legend || pair[0] == cards.Supreme {
			play(label+" prior", build(a, true), build(b, true))
		}
		play(label+" current", build(a, false), build(b, false))
	}
	// Only replace one central midfielder, using verified player ID 204.
	a, b := medians[cards.Orange], medians[cards.Orange]
	a[4] = 1000446
	b[4] = 204
	if versions[a[4]].PlayerID != 204 || versions[b[4]].PlayerID != 204 {
		t.Fatal("identity mismatch")
	}
	play("Gerrard legend vs orange prior", build(a, true), build(b, true))
	play("Gerrard legend vs orange current", build(a, false), build(b, false))
}
