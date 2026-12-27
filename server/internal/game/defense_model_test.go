package game

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func TestFrozenDefenseModel(t *testing.T) {
	db := database(t)
	svc := New(db, true)
	var teams [2]fixtureTeam
	for i, name := range []string{"left", "right"} {
		team, _, err := competitionTeam(db, register(t, svc, name))
		check(t, err)
		teams[i] = team
	}
	raw, err := freezeCurrentFixture(db, "league", 123, 42, teams)
	check(t, err)
	current, err := playFixture(raw)
	check(t, err)
	var fields map[string]json.RawMessage
	check(t, json.Unmarshal(raw, &fields))
	if string(fields["defense_model"]) != "3" || current.Motion == nil || current.Motion.Version != 1 || len(current.Motion.Segments) == 0 || len(current.Motion.Attempts) == 0 {
		t.Fatal("正式新赛缺少防守记录")
	}
	public, err := json.Marshal(current)
	check(t, err)
	for _, key := range []string{"defense_model", "skill_conflicts", "resistance", "version_id", "bonds"} {
		if bytes.Contains(public, []byte(`"`+key+`":`)) {
			t.Fatal("公开战报泄露", key)
		}
	}
	delete(fields, "rule_version")
	bad, err := json.Marshal(fields)
	check(t, err)
	_, err = playFixture(bad)
	wantError(t, err, ErrInvalid)
	fields["rule_version"] = json.RawMessage(`"attributes-v1"`)
	fields["defense_model"] = json.RawMessage(`2`)
	v2raw, err := json.Marshal(fields)
	check(t, err)
	v2, err := playFixture(v2raw)
	check(t, err)
	if v2.Motion == nil || reflect.DeepEqual(v2.Events, current.Events) {
		t.Fatal("冻结的二代比赛不应切换跑位模型")
	}
	fields["defense_model"] = json.RawMessage(`1`)
	previous, err := json.Marshal(fields)
	check(t, err)
	v1, err := playFixture(previous)
	check(t, err)
	if v1.Motion == nil || reflect.DeepEqual(v1.Events, current.Events) {
		t.Fatal("冻结的一代战报不应切换到新推进模型")
	}
	delete(fields, "defense_model")
	legacy, err := json.Marshal(fields)
	check(t, err)
	old, err := playFixture(legacy)
	check(t, err)
	if old.Motion != nil {
		t.Fatal("缺省版本不应切换模型")
	}
	for _, version := range []string{"0", "4", "-1", "65537", "null", `"0"`, "0.5"} {
		fields["defense_model"] = json.RawMessage(version)
		data, err := json.Marshal(fields)
		check(t, err)
		got, err := playFixture(data)
		if version == "0" {
			check(t, err)
			if !reflect.DeepEqual(old, got) {
				t.Fatal("版本 0 改变了旧战报")
			}
		} else if !errors.Is(err, ErrInvalid) || len(got.Events) != 0 {
			t.Fatalf("未支持的版本 %s 不能按旧模型开赛: %v", version, err)
		}
	}
}
