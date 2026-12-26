package game

import (
	"fmt"
	"strings"
	"testing"
)

func TestBotProfiles(t *testing.T) {
	db := database(t)
	s := New(db, false)
	var accounts []gameAccount
	var ids []uint64
	for i := range 101 {
		accounts = append(accounts, gameAccount{Username: fmt.Sprintf("user%d", i), IsBot: i < 100, Manager: "原经理", Club: "原球队", AvatarSeed: 17, Coins: 88})
		if i < 100 {
			ids = append(ids, uint64(100-i))
		}
	}
	check(t, db.Create(&accounts).Error)
	for _, bad := range [][]uint64{nil, {0}, {1, 1}, {1, 101}, {1, 102}, append(ids, 101)} {
		if _, err := s.PreviewBotProfiles(bad); err == nil {
			t.Fatal(bad)
		}
	}
	items, err := s.PreviewBotProfiles(ids)
	check(t, err)
	if len(items) != 100 {
		t.Fatal(len(items))
	}
	managers, clubs := map[string]bool{}, map[string]bool{}
	for i, item := range items {
		b, a := item.Before, item.After
		if b.ID != ids[i] || a.ID != b.ID || a.Manager == b.Manager || a.Club == b.Club || a.AvatarSeed == b.AvatarSeed || managers[a.Manager] || clubs[a.Club] {
			t.Fatal(item)
		}
		managers[a.Manager], clubs[a.Club] = true, true
	}
	unchanged := func() {
		var got []gameAccount
		check(t, db.Order("id").Find(&got).Error)
		for i, a := range got {
			if a != accounts[i] {
				t.Fatal(a)
			}
		}
	}
	unchanged()
	x, y := items[0], items[1]
	for _, bad := range []BotProfileChange{x, {y.Before, x.After}, {y.Before, BotProfile{ID: y.Before.ID, Manager: " ", Club: "队", AvatarSeed: 1}}} {
		wantError(t, s.UpdateBotProfiles([]BotProfileChange{x, bad}), ErrInvalid)
	}
	for _, edit := range []func(*BotProfile){
		func(p *BotProfile) { p.Manager = strings.Repeat("球", 65) }, func(p *BotProfile) { p.Club = "\n" },
		func(p *BotProfile) { p.AvatarSeed = 0 }, func(p *BotProfile) { p.AvatarSeed = 2147483648 },
	} {
		bad := y
		edit(&bad.After)
		wantError(t, s.UpdateBotProfiles([]BotProfileChange{x, bad}), ErrInvalid)
	}
	human := y
	human.Before.ID, human.After.ID = 101, 101
	if s.UpdateBotProfiles([]BotProfileChange{x, human}) == nil {
		t.Fatal("human updated")
	}
	stale := y
	stale.Before.Manager = "过期"
	wantError(t, s.UpdateBotProfiles([]BotProfileChange{x, stale}), ErrConflict)
	unchanged()
	check(t, s.UpdateBotProfiles(items))
	wantError(t, s.UpdateBotProfiles(items), ErrConflict)
	for _, item := range items {
		p := item.After
		a := &accounts[p.ID-1]
		a.Manager, a.Club, a.AvatarSeed = p.Manager, p.Club, int32(p.AvatarSeed)
	}
	unchanged()
}
