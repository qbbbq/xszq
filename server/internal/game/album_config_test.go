package game

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"testing"
	"time"
)

func TestAlbumConfigDefaults(t *testing.T) {
	c := defaultAlbumConfig()
	wantMembers := [][]uint64{
		{103, 2601001}, {103, 1000616, 1000150}, {1000686, 1000435, 2601001},
		{1000586, 1000733}, {1000592, 1000188, 1000150}, {1000231, 1000111, 1000329},
		{202, 203}, {1000653, 208}, {1000145, 1000407}, {1000400, 1000428, 1000500},
		{1000196, 1000650}, {1000324, 1000211, 1000196},
	}
	if c.Revision != 1 || c.FixedCap != 50 || c.PercentCap != 20 || len(c.Bonds) != len(wantMembers) {
		t.Fatal(c)
	}
	data, err := json.Marshal(c)
	check(t, err)
	if bytes.Contains(data, []byte(":null")) {
		t.Fatal("nil array in defaults")
	}
	for i, b := range c.Bonds {
		if b.Enabled || !slices.Equal(b.Members, wantMembers[i]) || len(b.Tiers) != 5 {
			t.Fatal(b)
		}
		for j, tier := range b.Tiers {
			count, main, sub := []int{1, 3, 5, 10, 20}[j], []int{2, 5, 8, 12, 18}[j], []int{0, 0, 3, 5, 8}[j]
			if i == 0 {
				count, main = []int{1, 2, 3, 5, 10}[j], []int{3, 5, 5, 5, 5}[j]
				sub = main
				if j >= 2 && (len(tier.Skills) != 1 || tier.Skills[0].Kind != []string{"genius", "king", "duo"}[j-2]) {
					t.Fatal(tier)
				}
			}
			if tier.Count != count || tier.Bonuses[0].Fixed != main || sub > 0 && tier.Bonuses[1].Fixed != sub {
				t.Fatal(b.Name, tier)
			}
		}
		c.Bonds[i].Enabled = true
	}
	stars, milestones := []int{}, map[int][]int{}
	var title, event bool
	first := map[int]int64{}
	for _, r := range c.Rules {
		switch r.Kind {
		case "first":
			if !r.Enabled || len(r.Rewards) != 2 || r.Rewards[0].Kind != "vouchers" || r.Rewards[1].Kind != "random_item" || r.Rewards[1].Amount != 1 {
				t.Fatal(r)
			}
			first[r.Quality] = r.Rewards[0].Amount
		case "star":
			if r.Enabled && r.Quality == 0 {
				stars = append(stars, r.Count)
			}
		case "milestone":
			if r.Enabled {
				milestones[r.Quality] = append(milestones[r.Quality], r.Count)
			}
		case "title":
			title = r.Enabled
		case "event":
			event = !r.Enabled && r.End > r.Start && r.Start > 0
		}
	}
	counts := []int{1, 3, 5, 10, 15, 20, 30, 40, 50, 60, 70}
	if !title || !event || first[3] != 10 || first[4] != 15 || !slices.Equal(stars, []int{1, 2, 4, 7, 12}) || !slices.Equal(milestones[3], counts) || !slices.Equal(milestones[4], counts[:8]) {
		t.Fatal(first, stars, milestones, title, event)
	}
	check(t, validateAlbumConfig(database(t), c))
}

