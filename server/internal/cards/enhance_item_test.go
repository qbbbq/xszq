package cards

import "testing"

func TestEnhancementItemQuality(t *testing.T) {
	main := Card{ID: 1, Owner: 2, Version: 3, Level: 8}
	for q := Green; q <= Supreme; q++ {
		for item := 0; item <= 110; item++ {
			plan, ok := EnhanceWithItem(2, main, q, item, true, 1, 1000, 999)
			if ok != (item == 101 || item == 102) || ok && plan != (Change{Level: 9, ConsumeMaterial: true}) {
				t.Fatal(q, item, plan, ok)
			}
		}
	}
}
