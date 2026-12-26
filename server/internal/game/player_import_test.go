package game

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"football/internal/attributes"
)

func importFixture(t *testing.T) (*Service, PlayerImportRequest) {
	db := database(t)
	check(t, migratePlayerImports(db))
	row := ImportRow{Source: "local", ExternalID: "01", Date: "2026-12-24", Name: "测试甲", Country: "日本", Club: "测试队", Positions: []string{"CF"}, Rating: 80, Quality: 2, BaseAttributes: attributes.Uniform([5]int{90, 80, 75, 80, 30}), Estimated: []string{"speed", "free_kick"}}
	other := row
	other.Name, other.ExternalID, other.Quality = "测试乙", "02", 3
	return New(db, true), PlayerImportRequest{Key: "a5f97c2e-a20f-45ed-b092-12c976c80587", Rows: []ImportRow{row, other}}
}

func TestPlayerImportAdmission(t *testing.T) {
	s, in := importFixture(t)
	old, err := s.CreateCatalogPlayer(catalogInput())
	check(t, err)
	for _, change := range []func(*ImportRow){
		func(r *ImportRow) { r.Club = strings.Repeat("队", 65) }, func(r *ImportRow) { r.Club = "队\x00" },
		func(r *ImportRow) { r.ExternalID = "" }, func(r *ImportRow) { r.Date = "2026-02-30" }, func(r *ImportRow) { r.Positions = nil },
		func(r *ImportRow) { r.Name, r.Country = old.Name, old.Country }, func(r *ImportRow) { r.Quality = 5 }, func(r *ImportRow) { r.Quality = 6 }, func(r *ImportRow) { r.Quality = 8 },
		func(r *ImportRow) { r.Retired = true }, func(r *ImportRow) { r.Estimated = []string{"rating"} }, func(r *ImportRow) { r.Estimated = []string{"speed", "speed"} },
		func(r *ImportRow) { r.ExternalID = " 01 " }, func(r *ImportRow) { r.Name = in.Rows[0].Name },
	} {
		original := in.Rows[1]
		change(&in.Rows[1])
		items, err := s.PreviewPlayerImports(in)
		check(t, err)
		if len(items) != 2 || items[1].Error == "" {
			t.Fatal(in, items)
		}
		if _, err := s.ImportPlayers(in); err == nil {
			t.Fatal(in)
		}
		in.Rows[1] = original
	}
	got, err := s.CatalogPlayer(old.ID)
	check(t, err)
	if !reflect.DeepEqual(got, old) {
		t.Fatal(got)
	}
	in.Rows[1].Quality, in.Rows[1].Retired, in.Rows[1].Rating = 4, true, 85
	_, err = s.ImportPlayers(in)
	check(t, err)
}

func TestPlayerImportEmptyClubAndRestart(t *testing.T) {
	s, in := importFixture(t)
	in.Rows[0].Club, in.Rows[1].Club = "", " \t "
	preview, err := s.PreviewPlayerImports(in)
	check(t, err)
	if len(preview) != 2 || preview[0].Error != "" || preview[1].Error != "" {
		t.Fatal(preview)
	}
	out, err := s.ImportPlayers(in)
	check(t, err)
	check(t, Migrate(s.db))
	restarted := New(s.db, true)
	for i, item := range preview {
		p, err := restarted.CatalogPlayer(out.IDs[i])
		check(t, err)
		if p.ID != item.ID || p.Club != "" {
			t.Fatal(p.ID, p.Club)
		}
	}
}

func TestPlayerImportAtomicReplay(t *testing.T) {
	s, in := importFixture(t)
	items, err := s.PreviewPlayerImports(in)
	check(t, err)
	check(t, s.db.Exec(`CREATE TRIGGER reject_second BEFORE INSERT ON game_versions WHEN NEW.name='测试乙' BEGIN SELECT RAISE(ABORT,'rollback'); END`).Error)
	if _, err = s.ImportPlayers(in); err == nil {
		t.Fatal("expected failure")
	}
	history, err := s.PlayerImports()
	check(t, err)
	if history == nil || len(history) != 0 {
		t.Fatal(history)
	}
	check(t, s.db.Exec(`DROP TRIGGER reject_second`).Error)
	out, err := s.ImportPlayers(in)
	check(t, err)
	if len(out.IDs) != 2 || out.IDs[0] != items[0].ID || out.IDs[1] != items[1].ID {
		t.Fatal(out)
	}
	p, err := s.CatalogPlayer(out.IDs[0])
	check(t, err)
	if p.Skill != "" || p.Code != items[0].Code || p.AttributeSource != "estimated" || *p.BaseAttributes != in.Rows[0].BaseAttributes {
		t.Fatal(p)
	}
	replay, err := s.ImportPlayers(in)
	check(t, err)
	history, err = s.PlayerImports()
	check(t, err)
	if !reflect.DeepEqual(out, replay) || !reflect.DeepEqual(history, []PlayerImportResult{out}) {
		t.Fatal(history, replay)
	}
	in.Rows[0].Edited = true
	if _, err = s.ImportPlayers(in); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	in.Key = "63047a1e-4af6-49cc-b274-9311358e0331"
	in.Rows[0].Name = "改名"
	in.Rows[1].ExternalID = "03"
	items, err = s.PreviewPlayerImports(in)
	check(t, err)
	if items[0].Error == "" || items[1].Error == "" {
		t.Fatal(items)
	}
	if _, err = s.ImportPlayers(in); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
}

func TestPlayerImportConcurrentReplay(t *testing.T) {
	s, in := importFixture(t)
	results := make(chan error, 2)
	for range 2 {
		go func() { _, err := s.ImportPlayers(in); results <- err }()
	}
	for range 2 {
		check(t, <-results)
	}
	history, err := s.PlayerImports()
	check(t, err)
	if len(history) != 1 {
		t.Fatal(history)
	}
}

func TestPlayerImportBatchLimit(t *testing.T) {
	s, in := importFixture(t)
	row := in.Rows[0]
	row.Estimated = []string{}
	in.Rows = nil
	for i := range 101 {
		row.ExternalID = fmt.Sprint(i)
		row.Name = "批量" + row.ExternalID
		in.Rows = append(in.Rows, row)
	}
	if _, err := s.ImportPlayers(in); err != ErrInvalid {
		t.Fatal(err)
	}
	in.Rows = in.Rows[:100]
	out, err := s.ImportPlayers(in)
	check(t, err)
	if len(out.IDs) != 100 {
		t.Fatal(out)
	}
}
