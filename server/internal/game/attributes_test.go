package game

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"football/internal/attributes"
)

func TestAttributeCappedCatalogEdit(t *testing.T) {
	db := database(t)
	s := New(db, true)
	in := catalogInput()
	in.Positions = []string{"LW"}
	in.Skill = "速度"
	in.BaseStats[0] = 9000
	p, err := s.CreateCatalogPlayer(in)
	check(t, err)
	if !validAttributes(*p.BaseAttributes) || p.BaseAttributes.Summary()[0] != 9000 {
		t.Fatal(p.BaseAttributes)
	}
	old := *p.BaseAttributes
	old.Speed, old.Shooting, old.FreeKick = 11400, 9000, 6600
	check(t, db.Save(&gameVersionAttributes{p.ID, old, "estimated"}).Error)
	check(t, Migrate(db))
	again, err := s.CatalogPlayer(p.ID)
	check(t, err)
	if *again.BaseAttributes != *p.BaseAttributes {
		t.Fatal(again.BaseAttributes)
	}
	again.Name = "新名字"
	saved, err := s.UpdateCatalogPlayer(p.ID, again.PlayerFields)
	check(t, err)
	if saved.Name != again.Name || saved.BaseStats[0] != 9000 {
		t.Fatal(saved)
	}
}

func TestAttributeMigration(t *testing.T) {
	db := database(t)
	s := New(db, true)
	ext, err := s.CreateCatalogPlayer(catalogInput())
	check(t, err)
	check(t, db.Migrator().DropTable(&gameVersionAttributes{}))
	report, err := previewAttributes(db)
	check(t, err)
	if len(report.Changes) != 935 || len(report.Rollback) != 935 || db.Migrator().HasTable(&gameVersionAttributes{}) {
		t.Fatal("preview must cover all versions without writing")
	}
	raw, err := json.MarshalIndent(report, "", "  ")
	check(t, err)
	check(t, os.WriteFile(filepath.Join(t.TempDir(), "attributes-report.json"), raw, 0600))
	t.Logf("versions=%d rollback=%d position=%d uniform=%d", len(report.Changes), len(report.Rollback), len(report.PositionOnly), len(report.Uniform))
	check(t, Migrate(db))
	profiles, err := loadCatalogProfiles(db)
	check(t, err)
	for i, r := range report.Changes {
		p := profiles[r.VersionID]
		if r.VersionID != report.Rollback[i].VersionID || r.Before != r.After || r.Before != p.BaseStats || r.Rating != p.Rating || r.Attributes != p.BaseAttributes || r.Source != "estimated" || r.Attributes.Percent(300).Summary() != attributes.Uniform(r.Before).Percent(300).Summary() {
			t.Fatal(r)
		}
	}
	v := attributes.Values{Speed: 1, Shooting: 200, FreeKick: 3, Interference: 33, Passing: 48, Strength: 66, Handling: 90}
	ext.BaseAttributes = &v
	saved, err := s.UpdateCatalogPlayer(ext.ID, ext.PlayerFields)
	check(t, err)
	if [5]int(saved.BaseStats) != [5]int{68, 11, 16, 22, 30} || saved.Rating != ext.Rating {
		t.Fatal(saved)
	}
	saved.BaseAttributes = nil
	saved.Skill = "速度"
	_, err = s.UpdateCatalogPlayer(ext.ID, saved.PlayerFields)
	check(t, err)
	check(t, Migrate(db))
	again, err := New(db, true).CatalogPlayer(ext.ID)
	check(t, err)
	if *again.BaseAttributes != v || again.AttributeSource != "edited" {
		t.Fatal(again)
	}
	again.BaseAttributes = nil
	again.BaseStats[0]++
	_, err = s.UpdateCatalogPlayer(ext.ID, again.PlayerFields)
	wantError(t, err, ErrConflict)
	report, err = previewAttributes(db)
	check(t, err)
	if len(report.Rollback) != 0 || len(report.Changes) != 935 {
		t.Fatal("reimport")
	}
}

