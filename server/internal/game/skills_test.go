package game

import (
	"encoding/json"
	"errors"
	"football/internal/attributes"
	"football/internal/match"
	"strings"
	"testing"
)

func TestSkillInjuryRoll(t *testing.T) {
	s := New(database(t), true)
	edit := skillRowFor(t, s, 105).Edit
	edit.Config.Contact.Injury, edit.Config.Contact.Loss = 2500, 10
	legacy := edit.Config.description()
	data, err := json.Marshal(edit.Config.Contact)
	check(t, err)
	if strings.Contains(string(data), "injury_roll_seconds") || strings.Contains(legacy, "翻滚") {
		t.Fatal(string(data), legacy)
	}
	edit.Config.Contact.InjuryRollSeconds = 1
	check(t, s.SaveSkill(105, edit))
	var x Snapshot
	check(t, x.loadPlayerStats(s.db, []uint64{105}))
	if live := x.live[105].Live; live == nil || *live != edit.Config.Contact {
		t.Fatal(live)
	}
	want := strings.Replace(legacy, "至终场）", "至终场，翻滚 1 秒，期间无法跑动）", 1)
	if got := x.VersionProfiles[105].LiveDescription; got != want || got == legacy {
		t.Fatal(got)
	}
	edit.Config.Contact.Injury = 0
	if strings.Contains(edit.Config.description(), "翻滚") {
		t.Fatal("zero injury rate cannot trigger a roll")
	}
}

func TestLiveConflictBindings(t *testing.T) {
	counts := [3]int{}
	for id, c := range catalogRules() {
		m := c.rule(id).Special
		if m.Flying > 0 {
			counts[0]++
		}
		if m.Domain > 0 {
			counts[1]++
		}
		if m.Rewind > 0 {
			counts[2]++
		}
		if skillSources()[id].Skill == "天外飞仙" && (m.Domain != 120 || m.Flying != 0) {
			t.Fatal(id, m)
		}
	}
	if counts != [3]int{11, 7, 3} {
		t.Fatal(counts)
	}
}

func TestReboundBindings(t *testing.T) {
	s := New(database(t), true)
	rows, err := s.Skills()
	check(t, err)
	want := map[uint64]int{1000249: 1400, 1000512: 1800}
	for _, row := range rows {
		r := row.Edit.Config.Rebound
		if chance, ok := want[row.ID]; ok {
			if !row.Enabled || r.Chance != chance || r.Cooldown != 3000 || !r.Miss || !r.Save || r.Block {
				t.Fatal(row)
			}
			delete(want, row.ID)
		} else if r != (match.ReboundRule{}) {
			t.Fatal(row.ID)
		}
	}
	if len(want) > 0 {
		t.Fatal(want)
	}
}

func TestPlaySettings(t *testing.T) {
	s := New(database(t), true)
	rows, err := s.Skills()
	check(t, err)
	for _, row := range rows {
		if row.ID != 1000231 {
			continue
		}
		edit := row.Edit
		edit.Config.Play = match.PlayRule{Safe: true, Unstoppable: true, Order: "lane", Count: 2, Control: "freeze", Seconds: 120, Radius: 600}
		check(t, s.SaveSkill(row.ID, edit))
		rows, err = s.Skills()
		check(t, err)
		for _, saved := range rows {
			if saved.ID == row.ID && saved.Edit.Config.rule(row.ID).Play != edit.Config.Play {
				t.Fatal("传球配置丢失")
			}
		}
		edit.Config.Play.Count = 7
		if edit.Config.valid() {
			t.Fatal("外场超过六人")
		}
		edit.Config.Play = match.PlayRule{Mode: "offball", Radius: 150}
		edit.Config.Trigger = "mark"
		edit.Config.Direct = 100
		if edit.Config.valid() {
			t.Fatal("无球抢断")
		}
		edit.Config.Direct = 0
		edit.Config.Effects = match.EffectSet{{Scope: "opponent", Kind: "freeze", Seconds: 180}}
		if !edit.Config.valid() {
			t.Fatal("无球盯人")
		}
		edit.Config.Play.Radius = -1
		if edit.Config.valid() {
			t.Fatal("负数距离")
		}
		return
	}
	t.Fatal("缺少版本")
}