func TestAlbumConfigValidation(t *testing.T) {
	db := database(t)
	c := defaultAlbumConfig()
	c.FixedCap, c.PercentCap = 0, 0
	c.Bonds[0].Enabled = true
	c.Bonds[0].Tiers[0].Bonuses = []AlbumBonus{
		{Scope: "position", Target: "GK", Stat: "handling", Percent: 10},
		{Scope: "country", Target: "阿根廷", Stat: "awareness", Fixed: 1},
		{Scope: "version", Target: "103", Stat: "free_kick", Fixed: 1},
	}
	c.Bonds[0].Tiers[0].Rewards = []AlbumReward{
		{Kind: "card", ID: 103, Amount: 1, Level: 9},
		{Kind: "random_card", Quality: 4, Amount: 1, Level: 1},
		{Kind: "item", ID: NormalItem, Amount: 1},
	}
	check(t, validateAlbumConfig(db, c))
	star := AlbumRule{Key: "another-star", Name: "star", Kind: "star", Count: 1, Quality: 3, Enabled: true, Rewards: []AlbumReward{{Kind: "vouchers", Amount: 1}}}
	duplicate := defaultAlbumConfig()
	duplicate.Rules = append(duplicate.Rules, star)
	wantError(t, validateAlbumConfig(db, duplicate), ErrInvalid)
	for name, edit := range map[string]func(*AlbumConfig){
		"key":              func(c *AlbumConfig) { c.Bonds[0].Key = "a:b" },
		"duplicate":        func(c *AlbumConfig) { c.Rules[0].Key = c.Rules[1].Key },
		"name":             func(c *AlbumConfig) { c.Bonds[0].Name = " " },
		"cap":              func(c *AlbumConfig) { c.FixedCap = -1 },
		"percent cap":      func(c *AlbumConfig) { c.PercentCap = 10001 },
		"quality":          func(c *AlbumConfig) { c.Rules[0].Quality = 5 },
		"rule":             func(c *AlbumConfig) { c.Rules[0].Kind = "other" },
		"count":            func(c *AlbumConfig) { c.Rules[0].Count = 2 },
		"missing reward":   func(c *AlbumConfig) { c.Rules[0].Rewards = nil },
		"overlap first":    func(c *AlbumConfig) { c.Rules[0].Quality = 0 },
		"period":           func(c *AlbumConfig) { c.Rules[0].Start = 1 },
		"reversed":         func(c *AlbumConfig) { c.Rules[0].Kind, c.Rules[0].Start, c.Rules[0].End = "event", 100, 99 },
		"milliseconds":     func(c *AlbumConfig) { c.Rules[0].Kind, c.Rules[0].Start, c.Rules[0].End = "event", 1, 1800000000000 },
		"unreachable":      func(c *AlbumConfig) { c.Rules[0].Kind, c.Rules[0].Count = "milestone", 76 },
		"single member":    func(c *AlbumConfig) { c.Bonds[0].Members = []uint64{103} },
		"member":           func(c *AlbumConfig) { c.Bonds[1].Members[1] = 0 },
		"duplicate member": func(c *AlbumConfig) { c.Bonds[1].Members[1] = 103 },
		"tiers":            func(c *AlbumConfig) { c.Bonds[0].Tiers = nil },
		"tier order":       func(c *AlbumConfig) { c.Bonds[0].Tiers[1].Count = 1 },
		"stat":             func(c *AlbumConfig) { c.Bonds[0].Tiers[0].Bonuses[0].Stat = "energy" },
		"scope":            func(c *AlbumConfig) { c.Bonds[0].Tiers[0].Bonuses[0].Scope = "any" },
		"all target":       func(c *AlbumConfig) { c.Bonds[0].Tiers[0].Bonuses[0].Target = "GK" },
		"position":         func(c *AlbumConfig) { c.Bonds[0].Tiers[0].Bonuses[0].Scope = "position" },
		"version":          func(c *AlbumConfig) { c.Bonds[0].Tiers[0].Bonuses[0].Scope = "version" },
		"negative":         func(c *AlbumConfig) { c.Bonds[0].Tiers[0].Bonuses[0].Fixed = -1 },
		"chance":           func(c *AlbumConfig) { c.Bonds[0].Tiers[2].Skills[0].Chance = 10001 },
		"duration":         func(c *AlbumConfig) { c.Bonds[0].Tiers[2].Skills[0].Duration = 0 },
		"limit":            func(c *AlbumConfig) { c.Bonds[0].Tiers[3].Skills[0].Limit = 0 },
		"cooldown":         func(c *AlbumConfig) { c.Bonds[0].Tiers[3].Skills[0].Cooldown = -1 },
		"percent":          func(c *AlbumConfig) { c.Bonds[0].Tiers[3].Skills[0].Percent = 0 },
		"target":           func(c *AlbumConfig) { c.Bonds[0].Tiers[2].Skills[0].Target = 202 },
		"partner":          func(c *AlbumConfig) { c.Bonds[0].Tiers[4].Skills[0].Partner = 103 },
		"duplicate skill":  func(c *AlbumConfig) { c.Bonds[0].Tiers[0].Skills = c.Bonds[0].Tiers[2].Skills },
		"template":         func(c *AlbumConfig) { c.Bonds[0].Enabled = true; c.Bonds[0].Tiers[2].Skills[0].Kind = "future" },
	} {
		t.Run(name, func(t *testing.T) {
			bad := defaultAlbumConfig()
			edit(&bad)
			wantError(t, validateAlbumConfig(db, bad), ErrInvalid)
		})
	}
	for _, reward := range []AlbumReward{
		{Kind: "unknown", Amount: 1}, {Kind: "vouchers", Amount: 0}, {Kind: "vouchers", Amount: walletMaxAmount + 1},
		{Kind: "vouchers", Amount: 1, ID: 1}, {Kind: "item", Amount: 1, ID: 1}, {Kind: "item", Amount: 1, ID: NormalItem, Level: 1},
		{Kind: "random_item", Amount: 1}, {Kind: "random_item", Amount: 1, ItemIDs: []uint64{101, 101}}, {Kind: "random_item", Amount: 1, ItemIDs: []uint64{101, 999}},
		{Kind: "card", Amount: 1, ID: 999999999, Level: 1}, {Kind: "card", Amount: 101, ID: 103, Level: 1}, {Kind: "card", Amount: 1, ID: 103, Level: 10},
		{Kind: "random_card", Amount: 1, Quality: 0, Level: 1}, {Kind: "random_card", Amount: 1, Quality: 9, Level: 1},
	} {
		c.Bonds[0].Tiers[0].Rewards = []AlbumReward{reward}
		if err := validateAlbumConfig(db, c); err != ErrInvalid {
			t.Fatalf("reward %+v: %v", reward, err)
		}
	}
}

