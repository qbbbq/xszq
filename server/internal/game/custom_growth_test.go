package game

import (
	"testing"

	"football/internal/cards"
)

func TestCustomGrowthSnapshots(t *testing.T) {
	db := database(t)
	check(t, migrateCustomGrowth(db))
	s := New(db, true)
	owner := register(t, s, "customgrowth")
	season := nationMatchSeason(t, db)
	id := season.Players[0]
	wantError(t, s.SetCustomGrowth(id, 150), ErrInvalid)
	_, err := s.CustomGrowth(id)
	wantError(t, err, ErrInvalid)
	wantError(t, s.SetCustomGrowth(0, 100), ErrInvalid)
	wantError(t, s.SetCustomGrowth(8999999, 100), ErrNotFound)
	for i, quality := range []cards.Quality{cards.Legend, cards.Red, cards.Supreme} {
		version := season.Players[i]
		check(t, db.Model(&gameVersion{}).Where("id = ?", version).Update("quality", quality).Error)
		factor, err := s.CustomGrowth(version)
		check(t, err)
		if factor != 100 {
			t.Fatal(version, factor)
		}
		check(t, s.SetCustomGrowth(version, []int{150, 1, 500}[i]))
	}
	check(t, migrateCustomGrowth(db))
	for _, invalid := range []int{0, -1, 501} {
		wantError(t, s.SetCustomGrowth(id, invalid), ErrInvalid)
	}
	factor, err := s.CustomGrowth(id)
	check(t, err)
	if factor != 150 {
		t.Fatal(factor)
	}
	card := gameCard{OwnerID: owner, VersionID: id, Level: 9, Experience: 29000}
	check(t, db.Create(&card).Error)
	x := Snapshot{Cards: []gameCard{card}, Players: []gamePlayer{{ID: 1, VersionID: id, Experience: 29000}}}
	check(t, x.loadPlayerStats(db, season.Players))
	p := x.Players[0]
	want := p.BaseAttributes.Growth(30, 9, 150)
	if p.GrowthFactor != 150 || p.Attributes != p.BaseAttributes.Growth(30, 0, 150) || x.Cards[0].GrowthPanel.Attributes != want {
		t.Fatal(p.GrowthFactor, p.Attributes)
	}
	season.Levels[0].Enhance = 9
	team, err := buildNation(db, season, 1)
	check(t, err)
	if team.Squad[0].Attributes != want {
		t.Fatal(team.Squad[0].Attributes, want)
	}
	listing, err := s.CreateListing(owner, "list", ListingInput{Asset: Asset{Kind: "card", InstanceID: card.ID}, Quantity: 1, UnitPrice: 30})
	check(t, err)
	if listing.GrowthPanel != *x.Cards[0].GrowthPanel || listing.Attributes != p.BaseAttributes {
		t.Fatal(listing)
	}
	buyer := marketBuyer(t, s, "growthbuyer")
	trade, err := s.BuyListing(buyer, "buy", Purchase{listing.ID, 1, listing.UnitPrice})
	check(t, err)
	check(t, s.SetCustomGrowth(id, 200))
	var frozen Trade
	check(t, db.First(&frozen, trade.ID).Error)
	check(t, x.loadPlayerStats(db, []uint64{id}))
	if frozen.GrowthPanel != listing.GrowthPanel || x.Cards[0].GrowthPanel.Attributes != p.BaseAttributes.Growth(30, 9, 200) {
		t.Fatal(frozen.GrowthPanel, x.Cards[0].GrowthPanel)
	}
}
