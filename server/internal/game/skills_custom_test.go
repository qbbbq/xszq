package game

import (
	"encoding/json"
	"football/internal/match"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func skillRowFor(t *testing.T, s *Service, id uint64) SkillRow {
	t.Helper()
	rows, err := s.Skills()
	check(t, err)
	for _, row := range rows {
		if row.ID == id {
			return row
		}
	}
	t.Fatalf("missing skill for version %d", id)
	return SkillRow{}
}

func TestCustomSkillDraft(t *testing.T) {
	s := New(database(t), true)
	p, err := s.CreateCatalogPlayer(catalogInput())
	check(t, err)
	row := skillRowFor(t, s, p.ID)
	if row.Enabled || row.Custom || !row.Edit.Config.valid() || row.Edit.Config.Effects == nil {
		t.Error("expected editable, inactive template", row)
	}
	edit := row.Edit
	edit.Config = SkillConfig{Trigger: "shot", Cooldown: 3000, Aim: 10, Contact: match.LiveSkill{Chance: 10000, Count: 1, Target: "keeper", Duration: 180}, Effects: match.EffectSet{}}
	trial, err := s.SkillTrial(p.ID, edit)
	if err != nil || trial["games"] != 100 || trial["casts"] == 0 || skillRowFor(t, s, p.ID).Custom {
		t.Error("trial must run without persisting", trial, err)
	}
	check(t, s.SaveSkill(p.ID, edit))
	saved := skillRowFor(t, s, p.ID)
	if saved.Enabled || !saved.Custom || saved.Edit.Config.Aim != 10 {
		t.Fatal("saving draft should not activate", saved)
	}
	wantError(t, s.SaveSkill(p.ID, edit), ErrConflict)
	_, err = s.SkillTrial(p.ID, edit)
	wantError(t, err, ErrConflict)
}

func TestSkillFrozenImpact(t *testing.T) {
	s := New(database(t), true)
	for _, tc := range []struct {
		id   uint64
		name string
		want int
	}{{105, "改名重炮", 100}, {1000236, "普通射门", 130}} {
		row := skillRowFor(t, s, tc.id)
		if !row.Builtin {
			t.Fatal("expected built-in", tc.id)
		}
		row.Edit.Skill = tc.name
		check(t, s.SaveSkill(tc.id, row.Edit))
		var x Snapshot
		check(t, x.loadPlayerStats(s.db, []uint64{tc.id}))
		data, err := json.Marshal(x.live[tc.id])
		check(t, err)
		var frozen struct {
			Impact int `json:"shot_impact"`
		}
		check(t, json.Unmarshal(data, &frozen))
		if frozen.Impact != tc.want {
			t.Errorf("%d: frozen impact %d, want %d", tc.id, frozen.Impact, tc.want)
		}
		if tc.id == 105 {
			var player match.Player
			check(t, s.bindDrill(&player, tc.id))
			if player.SkillRule.ShotImpact != 100 {
				t.Error("renamed crown drill still uses legacy name detection")
			}
		}
	}
}

func TestCustomSkillOverlap(t *testing.T) {
	s := New(database(t), true)
	p, err := s.CreateCatalogPlayer(catalogInput())
	check(t, err)
	row := skillRowFor(t, s, p.ID)
	edit := row.Edit
	edit.Config.Trigger = "pass"
	team := match.Effect{Scope: "allies", Kind: "attribute", Stat: 7, Percent: 20, Seconds: 120}
	self := match.Effect{Scope: "self", Kind: "attribute", Stat: 7, Percent: 10, Seconds: 60}
	for _, effects := range []match.EffectSet{{team, self}, {self, team}} {
		edit.Config.Effects = effects
		for _, enabled := range []bool{false, true} {
			edit.Enabled = enabled
			if err := row.validateEdit(&edit); err == nil {
				t.Errorf("overlap accepted: %v enabled=%v", effects, enabled)
			}
		}
	}
	team.Kind, team.Stat, self.Kind, self.Stat = "stat", 5, "stat", 2
	edit.Config.Effects = match.EffectSet{self, team}
	wantError(t, row.validateEdit(&edit), ErrInvalid)
	self.Scope = "enemies"
	edit.Config.Effects = match.EffectSet{self, team}
	check(t, row.validateEdit(&edit))
	team.ExcludeKeeper, self.Scope = true, "self"
	edit.Config.Trigger, edit.Config.Effects = "save", match.EffectSet{self, team}
	check(t, row.validateEdit(&edit))
}

func TestCustomSkillIneffective(t *testing.T) {
	s := New(database(t), true)
	p, err := s.CreateCatalogPlayer(catalogInput())
	check(t, err)
	for _, chance := range []int{0, 10000} {
		edit := skillRowFor(t, s, p.ID).Edit
		edit.Config.Trigger, edit.Config.Contact.Chance = "save", chance
		edit.Config.Effects = match.EffectSet{{Scope: "self", Kind: "attribute", Stat: 14, Percent: 10, Seconds: 60, ExcludeKeeper: chance != 0}}
		check(t, s.SaveSkill(p.ID, edit))
		edit = skillRowFor(t, s, p.ID).Edit
		_, err := s.SkillTrial(p.ID, edit)
		wantError(t, err, ErrInvalid)
		edit.Enabled = true
		wantError(t, s.SaveSkill(p.ID, edit), ErrInvalid)
	}
	edit := skillRowFor(t, s, p.ID).Edit
	edit.Enabled, edit.Config.Trigger = true, "shot"
	edit.Config.Effects[0].Scope = "opponent"
	wantError(t, s.SaveSkill(p.ID, edit), ErrInvalid)
	edit.Config.Aim = 5
	check(t, s.SaveSkill(p.ID, edit))
}

func TestCustomSkillReplacement(t *testing.T) {
	s := New(database(t), true)
	p, err := s.CreateCatalogPlayer(catalogInput())
	check(t, err)
	edit := skillRowFor(t, s, p.ID).Edit
	p.Skill = "替换技能"
	_, err = s.UpdateCatalogPlayer(p.ID, p.PlayerFields)
	check(t, err)
	wantError(t, s.SaveSkill(p.ID, edit), ErrConflict)
	_, err = s.SkillTrial(p.ID, edit)
	wantError(t, err, ErrConflict)
	edit.Reset = true
	wantError(t, s.SaveSkill(p.ID, edit), ErrConflict)
	p.Skill = edit.Skill
	_, err = s.UpdateCatalogPlayer(p.ID, p.PlayerFields)
	check(t, err)
	wantError(t, s.SaveSkill(p.ID, edit), ErrConflict)
	edit = skillRowFor(t, s, p.ID).Edit
	p.Skill, p.SkillLevel = "", nil
	_, err = s.UpdateCatalogPlayer(p.ID, p.PlayerFields)
	check(t, err)
	wantError(t, s.SaveSkill(p.ID, edit), ErrConflict)
	_, err = s.SkillTrial(p.ID, edit)
	wantError(t, err, ErrConflict)
}

func TestCustomSkillDescribedVersion(t *testing.T) {
	s := New(database(t), true)
	rows, err := s.Skills()
	check(t, err)
	for _, row := range rows {
		if row.Enabled || row.Locked {
			continue
		}
		edit := row.Edit
		edit.Enabled = true
		wantError(t, s.SaveSkill(row.ID, edit), ErrInvalid)
		edit.Config.Effects = match.EffectSet{{Scope: "self", Kind: "attribute", Stat: 0, Percent: 12, Seconds: 120}}
		check(t, s.SaveSkill(row.ID, edit))
		var x Snapshot
		check(t, x.loadPlayerStats(s.db, []uint64{row.ID}))
		rule := x.live[row.ID]
		if rule.ID == "" || rule.Bonus != 0 || rule.Rebound != (match.ReboundRule{}) || rule.Special != (match.Special{}) || rule.ShortCooldown {
			t.Fatal("descriptive source acquired builtin bonuses", row.ID, rule)
		}
		return
	}
	t.Fatal("no editable descriptive versions")
}

func TestCustomSkillMatchAndHistory(t *testing.T) {
	db := database(t)
	s := New(db, true)
	owner := register(t, s, "custom-skill-owner")
	player := snapshot(t, s, owner).Players[4]
	id := player.VersionID
	p, err := s.CatalogPlayer(id)
	check(t, err)
	p.Skill, p.SkillDescription, p.SkillLevel = "新传球", "原资料", intLevel(7)
	_, err = s.UpdateCatalogPlayer(id, p.PlayerFields)
	check(t, err)
	card := gameCard{OwnerID: owner, PlayerID: &player.ID, VersionID: id, Level: 3}
	check(t, db.Create(&card).Error)
	edit := skillRowFor(t, s, id).Edit
	edit.Skill, edit.SkillDescription, edit.SkillLevel = "  传球加强  ", "调整后的说明", 4
	edit.Config.Trigger = "pass"
	edit.Config.Effects = match.EffectSet{
		{Scope: "allies", Kind: "attribute", Stat: 7, Percent: 22, Seconds: 240},
		{Scope: "enemies", Kind: "attribute", Stat: 5, Percent: -14, Seconds: 120, ExcludeKeeper: true},
		{Scope: "self", Kind: "stat", Stat: 2, Percent: 5, Seconds: 60},
	}
	check(t, s.SaveSkill(id, edit))
	x := snapshot(t, s, owner)
	if got := x.Players[4]; got.SkillActive || got.SkillRule.ID != "" || got.SkillStatus != "described" || got.Skill != "传球加强" || *got.SkillLevel != 4 {
		t.Fatal("draft", got)
	}
	edit = skillRowFor(t, s, id).Edit
	edit.Enabled = true
	check(t, s.SaveSkill(id, edit))
	p, err = s.CatalogPlayer(id)
	check(t, err)
	if p.SkillStatus != "implemented" || p.Skill != edit.Skill || *p.SkillLevel != 4 || p.SkillDescription != edit.SkillDescription {
		t.Fatal(p)
	}
	p.Rating++
	_, err = s.UpdateCatalogPlayer(id, p.PlayerFields)
	check(t, err)
	x = snapshot(t, s, owner)
	if x.Players[4].SkillActive || x.Players[4].SkillRule.Bonus != 0 || x.Players[4].SkillDescription != edit.SkillDescription || !strings.Contains(x.VersionProfiles[id].LiveDescription, "传球+22%") {
		t.Fatal("threshold or metadata", x.Players[4])
	}
	check(t, db.Model(&card).Update("card_level", 4).Error)
	if got := snapshot(t, s, owner).Players[4]; !got.SkillActive || got.SkillRule.Live == nil || got.SkillRule.Special != (match.Special{}) {
		t.Fatal("activation", got)
	}
	home, _, err := competitionTeam(db, owner)
	check(t, err)
	away, _, err := competitionTeam(db, 0)
	check(t, err)
	frozen, err := freezeCurrentFixture(db, "friendly", 123, 42, [2]fixtureTeam{home, away})
	check(t, err)
	report, err := playFixture(frozen)
	check(t, err)
	if !slices.ContainsFunc(report.Events, func(e match.Event) bool { return e.Skill == edit.Skill && e.Kind == "pass_start" }) ||
		!slices.ContainsFunc(report.Statuses, func(a match.Status) bool { return a.Kind == "attribute" && a.Stat == 5 && a.Percent == -14 }) {
		t.Fatal("custom rule did not execute in a frozen fixture")
	}
	edit = skillRowFor(t, s, id).Edit
	edit.Enabled = false
	check(t, s.SaveSkill(id, edit))
	practice, err := s.Practice(owner)
	check(t, err)
	if got := practice.Players[4]; got.Active || got.SkillRule.ID != "" || got.Skill != edit.Skill {
		t.Fatal("disabled rule in new match", got)
	}
	edit = skillRowFor(t, s, id).Edit
	if len(edit.Config.Effects) != 3 {
		t.Fatal("disable lost configuration")
	}
	edit.Reset = true
	check(t, s.SaveSkill(id, edit))
	if got := snapshot(t, s, owner).Players[4]; got.SkillActive || got.Skill != "新传球" || got.SkillDescription != "原资料" || *got.SkillLevel != 7 {
		t.Fatal("reset", got)
	}
	again, err := playFixture(frozen)
	check(t, err)
	if !reflect.DeepEqual(report, again) {
		t.Fatal("skill edits changed history")
	}
}

func TestCustomSkillBindingAndLegacy(t *testing.T) {
	s := New(database(t), true)
	input := catalogInput()
	input.Skill, input.SkillLevel = "蓝白加冕", intLevel(9)
	p, err := s.CreateCatalogPlayer(input)
	check(t, err)
	edit := skillRowFor(t, s, p.ID).Edit
	edit.Enabled, edit.Config.Aim = true, 5
	check(t, s.SaveSkill(p.ID, edit))
	var x Snapshot
	check(t, x.loadPlayerStats(s.db, []uint64{p.ID}))
	if rule := x.live[p.ID]; rule.ID == "" || rule.ID == "blue_white_crown" || rule.Bonus != 0 || rule.Special != (match.Special{}) || x.VersionProfiles[p.ID].PreviewKey != "" {
		t.Fatal("name granted a dedicated rule", rule)
	}
	edit = skillRowFor(t, s, p.ID).Edit
	check(t, s.db.Model(&gameVersionProfile{}).Where("version_id = ?", p.ID).Update("skill", "另一技能").Error)
	if row := skillRowFor(t, s, p.ID); row.Enabled || row.Custom || row.Skill != "另一技能" {
		t.Fatal("stale override", row)
	}
	wantError(t, s.SaveSkill(p.ID, edit), ErrConflict)
	_, err = s.SkillTrial(p.ID, edit)
	wantError(t, err, ErrConflict)
	old := skillRowFor(t, s, 105).Edit.Config
	old.Cooldown = 3300
	data, err := json.Marshal(old)
	check(t, err)
	check(t, s.db.Create(&gameSkillOverride{VersionID: 105, Revision: 2, Data: data}).Error)
	row := skillRowFor(t, s, 105)
	if !row.Enabled || !row.Builtin || row.Edit.Config.Cooldown != 3300 {
		t.Fatal("old override lost", row)
	}
	row.Edit.Skill = "改名后"
	check(t, s.SaveSkill(105, row.Edit))
	original, err := s.CatalogPlayer(105)
	check(t, err)
	original.Rating++
	_, err = s.UpdateCatalogPlayer(105, original.PlayerFields)
	check(t, err)
	if got := skillRowFor(t, s, 105); !got.Builtin || got.Skill != row.Edit.Skill || got.Edit.Config.Cooldown != 3300 {
		t.Fatal("catalog echo severed permanent binding", got)
	}
}