func TestSkillDribbleOptionsValidateMapAndReload(t *testing.T) {
	s := New(database(t), true)
	rows, err := s.Skills()
	check(t, err)
	for _, row := range rows {
		if row.ID != 1000610 {
			continue
		}
		edit := row.Edit
		edit.Config.Control = &match.DribbleControl{Timing: "before", Kind: "confuse", Target: "area", Chance: 80, Radius: 180, Count: 3, Seconds: 5, Stat: 5, Loss: 20}
		edit.Config.Protection = &match.DribbleProtection{Injury: 30, Down: 20, Exit: 10, Seconds: 0}
		if !edit.Config.validFor(row.ID) {
			t.Fatal("有效突破配置被拒绝")
		}
		check(t, s.SaveSkill(row.ID, edit))
		rows, err = s.Skills()
		check(t, err)
		found := false
		for _, saved := range rows {
			if saved.ID == row.ID {
				found = true
				if got := saved.Edit.Config.rule(row.ID); got.Control == nil || got.Protection == nil || *got.Control != *edit.Config.Control || *got.Protection != *edit.Config.Protection {
					t.Fatal("突破配置映射失败")
				}
				text := saved.Edit.Config.description()
				for _, part := range []string{"发动时", "80%", "1.8 米", "困惑 5 秒", "全属性降低 20%", "仅本次对抗", "30、20、10 个百分点"} {
					if !strings.Contains(text, part) {
						t.Fatal(text)
					}
				}
			}
		}
		if !found {
			t.Fatal("突破配置保存重载失败")
		}
		edit.Config.Trigger = "save"
		if !errors.Is(s.SaveSkill(row.ID, edit), ErrInvalid) {
			t.Fatal("扑救不能保留突破配置")
		}
		edit.Config.Trigger = "dribble"
		edit.Config.Control.Target = "bad"
		if edit.Config.validFor(row.ID) {
			t.Fatal("无效突破目标被接受")
		}
		return
	}
	t.Fatal("缺少突破版本")
}

func TestSkillDribbleBounds(t *testing.T) {
	c := SkillConfig{Trigger: "dribble", Cooldown: 3000, Contact: match.LiveSkill{Target: "opponent", Count: 1, Duration: 1}}
	v := &match.DribbleControl{Timing: "after", Kind: "freeze", Target: "area", Count: 7, Radius: 1200, Seconds: 5400, Stat: 5, Loss: 100}
	c.Control = v
	if !c.valid() {
		t.Fatal(v)
	}
	for field, bounds := range map[*int][2]int{
		&v.Chance: {0, 100}, &v.Radius: {1, 1200}, &v.Count: {1, 7},
		&v.Seconds: {1, 5400}, &v.Stat: {0, 5}, &v.Loss: {0, 100},
	} {
		original := *field
		for _, n := range []int{bounds[0] - 1, bounds[1] + 1} {
			*field = n
			if c.valid() {
				t.Fatalf("越界控制配置: %+v", v)
			}
		}
		*field = original
	}
	v.Target = "opponent"
	for _, pair := range [][2]int{{0, 1}, {1, 1}, {0, 2}} {
		v.Radius, v.Count = pair[0], pair[1]
		if c.valid() != (pair == [2]int{0, 1}) {
			t.Fatal(v)
		}
	}
	p := &match.DribbleProtection{Seconds: 5400}
	c.Control, c.Protection = nil, p
	if !c.valid() {
		t.Fatal(p)
	}
	for field, limit := range map[*int]int{&p.Injury: 100, &p.Down: 100, &p.Exit: 100, &p.Seconds: 5400} {
		for _, n := range []int{-1, 0, limit, limit + 1} {
			*field = n
			if c.valid() != (n >= 0 && n <= limit) {
				t.Fatal(p)
			}
		}
		*field = 0
	}
}

