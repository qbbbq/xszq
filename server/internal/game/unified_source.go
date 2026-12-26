package game

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

//go:embed data/unified_players.json
var unifiedSourceJSON []byte

// UnifiedSourceRecord is source material, not the existing database model.
// Base level is deliberately absent. SkillLevel is nil when there is no skill.
type UnifiedSourceRecord struct {
	SourceID         string `json:"source_id"`
	VersionID        uint64 `json:"version_id"`
	PlayerID         uint64 `json:"player_id"`
	Code             string `json:"code"`
	Quality          int    `json:"quality"`
	Name             string `json:"name"`
	Position         string `json:"position"`
	Rating           int    `json:"rating"`
	Country          string `json:"country"`
	Club             string `json:"club"`
	BaseStats        []int  `json:"base_stats"`
	Birthday         string `json:"birthday"`
	BirthdayNote     string `json:"birthday_note"`
	Bio              string `json:"bio"`
	PortraitFile     string `json:"portrait_file"`
	PortraitDefault  bool   `json:"portrait_default"`
	Skill            string `json:"skill"`
	SkillLevel       *int   `json:"skill_level"`
	SkillDescription string `json:"skill_description"`
}

type unifiedSourceDocument struct {
	SchemaVersion int                   `json:"schema_version"`
	SourceDigest  string                `json:"source_digest"`
	BindingDigest string                `json:"binding_digest"`
	Records       []UnifiedSourceRecord `json:"records"`
}

