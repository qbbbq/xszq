package game

import (
	"reflect"
	"testing"
)

func TestDrawSnapshotDrift(t *testing.T) {
	db := database(t)
	s := New(db, false)
	before, err := readDrawPool(db, "orange", false)
	check(t, err)
	for _, change := range []string{"rating", "name", "identity", "quality", "member"} {
		admin, err := s.DrawAdmin()
		check(t, err)
		c := admin.Configs[0]
		c.SinglePrice++
		var id uint64
		for _, o := range admin.Options["orange"] {
			if o.Rating < 85 {
				id = o.VersionID
				break
			}
		}
		if id == 0 {
			t.Fatal("missing ordinary member")
		}
		switch change {
		case "rating":
			check(t, db.Model(&gameVersionProfile{}).Where("version_id=?", id).Update("rating", 87).Error)
		case "name":
			check(t, db.Model(&gameVersion{}).Where("id=?", id).Update("name", "new identity").Error)
		case "identity":
			check(t, db.Model(&gameVersion{}).Where("id=?", id).Update("player_id", 999999).Error)
		case "quality":
			check(t, db.Model(&gameVersion{}).Where("id=?", id).Update("quality", 4).Error)
		case "member":
			// Even if the draft excludes the changed row, the preview covered the whole pool.
			c.VersionIDs = []uint64{103, drawCR}
			c.Bands = []DrawBand{{80, 99, 0}}
			c.Specials = []DrawSpecial{{103, 5000}, {drawCR, 5000}}
			check(t, db.Model(&gameVersion{}).Where("id=?", id).Update("tombstoned", true).Error)
		}
		_, err = s.PublishDraw("ops", c)
		if err != ErrConflict {
			t.Fatalf("%s: wanted conflict, got %v", change, err)
		}
	}
	after, err := readDrawPool(db, "orange", false)
	check(t, err)
	var count int64
	check(t, db.Model(&gameDrawAudit{}).Count(&count).Error)
	if !reflect.DeepEqual(before, after) || count != 0 {
		t.Fatal("stale preview changed pool or audit")
	}
	admin, err := s.DrawAdmin()
	check(t, err)
	c := admin.Configs[0]
	c.Enabled = false
	saved, err := s.PublishDraw("ops", c)
	check(t, err)
	stored, err := readDrawPool(db, "orange", false)
	check(t, err)
	if saved.CatalogSnapshot == "" || stored.Config.CatalogSnapshot != "" || stored.Config.Enabled || stored.Revision != before.Revision+1 {
		t.Fatal("switch-off must refresh the response without persisting the preview token")
	}
}