func TestSkillDirectSaveOption(t *testing.T) {
	c := SkillConfig{Trigger: "save", Cooldown: 3000, DirectSave: 35, Contact: match.LiveSkill{Chance: 10000, Target: "keeper", Count: 1, Duration: 180}}
	c.Save = 10
	if !c.valid() || c.rule(1).DirectSave != 35 || c.rule(1).Bonus != 20 || !strings.Contains(c.description(), "直接扑救 35%") {
		t.Fatal("直接扑救配置未生效")
	}
	c.Save = 0
	for _, n := range []int{-1, 0, 100, 101} {
		c.DirectSave = n
		if c.valid() != (n >= 0 && n <= 100) {
			t.Fatal(n)
		}
	}
	c.DirectSave = 35
	c.Trigger = "shot"
	if c.valid() {
		t.Fatal("非扑救动作接受直接扑救")
	}
}

func TestTransferCatalog(t *testing.T) {
	rows, err := New(database(t), true).Skills()
	check(t, err)
	count := 0
	for _, row := range rows {
		r := row.Edit.Config.Transfer
		if r.Seconds == 0 {
			continue
		}
		count++
		t.Log(row.ID, row.Skill, r.Percent, r.Seconds)
		if !row.Enabled || r.Ratio != 100 || r.Resist || !r.Stack {
			t.Fatal(row)
		}
		if row.Skill == "潘帕斯雄鹰plus" && row.Edit.Config.rule(row.ID).Special.Flying != 16 {
			t.Fatal("缺少直接进球")
		}
	}
	if count != 14 {
		t.Fatal(count)
	}
}

func TestLiveCoverage(t *testing.T) {
	s := New(database(t), true)
	rows, err := s.Skills()
	check(t, err)
	enabled := 0
	for _, r := range rows {
		if r.Enabled {
			enabled++
			if !r.Edit.Config.valid() {
				t.Fatal(r.ID)
			}
		}
	}
	for _, r := range rows {
		if (r.ID == 201 || r.ID == 207 || r.ID == drawCR) && !r.Enabled {
			t.Fatal("未绑定", r.ID)
		}
	}
	t.Log("实战", enabled, "仅资料", len(rows)-enabled)
	if enabled != 385 {
		t.Fatal("检查图鉴绑定变更")
	}
}

