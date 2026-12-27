package game

import "testing"

func TestStarterOnlyUpgrade(t *testing.T) {
	db := database(t)
	check(t, db.Where("item IN ?", []int{OrangePackItem, VeteranPackItem}).Delete(&ItemPermission{}).Error)
	check(t, db.Exec("ALTER TABLE game_starter_kits DROP COLUMN vouchers").Error)
	check(t, db.Model(&ItemPermission{}).Where("item = ?", FilmItem).Update("tradable", false).Error)
	check(t, UpgradeStarterOnly(db))
	check(t, CheckItemSchema(db))
	kit, err := readStarterKit(db, false)
	check(t, err)
	if kit.Vouchers != 0 {
		t.Fatal("expected zero initial vouchers")
	}
	check(t, db.Model(&gameStarterKit{}).Where("id = 1").Update("vouchers", 37).Error)
	check(t, db.Model(&ItemPermission{}).Where("item = ?", VeteranPackItem).Update("tradable", false).Error)
	check(t, UpgradeStarterOnly(db))
	got, err := readStarterKit(db, false)
	check(t, err)
	perms, err := itemPermissions(db)
	check(t, err)
	if got.Vouchers != 37 || perms[FilmItem-NormalItem].Tradable || !perms[9].Tradable || perms[10].Tradable {
		t.Fatal("overwrote existing settings")
	}
}

func TestStarterOnlyRejectsPartialSchema(t *testing.T) {
	db := database(t)
	check(t, db.Where("item = ?", VeteranPackItem).Delete(&ItemPermission{}).Error)
	check(t, db.Exec("ALTER TABLE game_starter_kits DROP COLUMN vouchers").Error)
	if UpgradeStarterOnly(db) == nil || db.Migrator().HasColumn(&gameStarterKit{}, "Vouchers") {
		t.Fatal("partial schema must be rejected before DDL")
	}
}
