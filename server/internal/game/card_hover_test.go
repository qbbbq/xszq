package game

import (
	"encoding/json"
	"testing"

	"football/internal/attributes"
	"football/internal/cards"
)

func TestQualityGrowthPanels(t *testing.T) {
	base := attributes.Uniform([5]int{100, 100, 100, 100, 100})
	x := Snapshot{}
	profiles := map[uint64]playerProfile{}
	want := []int{147, 150, 153, 153, 147, 147, 148, 147}
	for i := range want {
		id := uint64(i + 1)
		profiles[id] = playerProfile{BaseAttributes: base, BaseStats: base.Summary()}
		x.Versions = append(x.Versions, gameVersion{ID: id, Quality: cards.Quality(id)})
		x.Players = append(x.Players, gamePlayer{ID: id, VersionID: id, Experience: 29000})
		x.Cards = append(x.Cards, gameCard{VersionID: id, Level: 9, Experience: 29000}, gameCard{VersionID: id, Level: 9, PlayerID: &id})
	}
	x.populateStats(profiles)
	for i, n := range want {
		p, panel := x.Players[i], x.Cards[2*i].GrowthPanel
		if panel == nil || panel.Attributes.Speed != n || panel.Stats != p.Stats || panel.Attributes != p.Attributes || p.GrowthAttributes.Speed != n-118 || p.GrowthBonus[0] != n-118 {
			t.Fatalf("quality %d: want %d, panel %+v player %+v", i+1, n, panel, p)
		}
	}
}

func TestCardHoverGrowth(t *testing.T) {
	base := attributes.Values{Speed: 24, Shooting: 150, FreeKick: 51}
	x := Snapshot{Versions: []gameVersion{{ID: 1}}, Cards: []gameCard{{VersionID: 1, Level: 1, Experience: 1000}}}
	profiles := map[uint64]playerProfile{1: {BaseAttributes: base, BaseStats: base.Summary()}}
	for _, exp := range []int{1000, 29000, 29000, 0} {
		x.Cards[0].Experience = exp
		x.populateStats(profiles)
		raw, err := json.Marshal(x.Cards[0])
		check(t, err)
		var wire struct {
			Panel struct {
				Attributes attributes.Values `json:"attributes"`
				Stats      [5]int            `json:"stats"`
			} `json:"growth_panel"`
		}
		check(t, json.Unmarshal(raw, &wire))
		want := base.Growth(1+exp/1000, 1, 100)
		if wire.Panel.Attributes != want || wire.Panel.Stats != want.Summary() {
			t.Fatalf("experience %d: %s, want %+v", exp, raw, want)
		}
	}
}
