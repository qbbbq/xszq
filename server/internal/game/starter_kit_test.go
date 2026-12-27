package game

import (
	"reflect"
	"testing"
)

func TestStarterPacksUpgrade(t *testing.T) {
	db := database(t)
	check(t, db.Where("item IN ?", []int{OrangePackItem, VeteranPackItem}).Delete(&ItemPermission{}).Error)
	check(t, db.Model(&ItemPermission{}).Where("item = ?", FilmItem).Update("tradable", false).Error)
	check(t, db.Exec("ALTER TABLE game_starter_kits DROP COLUMN vouchers").Error)
	for range 2 {
		check(t, Migrate(db))
	}
	s := New(db, false)
	items, err := s.AdminItemPermissions()
	check(t, err)
	if len(items) != 11 || items[FilmItem-NormalItem].Tradable || items[9].Item != OrangePackItem || items[10].Item != VeteranPackItem {
		t.Fatal(items)
	}
	kit, err := s.StarterKit()
	check(t, err)
	if kit.Vouchers != 0 {
		t.Fatal("default vouchers changed")
	}
	kit.Vouchers = 500
	_, err = s.SaveStarterKit(kit)
	check(t, err)
	id := register(t, s, "voucher-ledger")
	var entries []gameWalletEntry
	check(t, db.Where("owner_id = ? AND source = ?", id, "starter_kit").Find(&entries).Error)
	if len(entries) != 1 || entries[0].Delta != 500 || entries[0].BalanceAfter != 500 {
		t.Fatal(entries)
	}
}
func TestStarterKitRegistration(t *testing.T) {
	db := database(t)
	s := New(db, true)
	live := New(db, false)
	empty := StarterKit{0, 1, []StarterItem{}, []StarterCard{}, []StarterGear{}}
	got, err := live.StarterKit()
	check(t, err)
	if !reflect.DeepEqual(got, empty) {
		t.Fatal(got)
	}
	old := register(t, s, "old")
	k, err := s.SaveStarterKit(StarterKit{0, 1, []StarterItem{{NormalItem, 9999}, {FilmItem, 17}},
		[]StarterCard{{201, 8, 2}, {201, 9, 1}}, []StarterGear{{"boots", 0, 1}, {"gloves", 9, 2}}})
	check(t, err)
	check(t, Migrate(db))
	got, err = live.StarterKit()
	check(t, err)
	if k.Revision != 2 || !reflect.DeepEqual(k, got) {
		t.Fatal(got, k)
	}
	id := register(t, live, "live")
	x := snapshot(t, live, id)
	if len(x.Players) != 7 || len(x.Cards) != 3 || len(x.Equipment) != 3 || x.Cards[2].Level != 9 || x.Equipment[2].Level != 9 || x.Items[0].Available != 9999 || x.Items[FilmItem-NormalItem].Available != 17 || x.Wallet.Films != 17 {
		t.Fatal("custom kit not reflected in snapshot")
	}
	var stocks []gameItem
	check(t, db.Where("owner_id = ?", id).Find(&stocks).Error)
	if len(stocks) != 1 || stocks[0].Item != NormalItem {
		t.Fatal(stocks)
	}
	check(t, s.RegisterWithLineup("custom-a", "test-password", "m", "c", true))
	empty.Revision = k.Revision
	_, err = s.SaveStarterKit(empty)
	check(t, err)
	for _, name := range []string{"custom-a", "empty-a"} {
		n := 3
		if name == "empty-a" {
			n = 0
			check(t, s.RegisterWithLineup(name, "test-password", "m", "c", true))
		}
		token, err := s.Login(name, "test-password")
		check(t, err)
		owner, err := s.Authenticate(token)
		check(t, err)
		a := snapshot(t, s, owner)
		if len(a.Players) != 11 || len(a.Cards) != n+1 || len(a.Equipment) != n+1 {
			t.Fatal(name, len(a.Cards), len(a.Equipment))
		}
		c, g := a.Cards[n], a.Equipment[0]
		if c.Level != 8 || c.VersionID != 201 || c.PlayerID == nil || *c.PlayerID != a.Players[0].ID || g.Kind != "boots" || g.PlayerID == nil || *g.PlayerID != a.Players[0].ID {
			t.Fatal(c, g)
		}
	}
	why := register(t, s, "whysss")
	_, err = s.Login("whysss", "test-password")
	check(t, err)
	y := snapshot(t, s, why)
	if len(y.Cards)+len(y.Equipment)+y.Wallet.Films != 0 || previewCount(t, db, why) != 0 || len(snapshot(t, s, old).Cards) != 13 {
		t.Fatal("empty kit, preview gate or existing account changed")
	}
}

