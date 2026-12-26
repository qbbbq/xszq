package game

import (
	"slices"
	"testing"
)

func TestDrawBuckets(t *testing.T) {
	for _, bp := range [][]int{{6000, 3500, 300, 0, 100, 100}, {3000, 5000, 1500, 500}, {6000, 3500, 200, 100, 100, 100}} {
		got := make([]int, len(bp))
		for i := 0; i < 10000; i++ {
			got[drawBucket(bp, i)]++
		}
		if !slices.Equal(got, bp) {
			t.Fatal(got)
		}
		end := 0
		for i, n := range bp {
			end += n
			if n > 0 && (drawBucket(bp, end-n) != i || drawBucket(bp, end-1) != i) {
				t.Fatal(i, end)
			}
		}
	}
}

func TestDrawCompile(t *testing.T) {
	db := database(t)
	for _, key := range []string{"orange", "veteran"} {
		options, err := drawOptions(db, key, nil, false)
		check(t, err)
		c := initialDraw(key, options)
		p, err := compileDraw(c, options)
		check(t, err)
		counts := []int{31, 41, 1, 0, 1, 1}
		bp := []int{6000, 3500, 300, 0, 100, 100}
		if key == "veteran" {
			counts = []int{13, 26, 7, 1}
			bp = []int{3000, 5000, 1500, 500}
		}
		if !slices.Equal(p.bp, bp) {
			t.Fatal(p.bp)
		}
		for _, failAt := range []int{1, 2} {
			calls := 0
			_, err := p.pick(func(n int) (int, error) {
				calls++
				if calls == failAt {
					return 0, errInternal
				}
				return 0, nil
			})
			wantError(t, err, errInternal)
		}
		ticket := 0
		for i, ids := range p.ids {
			if len(ids) != counts[i] {
				t.Fatalf("%s %d: %v", key, i, ids)
			}
			for j, id := range ids {
				if i < 4 && (id == 103 || id == drawCR) {
					t.Fatal(id)
				}
				calls := 0
				got, err := p.pick(func(n int) (int, error) {
					calls++
					if calls == 1 && n == 10000 {
						return ticket, nil
					}
					if n != len(ids) {
						t.Fatal(n)
					}
					return j, nil
				})
				check(t, err)
				if got != id || calls != 2 {
					t.Fatal(got)
				}
			}
			ticket += bp[i]
		}
		if key != "orange" {
			continue
		}
		for i, change := range []func(*DrawConfig){
			func(c *DrawConfig) { c.Name = " " },
			func(c *DrawConfig) { c.SinglePrice = 0 },
			func(c *DrawConfig) { c.TenPrice = -1 },
			func(c *DrawConfig) { c.TenPrice = walletMaxBalance + 1 },
			func(c *DrawConfig) { c.Bands[0].BP-- },
			func(c *DrawConfig) { c.Bands[0].BP++ },
			func(c *DrawConfig) { c.Bands[0].Min = 79 },
			func(c *DrawConfig) { c.Bands[1].Min = 84 },
			func(c *DrawConfig) { c.Bands[1].Max = 84 },
			func(c *DrawConfig) { c.Bands[3].Max = 100 },
			func(c *DrawConfig) { c.Bands[2].BP = 200; c.Bands[3].BP = 100 },
			func(c *DrawConfig) { c.Specials[0] = c.Specials[1] },
			func(c *DrawConfig) { c.Specials[0].BP = -1; c.Specials[1].BP = 201 },
			func(c *DrawConfig) { c.VersionIDs = append(c.VersionIDs, 103) },
			func(c *DrawConfig) { c.VersionIDs = append(c.VersionIDs, 1000002) },
			func(c *DrawConfig) { c.VersionIDs = c.VersionIDs[:len(c.VersionIDs)-1] },
		} {
			bad := initialDraw(key, options)
			change(&bad)
			if _, err := compileDraw(bad, options); err == nil {
				t.Fatal(i)
			}
		}
		for _, rating := range []int{79, 80, 84, 85, 89, 90, 94, 95, 99, 100} {
			opt := slices.Clone(options)
			opt = append(opt, DrawOption{VersionID: 9000000, Rating: rating, Quality: 3})
			cfg := initialDraw(key, opt)
			got, err := compileDraw(cfg, opt)
			if rating < 80 || rating >= 100 {
				if err == nil {
					t.Fatal(rating)
				}
				continue
			}
			check(t, err)
			if !slices.Contains(got.ids[(rating-80)/5], uint64(9000000)) {
				t.Fatal(rating)
			}
		}
	}
}
