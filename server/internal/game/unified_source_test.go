package game

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestUnifiedSourceEmbeddedContract(t *testing.T) {
	rows, err := UnifiedCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 926 {
		t.Fatalf("嵌入目录条数 = %d，期望926", len(rows))
	}
	if SourceDigest() != "799d6439d90921f13c2f299909c8837a1fd4a6a0fc50edc304a38a8d80c7a12a" ||
		BindingDigest() != "113d36d4f9a0f6f3f5308701c852dfbba8d2b543d18e601189f690e68a792d10" {
		t.Fatal("规范字段或固定绑定摘要不符")
	}
	counts, ids, sources, codes := map[int]int{}, map[uint64]bool{}, map[string]bool{}, map[string]bool{}
	byID := map[uint64]UnifiedSourceRecord{}
	noSkill, messi := 0, 0
	for _, r := range rows {
		if ids[r.VersionID] || sources[r.SourceID] || codes[r.Code] {
			t.Fatalf("重复绑定: %+v", r)
		}
		ids[r.VersionID], sources[r.SourceID], codes[r.Code] = true, true, true
		byID[r.VersionID] = r
		counts[r.Quality]++
		if r.Skill == "" {
			noSkill++
			if r.SkillLevel != nil {
				t.Fatalf("无技能伪造门槛: %s", r.SourceID)
			}
		}
		if r.PlayerID == 10 {
			messi++
		}
	}
	if !reflect.DeepEqual(counts, map[int]int{1: 130, 2: 86, 3: 86, 4: 78, 5: 307, 6: 99, 7: 110, 8: 30}) || noSkill != 340 || messi != 10 {
		t.Fatalf("品质/无技能/梅西身份数量不符: %v %d %d", counts, noSkill, messi)
	}
	want := map[uint64]string{
		1: "埃尔顿", 2: "布鲁诺", 3: "奥尔森", 4: "吴天宇", 5: "M·费尔南德斯", 6: "赵磊", 7: "徐建峰",
		101: "梅西(第48周最佳)", 102: "梅西(生涯)", 103: "梅西", 104: "梅西(时刻)", 105: "梅西(世界冠军)",
		201: "希勒", 202: "维埃拉", 203: "罗伊·基恩", 204: "杰拉德", 205: "巴雷西", 206: "耶罗",
		207: "格雷戈里·库佩", 208: "鲁伊·科斯塔", 209: "普拉蒂尼", 210: "赞布罗塔", 211: "罗西", 301: "马尔蒂尼",
	}
	if !reflect.DeepEqual(want, LegacyUnifiedMappings()) {
		t.Fatal("24条旧版本映射不符")
	}
	for id, source := range want {
		if byID[id].SourceID != source {
			t.Fatalf("版本%d应绑定%s", id, source)
		}
	}
	if byID[105].Birthday != "1980.01.01" || byID[105].BirthdayNote != "网页疑似占位日期" {
		t.Fatal("占位生日必须如实保留并标注")
	}
}

func TestUnifiedSourceDeepCopy(t *testing.T) {
	first, err := UnifiedCatalog()
	if err != nil || len(first) != 926 {
		t.Fatalf("无法取得目录: %d %v", len(first), err)
	}
	before, _ := json.Marshal(first)
	for i := range first {
		first[i].SourceID = "mutated"
		first[i].BaseStats[0] = -1
		if first[i].SkillLevel != nil {
			*first[i].SkillLevel = -1
		}
	}
	mappings := LegacyUnifiedMappings()
	mappings[105] = "mutated"
	delete(mappings, 301)
	second, err := UnifiedCatalog()
	if err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(second)
	if !bytes.Equal(before, after) || len(LegacyUnifiedMappings()) != 24 || LegacyUnifiedMappings()[105] != "梅西(世界冠军)" {
		t.Fatal("调用者修改污染内部目录或映射")
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			rows, err := UnifiedCatalog()
			if err != nil || len(rows) != 926 {
				t.Errorf("并发读取失败: %v", err)
				return
			}
			rows[0].BaseStats[0] = -5
		})
	}
	wg.Wait()
}

func TestUnifiedSourceEmptyClub(t *testing.T) {
	doc, err := loadUnifiedSource()
	check(t, err)
	doc.Records = []UnifiedSourceRecord{doc.Records[0]}
	doc.Records[0].Club = ""
	data, err := json.Marshal(doc)
	check(t, err)
	_, err = parseUnifiedSource(data)
	check(t, err)
	missing := bytes.Replace(data, []byte(`"club":"",`), nil, 1)
	if _, err := decodeUnifiedSource(missing, true); err == nil {
		t.Fatal("fixed archive must retain the club field")
	}
	parsed, err := parseUnifiedSource(missing)
	check(t, err)
	if parsed.Records[0].Club != "" || parsed.SourceDigest != doc.SourceDigest || parsed.BindingDigest != doc.BindingDigest {
		t.Fatal("omitted club changed source metadata")
	}
	for _, bad := range []string{`"club":null,`, `"Club":"x",`, `"unknown":"x",`} {
		if _, err := parseUnifiedSource(bytes.Replace(data, []byte(`"club":"",`), []byte(bad), 1)); err == nil {
			t.Fatal("accepted", bad)
		}
	}
}