func TestStarterKitLegacyFirstLogin(t *testing.T) {
	db := database(t)
	s := New(db, true)
	id := previewAccount(t, s, "whysss")
	before := snapshot(t, s, id)
	check(t, db.Exec("ALTER TABLE game_accounts DROP COLUMN starter_revision").Error)
	check(t, db.Migrator().DropTable(&gameStarterKit{}))
	check(t, Migrate(db))
	_, err := s.SaveStarterKit(StarterKit{0, 1, []StarterItem{}, []StarterCard{}, []StarterGear{}})
	check(t, err)
	_, err = s.Login("whysss", "test-password")
	check(t, err)
	assertPreviewCards(t, s, id, before)
}

func TestStarterKitCASAndDelete(t *testing.T) {
	db := database(t)
	s := New(db, true)
	k := StarterKit{0, 1, []StarterItem{}, []StarterCard{{1000001, 1, 1}}, []StarterGear{}}
	results := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := s.SaveStarterKit(k)
			results <- err
		}()
	}
	a, b := <-results, <-results
	if !(a == nil && b == ErrConflict || b == nil && a == ErrConflict) {
		t.Fatal(a, b)
	}
	wantError(t, s.DeleteCatalogPlayer(1000001), ErrProtected)
	_, err := s.SaveStarterKit(StarterKit{0, 2, []StarterItem{}, []StarterCard{}, []StarterGear{}})
	check(t, err)
	check(t, s.DeleteCatalogPlayer(1000001))
	k.Revision = 3
	_, err = s.SaveStarterKit(k)
	wantError(t, err, ErrInvalid)
	options, err := s.StarterKitOptions()
	check(t, err)
	for _, c := range options.Cards {
		if c.VersionID == 1000001 {
			t.Fatal(c)
		}
	}
	register(t, s, "after-delete")
}

func TestStarterKitBatchRollback(t *testing.T) {
	db := database(t)
	s := New(db, false)
	_, err := s.SaveStarterKit(StarterKit{0, 1, []StarterItem{{FilmItem, 7}, {StoneItem, 2}}, []StarterCard{{101, 1, 999}}, []StarterGear{{"medal", 0, 1}}})
	check(t, err)
	check(t, db.Exec(`CREATE TRIGGER no_gear BEFORE INSERT ON game_gears BEGIN SELECT RAISE(ABORT,'failure'); END`).Error)
	wantError(t, s.Register("retry", "pwd", "m", "c"), errInternal)
	for _, model := range []any{&gameAccount{}, &gamePlayer{}, &gameCard{}, &gameItem{}, &gameBenchSeat{}} {
		var count int64
		check(t, db.Model(model).Count(&count).Error)
		if count != 0 {
			t.Fatalf("partial grant: %T", model)
		}
	}
	check(t, db.Exec("DROP TRIGGER no_gear").Error)
	x := snapshot(t, s, register(t, s, "retry"))
	if len(x.Cards) != 999 || len(x.Equipment) != 1 || x.Wallet.Films != 7 {
		t.Fatal("incomplete batch")
	}
}
