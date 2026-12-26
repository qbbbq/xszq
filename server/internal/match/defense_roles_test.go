package match

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
)

// Only three defenders near the play, with the option to open up a second lane.
func defenseDrill() *simulation {
	s := drill()
	s.defense = &defenseUnit{}
	s.pos = [14]point{
		{2, 20}, {10, 8}, {10, 32}, {20, 4}, {45, 10}, {20, 36}, {35, 20},
		{58, 20}, {42, 20}, {43, 17}, {51, 22}, {32, 4}, {32, 36}, {25, 30},
	}
	s.home = s.pos
	s.ball, s.outlet = s.pos[6], s.pos[6]
	s.next = 15000
	for i, p := range s.pos {
		s.positions[i] = p.wire()
		s.out[i] = i >= 11 || i > 0 && i < 4 || i == 5
	}
	s.Players[8].Attributes.Aggression = 300
	s.Players[9].Attributes.Tackling = 300
	s.Players[10].Attributes.Awareness = 300
	return s
}

func requireRole(t *testing.T, s *simulation, role string, want int) {
	t.Helper()
	got := -1
	for i, job := range s.defense.tasks {
		if job.role == role {
			if got >= 0 || i%7 == 0 || i/7 == s.last/7 {
				t.Fatalf("invalid %s: %d and %d", role, got, i)
			}
			got = i
		}
	}
	if got != want {
		t.Fatalf("%s: got %d, want %d; %+v", role, got, want, s.defense.tasks)
	}
}

func TestDefenseAttributes(t *testing.T) {
	for _, build := range []int{0, 60000} {
		for _, tc := range []struct {
			role string
			i    int
			low  func(*Player)
		}{
			{"press", 8, func(p *Player) { p.Attributes.Aggression = 20 }},
			{"lane", 9, func(p *Player) { p.Attributes.Tackling = 20 }},
			{"cover", 10, func(p *Player) { p.Attributes.Awareness = 20 }},
		} {
			a, b := defenseDrill(), defenseDrill()
			a.buildUntil, b.buildUntil = build, build
			tc.low(&b.Players[tc.i])
			a.move(200, a.ball, -1)
			b.move(200, b.ball, -1)
			requireRole(t, a, "press", 8)
			requireRole(t, a, "lane", 9)
			requireRole(t, a, "cover", 10)
			requireRole(t, b, tc.role, -1)
			if a.pos[tc.i].dist(b.pos[tc.i]) < .01 || a.pos[8].x >= 42 || a.pos[9].y >= 17 || a.pos[10].y >= 22 {
				t.Fatal("no independent response", tc.role, build, a.pos, b.pos)
			}
			if len(a.Events) != 0 || a.owner != 6 || a.buildUntil != build || a.cool != [14]int{} {
				t.Fatal("movement changed match facts")
			}
		}
	}
	s := defenseDrill()
	s.startEffect(8, 8, Effect{Scope: "self", Kind: "stat", Stat: 1, Percent: -95, Seconds: 1})
	s.move(200, s.ball, -1)
	requireRole(t, s, "press", -1)
}

func TestDefenseSpeed(t *testing.T) {
	for _, speed := range []int{10, 300} {
		s := defenseDrill()
		// Keep the outlet stationary, so its own run cannot close the gap.
		s.ms = 1
		s.home[4].x -= (s.ball.x - 30) * .48
		s.Players[9].Attributes.Speed = speed
		for range 4 {
			p := s.pos[9]
			maxStep := .2 * (4 + .02*s.effective(9).speed)
			s.move(200, s.ball, -1)
			requireRole(t, s, "lane", 9)
			if s.pos[9].dist(p) > maxStep+1e-9 {
				t.Fatal("speed budget", speed, p, s.pos[9])
			}
		}
		gap := math.Sqrt(laneDistance(s.positions[9], s.positions[6], s.positions[4])) / 100
		if (gap <= 1.15) != (speed == 300) {
			t.Fatal("same read, different arrival", speed, gap, s.pos[9])
		}
		t.Log("speed", speed, "distance to lane after 800 ms", gap)
	}
}