func TestAttributeGrowthAndProduct(t *testing.T) {
	s, id, x := demoAccount(t)
	p := x.Players[0]
	row, err := s.CatalogPlayer(p.VersionID)
	check(t, err)
	row.BaseAttributes.Shooting = 200
	_, err = s.UpdateCatalogPlayer(row.ID, row.PlayerFields)
	check(t, err)
	check(t, s.SetGearAttributes("boots", attributes.Values{Shooting: 20}))
	check(t, s.db.Model(&p).Update("experience", 29000).Error)
	check(t, s.db.Create(&gameCard{OwnerID: id, VersionID: p.VersionID, Level: 9, PlayerID: &p.ID}).Error)
	g := x.Equipment[0]
	check(t, s.db.Model(&g).Updates(map[string]any{"gear_level": 9, "player_id": p.ID}).Error)
	got := snapshot(t, s, id).Players[0]
	if got.Attributes.Shooting != 332 || got.GearAttributes.Speed != 0 || got.Stats != got.Attributes.Summary() {
		t.Fatal(got)
	}
	product, err := cardProduct(s.db, Asset{Kind: "card"}, row.ID, 9, 0)
	check(t, err)
	if product.Attributes != *row.BaseAttributes || product.Stats != row.BaseAttributes.Summary() {
		t.Fatal(product)
	}
	trade := Trade{Product: product}
	check(t, s.db.Create(&trade).Error)
	row.BaseAttributes.Shooting = 0
	_, err = s.UpdateCatalogPlayer(row.ID, row.PlayerFields)
	check(t, err)
	var old Trade
	check(t, s.db.First(&old, trade.ID).Error)
	raw, err := json.Marshal(old)
	check(t, err)
	if old.Attributes.Shooting != 200 || strings.Contains(string(raw), "resist") {
		t.Fatal(string(raw))
	}
}

func TestAttributeFormation(t *testing.T) {
	slot := FormationSlotPreview{BonusPercent: [5]int{10, 20, 30, 40, 50}, ReductionPercent: [5]int{0, 0, 0, 0, 50}}
	slot.applyAttributes(attributes.Values{Shooting: 200, Tackling: 100, Passing: 100, Control: 100, Handling: 100})
	if slot.FinalAttributes != (attributes.Values{Shooting: 220, Tackling: 120, Passing: 130, Control: 140, Handling: 75}) || slot.FinalStats != slot.FinalAttributes.Summary() {
		t.Fatal(slot)
	}
}

func TestAttributeGearQuotes(t *testing.T) {
	s, id, x := demoAccount(t)
	shop, err := s.AdminSaveProduct("admin", "gear", ShopInput{Kind: "gear", GearKind: "boots", Stock: 2, UnitPrice: 30, Enabled: true})
	check(t, err)
	if shop.Attributes != attributes.Uniform([5]int{8, 0, 3, 4, 0}) {
		t.Fatal(shop)
	}
	v := attributes.Values{Speed: 24}
	check(t, s.SetGearAttributes("boots", v))
	var updated ShopProduct
	check(t, s.db.First(&updated, shop.ID).Error)
	if updated.Attributes != v || updated.QuoteVersion != shop.QuoteVersion+1 || updated.Stock != shop.Stock {
		t.Fatal(updated)
	}
	_, err = s.BuyProduct(id, "old", ShopPurchase{shop.ID, 1, shop.UnitPrice, shop.QuoteVersion})
	wantError(t, err, ErrConflict)
	g := x.Equipment[0]
	check(t, s.db.Model(&g).Update("gear_level", 9).Error)
	listing, err := s.CreateListing(id, "sell", ListingInput{Asset: Asset{Kind: "gear", InstanceID: g.ID}, Quantity: 1, UnitPrice: 30})
	check(t, err)
	if listing.Attributes != v.Equipment(9) || listing.Stats != listing.Attributes.Summary() {
		t.Fatal(listing)
	}
	wantError(t, s.SetGearAttributes("boots", attributes.Values{}), ErrConflict)
	buyer := marketBuyer(t, s, "buyer")
	trade, err := s.BuyListing(buyer, "new", Purchase{listing.ID, 1, listing.UnitPrice})
	check(t, err)
	if trade.Attributes != listing.Attributes {
		t.Fatal(trade)
	}
	check(t, s.SetGearAttributes("boots", attributes.Values{}))
	var history Trade
	check(t, s.db.First(&history, trade.ID).Error)
	if history.Attributes != listing.Attributes {
		t.Fatal(history)
	}
}

func TestAttributeLegacyQuotes(t *testing.T) {
	s, id, x := demoAccount(t)
	listing, err := s.CreateListing(id, "sell", ListingInput{Asset: Asset{Kind: "card", InstanceID: x.Cards[0].ID}, Quantity: 1, UnitPrice: 30})
	check(t, err)
	check(t, s.db.Exec("UPDATE game_listings SET attributes=NULL WHERE id=?", listing.ID).Error)
	old := Trade{Product: listing.Product}
	check(t, s.db.Create(&old).Error)
	check(t, s.db.Exec("UPDATE game_trades SET attributes=NULL WHERE id=?", old.ID).Error)
	check(t, Migrate(s.db))
	var quote Listing
	check(t, s.db.First(&quote, listing.ID).Error)
	var history Trade
	check(t, s.db.First(&history, old.ID).Error)
	if quote.Attributes != listing.Attributes || history.Attributes != (attributes.Values{}) || history.Stats != listing.Stats {
		t.Fatal(quote, history)
	}
}
