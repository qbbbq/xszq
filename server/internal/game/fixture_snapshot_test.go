package game

import (
	"bytes"
	"encoding/json"
	"football/internal/match"
	"reflect"
	"testing"
)

func TestFormationFixtureSnapshot(t *testing.T) {
	db := database(t)
	var teams [2]fixtureTeam
	for i, id := range []uint64{5, 8} {
		f, err := loadFormation(db, id)
		check(t, err)
		teams[i] = fixtureTeam{OwnerID: id, Club: f.Name, Formation: f}
		for j, slot := range f.Slots {
			pid := uint64(1 + i*7 + j)
			teams[i].Starters[j] = fixtureStarter{VersionID: pid, Identity: pid, Rating: 90, Positions: slot.AllowedPositions}
			p := &teams[i].Starters[j].Player
			p.ID, p.Name, p.Stats = pid, slot.Zone, [5]int{100, 100, 100, 100, 100}
		}
	}
	a := &teams[0].Formation.Slots
	(*a)[0], (*a)[6] = (*a)[6], (*a)[0]
	raw, err := freezeFixture("friendly", 123, 42, teams)
	check(t, err)
	first, err := playFixture(raw)
	check(t, err)
	s := New(db, true)
	policy, err := s.SaveSkillConflicts(match.ConflictPolicy{BlockDirect: true, Immune: true})
	check(t, err)
	frozen, err := freezeCurrentFixture(db, "league", 123, 42, teams)
	check(t, err)
	_, err = s.SaveSkillConflicts(match.ConflictPolicy{Revision: policy.Revision})
	check(t, err)
	var stored fixtureSnapshot
	check(t, json.Unmarshal(frozen, &stored))
	if stored.Policy != policy {
		t.Fatal("冲突规则未冻结")
	}
	played, err := playFixture(frozen)
	check(t, err)
	public, err := json.Marshal(played)
	check(t, err)
	if bytes.Contains(public, []byte("block_direct")) || bytes.Contains(public, []byte("skill_conflicts")) {
		t.Fatal("战报包含后台策略")
	}
	if first.Players[0].Position != "GK" || first.Players[1].Stats[1] != 110 || first.Players[11].Stats[0] != 100 || first.Players[11].Position != "FW" || first.Events[0].Positions[11][1] != 100 {
		t.Fatal(first.Players, first.Events[0])
	}
	teams[0].Formation.Bonuses[0].Percent = 99
	teams[1].Starters[1].Player.Stats[1] = 999
	again, err := playFixture(raw)
	check(t, err)
	if !reflect.DeepEqual(first, again) || teams[0].Starters[1].Player.Stats[1] != 100 {
		t.Fatal("快照漂移或改写了原始属性")
	}
	teams[1].Starters[1].Identity = teams[1].Starters[0].Identity
	if _, err := freezeFixture("friendly", 123, 42, teams); err == nil {
		t.Fatal("同一球员不同版本重复上场")
	}
}