func TestDefenseHandoff(t *testing.T) {
	for _, reason := range []string{"out", "stun", "down", "drift", "beaten"} {
		s := defenseDrill()
		s.Players[9].Attributes.Aggression = 350
		s.move(200, s.ball, -1)
		requireRole(t, s, "press", 8)
		s.pos[9] = point{39, 21}
		switch reason {
		case "out":
			s.out[8] = true
		case "stun":
			s.startEffect(8, 8, Effect{Scope: "self", Kind: "stun", Seconds: 1})
		case "down":
			s.down[8] = s.ms + 500
		case "drift":
			s.drift[8] = s.ms + 500
		case "beaten":
			s.pos[8], s.velocity[8] = point{32, 20}, point{-5, 0}
		}
		p, v := s.pos[8], s.velocity[8]
		s.move(100, s.ball, -1)
		requireRole(t, s, "press", 9)
		requireRole(t, s, "cover", 10)
		switch reason {
		case "beaten":
			requireRole(t, s, "recover_run", 8)
			if s.velocity[8].x <= v.x || s.velocity[8].x >= 0 {
				t.Fatal("did not brake before turning", s.velocity[8])
			}
			for range 5 {
				s.move(200, s.ball, -1)
			}
			if s.velocity[8].x <= 0 {
				t.Fatal("no recovery run")
			}
		case "drift":
			if s.velocity[8] != v.mul(.8) || s.defense.tasks[8].role != "" {
				t.Fatal("inertia lost")
			}
		default:
			if s.pos[8] != p || s.defense.tasks[8].role != "" {
				t.Fatal(reason, s.pos[8])
			}
		}
	}
}

func TestDefensePriorityAndHold(t *testing.T) {
	s := defenseDrill()
	s.out[9], s.out[10] = true, true
	s.pos[6], s.pos[8] = point{48, 20}, point{52, 20}
	s.ball = s.pos[6]
	s.move(200, s.ball, -1)
	requireRole(t, s, "cover", 8)
	requireRole(t, s, "press", -1)
	requireRole(t, s, "lane", -1)
	s = defenseDrill()
	s.out[4], s.out[10] = true, true
	s.Players[9].Attributes = s.Players[8].Attributes
	s.home[9] = s.home[8]
	for _, tc := range []struct {
		ms   int
		x    float64
		want int
	}{{0, 42, 8}, {599, 38, 8}, {600, 41.4, 8}, {1200, 40, 9}, {1800, 42, 9}} {
		s.ms = tc.ms
		s.pos[8], s.pos[9] = point{42, 20}, point{tc.x, 20}
		s.velocity = [14]point{}
		s.move(1, s.ball, -1)
		requireRole(t, s, "press", tc.want)
	}
}

func TestDefenseCrossRoleHold(t *testing.T) {
	for _, ms := range []int{200, 600} {
		s := defenseDrill()
		s.out[11] = false
		s.pos[11] = point{44.35, 20}
		s.home[11] = s.pos[11]
		s.Players[9].Attributes.Aggression = 300
		s.Players[11].Attributes = s.Players[9].Attributes
		s.Players[11].Attributes.Tackling = 350
		s.move(1, s.ball, -1)
		requireRole(t, s, "lane", 9)
		s.ms, s.out[8] = ms, true
		s.move(1, s.ball, -1)
		requireRole(t, s, "lane", 9)
		requireRole(t, s, "press", 11)
	}
}

func TestDefenseNoUnforcedSwitch(t *testing.T) {
	s := defenseDrill()
	s.out[8] = true
	s.Players[9].Attributes.Aggression = 200
	s.move(200, s.ball, -1)
	requireRole(t, s, "press", -1)
	requireRole(t, s, "lane", 9)
	// The only lane runner enters pressing range. No threat changed, and
	// there was no presser to lose; proximity alone cannot break the hold.
	s.pos[9] = point{40, 17}
	s.move(200, s.ball, -1)
	requireRole(t, s, "lane", 9)
}

func TestDefenseReturnFromLock(t *testing.T) {
	s := defenseDrill()
	s.drift[8] = 330
	s.move(200, s.ball, -1)
	requireRole(t, s, "press", -1)
	p := s.pos[8]
	s.move(200, s.ball, -1)
	requireRole(t, s, "press", 8)
	if s.defense.tasks[8].since != 330 || s.pos[8].dist(p) > .07*5.6 || s.pos[8] == p {
		t.Fatal("did not respect split step", s.defense.tasks[8], p, s.pos[8])
	}
}

func TestDefenseRecoveryCompletes(t *testing.T) {
	s := defenseDrill()
	s.out[4], s.out[10] = true, true
	s.pos[8], s.pos[9], s.home[9] = point{36.05, 20}, point{33.49, 20}, point{25, 20}
	for i := range 24 {
		x := s.pos[9].x
		s.move(200, s.ball, -1)
		if s.pos[9].x < x-1e-8 || i >= 8 && s.pos[9].x <= s.ball.x {
			t.Fatal("oscillating behind ball", i, x, s.pos[9], s.defense.tasks[9])
		}
	}
}