var (
	unifiedDigestPattern   = regexp.MustCompile(`^[0-9a-f]{64}$`)
	unifiedPortraitPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*\.png$`)
	loadUnifiedSource      = sync.OnceValues(func() (unifiedSourceDocument, error) {
		return decodeUnifiedSource(unifiedSourceJSON, true)
	})
	// These are complete, reviewed source IDs, not a name-normalization rule.
	unifiedIdentityIDs = func() map[string]uint64 {
		groups := map[uint64][]string{
			1: {"埃尔顿"}, 2: {"布鲁诺"}, 3: {"奥尔森"}, 4: {"吴天宇"}, 5: {"M·费尔南德斯"}, 6: {"赵磊"}, 7: {"徐建峰"},
			10: {"梅西", "梅西(时刻)", "梅西(生涯)", "梅西(至尊)", "梅西(MSN)", "梅西(世界冠军)",
				"梅西(至尊对决)", "梅西(蓝白秘境)", "梅西(荣耀典藏)", "梅西(第48周最佳)"},
			201: {"希勒"}, 202: {"维埃拉", "维埃拉(巅峰)"},
			203: {"罗伊·基恩", "罗伊·基恩(擂台)", "罗伊·基恩(擂主)"},
			204: {"杰拉德", "杰拉德(巅峰)", "杰拉德(联赛传奇)"},
			205: {"巴雷西", "巴雷西(至尊)"}, 206: {"耶罗", "耶罗(擂台)", "耶罗(擂主)"},
			207: {"格雷戈里·库佩"}, 208: {"鲁伊·科斯塔"}, 209: {"普拉蒂尼", "普拉蒂尼(至尊)"},
			210: {"赞布罗塔"}, 211: {"罗西", "罗西(西班牙之夏)", "罗西(巅峰)"},
			301: {"马尔蒂尼", "马尔蒂尼(生涯)", "马尔蒂尼(至尊)", "马尔蒂尼(圣西罗永恒)",
				"马尔蒂尼(红黑秘境)", "马尔蒂尼(荣耀典藏)"},
		}
		ids := make(map[string]uint64)
		for id, sources := range groups {
			for _, source := range sources {
				ids[source] = id
			}
		}
		return ids
	}()
)

// validateUnifiedJSON rejects duplicate keys, which encoding/json normally accepts.
func validateUnifiedJSON(data []byte) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var value func() error
	value = func() error {
		token, err := d.Token()
		if err != nil {
			return err
		}
		if delim, ok := token.(json.Delim); ok {
			keys := map[string]bool{}
			for d.More() {
				if delim == '{' {
					key, err := d.Token()
					if err != nil {
						return err
					}
					name, ok := key.(string)
					if !ok || keys[name] {
						return fmt.Errorf("duplicate/invalid JSON key: %v", key)
					}
					keys[name] = true
				}
				if err := value(); err != nil {
					return err
				}
			}
			_, err = d.Token()
			return err
		}
		return nil
	}
	if err := value(); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("trailing JSON data: %v", err)
	}
	return nil
}

func unifiedRequiredFields(data []byte, fields, nullable, optional string) error {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(data, &object); err != nil {
		return err
	}
	for _, name := range strings.Fields(fields) {
		raw, ok := object[name]
		if !ok && name == optional {
			continue
		}
		if !ok || (name != nullable && bytes.Equal(bytes.TrimSpace(raw), []byte("null"))) {
			return fmt.Errorf("missing/null field: %s", name)
		}
		delete(object, name)
	}
	if len(object) != 0 {
		return fmt.Errorf("unknown unified source fields")
	}
	return nil
}

func parseUnifiedSource(data []byte) (unifiedSourceDocument, error) {
	return decodeUnifiedSource(data, false)
}

func decodeUnifiedSource(data []byte, fixedArchive bool) (unifiedSourceDocument, error) {
	var result unifiedSourceDocument
	if err := validateUnifiedJSON(data); err != nil {
		return result, err
	}
	if err := unifiedRequiredFields(data, "schema_version source_digest binding_digest records", "", ""); err != nil {
		return result, err
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&result); err != nil {
		return unifiedSourceDocument{}, err
	}
	if result.SchemaVersion != 1 || !unifiedDigestPattern.MatchString(result.SourceDigest) ||
		!unifiedDigestPattern.MatchString(result.BindingDigest) || len(result.Records) == 0 {
		return unifiedSourceDocument{}, fmt.Errorf("invalid unified source envelope")
	}
	var raw struct {
		Records []json.RawMessage `json:"records"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return unifiedSourceDocument{}, err
	}
	legacy := LegacyUnifiedMappings()
	legacyIDs := make(map[string]uint64, len(legacy))
	for id, source := range legacy {
		legacyIDs[source] = id
	}
	legacyPositions := map[uint64]string{
		1: "GK", 2: "DF", 3: "DF", 4: "MF", 5: "MF", 6: "MF", 7: "FW",
		101: "FW", 102: "FW", 103: "FW", 104: "FW", 105: "FW",
		201: "FW", 202: "MF", 203: "MF", 204: "MF", 205: "DF", 206: "DF", 207: "GK",
		208: "MF", 209: "MF", 210: "DF", 211: "FW", 301: "DF",
	}
	ids, sources, codes := map[uint64]bool{}, map[string]bool{}, map[string]bool{}
	optional := "club"
	if fixedArchive {
		optional = "" // The embedded archive must retain its full source projection.
	}
	for i, r := range result.Records {
		if err := unifiedRequiredFields(raw.Records[i], "source_id version_id player_id code quality name position rating country club base_stats birthday birthday_note bio portrait_file portrait_default skill skill_level skill_description", "skill_level", optional); err != nil {
			return unifiedSourceDocument{}, fmt.Errorf("record %d (%s): %w", i, r.SourceID, err)
		}
		invalid := func(field string) (unifiedSourceDocument, error) {
			return unifiedSourceDocument{}, fmt.Errorf("record %d (%s): invalid %s", i, r.SourceID, field)
		}
		numeric := r.SourceID != ""
		for _, c := range r.SourceID {
			numeric = numeric && unicode.IsDigit(c)
		}
		if strings.TrimSpace(r.SourceID) == "" || strings.TrimSpace(r.SourceID) != r.SourceID || numeric || strings.IndexFunc(r.SourceID, unicode.IsControl) >= 0 {
			return invalid("source_id (not a bare numeric ID)")
		}
		const maxSafe = 1<<53 - 1
		if r.VersionID == 0 || r.VersionID > maxSafe || r.PlayerID == 0 || r.PlayerID > maxSafe {
			return invalid("safe version_id/player_id")
		}
		if ids[r.VersionID] || sources[r.SourceID] || codes[r.Code] {
			return invalid("duplicate version_id/source_id/code")
		}
		ids[r.VersionID], sources[r.SourceID], codes[r.Code] = true, true, true
		if (legacyIDs[r.SourceID] != 0 && legacyIDs[r.SourceID] != r.VersionID) ||
			(r.VersionID < 1000001 && legacy[r.VersionID] != r.SourceID) {
			return invalid("permanent legacy binding")
		}
		pid := unifiedIdentityIDs[r.SourceID]
		if pid == 0 {
			pid = r.VersionID
		}
		if r.PlayerID != pid || r.Code != "web-"+strconv.FormatUint(r.VersionID, 10) || len(r.Code) > 32 {
			return invalid("player_id/code binding")
		}
		if r.Quality < 1 || r.Quality > 8 || (r.Position != "GK" && r.Position != "DF" && r.Position != "MF" && r.Position != "FW") ||
			(legacyPositions[r.VersionID] != "" && legacyPositions[r.VersionID] != r.Position) {
			return invalid("quality/position")
		}
		for _, text := range []string{r.Name, r.Country, r.Birthday} {
			if strings.TrimSpace(text) == "" {
				return invalid("required text")
			}
		}
		if !validPlayerClub(r.Club) {
			return invalid("club")
		}
		for _, text := range []string{r.Name, r.Country, r.BirthdayNote, r.Bio, r.Skill, r.SkillDescription} {
			if strings.ContainsRune(text, 0) {
				return invalid("text")
			}
		}
		if r.Rating < 1 || r.Rating > 999 || len(r.BaseStats) != 5 {
			return invalid("rating/base_stats")
		}
		for _, stat := range r.BaseStats {
			if stat < 1 || stat > 999 {
				return invalid("base_stats")
			}
		}
		birthday, err := time.Parse("2006.01.02", r.Birthday)
		if err != nil || birthday.Year() < 1 || birthday.Format("2006.01.02") != r.Birthday {
			return invalid("birthday")
		}
		if !unifiedPortraitPattern.MatchString(r.PortraitFile) {
			return invalid("portrait_file basename")
		}
		if (r.Skill == "" && r.SkillLevel != nil) || (r.Skill != "" && (r.SkillLevel == nil || (*r.SkillLevel != 5 && *r.SkillLevel != 7 && *r.SkillLevel != 9))) {
			return invalid("skill_level")
		}
	}
	return result, nil
}

