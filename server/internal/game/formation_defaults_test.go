package game

import "testing"

func TestFormationDefaultRules(t *testing.T) {
	db := database(t)
	check(t, migrateFormations(db))
	bonuses := []FormationBonus{
		{"all", "organization", 5}, {"midfield", "attack", 10},
		{"midfield", "organization", 10}, {"front", "attack", 10},
		{"back", "defense", 10}, {"front", "physical", 10},
		{"midfield", "organization", 12}, {"front", "attack", 12},
	}
	counters := []FormationCounter{
		{6, "front", "attack", 10}, {5, "back", "defense", 10},
		{4, "midfield", "organization", 10}, {7, "back", "defense", 10},
		{8, "front", "attack", 10}, {3, "midfield", "organization", 10},
		{1, "midfield", "organization", 10}, {2, "back", "defense", 10},
	}
	for i := range bonuses {
		f, err := loadFormation(db, uint64(i+1))
		check(t, err)
		if len(f.Bonuses) != 1 || f.Bonuses[0] != bonuses[i] || len(f.Counters) != 1 || f.Counters[0] != counters[i] || len(f.ReferencedBy) != 1 {
			t.Fatalf("%s: %v %v %v", f.Name, f.Bonuses, f.Counters, f.ReferencedBy)
		}
	}
}

func TestFormationExistingFixedBatch(t *testing.T) {
	db := database(t)
	check(t, db.Exec("DELETE FROM game_formation_counters").Error)
	check(t, db.Exec("DELETE FROM game_formation_bonus").Error)
	check(t, db.Exec("DELETE FROM game_formation_sequences WHERE key LIKE 'preset:%'").Error)
	check(t, db.Create(&gameFormationBonus{1, "all", "attack", 31}).Error)
	check(t, db.Exec("CREATE TRIGGER reject_rule BEFORE INSERT ON game_formation_counters BEGIN SELECT RAISE(ABORT,'rollback'); END").Error)
	if migrateFormations(db) == nil {
		t.Fatal("未尝试升级旧预设")
	}
	var n int64
	check(t, db.Model(&gameFormationBonus{}).Count(&n).Error)
	if n != 1 {
		t.Fatal("升级未回滚", n)
	}
	check(t, db.Exec("DROP TRIGGER reject_rule").Error)
	check(t, migrateFormations(db))
	a, err := loadFormation(db, 1)
	check(t, err)
	b, err := loadFormation(db, 2)
	check(t, err)
	if len(a.Bonuses) != 1 || a.Bonuses[0].Percent != 31 || len(a.Counters) != 0 || len(b.Counters) != 1 || b.Counters[0].TargetFormationID != 5 {
		t.Fatal(a, b)
	}
}
