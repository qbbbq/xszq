package game

import "testing"

func TestDrawReport(t *testing.T) {
	s, id := drawFixture(t, 3000)
	f := DrawFilter{OwnerID: id, Club: "club", Username: "drawone", Pool: "orange", Revision: 1, Page: 1, PageSize: 50}
	in := DrawInput{Op: "single", Pool: f.Pool, Revision: 1}
	r, err := s.Draw(id, "one", in)
	check(t, err)
	stats, err := s.DrawStats(f)
	check(t, err)
	if stats.Cost != 100 || stats.Awards != 0 || len(stats.Items) != 0 {
		t.Fatal(stats)
	}
	slot := 0
	in.Op = "choose"
	in.RoundID = r.RoundID
	in.Slot = &slot
	_, err = s.Draw(id, "pick", in)
	check(t, err)
	ten := DrawInput{Op: "ten", Pool: f.Pool, Revision: 1, LastRoundID: r.RoundID}
	for range 2 {
		r, err = s.Draw(id, "ten", ten)
		check(t, err)
	}
	cfg, err := s.DrawConfig(f.Pool)
	check(t, err)
	cfg.SinglePrice = 120
	_, err = s.PublishDraw("ops", cfg)
	check(t, err)
	_, err = s.Draw(id, "new", DrawInput{Op: "single", Pool: f.Pool, Revision: 2, LastRoundID: r.RoundID})
	check(t, err)
	stats, err = s.DrawStats(f)
	check(t, err)
	if stats.Cost != 1100 || stats.Awards != 11 {
		t.Fatal(stats)
	}
	got := map[uint64]int64{}
	for _, item := range stats.Items {
		if item.Revision != 1 || item.Pool != "orange" {
			t.Fatal(item)
		}
		got[item.VersionID] += item.Count
	}
	page, err := s.DrawRecords(f)
	check(t, err)
	if page.Total != 2 || page.Cost != 1100 {
		t.Fatal(page)
	}
	for _, row := range page.Items {
		var w gameWalletEntry
		check(t, s.db.First(&w, row.WalletEntryID).Error)
		if w.Delta != -row.Cost || w.Source != "shop_draw" || w.OwnerID != id {
			t.Fatal(w)
		}
		for _, card := range row.Cards {
			var saved gameCard
			check(t, s.db.First(&saved, card.CardID).Error)
			if saved.VersionID != card.VersionID || saved.OwnerID != id {
				t.Fatal(card)
			}
			got[card.VersionID]--
		}
	}
	for _, n := range got {
		if n != 0 {
			t.Fatal(got)
		}
	}
	f.To = page.Items[1].At
	stats, err = s.DrawStats(f)
	check(t, err)
	if stats.Cost != 0 || stats.Awards != 0 {
		t.Fatal(stats)
	}
	f.To = 0
	f.OwnerID++
	page, err = s.DrawRecords(f)
	check(t, err)
	if page.Total != 0 {
		t.Fatal(page)
	}
}
