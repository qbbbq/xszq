package game

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"football/internal/attributes"
	"football/internal/match"
)

func TestAlbumBondStats(t *testing.T) {
	base := attributes.Uniform([5]int{75, 70, 80, 90, 60})
	profiles := map[uint64]playerProfile{
		9: {Country: "AR", BaseStats: base.Summary(), BaseAttributes: base},
		8: {Country: "BR", BaseStats: base.Summary(), BaseAttributes: base},
	}
	id := uint64(23)
	x := Snapshot{
		Versions:  []gameVersion{{ID: 9, Position: "FW"}, {ID: 8, Position: "GK"}},
		Players:   []gamePlayer{{ID: id, VersionID: 9, Experience: 10000, Starter: true}, {ID: 24, VersionID: 8}},
		Equipment: []gameGear{{Kind: "boots", Level: 2, PlayerID: &id}},
		Cards:     []gameCard{{Level: 4, VersionID: 9, PlayerID: &id}},
	}
	x.populateStats(profiles)
	before := x.Players[0]
	plain, err := json.Marshal(x)
	check(t, err)
	if bytes.Contains(plain, []byte(`"bond_`)) {
		t.Fatal("empty bond fields changed the snapshot")
	}
	counts := map[uint64]int{103: 5, 1000616: 3, 1000150: 4}
	c := AlbumConfig{FixedCap: 8, PercentCap: 20, Bonds: []AlbumBond{
		{Key: "msn", Name: "MSN", Enabled: true, Members: []uint64{103, 1000616, 1000150}, Tiers: []AlbumTier{
			{Count: 1, Bonuses: []AlbumBonus{{Scope: "all", Stat: "body", Fixed: 2}}},
			{Count: 3, Bonuses: []AlbumBonus{{Scope: "all", Stat: "attack", Fixed: 5, Percent: 7}}},
			{Count: 5, Bonuses: []AlbumBonus{{Scope: "all", Stat: "defense", Fixed: 8}}},
		}},
		{Key: "extra", Name: "Extra", Enabled: true, Members: []uint64{103, 1000150}, Tiers: []AlbumTier{{Count: 1, Bonuses: []AlbumBonus{
			{Scope: "position", Target: "FW", Stat: "speed", Fixed: 6, Percent: 19},
			{Scope: "country", Target: "AR", Stat: "shooting", Percent: 3},
			{Scope: "version", Target: "9", Stat: "passing", Fixed: 2},
		}}}},
	}}
	x.album = resolveAlbumEffects(c, AlbumProgress{Counts: counts}, x.Players)
	for range 2 {
		x.populateStats(profiles)
		p := x.Players[0]
		want := attributes.Values{Speed: before.Attributes.Percent(20).Speed + 8, Shooting: before.Attributes.Percent(10).Shooting + 5,
			FreeKick: before.Attributes.Percent(7).FreeKick + 5, Passing: 2}
		if p.BondAttributes != want || p.Attributes != before.Attributes.Add(want) || p.Stats != p.Attributes.Summary() ||
			p.RoundingDelta != before.RoundingDelta || !slices.Equal(p.BondSources, []string{"MSN", "Extra"}) {
			t.Fatalf("unexpected merged attributes: %+v, sources %v", p.BondAttributes, p.BondSources)
		}
		for i, n := range p.Stats {
			if n-before.Stats[i] != p.BondBonus[i] {
				t.Fatal("summary does not reconcile", p.BondBonus)
			}
		}
		bench := x.Players[1]
		if bench.BondBonus != [5]int{10} || !slices.Equal(bench.BondSources, []string{"MSN"}) {
			t.Fatal("scope leaked to bench", bench.BondAttributes, bench.BondSources)
		}
	}
	c.FixedCap, c.PercentCap = 0, 0
	x.album = resolveAlbumEffects(c, AlbumProgress{Counts: counts}, x.Players)
	x.populateStats(profiles)
	if x.Players[0].BondAttributes.Speed != before.Attributes.Percent(26).Speed+11 {
		t.Fatal("zero should disable each cap")
	}
	x.album = albumEffects{}
	x.populateStats(profiles)
	again, err := json.Marshal(x)
	check(t, err)
	if !bytes.Equal(plain, again) {
		t.Fatal("stale bond data after recalculation")
	}
}

