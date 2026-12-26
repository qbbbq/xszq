package game

import (
	"reflect"
	"testing"

	"football/internal/cards"
)

func TestDrawCatalog(t *testing.T) {
	db := database(t)
	// Recreate a pre-draw runtime with both older Ronaldo instances and no draw tables.
	check(t, db.Migrator().DropTable(&gameDrawPool{}, &gameDrawRound{}, &gameDrawCandidate{}, &gameDrawAward{}, &gameDrawReceipt{}, &gameDrawAudit{}))
	check(t, db.Delete(&gameVersionAttributes{}, "version_id=?", drawCR).Error)
	check(t, db.Delete(&gameVersionProfile{}, "version_id=?", drawCR).Error)
	check(t, db.Delete(&gameVersion{}, drawCR).Error)
	s := New(db, false)
	owner := register(t, s, "drawcatalog")
	for _, id := range []uint64{1000002, 1000004} {
		check(t, db.Create(&gameCard{OwnerID: owner, VersionID: id, Level: 7, Experience: 4567}).Error)
	}
	before := snapshot(t, s, owner)
	if len(before.Versions) != 933 {
		t.Fatal(len(before.Versions))
	}
	check(t, Migrate(db))
	check(t, Migrate(db))
	check(t, validateUnifiedBindings(db))
	x := snapshot(t, s, owner)
	if len(x.Versions) != 934 || x.Wallet != before.Wallet || !reflect.DeepEqual(x.Players, before.Players) {
		t.Fatal("runtime upgrade changed existing players or wallet")
	}
	p := x.VersionProfiles[2601001]
	audit, err := s.PlayerAudit()
	check(t, err)
	found := false
	for _, row := range audit {
		if row.ID == 2601001 {
			found = true
			if len(row.Issues) > 0 {
				t.Fatal(row.Issues)
			}
		}
	}
	if !found {
		t.Fatal("audit missing")
	}
	if p.Rating != 92 || p.GrowthFactor != 120 || p.PortraitDefault || p.PortraitFile != "h171_067.png" || p.BaseStats != [5]int{121, 49, 88, 93, 25} || p.BaseAttributes.Summary() != p.BaseStats || !reflect.DeepEqual(before.Cards, x.Cards) {
		t.Fatal(p)
	}
	var v gameVersion
	check(t, db.First(&v, 2601001).Error)
	if v.PlayerID != 1000002 || v.Quality != cards.Orange || v.Position != "FW" || x.VersionProfiles[1000002].Rating != 109 || x.VersionProfiles[1000004].Rating != 113 {
		t.Fatal(v)
	}
	q, err := questCatalog(db)
	check(t, err)
	if _, ok := q[v.ID]; ok {
		t.Fatal("quest")
	}
	fp, err := loadFriendlyPool(db)
	check(t, err)
	for _, c := range fp[cards.Orange] {
		if c.VersionID == v.ID {
			t.Fatal("friendly")
		}
	}
	var n int64
	check(t, botCatalog(db).Where("v.id=?", v.ID).Count(&n).Error)
	if n != 1 {
		t.Fatal("team detail cannot resolve the owned version")
	}
	bots, err := loadBotPool(db)
	check(t, err)
	for _, m := range bots.players {
		if m.ID == drawCR {
			t.Fatal("draw version leaked into bot selection")
		}
	}
	for _, row := range []struct {
		table string
		field string
		value any
	}{{"game_version_profiles", "portrait_default", true}, {"game_version_profiles", "portrait_file", "fake.png"}, {"game_versions", "tombstoned", true}, {"game_versions", "quality", 4}} {
		column := "version_id"
		if row.table == "game_versions" {
			column = "id"
		}
		tx := db.Begin()
		check(t, tx.Error)
		check(t, tx.Table(row.table).Where(column+"=?", 103).Update(row.field, row.value).Error)
		opts, err := drawOptions(tx, "orange", nil, false)
		check(t, err)
		check(t, tx.Rollback().Error)
		for _, o := range opts {
			if o.VersionID == 103 {
				t.Fatal(row)
			}
		}
	}
	check(t, db.Model(&gameVersion{}).Where("quality=3 AND id<>?", v.ID).Update("tombstoned", true).Error)
	wantError(t, awardCards(db, owner, cards.Orange, 0, 1, &Result{}), ErrPoolUnavailable)
	batch, err := s.AdminRefreshShop("ops", "refresh")
	check(t, err)
	check(t, db.Model(&ShopProduct{}).Where("batch_id=? AND version_id=?", batch.ID, drawCR).Count(&n).Error)
	if n != 0 {
		t.Fatal("draw version leaked into daily shop")
	}
}
