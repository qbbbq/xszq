package game

import (
	"slices"
	"testing"

	"football/internal/match"
	"gorm.io/gorm"
)

func TestJapanInstall(t *testing.T) {
	db := emptyUnifiedDB(t)
	check(t, migrateUnifiedCatalog(db))
	check(t, migrateTeams(db))
	// An older custom version of the same player must keep its identity and data.
	old := gameVersion{ID: japanStart, PlayerID: 99882, Name: "远藤航", Code: "old", Position: "MF", Quality: 1}
	check(t, db.Create(&old).Error)
	check(t, db.Create(&gameVersionProfile{VersionID: old.ID, Country: "日本", Positions: []string{"CM"}, Rating: 66}).Error)
	var ids []uint64
	for pass := 0; pass < 2; pass++ {
		check(t, db.Transaction(func(tx *gorm.DB) error {
			formation, got, err := installJapan(tx)
			if err != nil {
				return err
			}
			if formation != "2-3-1B" || len(got) != 7 || pass == 1 && !slices.Equal(ids, got) {
				t.Fatalf("%s %v", formation, got)
			}
			ids = got
			return nil
		}))
		check(t, validateUnifiedBindings(db))
		var count int64
		check(t, db.Model(&gameVersion{}).Count(&count).Error)
		if count != 934 {
			t.Fatal(count)
		}
		if pass == 0 {
			check(t, db.Model(&gameVersionProfile{}).Where("version_id = ?", ids[0]).Update("rating", 101).Error)
		}
	}
	check(t, Migrate(db))
	s := New(db, true)
	for i, name := range []string{"铃木彩艳", "富安健洋", "板仓滉", "三笘薰", "远藤航", "久保建英", "上田绮世"} {
		p, err := s.CatalogPlayer(ids[i])
		check(t, err)
		if p.Name != name || p.Country != "日本" || len(p.Positions) == 0 || p.Positions[0] != []string{"GK", "CB", "CB", "WM", "CM", "WM", "CF"}[i] ||
			p.Quality != []int{2, 3, 2, 3, 3, 3, 2}[i] || !p.PortraitDefault || p.PortraitFile != "face_default.png" || p.BaseAttributes == nil ||
			p.SkillStatus != "implemented" || p.Deletable || i == 0 && p.Rating != 101 || i == 4 && p.PlayerID != old.PlayerID {
			t.Fatal(p)
		}
	}
	p, err := s.CatalogPlayer(old.ID)
	check(t, err)
	if p.Rating != 66 || p.Code != "old" {
		t.Fatal(p)
	}
	owner := register(t, s, "japan-recruit")
	card := gameCard{OwnerID: owner, VersionID: ids[4], Level: 1}
	check(t, db.Create(&card).Error)
	if apply(t, s, owner, "japan-use", Action{Kind: "use", CardID: card.ID}).PlayerID == 0 {
		t.Fatal("recruit")
	}
}

func TestJapanLiveSkills(t *testing.T) {
	db := database(t)
	_, ids, err := installJapan(db)
	check(t, err)
	s := New(db, true)
	rows, err := s.Skills()
	check(t, err)
	squad := drillPlayers()
	for i, name := range []string{"蓝色守护", "全能壁垒", "钢铁防线", "三笘区域", "中场铁闸", "蓝武士之星", "禁区猎手"} {
		j := slices.IndexFunc(rows, func(r SkillRow) bool { return r.ID == ids[i] })
		if j < 0 || !rows[j].Enabled || rows[j].Skill != name || rows[j].MinCooldown != 300 {
			t.Fatal(name)
		}
		c := rows[j].Edit.Config
		if c.Cooldown != []int{600, 900, 600, 300, 900, 900, 600}[i] {
			t.Fatal(name, c)
		}
		squad[i].Active, squad[i].Skill, squad[i].SkillRule = true, name, c.rule(ids[i])
		if i == 4 {
			edit := rows[j].Edit
			edit.Config.Transfer.Percent = 23
			check(t, s.SaveSkill(ids[i], edit))
		}
	}
	_, _, err = installJapan(db)
	check(t, err)
	stored, err := s.Skills()
	check(t, err)
	if !slices.ContainsFunc(stored, func(row SkillRow) bool {
		return row.ID == ids[4] && row.Custom && row.Edit.Config.Transfer.ToStat == 1 && row.Edit.Config.Transfer.Percent == 23
	}) {
		t.Fatal("lost transfer override")
	}
	if r := squad[0].SkillRule; r.DirectSave != 20 || r.Bonus != 50 {
		t.Fatal(r)
	}
	if r := squad[3].SkillRule; r.Protection == nil || r.Protection.Down != 10 || r.Protection.Injury != 10 || r.Protection.Seconds != 0 {
		t.Fatal(r)
	}
	if r := squad[5].SkillRule; !r.Play.Safe || !r.Play.Unstoppable {
		t.Fatal(r)
	}
	if r := squad[6].SkillRule; r.OnTargetBonus != 20 || r.GoalBonus != 15 {
		t.Fatal(r)
	}
	var cast [7]bool
	seen := map[[3]int]bool{}
	var gain, loss, confuse, short bool
	for seed := uint32(1); seed <= 12; seed++ {
		r := match.Simulate([2]string{"Japan", "Test"}, squad, seed)
		first := -1
		for _, e := range r.Events {
			if e.Actor < 7 && e.Skill != "" {
				cast[e.Actor] = true
				if e.Actor == 5 {
					if first >= 0 && e.Second-first < 2700 {
						short = true
					}
					first = e.Second
				}
			}
		}
		for _, m := range r.Marks {
			if m.Actor == 2 {
				cast[2] = true
			}
		}
		for _, v := range r.Statuses {
			if v.Kind == "stat" {
				seen[[3]int{v.Source, v.Stat, v.Percent}] = true
			}
			if v.Source == 3 && v.Kind == "confuse_lock" && v.End-v.Start == 5 {
				confuse = true
			}
		}
		for _, v := range r.Transfers {
			if v.Source == 4 {
				gain = gain || v.Stat == 1 && v.Points[4] == 16
				loss = loss || v.Stat == 0 && slices.Contains(v.Points[:], -16)
				if v.Stat == 0 && v.Points[4] > 0 {
					t.Fatal("attack credited instead of defense")
				}
			}
		}
		if !slices.Contains(cast[:], false) && gain && loss && confuse && short {
			break
		}
	}
	if slices.Contains(cast[:], false) || !gain || !loss || !confuse || !short {
		t.Fatalf("casts %v gain %v loss %v confusion %v cooldown %v", cast, gain, loss, confuse, short)
	}
	for _, key := range [][3]int{{1, 1, 45}, {1, 1, 10}, {1, 3, 25}, {2, 1, 25}, {2, 0, -15}, {3, 0, 40}, {3, 2, 30}, {4, 1, 40}, {4, 2, -10}, {5, 0, 10}, {5, 2, 15}} {
		if !seen[key] {
			t.Fatal(key, seen)
		}
	}
}
