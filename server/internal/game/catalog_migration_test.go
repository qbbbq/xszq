package game

import (
	"reflect"
	"testing"
)

func TestCatalogMigrationKeepsEdits(t *testing.T) {
	db := database(t)
	s := New(db, true)
	owner := register(t, s, "catalog-migration")
	before := snapshot(t, s, owner)
	var count int64
	check(t, db.Model(&gameVersionProfile{}).Count(&count).Error)
	if count != int64(len(before.Versions)) {
		t.Fatalf("资料数量：%d", count)
	}
	check(t, db.Model(&gameVersion{}).Where("id = ?", 1).Update("name", "已编辑门将").Error)
	check(t, db.Model(&gameVersionProfile{}).Where("version_id = ?", 1).Updates(map[string]any{"rating": 120, "base_stats": "[199,65,132,101,135]", "skill_level": 9}).Error)
	for i := 0; i < 2; i++ {
		check(t, Migrate(db))
	}
	after := snapshot(t, New(db, true), owner)
	if after.Players[0].Rating != 120 || after.Players[0].BaseStats[0] != 199 || after.Players[0].SkillLevel == nil || *after.Players[0].SkillLevel != 9 {
		t.Fatal("快照未读取数据库资料", after.Players[0])
	}
	if !reflect.DeepEqual(before.Cards, after.Cards) || !reflect.DeepEqual(before.Equipment, after.Equipment) || before.Wallet != after.Wallet {
		t.Fatal("迁移修改了资产")
	}
	var version gameVersion
	check(t, db.First(&version, 1).Error)
	if version.Name != "已编辑门将" {
		t.Fatal("迁移覆盖姓名")
	}
	check(t, db.Delete(&gameVersionProfile{}, "version_id = ?", 1).Error)
	missing := snapshot(t, s, owner)
	if _, ok := missing.VersionProfiles[1]; ok || missing.Players[0].BaseStats != [5]int{} || missing.Players[0].SkillActive {
		t.Fatal("缺资料时回退了代码配置")
	}
	check(t, Migrate(db))
	if snapshot(t, s, owner).Players[0].Rating != 0 {
		t.Fatal("启动不应从静态数据补回已删除资料")
	}
}
