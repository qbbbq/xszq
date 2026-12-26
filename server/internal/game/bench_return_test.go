package game

import (
	"reflect"
	"slices"
	"testing"

	"gorm.io/gorm"
)

func TestBenchReturnRoundTrip(t *testing.T) {
	db := database(t)
	s := New(db, true)
	owner := register(t, s, "bench-return")
	players := []gamePlayer{{OwnerID: owner, VersionID: 105, Experience: 1234}, {OwnerID: owner, VersionID: 105, Experience: 8765}, {OwnerID: owner, VersionID: 105}}
	check(t, db.Create(&players).Error)
	p := players[1]
	worn := gameCard{OwnerID: owner, VersionID: p.VersionID, PlayerID: &p.ID, Level: 8, Locked: true, Experience: 500}
	check(t, db.Create(&worn).Error)
	gear := []gameGear{{OwnerID: owner, PlayerID: &p.ID, Kind: "boots", Level: 4}, {OwnerID: owner, PlayerID: &p.ID, Kind: "medal", Level: 6, Locked: true}}
	check(t, db.Create(&gear).Error)
	state, err := s.Lineup(owner)
	check(t, err)
	order := []uint64{players[2].ID, p.ID, players[0].ID}
	_, err = s.SaveLineup(owner, LineupInput{FormationID: state.FormationID, Slots: state.Slots[:], Bench: order, Fingerprint: state.Fingerprint})
	check(t, err)
	ret := func(id, rev uint64) (Result, error) {
		var r Result
		err := db.Transaction(func(tx *gorm.DB) error {
			return returnPlayer(tx, owner, Action{Kind: "return_player", PlayerID: id, Revision: rev}, &r)
		})
		return r, err
	}
	_, err = ret(p.ID, 0)
	wantError(t, err, ErrConflict)
	if _, err = ret(state.Slots[0], 1); err == nil {
		t.Fatal("returned starter")
	}
	r, err := ret(p.ID, 1)
	check(t, err)
	if _, err = ret(p.ID, 2); err == nil {
		t.Fatal("returned twice")
	}
	state, err = s.Lineup(owner)
	check(t, err)
	if state.Revision != 2 || !slices.Equal(state.Bench, []uint64{order[0], order[2]}) {
		t.Fatal(state.Revision, state.Bench)
	}
	var card gameCard
	check(t, db.First(&card, worn.ID).Error)
	if card.PlayerID != nil || !card.Locked || card.Level != worn.Level || card.Experience != worn.Experience {
		t.Fatal(card)
	}
	for _, g := range gear {
		var got gameGear
		check(t, db.First(&got, g.ID).Error)
		if got.PlayerID != nil || got.Level != g.Level || got.Locked != g.Locked {
			t.Fatal(got)
		}
	}
	other, err := ret(players[0].ID, 2)
	check(t, err)
	var second gameCard
	check(t, db.First(&second, other.CardID).Error)
	if second.Experience != players[0].Experience || second.Level != 1 || second.VersionID != p.VersionID {
		t.Fatal(second)
	}
	state, err = s.Lineup(owner)
	check(t, err)
	if !slices.Equal(state.Bench, []uint64{order[0]}) {
		t.Fatal("退回的球员不应出现在替补席", state.Bench)
	}
	used := apply(t, s, owner, "restore", Action{Kind: "use", CardID: r.CardID})
	after, err := s.Lineup(owner)
	check(t, err)
	if after.Slots != state.Slots || !slices.Equal(after.Bench, []uint64{order[0], used.PlayerID}) {
		t.Fatal("重新招募应追加到替补末尾", after.Bench)
	}
	var got gamePlayer
	check(t, db.First(&got, used.PlayerID).Error)
	if got.Experience != p.Experience || got.VersionID != p.VersionID || got.Starter {
		t.Fatal(got)
	}
}

func TestBenchReturnLegacyRollback(t *testing.T) {
	db := database(t)
	s := New(db, true)
	owner := register(t, s, "bench-rollback")
	p := gamePlayer{OwnerID: owner, VersionID: 105, Experience: 1000}
	check(t, db.Create(&p).Error)
	check(t, db.Create(&gameCard{OwnerID: owner, VersionID: p.VersionID, PlayerID: &p.ID, Level: 5}).Error)
	before := snapshot(t, s, owner)
	ret := func(tx *gorm.DB) error {
		return returnPlayer(tx, owner, Action{Kind: "return_player", PlayerID: p.ID}, &Result{})
	}
	check(t, db.Exec(`CREATE TRIGGER no_return BEFORE INSERT ON game_cards BEGIN SELECT RAISE(IGNORE); END`).Error)
	if db.Transaction(ret) == nil || !reflect.DeepEqual(before, snapshot(t, s, owner)) {
		t.Fatal("failed return was not rolled back")
	}
	check(t, db.Exec(`DROP TRIGGER no_return`).Error)
	check(t, db.Transaction(ret))
	state, err := s.Lineup(owner)
	check(t, err)
	if state.Revision != 1 || len(state.Bench) != 0 || state.Slots != before.Lineup.Slots {
		t.Fatal(state.Revision, state.Bench, state.Slots)
	}
}

func TestBenchLimitFinalLineup(t *testing.T) {
	db := database(t)
	s := New(db, true)
	owner := register(t, s, "bench-full")
	for range 10 {
		check(t, db.Create(&gamePlayer{OwnerID: owner, VersionID: 105}).Error)
	}
	c := gameCard{OwnerID: owner, VersionID: 105, Level: 1, Experience: 700}
	check(t, db.Create(&c).Error)
	state, err := s.Lineup(owner)
	check(t, err)
	before := snapshot(t, s, owner)
	_, err = s.Apply(owner, "full", Action{Kind: "use", CardID: c.ID})
	wantError(t, err, ErrBenchFull)
	if !reflect.DeepEqual(before, snapshot(t, s, owner)) {
		t.Fatal("满员招募失败不应消耗卡片或改变球队")
	}
	slots, bench := state.Slots, slices.Clone(state.Bench)
	slots[6], bench[0] = bench[0], slots[6]
	in := LineupInput{FormationID: state.FormationID, Slots: slots[:], Bench: bench, Fingerprint: state.Fingerprint}
	_, err = s.SaveLineup(owner, in)
	check(t, err)
	after := snapshot(t, s, owner)
	if after.Lineup.Slots != slots || !slices.Equal(after.Lineup.Bench, bench) || !reflect.DeepEqual(after.Cards, before.Cards) {
		t.Fatal("满员时已有球员一换一不应消耗球员卡")
	}
}