func TestDefenseAlternateLane(t *testing.T) {
	s := defenseDrill()
	s.pos[6], s.pos[4] = point{20, 20}, point{27, 20}
	s.pos[8], s.pos[9], s.pos[10] = point{21.05, 20}, point{22, 20}, point{25, 21}
	s.home, s.ball = s.pos, s.pos[6]
	s.move(200, s.ball, -1)
	requireRole(t, s, "press", 8)
	requireRole(t, s, "lane", 10)
}

func TestDefenseMirrorProtection(t *testing.T) {
	for _, team := range []int{0, 1} {
		s := defenseDrill()
		a, j, i := team*7+6, team*7+4, (1-team)*7+1
		for k := range s.pos {
			s.out[k] = k != a && k != j && k != i && k != i+1
		}
		s.owner, s.last = a, a
		s.pos[a], s.pos[j], s.pos[i], s.pos[i+1] = point{14.1, 20}, point{19, 20}, point{18.1, 20}, point{16.1, 22.5}
		if team == 1 {
			for k := range s.pos {
				s.pos[k].x = 60 - s.pos[k].x
			}
		}
		s.ball = s.pos[a]
		s.Players[i].Attributes.Aggression = 80
		s.Players[i+1].Attributes.Aggression = 20
		s.move(1, s.ball, -1)
		requireRole(t, s, "press", -1)
	}
}

func TestDefenseNewRisk(t *testing.T) {
	s := defenseDrill()
	s.out[4], s.out[9], s.out[10] = true, true, true
	s.pos[6], s.pos[8] = point{41.9, 20}, point{52, 20}
	s.ball, s.home[8], s.attacking = s.pos[6], s.pos[8], true
	s.move(200, s.ball, -1)
	requireRole(t, s, "cover", -1)
	s.move(200, s.ball, -1)
	requireRole(t, s, "cover", 8)
}

func TestDefenseBackLineRisk(t *testing.T) {
	for _, protected := range []bool{false, true} {
		s := defenseDrill()
		s.out[9], s.out[10] = true, !protected
		s.move(200, s.ball, -1)
		if protected {
			requireRole(t, s, "press", 8)
		} else {
			requireRole(t, s, "press", -1)
		}
	}
}

func TestDefenseSpacing(t *testing.T) {
	s := defenseDrill()
	s.pos[6], s.pos[8], s.pos[9] = point{57.9, 20}, point{58.9, 22.5}, point{58.9, 17.5}
	s.ball, s.out[4], s.out[10] = s.pos[6], true, true
	s.move(100, s.ball, -1)
	a, b := s.defense.tasks[8], s.defense.tasks[9]
	if a.role == b.role || a.to.dist(b.to) < 1.45 {
		t.Fatal("competing primary runs", a, b)
	}
	s = defenseDrill()
	s.out[11], s.out[12] = false, false
	s.pos[11], s.pos[12] = point{49, 32}, point{47, 33}
	s.home[11], s.home[12] = point{46, 34}, point{46, 34}
	s.move(200, s.ball, -1)
	a, b = s.defense.tasks[11], s.defense.tasks[12]
	if a.role != "" || b.role != "" || a.to.dist(b.to) < 1.45 {
		t.Fatal("secondary runners did not yield", a, b)
	}
	side := point{38, .8}
	if got := openTarget(point{38, 0}, []point{side}); got.dist(side) < 1.45 || got != got.field() {
		t.Fatal("no room at touchline", got)
	}
}

func TestDefenseBraking(t *testing.T) {
	job := defenseTask{role: "press", to: point{36.05, 20}}
	for _, start := range []float64{37, 45, 36.06, 36.05} {
		p, v := point{start, 20}, point{-5.6, 0}
		for i := range 30 {
			next, vel := job.advance(p, v, 5.6, .2)
			if vel.dist(v) > 5.6/sprintSeconds*.2+1e-8 || next.dist(p) > 1.12+1e-8 {
				t.Fatal("instant brake", i, p, v, next, vel)
			}
			if start == 45 && next.x < job.to.x-1e-8 {
				t.Fatal("overshot stationary target despite ample braking distance", next)
			}
			p, v = next, vel
		}
		if p.dist(job.to) > .001 || v.dist(point{}) > .001 {
			t.Fatal("did not settle", p, v)
		}
	}
	for _, vx := range []float64{-5, 0, 5} {
		eta := arrivalTime(point{31.05, 20}, point{vx, 0}, job.to, 5.6)
		if eta <= 5/5.6 || vx < 0 && eta < 2 || vx > 0 && eta > 1 {
			t.Fatal("arrival ignores acceleration or turn", vx, eta)
		}
	}
}

