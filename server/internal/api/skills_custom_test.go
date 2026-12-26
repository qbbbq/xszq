package api

import (
	"encoding/json"
	"football/internal/game"
	"football/internal/match"
	"strings"
	"testing"
)

func TestAdminSkillsCustom(t *testing.T) {
	c, _ := adminFixture(t)
	token := adminLogin(t, c.router)
	adminCall(t, c.router, "POST", "/admin/api/players", token, adminPlayerJSON, 201)
	const path = "/admin/api/skills/9001"
	read := func() game.SkillRow {
		var rows []game.SkillRow
		if err := json.Unmarshal(adminCall(t, c.router, "GET", "/admin/api/skills", token, "", 200), &rows); err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			if row.ID == 9001 {
				return row
			}
		}
		t.Fatal("missing custom version")
		return game.SkillRow{}
	}
	edit := read().Edit
	edit.Skill, edit.SkillDescription, edit.SkillLevel = "新技能", "新说明", 3
	edit.Config.Effects = match.EffectSet{{Scope: "self", Kind: "attribute", Stat: 14, Percent: 15, Seconds: 180}}
	data, _ := json.Marshal(edit)
	body := string(data)
	for _, tc := range []struct{ from, to, hint string }{
		{`"skill_level":3`, `"skill_level":0`, "同版本卡门槛"},
		{`"skill":"新技能"`, `"skill":" "`, "技能名称"},
		{`"injury":0`, `"injury":100`, "受伤降幅"},
		{`"injury":0`, `"injury":0,"injury_roll_seconds":-1`, "受伤翻滚时长须为 0～5400 秒"},
		{`"injury":0`, `"injury":0,"injury_roll_seconds":5401`, "受伤翻滚时长须为 0～5400 秒"},
		{`"injury":0`, `"injury":0,"injury_roll_seconds":1.5`, "受伤翻滚时长（秒）：请输入有效整数"},
		{`"injury":0`, `"injury":0,"injury_roll_seconds":null`, "受伤翻滚时长（秒）：未填写"},
		{`"injury":0`, `"injury":0,"injury_roll_seconds":"3"`, "受伤翻滚时长（秒）：必须填写整数"},
		{`"seconds":180`, `"seconds":0`, "效果 1：持续秒数"},
		{`"seconds":180`, `"seconds":null`, "持续秒数：未填写"},
		{`"cooldown":3000`, `"cooldown":600`, "45 分钟"},
	} {
		bad := strings.Replace(body, tc.from, tc.to, 1)
		if response := adminCall(t, c.router, "PUT", path, token, bad, 400); !strings.Contains(string(response), tc.hint) {
			t.Fatalf("want %s, got %s", tc.hint, response)
		}
	}
	badEdit := edit
	badEdit.Config.Effects = append(match.EffectSet{}, edit.Config.Effects[0], edit.Config.Effects[0])
	badEdit.Config.Effects[1].Scope = "allies"
	badBody, _ := json.Marshal(badEdit)
	if response := adminCall(t, c.router, "PUT", path, token, string(badBody), 400); !strings.Contains(string(response), "重叠") {
		t.Fatal(string(response))
	}
	badEdit = edit
	badEdit.Config.Contact.Chance = 0
	badBody, _ = json.Marshal(badEdit)
	if response := adminCall(t, c.router, "POST", path+"/trial", token, string(badBody), 400); !strings.Contains(string(response), "发动概率") {
		t.Fatal(string(response))
	}
	for _, bad := range []string{`"stat":15`, `"stat":-1`, `"stat":1.5`, `"stat":0,"stat":1`} {
		adminCall(t, c.router, "PUT", path, token, strings.Replace(body, `"stat":14`, bad, 1), 400)
	}
	adminCall(t, c.router, "PUT", path, token, strings.Replace(body, `"skill_level":3`, `"skill_level":0`, 1), 400)
	adminCall(t, c.router, "PUT", path, token, strings.Replace(body, edit.Binding, "stale", 1), 409)
	adminCall(t, c.router, "POST", path+"/trial", token, body, 200)
	adminCall(t, c.router, "PUT", path, token, body, 200)
	adminCall(t, c.router, "POST", path+"/trial", token, body, 409)
	if row := read(); row.Enabled || !row.Custom || row.Edit.SkillLevel != 3 || row.Edit.SkillDescription != edit.SkillDescription {
		t.Fatal(row)
	}
	edit.Revision++
	edit.Enabled = true
	edit.Config.Contact.Injury, edit.Config.Contact.Loss, edit.Config.Contact.InjuryRollSeconds = 2500, 10, 5400
	data, _ = json.Marshal(edit)
	adminCall(t, c.router, "POST", path+"/trial", token, string(data), 200)
	adminCall(t, c.router, "PUT", path, token, string(data), 200)
	if row := read(); !row.Enabled || row.Skill != edit.Skill || row.Edit.Config.Effects[0] != edit.Config.Effects[0] || row.Edit.Config.Contact != edit.Config.Contact {
		t.Fatal(row)
	}
	edit.Revision++
	data, _ = json.Marshal(edit)
	adminCall(t, c.router, "PUT", path, token, strings.Replace(string(data), `"injury_roll_seconds":5400`, `"injury_roll_seconds":0`, 1), 200)
	if got := read().Edit.Config.Contact; got.InjuryRollSeconds != 0 || got.Injury != 2500 {
		t.Fatal(got)
	}
}
