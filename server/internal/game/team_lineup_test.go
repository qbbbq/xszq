package game

import (
	"reflect"
	"testing"

	"gorm.io/gorm"
)

func TestTeamAccountMigration(t *testing.T) {
	db := database(t)
	s := New(db, true)
	check(t, s.Register("teamowner", "example-password", "教练", "球队"))
	token, err := s.Login("teamowner", "example-password")
	check(t, err)
	id, err := s.Authenticate(token)
	check(t, err)
	if db.Migrator().HasColumn(&gameAccount{}, "is_bot") {
		check(t, db.Exec("ALTER TABLE game_accounts DROP COLUMN is_bot").Error)
	}
	check(t, Migrate(db))
	check(t, Migrate(db))
	var count int64
	check(t, db.Model(&gameAccount{}).Where("id = ? AND is_bot = ?", id, false).Count(&count).Error)
	if count != 1 {
		t.Fatal("旧玩家未保留")
	}
	check(t, db.Model(&gameAccount{}).Where("id = ?", id).Update("is_bot", true).Error)
	_, err = s.Login("teamowner", "example-password")
	wantError(t, err, ErrUnauthorized)
	_, err = s.Authenticate(token)
	wantError(t, err, ErrUnauthorized)
}

func TestTeamLineupSave(t *testing.T) {
	db := database(t)
	s := New(db, true)
	f, err := s.SaveFormation(0, formationPresets()[0])
	check(t, err)
	a := gameAccount{Username: "owner", Club: "球队"}
	check(t, db.Create(&a).Error)
	var ids [7]uint64
	var identities []uint64
	want := 0
	for i, slot := range f.Slots {
		var row struct {
			ID, PlayerID uint64
			Rating       int
		}
		q := db.Table("game_versions v").Select("v.id, v.player_id, p.rating").Joins("JOIN game_version_profiles p ON p.version_id=v.id").Where("p.positions LIKE ?", "%\""+slot.AllowedPositions[0]+"\"%")
		if i > 0 {
			q = q.Where("v.player_id NOT IN ?", identities)
		}
		check(t, q.Take(&row).Error)
		p := gamePlayer{OwnerID: a.ID, VersionID: row.ID}
		check(t, db.Create(&p).Error)
		ids[i] = p.ID
		identities = append(identities, row.PlayerID)
		want += row.Rating
	}
	line := gameLineup{OwnerID: a.ID, FormationID: f.ID, Slots: ids}
	save := func(value gameLineup) error {
		return db.Transaction(func(tx *gorm.DB) error {
			score, err := saveTeamLineup(tx, value)
			if err == nil && score != want {
				t.Errorf("综合分数 %d，预期 %d", score, want)
			}
			return err
		})
	}
	check(t, save(line))
	wantError(t, save(line), ErrConflict)
	line.Revision = 1
	wantError(t, s.DeleteFormation(f.ID), ErrConflict)
	bad := line
	bad.Slots[0], bad.Slots[6] = ids[6], ids[0]
	wantError(t, save(bad), ErrInvalid)
	bad = line
	bad.Slots[1] = ids[2]
	wantError(t, save(bad), ErrInvalid)
	var original gamePlayer
	check(t, db.First(&original, ids[1]).Error)
	other := gamePlayer{OwnerID: a.ID + 1, VersionID: original.VersionID}
	check(t, db.Create(&other).Error)
	bad.Slots[1] = other.ID
	wantError(t, save(bad), ErrInvalid)
	check(t, db.Model(&other).Update("owner_id", a.ID).Error)
	bad.Slots[2], bad.Slots[1] = other.ID, ids[1]
	wantError(t, save(bad), ErrInvalid)
	check(t, Migrate(db))
	var after gameLineup
	check(t, db.First(&after, "owner_id = ?", a.ID).Error)
	if !reflect.DeepEqual(after, line) {
		t.Fatal(after)
	}
	check(t, db.Transaction(func(tx *gorm.DB) error {
		return swapPlayers(tx, a.ID, Action{PlayerID: other.ID, StarterID: ids[1]})
	}))
	check(t, db.First(&after, "owner_id = ?", a.ID).Error)
	if after.Slots[1] != other.ID || after.Revision != 2 {
		t.Fatal(after)
	}
}
