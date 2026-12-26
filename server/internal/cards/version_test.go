package cards

import "testing"

func TestVersions(t *testing.T) {
	for i, q := range []Quality{Green, Purple, Orange, Veteran, Legend, Red, Quality(7), Quality(8)} {
		if int(q) != i+1 {
			t.Errorf("quality %d, want %d", q, i+1)
		}
	}
	for i := 0; i <= 255; i++ {
		q := Quality(i)
		if q.ShowFace() != (i >= 2 && i <= 8) {
			t.Errorf("unexpected ShowFace for quality %d", i)
		}
		if CanAdd(nil, Version{1, 10, "A", q}) != (i >= 1 && i <= 8) {
			t.Errorf("unexpected CanAdd for quality %d", i)
		}
	}

	existing := []Version{{1, 10, "A", Green}, {2, 10, "B", Legend}, {3, 10, "C", Red}}
	for _, tc := range []struct {
		name string
		v    Version
		want bool
	}{
		{"zero ID", Version{0, 10, "D", Green}, false},
		{"zero player", Version{4, 0, "D", Green}, false},
		{"empty code", Version{4, 10, "", Green}, false},
		{"global ID collision", Version{3, 20, "D", Legend}, false},
		{"same player and code", Version{4, 10, "B", Red}, false},
		{"other player same code", Version{4, 20, "B", Legend}, true},
		{"first purple", Version{4, 10, "D", Purple}, true},
		{"another legend", Version{4, 10, "D", Legend}, true},
		{"another red", Version{4, 10, "D", Red}, true},
	} {
		if got := CanAdd(existing, tc.v); got != tc.want {
			t.Errorf("%s: CanAdd = %t, want %t", tc.name, got, tc.want)
		}
	}

	for _, first := range []Quality{Purple, Orange, Veteran} {
		prior := []Version{{1, 10, "A", first}}
		for next := Green; next <= Quality(8); next++ {
			want := true
			if CanAdd(prior, Version{2, 10, "B", next}) != want {
				t.Errorf("after quality %d, adding %d: want %t", first, next, want)
			}
			if !CanAdd(prior, Version{2, 20, "B", next}) {
				t.Errorf("quality %d should not block %d for another player", first, next)
			}
		}
	}
}