func TestAlbumBondSkills(t *testing.T) {
	genius := AlbumSkill{Kind: "genius", Name: "G", Target: 103, Chance: 2345, Percent: 23, Duration: 30, Cooldown: 50, Limit: 2}
	king := AlbumSkill{Kind: "king", Name: "K", Target: 104}
	duo := AlbumSkill{Kind: "duo", Name: "D", Target: 103, Partner: 104}
	b := AlbumBond{Key: "pair", Enabled: true, Members: []uint64{103, 104}, Tiers: []AlbumTier{
		{Count: 3, Skills: []AlbumSkill{genius}}, {Count: 5, Skills: []AlbumSkill{king}}, {Count: 10, Skills: []AlbumSkill{duo}},
	}}
	duplicate := b
	duplicate.Key = "duplicate"
	c := AlbumConfig{Bonds: []AlbumBond{b, duplicate}}
	p := AlbumProgress{Counts: map[uint64]int{103: 10, 104: 10}}
	players := []gamePlayer{{VersionID: 103, Starter: true}, {VersionID: 104, Starter: true}}
	if len(resolveAlbumEffects(c, p, players).skills) != 0 {
		t.Fatal("unequipped skills")
	}
	p.Equipped = []string{"pair", "duplicate"}
	if got := resolveAlbumEffects(c, p, players).skills; !reflect.DeepEqual(got, map[uint64][]AlbumSkill{103: {genius, duo}, 104: {king}}) {
		t.Fatal("cumulative skills or deduplication", got)
	}
	players[1].Starter = false
	if got := resolveAlbumEffects(c, p, players).skills; !reflect.DeepEqual(got, map[uint64][]AlbumSkill{103: {genius}}) {
		t.Fatal("bench partner should not enable duo or block a personal skill", got)
	}
	players[1].Starter = true
	p.Counts[104] = 4
	if got := resolveAlbumEffects(c, p, players).skills; !reflect.DeepEqual(got, map[uint64][]AlbumSkill{103: {genius}}) {
		t.Fatal("locked tier contributed skills", got)
	}
	c.Bonds[0].Enabled = false
	p.Equipped = []string{"pair"}
	if len(resolveAlbumEffects(c, p, players).skills) != 0 {
		t.Fatal("disabled skills")
	}
	personal := king
	personal.Target = 103
	third, fourth := b, b
	third.Key, fourth.Key = "third", "fourth"
	third.Tiers = []AlbumTier{{Count: 1, Skills: []AlbumSkill{personal}}}
	fourth.Tiers = []AlbumTier{{Count: 1, Skills: []AlbumSkill{{Kind: "genius", Target: 104}}}}
	c.Bonds = []AlbumBond{b, duplicate, third, fourth}
	p.Counts[104] = 10
	p.Equipped = []string{"pair", "duplicate", "third", "fourth"}
	if got := resolveAlbumEffects(c, p, players).skills; !reflect.DeepEqual(got, map[uint64][]AlbumSkill{103: {genius, duo, personal}, 104: {king}}) {
		t.Fatal("duo consumed a personal slot or fourth group contributed", got)
	}
}

