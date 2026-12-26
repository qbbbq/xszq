package game

import (
	"reflect"
	"slices"
	"testing"
)

func TestLineupInventoryIsolation(t *testing.T) {
	s, owner, initial := demoAccount(t)
	before, err := s.Lineup(owner)
	check(t, err)
	if len(initial.Cards) == 0 || len(before.Players) != 7 || len(before.Bench) != 0 || initial.BenchCapacity.Used != 0 {
		t.Fatal("七名首发以外没有已入队球员")
	}
	cards := []gameCard{{OwnerID: owner, VersionID: 105, Level: 1}, {OwnerID: owner, VersionID: 105, Level: 1, Experience: 3200}}
	check(t, s.db.Create(&cards).Error)
	assertUnchanged := func() {
		t.Helper()
		after, err := s.Lineup(owner)
		check(t, err)
		if !reflect.DeepEqual(before, after) {
			t.Fatalf("未使用卡改变了阵容或指纹：%s → %s", before.Fingerprint, after.Fingerprint)
		}
	}
	assertUnchanged()
	apply(t, s, owner, "remove", Action{Kind: "dismantle", CardID: cards[0].ID, ExpectedLevel: 1})
	assertUnchanged()
	inventory := snapshot(t, s, owner).Cards
	slots := before.Slots
	slots[1], slots[2] = slots[2], slots[1]
	_, err = s.SaveLineup(owner, LineupInput{FormationID: before.FormationID, Revision: before.Revision, Fingerprint: before.Fingerprint, Slots: slots[:], Bench: before.Bench})
	check(t, err)
	after := snapshot(t, s, owner)
	if after.Lineup.Slots != slots || len(after.Players) != 7 || !reflect.DeepEqual(after.Cards, inventory) {
		t.Fatal("普通换位不得招募或改动库存")
	}
}

func TestLineupBagRecruit(t *testing.T) {
	s, owner, _ := demoAccount(t)
	other := register(t, s, "other-coach")
	cards := []gameCard{
		{OwnerID: owner, VersionID: 105, Level: 1, Experience: 500},
		{OwnerID: owner, VersionID: 105, Level: 1, Experience: 3200},
		{OwnerID: other, VersionID: 105, Level: 1},
		{OwnerID: owner, VersionID: 105, Level: 2},
		{OwnerID: owner, VersionID: 105, Level: 1, Locked: true},
	}
	check(t, s.db.Create(&cards).Error)
	state, err := s.Lineup(owner)
	check(t, err)
	before := snapshot(t, s, owner)
	for _, c := range cards[2:] {
		if _, err := s.Apply(owner, "invalid", Action{Kind: "use", CardID: c.ID}); err == nil || !reflect.DeepEqual(before, snapshot(t, s, owner)) {
			t.Fatalf("不可用的卡 #%d 不应招募或改动资产", c.ID)
		}
	}
	chosen := cards[1]
	a := Action{Kind: "use", CardID: chosen.ID}
	r := apply(t, s, owner, "recruit", a)
	if apply(t, s, owner, "recruit", a) != r {
		t.Fatal("重复确认未返回原球员")
	}
	if _, err := s.Apply(owner, "reuse", a); err == nil {
		t.Fatal("同一张卡不能再次使用")
	}
	updated, err := s.Lineup(owner)
	check(t, err)
	if updated.Slots != state.Slots || !slices.Equal(updated.Bench, []uint64{r.PlayerID}) || updated.Fingerprint == state.Fingerprint {
		t.Fatal("入队后应仅新增一个替补并更新阵容指纹")
	}
	_, err = s.SaveLineup(owner, LineupInput{FormationID: state.FormationID, Revision: state.Revision, Fingerprint: state.Fingerprint, Slots: state.Slots[:]})
	wantError(t, err, ErrConflict)
	after := snapshot(t, s, owner)
	want := slices.DeleteFunc(before.Cards, func(c gameCard) bool { return c.ID == chosen.ID })
	if !reflect.DeepEqual(after.Cards, want) || len(after.Players) != 8 || after.BenchCapacity.Used != 1 {
		t.Fatal("应仅消耗选中的同版卡，占用一个席位")
	}
	p := after.Players[7]
	if p.ID != r.PlayerID || p.Starter || p.VersionID != chosen.VersionID || p.Experience != chosen.Experience {
		t.Fatal("未按指定卡恢复替补", p)
	}
}