// UnifiedCatalog returns an independent deep copy, including stats and skill pointers.
func UnifiedCatalog() ([]UnifiedSourceRecord, error) {
	document, err := loadUnifiedSource()
	if err != nil {
		return nil, err
	}
	rows := append([]UnifiedSourceRecord(nil), document.Records...)
	for i := range rows {
		rows[i].BaseStats = append([]int(nil), rows[i].BaseStats...)
		if rows[i].SkillLevel != nil {
			level := *rows[i].SkillLevel
			rows[i].SkillLevel = &level
		}
	}
	return rows, nil
}

// SourceDigest identifies the sorted normalized source projection, not raw file bytes.
func SourceDigest() string {
	document, _ := loadUnifiedSource()
	return document.SourceDigest
}

// BindingDigest identifies the full permanent binding document, including removed IDs.
func BindingDigest() string {
	document, _ := loadUnifiedSource()
	return document.BindingDigest
}

// LegacyUnifiedMappings returns the approved old version ID -> full source ID mapping.
func LegacyUnifiedMappings() map[uint64]string {
	return map[uint64]string{
		1: "埃尔顿", 2: "布鲁诺", 3: "奥尔森", 4: "吴天宇", 5: "M·费尔南德斯", 6: "赵磊", 7: "徐建峰",
		101: "梅西(第48周最佳)", 102: "梅西(生涯)", 103: "梅西", 104: "梅西(时刻)", 105: "梅西(世界冠军)",
		201: "希勒", 202: "维埃拉", 203: "罗伊·基恩", 204: "杰拉德", 205: "巴雷西", 206: "耶罗",
		207: "格雷戈里·库佩", 208: "鲁伊·科斯塔", 209: "普拉蒂尼", 210: "赞布罗塔", 211: "罗西", 301: "马尔蒂尼",
	}
}