func TestLiveBalance(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	rows, err := New(database(t), true).Skills()
	check(t, err)
	skills := map[uint64]SkillRow{}
	for _, row := range rows {
		skills[row.ID] = row
	}
	ids := []uint64{105, 1000319, 1000138, 1000369, 1000888}
	defenders := []uint64{301, 1000344, 1000203, 1000485}
	for _, live := range []bool{false, true} {
		stats := map[string]int{}
		scores := map[[2]int]int{}
		for n := 0; n < 10000; n++ {
			squad := drillPlayers()
			// Keep the original 20,000-game legacy-engine baseline. The new
			// attributes engine has its own balance suite in internal/match.
			for i := range squad {
				squad[i].Attributes = attributes.Values{}
			}
			for _, side := range []int{0, 1} {
				for i, id := range map[int]uint64{1: defenders[(n+side)%4], 2: defenders[(n+side+2)%4], 4: 1000610, 6: ids[(n+side)%5]} {
					p := &squad[side*7+i]
					row := skills[id]
					p.Skill = row.Skill
					p.Resistance = 300
					if live {
						p.SkillRule = row.Edit.Config.rule(id)
					} else {
						p.SkillRule = versionSkillRule(id, p.Position)
					}
					p.Active = p.SkillRule.ID != ""
				}
			}
			r := match.Simulate([2]string{"红", "蓝"}, squad, uint32(n))
			scores[r.Score]++
			stats["进球"] += r.Score[0] + r.Score[1]
			var casts [14]int
			var out [14]bool
			for _, e := range r.Events {
				if e.Skill != "" {
					casts[e.Actor]++
					stats[e.Skill]++
					if live && casts[e.Actor] > 2 {
						t.Fatal(n, e.Actor)
					}
				}
				if e.Kind == "shot" && out[e.Target] {
					stats["空门射门"]++
				}
				for _, a := range r.Incidents {
					if a.Second == e.Second && a.Kind != "yellow" {
						out[a.Player] = true
					}
				}
			}
			keeperExit := false
			for _, e := range r.Incidents {
				stats[e.Kind]++
				if e.Kind == "exit" && e.Player%7 == 0 {
					stats["门将伤退"]++
					keeperExit = true
				}
			}
			if keeperExit {
				stats["发生门将伤退的场次"]++
			}
			injuries := map[[3]int]bool{}
			for _, s := range r.Statuses {
				if s.Kind == "down" {
					stats[s.Kind]++
				}
				if s.Kind == "injury" {
					injuries[[3]int{s.Source, s.Target, s.Start}] = true
				}
			}
			stats["injury"] += len(injuries)
		}
		t.Log(live, stats, "0:0", scores[[2]int{}], "1:0", scores[[2]int{1, 0}], "1:1", scores[[2]int{1, 1}])
	}
}

func TestLiveSettings(t *testing.T) {
	db := database(t)
	s := New(db, true)
	owner := register(t, s, "live-rules")
	rows, err := s.Skills()
	check(t, err)
	var edit SkillEdit
	active := 0
	for _, row := range rows {
		if row.Enabled {
			active++
		}
		if row.ID == 105 {
			edit = row.Edit
		}
	}
	if active < 10 || len(rows) != 594 || edit.Config.Cooldown != 3000 {
		t.Fatal(active, len(rows), edit)
	}
	for _, row := range rows {
		if row.ID == 201 {
			v := sourceTestVersion(t, 201)
			p, err := s.catalogRecord(db, v)
			check(t, err)
			if p.SkillStatus != "implemented" {
				t.Fatal("后台球员页与实战状态不一致")
			}
		}
	}
	edit.Config.Cooldown = 2699
	if !errors.Is(s.SaveSkill(105, edit), ErrInvalid) {
		t.Fatal("短冷却")
	}
	edit.Config.Cooldown = 3300
	check(t, s.SaveSkill(105, edit))
	if !errors.Is(s.SaveSkill(105, edit), ErrConflict) {
		t.Fatal("过期写入")
	}
	x := snapshot(t, s, owner)
	if x.live[105].Cooldown != 3300 || x.live[301].DirectChance != 80 || x.live[1000319].Live.Exit != 1500 {
		t.Fatal("实战配置未生效")
	}
	edit.Reset = true
	edit.Revision++
	check(t, s.SaveSkill(105, edit))
	if snapshot(t, s, owner).live[105].Cooldown != 3000 {
		t.Fatal("恢复默认失败")
	}
}