func TestUnifiedSourceRejectsInvalidData(t *testing.T) {
	tests := []struct {
		name string
		edit func(map[string]any, []any, map[string]any)
	}{
		{"schema", func(d map[string]any, _ []any, _ map[string]any) { d["schema_version"] = 2 }},
		{"digest", func(d map[string]any, _ []any, _ map[string]any) { d["source_digest"] = "bad" }},
		{"binding digest", func(d map[string]any, _ []any, _ map[string]any) { d["binding_digest"] = "" }},
		{"empty", func(d map[string]any, _ []any, _ map[string]any) { d["records"] = []any{} }},
		{"unknown top", func(d map[string]any, _ []any, _ map[string]any) { d["raw"] = true }},
		{"missing birthday note", func(_ map[string]any, _ []any, r map[string]any) { delete(r, "birthday_note") }},
		{"missing portrait default", func(_ map[string]any, _ []any, r map[string]any) { delete(r, "portrait_default") }},
		{"missing skill level", func(_ map[string]any, _ []any, r map[string]any) { delete(r, "skill_level") }},
		{"null name", func(_ map[string]any, _ []any, r map[string]any) { r["name"] = nil }},
		{"empty name", func(_ map[string]any, _ []any, r map[string]any) { r["name"] = "" }},
		{"unknown record", func(_ map[string]any, _ []any, r map[string]any) { r["raw"] = map[string]any{} }},
		{"invented level", func(_ map[string]any, _ []any, r map[string]any) { r["level"] = 30 }},
		{"quality", func(_ map[string]any, _ []any, r map[string]any) { r["quality"] = 9 }},
		{"position", func(_ map[string]any, _ []any, r map[string]any) { r["position"] = "CB" }},
		{"numeric source", func(_ map[string]any, _ []any, r map[string]any) { r["source_id"] = "1000001" }},
		{"zero id", func(_ map[string]any, _ []any, r map[string]any) { r["version_id"] = 0 }},
		{"unsafe version", func(_ map[string]any, _ []any, r map[string]any) { r["version_id"] = uint64(1) << 53 }},
		{"unsafe player", func(_ map[string]any, _ []any, r map[string]any) { r["player_id"] = uint64(1) << 53 }},
		{"false identity", func(_ map[string]any, _ []any, r map[string]any) { r["player_id"] = 10 }},
		{"code", func(_ map[string]any, _ []any, r map[string]any) { r["code"] = strings.Repeat("x", 33) }},
		{"portrait escape", func(_ map[string]any, _ []any, r map[string]any) { r["portrait_file"] = "../x.png" }},
		{"portrait stream", func(_ map[string]any, _ []any, r map[string]any) { r["portrait_file"] = "x:bad.png" }},
		{"portrait bool", func(_ map[string]any, _ []any, r map[string]any) { r["portrait_default"] = 1 }},
		{"birthday", func(_ map[string]any, _ []any, r map[string]any) { r["birthday"] = "2000.02.31" }},
		{"rating", func(_ map[string]any, _ []any, r map[string]any) { r["rating"] = 0 }},
		{"stats length", func(_ map[string]any, _ []any, r map[string]any) { r["base_stats"] = []int{1, 2, 3, 4} }},
		{"stats value", func(_ map[string]any, _ []any, r map[string]any) { r["base_stats"] = []int{1, 2, 3, 4, -1} }},
		{"no skill threshold", func(_ map[string]any, _ []any, r map[string]any) { r["skill_level"] = 9 }},
		{"skill no threshold", func(_ map[string]any, _ []any, r map[string]any) { r["skill"] = "new" }},
		{"duplicate source", func(_ map[string]any, rows []any, r map[string]any) {
			rows[1].(map[string]any)["source_id"] = r["source_id"]
		}},
		{"duplicate version", func(_ map[string]any, rows []any, r map[string]any) {
			rows[1].(map[string]any)["version_id"] = r["version_id"]
		}},
		{"duplicate code", func(_ map[string]any, rows []any, r map[string]any) { rows[1].(map[string]any)["code"] = r["code"] }},
		{"legacy source mismatch", func(_ map[string]any, rows []any, _ map[string]any) {
			for _, entry := range rows {
				r := entry.(map[string]any)
				if r["source_id"] == "梅西(世界冠军)" {
					r["source_id"] = "other"
				}
			}
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var d map[string]any
			if err := json.Unmarshal(unifiedSourceJSON, &d); err != nil {
				t.Fatal(err)
			}
			rows := d["records"].([]any)
			tc.edit(d, rows, rows[0].(map[string]any))
			data, err := json.Marshal(d)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := parseUnifiedSource(data); err == nil {
				t.Fatal("无效资料未被拒绝")
			}
		})
	}
	for _, data := range [][]byte{
		nil, []byte("null"), []byte("[]"), []byte("{}"), []byte(`{"schema_version":1,"schema_version":1}`),
		append(append([]byte{}, unifiedSourceJSON...), []byte(" {}")...),
		bytes.Replace(unifiedSourceJSON, []byte(`"name":`), []byte(`"name":"duplicate","name":`), 1),
	} {
		if _, err := parseUnifiedSource(data); err == nil {
			t.Error("无效JSON/重复字段未被拒绝")
		}
	}
}
