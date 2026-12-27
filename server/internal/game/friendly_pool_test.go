package game

import (
	"bytes"
	"encoding/json"
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"football/internal/cards"
	"gorm.io/gorm"
)

func TestFriendlyPoolPortraitManifest(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "client", "assets", "portraits")
	entries, err := os.ReadDir(dir)
	check(t, err)
	files := map[string]bool{}
	for _, e := range entries {
		files[e.Name()] = e.Type().IsRegular()
	}
	rows, err := UnifiedCatalog()
	check(t, err)
	checked := map[string]bool{}
	// The public repository distributes the fallback PNG, not the optional portrait library.
	// Keep the ordinary local test strict; only a declared public build may omit files.
	public := os.Getenv("FOOTBALL_PUBLIC_ASSETS") == "1"
	if !files["face_default.png"] {
		t.Fatal("public fallback portrait missing")
	}
	for _, r := range rows {
		name := r.PortraitFile
		if !unifiedPortraitPattern.MatchString(name) || r.PortraitDefault != (name == "face_default.png") {
			t.Fatalf("version %d: invalid portrait %q default=%v", r.VersionID, name, r.PortraitDefault)
		}
		if !files[name] && public {
			name = "face_default.png"
		}
		if !checked[name] {
			data, err := os.ReadFile(filepath.Join(dir, name))
			check(t, err)
			if _, err := png.Decode(bytes.NewReader(data)); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			checked[name] = true
		}
	}
	t.Logf("%d versions, %d distinct PNGs", len(rows), len(checked))
}

func TestFriendlyPoolQuality(t *testing.T) {
	counts := [9]int{}
	for roll := 0; roll < 1000; roll++ {
		q := friendlyQuality(roll)
		counts[q]++
	}
	for roll, want := range map[int]cards.Quality{0: 1, 599: 1, 600: 7, 867: 7, 868: 2, 967: 2, 968: 3, 997: 3, 998: 4, 999: 4} {
		if friendlyQuality(roll) != want {
			t.Fatal(roll)
		}
	}
	if counts != [9]int{1: 600, 7: 268, 2: 100, 3: 30, 4: 2} {
		t.Fatal(counts)
	}
}

func TestFriendlyPoolSeedAndSnapshot(t *testing.T) {
	db := database(t)
	pool, err := loadFriendlyPool(db)
	check(t, err)
	if len(pool) != 5 {
		t.Fatal(len(pool))
	}
	for q, versions := range pool {
		t.Logf("quality %d: %d versions", q, len(versions))
	}
	rolls := []int{599, 600, 868, 997, 998}
	call := 0
	round, err := pool.draw(func(n int) (int, error) {
		i := call / 2
		call++
		if call%2 == 1 {
			if n != 1000 {
				t.Fatal(n)
			}
			return rolls[i], nil
		}
		if n != len(pool[friendlyQuality(rolls[i])]) {
			t.Fatal(n)
		}
		return n - 1, nil
	})
	check(t, err)
	for i, card := range round {
		versions := pool[friendlyQuality(rolls[i])]
		if card != versions[len(versions)-1] || card.VersionID == 0 || card.Name == "" || card.Quality != friendlyQuality(rolls[i]) {
			t.Fatal(card)
		}
	}
	raw, err := json.Marshal(round)
	check(t, err)
	t.Log(string(raw))
	check(t, db.Model(&gameVersion{}).Where("id = ?", round[0].VersionID).Update("name", "changed").Error)
	var restored [5]friendlyCandidate
	check(t, json.Unmarshal(raw, &restored))
	if restored != round {
		t.Fatal(string(raw))
	}
	check(t, db.Transaction(func(tx *gorm.DB) error {
		check(t, tx.Exec("PRAGMA query_only = ON").Error)
		_, err := drawFriendlyRound(tx)
		return err
	}))
}