func TestSkillCustomizations(t *testing.T) {
	db := database(t)
	s := New(db, true)
	owner := register(t, s, "skill-custom")
	rows, err := s.Skills()
	check(t, err)
	var saveRow, shotRow SkillRow
	for _, row := range rows {
		if !row.Enabled {
			continue
		}
		if saveRow.ID == 0 && row.Edit.Config.Trigger == "save" {
			saveRow = row
		}
		if row.ID == 105 {
			shotRow = row
		}
	}
	if saveRow.ID == 0 || shotRow.ID != 105 {
		t.Fatal("缺少可编辑技能", saveRow.ID, shotRow.ID)
	}
	originalName := saveRow.Skill
	edit := saveRow.Edit
	edit.Skill = "  改后扑救  "
	edit.Config.Save = -15
	check(t, s.SaveSkill(saveRow.ID, edit))
	tooLong := edit
	tooLong.Skill = strings.Repeat("技", 65)
	tooLong.Revision++
	if !errors.Is(s.SaveSkill(saveRow.ID, tooLong), ErrInvalid) {
		t.Fatal("技能名称过长应拒绝")
	}
	// A skill without a default transfer can add one and an all-attribute effect.
	add := shotRow.Edit
	add.Skill = "改后加冕"
	add.Config.Effects = append(add.Config.Effects, match.Effect{Scope: "allies", Kind: "stat", Stat: 5, Percent: 10, Seconds: 300})
	add.Config.Transfer = match.TransferRule{Stat: 5, Percent: 5, Seconds: 300, From: "team", To: "team", FromKeeper: true, ToKeeper: true, Ratio: 100, Stack: true}
	check(t, s.SaveSkill(shotRow.ID, add))
	if bad := add; true {
		bad.Config.Transfer.From = "invalid"
		if bad.Config.validFor(shotRow.ID) {
			t.Fatal("非法掠夺来源应拒绝")
		}
	}
	x := snapshot(t, s, owner)
	profile := x.VersionProfiles[saveRow.ID]
	if profile.Skill != "改后扑救" || !strings.Contains(profile.LiveDescription, "扑救成功率 -15 个百分点") {
		t.Fatal(profile.Skill, profile.LiveDescription)
	}
	shotProfile := x.VersionProfiles[105]
	if shotProfile.Skill != "改后加冕" || !strings.Contains(shotProfile.LiveDescription, "本队全属性+10%") || !strings.Contains(shotProfile.LiveDescription, "掠夺对方全队全属性 5%") {
		t.Fatal(shotProfile.Skill, shotProfile.LiveDescription)
	}
	if x.live[105].Transfer.Stat != 5 || x.live[105].Bonus != 0 {
		t.Fatal(x.live[105])
	}
	effects := *x.live[105].Effects
	if len(effects) != len(shotRow.Edit.Config.Effects)+1 || effects[len(effects)-1].Stat != 5 {
		t.Fatal(effects)
	}
	// Reset removes both the renamed skill and config override.
	edit.Revision++
	edit.Reset = true
	edit.Skill = "改后扑救"
	check(t, s.SaveSkill(saveRow.ID, edit))
	rows, err = s.Skills()
	check(t, err)
	for _, row := range rows {
		if row.ID == saveRow.ID {
			if row.Custom || row.Skill != originalName || row.Edit.Skill != originalName || row.Edit.Config.Save != saveRow.Edit.Config.Save {
				t.Fatal("恢复默认未还原技能名称与配置", row.Skill, row.Edit.Skill, row.Custom)
			}
			return
		}
	}
	t.Fatal("缺少恢复后的技能行")
}

func TestLiveCatalog(t *testing.T) {
	db := database(t)
	profiles, err := loadCatalogProfiles(db)
	check(t, err)
	var vs []gameVersion
	check(t, activeCatalogVersions(db).Scan(&vs).Error)
	count := 0
	for _, v := range vs {
		p := profiles[v.ID]
		if p.Skill != "" {
			count++
		}
		switch p.Skill {
		case "虫洞", "强力盾", "回旋腿", "乌克兰核弹头", "阳光普照", "巴蒂GOAL", "杀手", "一剑封喉", "蓝白加冕", "红黑之魂":
			if _, ok := defaultSkill(v, p); !ok {
				t.Fatal(v.ID, p.Skill)
			}
			v.PlayerID++
			if _, ok := defaultSkill(v, p); ok {
				t.Fatal("错误身份不应取得技能", v.ID)
			}
		}
	}
	t.Log("有技能版本", count)
	if profiles[105].Skill == "" {
		t.Fatal("缺少图鉴")
	}
}
