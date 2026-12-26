package game

import (
	"reflect"
	"testing"
)

func TestDrawPublish(t *testing.T) {
	db := database(t)
	s := New(db, false)
	c, err := s.DrawConfig("orange")
	check(t, err)
	if !c.Enabled || c.Revision != 1 || c.SinglePrice != 100 || c.TenPrice != 1000 {
		t.Fatal(c)
	}
	c.SinglePrice = 101
	errs := make(chan error, 2)
	start := make(chan struct{})
	for range 2 {
		go func() { <-start; _, err := s.PublishDraw("ops", c); errs <- err }()
	}
	close(start)
	a, b := <-errs, <-errs
	if a != nil {
		a, b = b, a
	}
	check(t, a)
	wantError(t, b, ErrConflict)
	check(t, Migrate(db))
	next, err := s.DrawConfig("orange")
	check(t, err)
	c.Revision++
	if !reflect.DeepEqual(next, c) {
		t.Fatal(next)
	}
	var audits []gameDrawAudit
	check(t, db.Find(&audits).Error)
	if len(audits) != 1 || audits[0].Operator != "ops" || audits[0].Before.SinglePrice != 100 || audits[0].After.SinglePrice != 101 || audits[0].At <= 0 {
		t.Fatal(audits)
	}
	check(t, db.Exec(`CREATE TRIGGER no_audit BEFORE INSERT ON game_draw_audits BEGIN SELECT RAISE(ABORT,'stop'); END`).Error)
	next.Enabled = false
	if _, err := s.PublishDraw("ops", next); err == nil {
		t.Fatal("audit failed open")
	}
	got, err := s.DrawConfig("orange")
	check(t, err)
	if !reflect.DeepEqual(got, c) {
		t.Fatal(got)
	}
}

func TestDrawMissingVersion(t *testing.T) {
	db := database(t)
	s := New(db, false)
	check(t, db.Exec("DELETE FROM game_draw_pools").Error)
	check(t, db.Model(&gameVersion{}).Where("id=?", drawCR).Updates(map[string]any{"code": "custom", "player_id": 999999}).Error)
	check(t, Migrate(db))
	var old gameVersion
	check(t, db.First(&old, drawCR).Error)
	if old.Code != "custom" || old.PlayerID != 999999 {
		t.Fatal(old)
	}
	c, err := s.DrawConfig("orange")
	check(t, err)
	if c.Enabled {
		t.Fatal(c)
	}
	c.Enabled = true
	_, err = s.PublishDraw("ops", c)
	wantError(t, err, ErrPoolUnavailable)
	v, err := s.DrawConfig("veteran")
	check(t, err)
	if !v.Enabled || v.SinglePrice != 200 || v.TenPrice != 2000 {
		t.Fatal(v)
	}
}

func TestDrawManualBandChange(t *testing.T) {
	db := database(t)
	s := New(db, false)
	c, err := s.DrawConfig("orange")
	check(t, err)
	id := c.VersionIDs[0]
	if id == 103 {
		id = c.VersionIDs[1]
	}
	check(t, db.Model(&gameVersionProfile{}).Where("version_id=?", id).Update("rating", 95).Error)
	check(t, Migrate(db))
	again, err := s.DrawConfig("orange")
	check(t, err)
	if c.CatalogSnapshot == again.CatalogSnapshot {
		t.Fatal("rating change did not invalidate preview")
	}
	c.CatalogSnapshot = again.CatalogSnapshot
	if !reflect.DeepEqual(c, again) {
		t.Fatal("changed on startup")
	}
	c.Bands[2].BP = 200
	c.Bands[3].BP = 100
	next, err := s.PublishDraw("ops", c)
	check(t, err)
	if next.Revision != 2 || next.Bands[3].BP != 100 {
		t.Fatal(next)
	}
}
