package game

import (
	"testing"

	"football/internal/cards"
)

func TestGrowthDefaultsAndOverrides(t *testing.T) {
	for _, tc := range []struct {
		quality  cards.Quality
		factor   int
		editable bool
	}{
		{cards.Green, 100, false}, {cards.Blue, 105, false}, {cards.Purple, 110, false},
		{cards.Orange, 120, false}, {cards.Veteran, 120, false},
		{cards.Legend, 124, true}, {cards.Red, 124, true}, {cards.Supreme, 128, true},
	} {
		for _, custom := range []int{-1, 0, 1, 100, 119, 137, 500, 501} {
			want := tc.factor
			if tc.editable && custom >= 1 && custom <= 500 {
				want = custom
			}
			if got := growthFactor(tc.quality, custom); got != want {
				t.Fatalf("quality=%d custom=%d got=%d want=%d", tc.quality, custom, got, want)
			}
		}
	}
}

func TestGrowthExplicitOnePreserved(t *testing.T) {
	db := database(t)
	s := New(db, true)
	// Two versions of the same player and quality; only one has an override.
	check(t, s.SetCustomGrowth(105, 100))
	x := Snapshot{Cards: []gameCard{{VersionID: 105, Level: 1, Experience: 29000}, {VersionID: 104, Level: 1, Experience: 29000}}}
	check(t, x.loadPlayerStats(db, []uint64{104, 105}))
	for i, c := range x.Cards {
		p := x.VersionProfiles[c.VersionID]
		want := []int{100, 124}[i]
		got, err := s.CustomGrowth(c.VersionID)
		check(t, err)
		if got != want || p.GrowthFactor != want || c.GrowthPanel == nil || c.GrowthPanel.Attributes != p.BaseAttributes.Growth(30, 1, want) {
			t.Fatalf("version=%d admin=%d profile=%d panel=%+v", c.VersionID, got, p.GrowthFactor, c.GrowthPanel)
		}
		product, err := cardProduct(db, Asset{Kind: "card"}, c.VersionID, 1, 29000)
		check(t, err)
		if product.GrowthPanel != *c.GrowthPanel {
			t.Fatal("listing and card disagree", c.VersionID)
		}
	}
}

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
		if factor != []int{124, 124, 128}[i] {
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