func TestAlbumConfigDraftAndPublication(t *testing.T) {
	db := database(t)
	c := defaultAlbumConfig()
	c.Rules = nil
	c.Bonds = c.Bonds[:1]
	c.Bonds[0].Tiers[2].Skills[0].Kind = "future"
	check(t, validateAlbumConfig(db, c))
	c.Bonds[0].Tiers[2].Skills[0].Kind = "genius"
	row, err := readDrawPool(db, "orange", false)
	check(t, err)
	row.Config.Specials[0].BP = 0
	row.Config.Specials[1].BP = 200
	check(t, db.Save(&row).Error)
	check(t, validateAlbumConfig(db, c))
	c.Bonds[0].Enabled = true
	wantError(t, validateAlbumConfig(db, c), ErrInvalid)
	row.Config.Enabled = false
	check(t, db.Save(&row).Error)
	c.Bonds = defaultAlbumConfig().Bonds[2:3]
	c.Bonds[0].Enabled = true
	wantError(t, validateAlbumConfig(db, c), ErrInvalid)
}

func TestAlbumConfigRewardPools(t *testing.T) {
	db := database(t)
	// The shop-exclusive version can be granted by ID but is not in random packs.
	check(t, db.Model(&gameVersion{}).Where("quality = 3 AND id <> ?", drawCR).Update("tombstoned", true).Error)
	c := AlbumConfig{Revision: 1, Rules: []AlbumRule{{
		Key: "veteran-1", Name: "veteran", Enabled: true, Kind: "first", Quality: 4, Count: 1,
		Rewards: []AlbumReward{{Kind: "card", ID: drawCR, Level: 1, Amount: 1}},
	}}}
	check(t, validateAlbumConfig(db, c))
	c.Rules[0].Rewards[0] = AlbumReward{Kind: "random_card", Quality: 3, Level: 1, Amount: 1}
	wantError(t, validateAlbumConfig(db, c), ErrInvalid)
	c.Rules[0].Enabled = false
	check(t, validateAlbumConfig(db, c))
}

func TestAlbumConfigOptimisticAudit(t *testing.T) {
	db := database(t)
	check(t, db.AutoMigrate(&gameAlbumConfig{}, &gameAlbumAudit{}))
	c := defaultAlbumConfig()
	check(t, db.Save(&gameAlbumConfig{ID: 1, Revision: 1, Data: c}).Error)
	s := New(db, true)
	_, err := s.SaveAlbumConfig(c, " ")
	wantError(t, err, ErrInvalid)
	c.FixedCap = -1
	_, err = s.SaveAlbumConfig(c, "admin")
	wantError(t, err, ErrInvalid)
	c.FixedCap = 0
	c.Bonds[0].Tiers[0].Skills = nil
	start := time.Now().Unix()
	saved, err := s.SaveAlbumConfig(c, "admin")
	check(t, err)
	_, err = s.SaveAlbumConfig(c, "other")
	wantError(t, err, ErrConflict)
	var audits []gameAlbumAudit
	check(t, db.Where("revision > 1").Find(&audits).Error)
	if saved.Revision != 2 || saved.Bonds[0].Tiers[0].Skills == nil || len(audits) != 1 || audits[0].Operator != "admin" || audits[0].CreatedAt < start || audits[0].CreatedAt > time.Now().Unix() || !reflect.DeepEqual(audits[0].Data, saved) {
		t.Fatal("invalid saved config or audit")
	}
	check(t, db.Create(&gameAlbumAudit{Revision: 3, Operator: "conflict", Data: saved}).Error)
	if _, err := s.SaveAlbumConfig(saved, "admin"); err == nil {
		t.Fatal("audit insert failure ignored")
	}
	var row gameAlbumConfig
	check(t, db.First(&row, 1).Error)
	if row.Revision != 2 || !reflect.DeepEqual(row.Data, saved) {
		t.Fatal("failed save changed configuration")
	}
}

func TestAlbumConfigConcurrentPublish(t *testing.T) {
	db := database(t)
	check(t, db.AutoMigrate(&gameAlbumConfig{}, &gameAlbumAudit{}))
	c := defaultAlbumConfig()
	check(t, db.Save(&gameAlbumConfig{ID: 1, Revision: 1, Data: c}).Error)
	start, results := make(chan struct{}), make(chan error, 2)
	for _, operator := range []string{"alice", "bob"} {
		go func() {
			<-start
			_, err := New(db, false).SaveAlbumConfig(c, operator)
			results <- err
		}()
	}
	close(start)
	a, b := <-results, <-results
	if !(a == nil && b == ErrConflict || b == nil && a == ErrConflict) {
		t.Fatalf("expected one winner and one conflict, got %v, %v", a, b)
	}
	var audits []gameAlbumAudit
	check(t, db.Where("revision > 1").Find(&audits).Error)
	got, err := loadAlbumConfig(db, false)
	check(t, err)
	if got.Revision != 2 || len(audits) != 1 || !reflect.DeepEqual(audits[0].Data, got) {
		t.Fatal("unexpected version or audit after concurrent publish")
	}
}
