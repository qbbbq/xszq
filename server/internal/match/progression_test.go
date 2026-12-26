package match

import "testing"

func TestProgressionBalance(t *testing.T) {
	checkBalance(t, func(c [2]string, p [14]Player, seed uint32) Report {
		return SimulateWithProgression(c, p, seed, nil, ConflictPolicy{}, [2]SetPieces{})
	})
}

func TestOpeningProgression(t *testing.T) {
	var crossed, total, shots, delay int
	for seed := uint32(1); seed <= 10; seed++ {
		r := SimulateWithProgression(clubs, detailedLineup(), seed, nil, ConflictPolicy{}, [2]SetPieces{})
		start := -1
		for _, e := range r.Events {
			if e.Kind == "kickoff" {
				start = e.MS
				total++
			}
			if e.Kind == "shot" && e.MS%halfMS < 120000 {
				shots++
			}
			if start < 0 || (e.Kind != "pass_start" && e.Kind != "shot" && e.Kind != "dribble") || attackX(e.Actor/7, e.Ball[0]) < 550 {
				continue
			}
			delay += e.MS - start
			if e.MS-start <= 60000 {
				crossed++
			}
			start = -1
		}
	}
	t.Logf("within minute %d/%d, mean delay %dms, early shots %d", crossed, total, delay/total, shots)
	if crossed*4 < total*3 || shots == 0 {
		t.Fatal("开球后未及时进入对方半场或始终没有早期射门")
	}
}
