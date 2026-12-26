package match

import "testing"

func TestLineupSimulation(t *testing.T) {
	var players [14]Player
	var shape Shape
	for i := range players {
		role := "DF"
		if i%7 == 0 {
			role = "GK"
		} else if i > 8 {
			role = "FW"
		}
		players[i] = Player{Name: role, Position: role}
		shape[i] = Place{Row: i % 7 / 5, Column: i % 7 % 5}
	}
	shape[2] = Place{Row: 0, Column: 2}
	shape[9] = shape[2]
	for seed := range uint32(50) {
		r := SimulateLineup([2]string{"六后卫", "五前锋"}, players, seed, shape)
		if r.Events[0].Actor != 2 || r.Events[0].Positions[9][0] >= r.Events[0].Positions[8][0] || r.Events[len(r.Events)-1].Kind != "end" {
			t.Fatal(r.Events[0])
		}
		for _, e := range r.Events {
			if e.Kind == "pass" && (e.Actor == e.Target || e.Actor/7 != e.Target/7 || e.Actor == 7 && e.Target != 8) {
				t.Fatal(e)
			}
			for _, p := range e.Positions {
				if p[0] < 0 || p[0] > 1000 || p[1] < 0 || p[1] > 600 {
					t.Fatal(p)
				}
			}
		}
	}
}