func TestDefenseMirrorThreshold(t *testing.T) {
	for _, team := range []int{0, 1} {
		s := defenseDrill()
		a, i := team*7+6, (1-team)*7+1
		for j := range s.pos {
			s.out[j] = j != a && j != i
		}
		s.owner, s.last = a, a
		s.pos[a], s.pos[i] = point{15, 20}, point{19.44, 20}
		if team == 1 {
			s.pos[a].x, s.pos[i].x = 60-s.pos[a].x, 60-s.pos[i].x
		}
		s.ball = s.pos[a]
		s.Players[i].Attributes.Aggression = 80
		s.move(1, s.ball, -1)
		requireRole(t, s, "press", i)
	}
}

func TestDefenseMirrorAndRandom(t *testing.T) {
	a, b, old := defenseDrill(), defenseDrill(), defenseDrill()
	old.defense = nil
	for i, p := range a.pos {
		j := (i + 7) % 14
		b.Players[j], b.out[j] = a.Players[i], a.out[i]
		b.pos[j] = point{60 - p.x, p.y}
		b.home[j], b.positions[j] = b.pos[j], b.pos[j].wire()
	}
	b.owner, b.last, b.ball = 13, 13, b.pos[13]
	for range 14 {
		for _, s := range []*simulation{a, b, old} {
			s.move(200, s.ball, -1)
		}
		for i := 8; i <= 10; i++ {
			p := a.pos[i]
			if b.pos[i-7].dist(point{60 - p.x, p.y}) > 1e-8 || a.defense.tasks[i].role != b.defense.tasks[i-7].role {
				t.Fatal("mirror", i, a.ms, p, b.pos[i-7])
			}
		}
		if a.smart != old.smart || a.pos[4] != old.pos[4] || a.pos[7] != old.pos[7] || a.rng.Uint64() != old.rng.Uint64() {
			t.Fatal("changed awareness, random stream, support or keeper")
		}
	}
}

func TestDefenseFlight(t *testing.T) {
	s := defenseDrill()
	s.move(200, s.ball, -1)
	if job := s.defense.tasks[9]; job.target != 4 || job.to.y >= 17 {
		t.Fatal("expected visible runner", job)
	}
	s.out[5], s.pos[5], s.pos[4] = false, point{50, 30}, point{28, 7}
	s.pos[9] = point{43, 23}
	s.move(60, s.ball, -1)
	if job := s.defense.tasks[9]; job.role != "lane" || job.target != 5 || job.to.y <= 23 {
		t.Fatal("did not switch with threat", job)
	}
	// The passer actually plays across the middle, not towards the predicted runner.
	s.owner = -1
	s.defense.beginPass(s.ball, point{49, 20}, s.ms, 1400)
	s.move(60, point{49, 20}, 5)
	requireRole(t, s, "press", -1)
	// The old presser is now directly in the path. Don't privilege the player
	// who anticipated the wrong pass.
	requireRole(t, s, "lane", 8)
	if to := s.defense.tasks[8].to; to.y != 20 || to.x < 35 || to.x > 49 {
		t.Fatal("not on actual segment", to)
	}
	s.pos[8], s.pos[9], s.pos[10] = point{36, 20}, point{56, 20}, point{39, 20}
	s.ms += 800
	s.ball = point{43.6, 20}
	s.move(60, point{49, 20}, 5)
	requireRole(t, s, "lane", -1)
	if s.owner != -1 || len(s.Events) > 0 {
		t.Fatal("assignment awarded possession")
	}
}

func TestDefenseFlightEndpoint(t *testing.T) {
	for _, duration := range []int{811, 250} {
		s := defenseDrill()
		s.out[8], s.out[10], s.owner = true, true, -1
		s.ball, s.pos[9] = point{30, 20}, point{44, 20}
		s.defense.beginPass(s.ball, point{42, 20}, 0, duration)
		s.move(60, point{42, 20}, 4)
		if duration == 250 {
			requireRole(t, s, "lane", -1)
		} else {
			requireRole(t, s, "lane", 9)
			if to := s.defense.tasks[9].to; to != (point{42, 20}) {
				t.Fatal("target on extension", to)
			}
		}
	}
}