func TestFriendlyPoolSmallCatalog(t *testing.T) {
	db := emptyUnifiedDB(t)
	check(t, db.AutoMigrate(&gameVersion{}, &gameVersionProfile{}, &gameSourceBinding{}))
	rows, err := UnifiedCatalog()
	check(t, err)
	seen := map[cards.Quality]bool{}
	for _, r := range rows {
		v, p := sourceRows(r)
		if seen[v.Quality] || r.PortraitDefault {
			continue
		}
		if v.Quality != cards.Orange && v.Quality != cards.Veteran {
			continue
		}
		check(t, db.Create(&v).Error)
		check(t, db.Create(&p).Error)
		check(t, db.Create(&gameSourceBinding{SourceID: r.SourceID, VersionID: v.ID}).Error)
		seen[v.Quality] = true
	}
	for _, q := range []cards.Quality{cards.Green, cards.Blue, cards.Purple, cards.Orange, cards.Veteran, cards.Legend, cards.Red, cards.Supreme} {
		id := 9000000 + uint64(q)
		v := gameVersion{ID: id, PlayerID: id, Code: "custom", Quality: q, Name: "Custom", Position: "MF"}
		p := gameVersionProfile{VersionID: id, Positions: []string{"MF"}, Rating: 50, PortraitFile: "114.png"}
		check(t, db.Create(&v).Error)
		check(t, db.Create(&p).Error)
	}
	pool, err := loadFriendlyPool(db)
	check(t, err)
	if len(pool) != 5 {
		t.Fatal(pool)
	}
	for q, versions := range pool {
		if len(versions) != 1 || (versions[0].Name == "Custom") != (q != cards.Orange && q != cards.Veteran) {
			t.Fatal(q, versions)
		}
	}
}

func TestFriendlyPoolReplacementAndFailure(t *testing.T) {
	pool, err := loadFriendlyPool(database(t))
	check(t, err)
	for range 2 {
		round, err := pool.draw(func(int) (int, error) { return 0, nil })
		check(t, err)
		for _, c := range round {
			if c != pool[cards.Green][0] {
				t.Fatal(round)
			}
		}
	}
	failure := errors.New("random failed")
	calls := 0
	round, err := pool.draw(func(int) (int, error) {
		calls++
		if calls == 10 {
			return 0, failure
		}
		return 0, nil
	})
	if !errors.Is(err, failure) || round != [5]friendlyCandidate{} {
		t.Fatal(round, err)
	}
}

func TestFriendlyPoolExclusionsAndRollback(t *testing.T) {
	db := database(t)
	pool, err := loadFriendlyPool(db)
	check(t, err)
	for q, versions := range pool {
		id := versions[0].VersionID
		err := db.Transaction(func(tx *gorm.DB) error {
			check(t, tx.Model(&gameVersion{}).Where("quality = ? AND id <> ?", q, id).Update("tombstoned", true).Error)
			switch q {
			case cards.Orange, cards.Veteran:
				other := pool[cards.Orange][0]
				if q == cards.Orange {
					other = pool[cards.Veteran][0]
				}
				for _, name := range []string{"", "missing.png", "face_default.png", other.PortraitFile} {
					check(t, tx.Model(&gameVersionProfile{}).Where("version_id = ?", id).Update("portrait_file", name).Error)
					if _, err := drawFriendlyRound(tx); !errors.Is(err, errFriendlyPoolEmpty) {
						t.Fatalf("quality %d accepted %q: %v", q, name, err)
					}
				}
				check(t, tx.Model(&gameVersionProfile{}).Where("version_id = ?", id).Updates(map[string]any{"portrait_file": versions[0].PortraitFile, "portrait_default": true}).Error)
			case cards.Blue:
				check(t, tx.Delete(&gameVersionProfile{}, "version_id = ?", id).Error)
			case cards.Purple:
				check(t, tx.Model(&gameSourceBinding{}).Where("version_id = ?", id).Update("tombstoned", true).Error)
			default:
				check(t, tx.Model(&gameVersion{}).Where("id = ?", id).Update("tombstoned", true).Error)
			}
			_, err := drawFriendlyRound(tx)
			return err
		})
		if !errors.Is(err, errFriendlyPoolEmpty) {
			t.Fatalf("quality %d: %v", q, err)
		}
		restored, err := loadFriendlyPool(db)
		check(t, err)
		if len(restored[q]) != len(versions) {
			t.Fatal("transaction did not roll back")
		}
	}
}