func TestAlbumBondFixtures(t *testing.T) {
	db := database(t)
	check(t, db.AutoMigrate(&gameAlbumProgress{}, &gameAlbumConfig{}))
	s := New(db, true)
	other := register(t, s, "plain-club")
	owner := register(t, s, "bond-club")
	before := snapshot(t, s, owner)
	plain, err := s.Practice(owner)
	check(t, err)
	plainJSON, err := json.Marshal(plain.Players)
	check(t, err)
	if bytes.Contains(bytes.ToLower(plainJSON), []byte(`"bonds"`)) || bytes.Contains(plainJSON, []byte(`"version_id"`)) {
		t.Fatal("no-bond roster changed public match JSON")
	}
	front := before.Players[6]
	if front.ID == front.VersionID {
		t.Fatal("fixture needs distinct instance and catalog IDs")
	}
	king := AlbumSkill{Kind: "king", Name: "King", Target: 7, Chance: 9876, Percent: 18, Duration: 31, Cooldown: 251, Limit: 3}
	duo := AlbumSkill{Kind: "duo", Name: "Duo", Target: 7, Partner: 4, Chance: 9999, Percent: 7, Duration: 33, Cooldown: 101, Limit: 5}
	c := AlbumConfig{Revision: 1, Bonds: []AlbumBond{{Key: "pair", Name: "Pair", Enabled: true, Members: []uint64{7, 4},
		Tiers: []AlbumTier{{Count: 1, Bonuses: []AlbumBonus{{Scope: "all", Stat: "attack", Fixed: 11}}, Skills: []AlbumSkill{king, duo}}}}}}
	check(t, db.Save(&gameAlbumConfig{ID: 1, Revision: 1, Data: c}).Error)
	progress := gameAlbumProgress{OwnerID: owner, Data: AlbumProgress{Counts: map[uint64]int{7: 1, 4: 1}}}
	check(t, db.Save(&progress).Error)
	preview, err := s.PreviewContest(owner, "challenge", other)
	check(t, err)
	progress.Data.Equipped = []string{"pair"}
	check(t, db.Save(&progress).Error)
	x := snapshot(t, s, owner)
	want := front.Attributes.Add(attributes.Uniform([5]int{11}))
	if x.Players[6].Attributes != want || x.Players[6].SkillActive != front.SkillActive || x.Players[6].Skill != front.Skill ||
		x.Lineup.SlotAttributes[6].BaseAttributes != want || preview.Rules.Left.Slots[6].BaseAttributes != want ||
		preview.Rules.Right.Slots[6].BaseAttributes != front.Attributes {
		t.Fatal("bonuses not applied exactly once to the owning team")
	}
	var squad [14]match.Player
	check(t, practiceRoster(x, &squad))
	if squad[6].ID != front.ID || squad[6].VersionID != 7 || squad[3].VersionID != 4 || squad[6].Active != front.SkillActive ||
		!slices.Equal(squad[6].Bonds, []match.BondSkill{match.BondSkill(king), match.BondSkill(duo)}) || len(squad[13].Bonds) != 0 {
		t.Fatal("practice lost skill parameters, partner ID or native skill state")
	}
	practice, err := s.Practice(owner)
	check(t, err)
	if practice.Players[6].Attributes != x.Lineup.SlotAttributes[6].FinalAttributes || practice.Players[13].Stats[0] != 65 {
		t.Fatal("practice did not use the team snapshot or modified the academy")
	}
	visit, err := s.VisitTeam(other, owner)
	check(t, err)
	if visit.Players[6].Attributes != want {
		t.Fatal("visiting team panel disagrees with snapshot")
	}
	season := nationMatchSeason(t, db)
	nation, err := buildNation(db, season, 1)
	check(t, err)
	national, err := simulateNation(db, owner, nation, 17)
	check(t, err)
	if national.Players[6].Attributes != x.Lineup.SlotAttributes[6].FinalAttributes || national.Players[13].Attributes != nation.Squad[6].Attributes {
		t.Fatal("nation match omitted home bonuses or changed the fixed opponent")
	}
	teams, _, _, err := contestState(db, &gameContest{OwnerID: other, Opponent: owner, Kind: "challenge"}, false)
	check(t, err)
	league, err := freezeCurrentFixture(db, "league", 100, 42, teams)
	check(t, err)
	// Changing only private equipped skills must not invalidate the preview.
	report, err := s.StartContest(owner, preview.ID)
	check(t, err)
	var row gameContest
	check(t, db.First(&row, preview.ID).Error)
	friendly, err := s.PreviewContest(owner, "friendly", 0)
	check(t, err)
	played, err := s.StartContest(owner, friendly.ID)
	check(t, err)
	var training gameContest
	check(t, db.First(&training, friendly.ID).Error)
	var friendlySnapshot fixtureSnapshot
	check(t, json.Unmarshal(training.Snapshot, &friendlySnapshot))
	if !slices.Equal(friendlySnapshot.Teams[0].Bonds[7], []AlbumSkill{king, duo}) || len(friendlySnapshot.Teams[1].Bonds) != 0 ||
		played.Players[6].Attributes != friendly.Rules.Left.Slots[6].FinalAttributes {
		t.Fatal("friendly kickoff did not isolate skills and freeze adjusted attributes")
	}
	check(t, db.Delete(&progress).Error)
	for side, raw := range [][]byte{row.Snapshot, league} {
		var frozen fixtureSnapshot
		check(t, json.Unmarshal(raw, &frozen))
		if !reflect.DeepEqual(frozen.Teams[side].Bonds, map[uint64][]AlbumSkill{7: {king, duo}}) || len(frozen.Teams[1-side].Bonds) != 0 {
			t.Fatal("wrong owner or version in frozen skills", frozen.Teams[side].Bonds)
		}
		again, err := playFixture(raw)
		check(t, err)
		if again.Players[7*side+6].Attributes != preview.Rules.Left.Slots[6].FinalAttributes || side == 0 && !reflect.DeepEqual(again, report) {
			t.Fatal("frozen fixture drifted", side)
		}
	}
	replay, err := s.ContestReplay(other, row.ID)
	check(t, err)
	if !reflect.DeepEqual(replay, report) {
		t.Fatal("stored report drifted")
	}
	for _, r := range []*match.Report{&practice, &national, &report, &replay, &played} {
		for _, player := range r.Players {
			if player.VersionID != 0 || player.Bonds != nil {
				t.Fatal("private match input in public report")
			}
		}
	}
	public, err := json.Marshal([]any{x, visit, preview, practice, national, report, replay, played})
	check(t, err)
	if bytes.Contains(bytes.ToLower(public), []byte(`"bonds"`)) || bytes.Contains(public, []byte(`"chance":9876`)) || !bytes.Contains(public, []byte(`"bond_sources":["Pair"]`)) {
		t.Fatal("private rule exposed or public source missing")
	}
}