func TestDefensePassContact(t *testing.T) {
	// Identical direct-interception skill and protected pass. Only the player's
	// speed changes. Neither an assignment nor the skill can replace contact.
	for _, speed := range []int{10, 300} {
		s := defenseDrill()
		s.ms, s.out[8] = 1, true
		s.pos[10] = point{49, 30} // Keep the receiver onside without blocking the lane.
		s.pos[6], s.pos[4], s.pos[9] = point{30, 20}, point{44, 20}, point{36, 23.8}
		s.ball, s.home = s.pos[6], s.pos
		s.Players[6].Active, s.Players[9].Active = true, true
		s.Players[6].SkillRule = SkillRule{Trigger: "pass", Play: PlayRule{Safe: true}}
		s.Players[9].SkillRule = SkillRule{Trigger: "intercept", DirectChance: 100, Cooldown: 10}
		s.Players[9].Attributes.Speed = speed
		for range 2 {
			s.move(200, s.ball, -1)
			requireRole(t, s, "lane", 9)
		}
		s.send(4, s.pos[4], s.effective(6), "")
		if len(s.Events) != 2 || s.Events[0].Kind != "pass_start" || *s.defense != (defenseUnit{}) {
			t.Fatal("unexpected pass state", s.Events, s.defense)
		}
		e := s.Events[1]
		if speed == 10 {
			if s.owner != 4 || e.Kind != "pass" || s.ready[9] != 0 {
				t.Fatal("late run awarded interception", e)
			}
		} else if s.owner != 9 || e.Kind != "intercept" || e.Detail != "pass" || e.Skill == "" || s.pos[9].dist(s.ball) > 1.15 {
			t.Fatal("no legal contact", e, s.pos[9], s.ball)
		}
		t.Log("speed", speed, e.Kind, "at", e.MS, "ms, owner", s.owner)
	}
}

func TestDefenseBoundaries(t *testing.T) {
	for _, mode := range []string{"loose", "shot", "rebound", "dead", "turnover"} {
		s := defenseDrill()
		s.move(200, s.ball, -1)
		receiver := -1
		switch mode {
		case "dead":
			s.stop("corner", 0, point{60, 0})
		case "turnover":
			s.buildUntil = 10000
			s.take(8)
			if s.buildUntil != 10000 {
				t.Fatal("clock reset")
			}
		default:
			s.owner = -1
			s.shotInFlight = mode == "shot"
			if mode == "rebound" {
				receiver = 4
			}
			old := *s
			g := *s.game
			old.game, old.defense = &g, nil
			old.move(60, s.pos[4], receiver)
			s.move(60, s.pos[4], receiver)
			if s.pos != old.pos || s.velocity != old.velocity {
				t.Fatal("overrode", mode)
			}
		}
		if *s.defense != (defenseUnit{}) {
			t.Fatal("stale tasks", mode, s.defense)
		}
	}
}

func defenseMatch(clubs [2]string, p [14]Player, seed uint32) Report {
	return simulateMatch(clubs, p, seed, nil, ConflictPolicy{}, [2]SetPieces{}, &defenseUnit{})
}

func TestDefenseIsolation(t *testing.T) {
	p := detailedLineup()
	old := Simulate(clubs, p, 12)
	b, err := json.Marshal(old)
	if err != nil || len(b) != 310737 || len(old.Events) != 1096 || old.Score != [2]int{} || old.Shots != [2]int{11, 4} || old.Saves != [2]int{1, 7} {
		t.Fatal("old baseline changed", len(b), len(old.Events), old.Score, old.Shots, old.Saves)
	}
	r := defenseMatch(clubs, p, 12)
	if r.Motion != nil || reflect.DeepEqual(old, r) || !reflect.DeepEqual(r, defenseMatch(clubs, p, 12)) || !reflect.DeepEqual(old, Simulate(clubs, p, 12)) {
		t.Fatal("not isolated or reproducible")
	}
	prev := r.Events[0]
	for _, e := range r.Events {
		for i, pos := range e.Positions {
			if math.Sqrt(laneDistance(pos, prev.Positions[i], prev.Positions[i]))/100 > 5.6*float64(e.MS-prev.MS)/1000+.1 {
				t.Fatal("teleport", i, prev.MS, e.MS)
			}
		}
		prev = e
	}
	if prev.Kind != "end" || prev.MS != 2*halfMS {
		t.Fatal("incomplete", prev)
	}
}
