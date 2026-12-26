package match

import (
	"bytes"
	"encoding/json"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
)

func tracedDrill() *simulation {
	s := defenseDrill()
	s.defense.trace = &defenseTrace{}
	return s
}

func traceJSON(t *testing.T, r Report) []byte {
	t.Helper()
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func checkTrace(t *testing.T, r Report) {
	t.Helper()
	m := r.Motion
	if m == nil || m.Version != 1 || len(m.Segments)+len(m.Attempts) == 0 {
		t.Fatal("missing trace")
	}
	var end, after [14]int
	for _, seg := range m.Segments {
		i := seg.Actor
		if i < 0 || i >= 14 || i%7 == 0 || seg.StartMS < end[i] || seg.EndMS <= seg.StartMS || seg.EndMS > 2*halfMS || seg.StartMS < halfMS && seg.EndMS > halfMS {
			t.Fatal("time or actor", seg)
		}
		if target := seg.Target; target != nil && (*target < 0 || *target >= 14 || *target/7 == i/7) {
			t.Fatal("target", seg)
		}
		switch seg.Role {
		case "press", "lane", "cover", "recover_run":
		default:
			t.Fatal("role", seg)
		}
		last := seg.StartMS - 1
		for _, p := range seg.Points {
			if p[0] <= last || p[0] > seg.EndMS || p[1] < 0 || p[1] > 1000 || p[2] < 0 || p[2] > 600 {
				t.Fatal("path", seg)
			}
			last = p[0]
		}
		end[i] = seg.EndMS
	}
	for _, a := range m.Attempts {
		i := a.Actor
		if i < 0 || i >= 14 || i%7 == 0 || a.MS < after[i] || a.MS >= 2*halfMS || a.Kind != "reach" && a.Kind != "late" {
			t.Fatal("attempt", a)
		}
		after[i] = a.MS + 1
		if a.EventIndex == nil {
			continue
		}
		if *a.EventIndex < 0 || *a.EventIndex >= len(r.Events) || a.Kind != "reach" {
			t.Fatal("index", a)
		}
		e := r.Events[*a.EventIndex]
		if e.MS != a.MS || !(e.Kind == "intercept" && (e.Detail == "pass" || e.Detail == "tackle") && e.Actor == i || e.Kind == "dribble" && e.Target == i) {
			t.Fatal("wrong result", a, e)
		}
	}
}

func TestDefenseTraceRuns(t *testing.T) {
	s := tracedDrill()
	s.ms = 1
	s.home[4].x -= 2.4
	frames := map[int][14][2]int{1: s.positions}
	for range 6 {
		s.move(200, s.ball, -1)
		frames[s.ms] = s.positions
	}
	s.stop("corner", 0, point{60, 0})
	s.move(200, s.ball, -1)
	r := s.replay()
	checkTrace(t, r)
	if len(r.Events) != 0 || len(r.Motion.Attempts) != 0 || len(r.Motion.Segments) != 3 {
		t.Fatal("invented fact or failed merge", r.Motion)
	}
	for _, seg := range r.Motion.Segments {
		want := map[int]string{8: "press", 9: "lane", 10: "cover"}
		if seg.Role != want[seg.Actor] || seg.StartMS != 1 || seg.EndMS != 1201 || len(seg.Points) < 2 || seg.Target == nil {
			t.Fatal("lost key run", seg)
		}
		for _, p := range seg.Points {
			if frames[p[0]][seg.Actor] != [2]int{p[1], p[2]} {
				t.Fatal("not an actual position", p)
			}
		}
	}
	if !reflect.DeepEqual(r.Motion, s.replay().Motion) {
		t.Fatal("packing modified the recorder")
	}
}

func TestDefenseTraceBreaks(t *testing.T) {
	s := tracedDrill()
	s.ms = halfMS - 200
	s.move(200, s.ball, -1)
	s.half, s.limit = 1, 2*halfMS
	s.move(200, s.ball, -1)
	s.drift[8] = s.ms + 90
	s.move(200, s.ball, -1)
	s.down[8] = s.ms + 800
	s.move(200, s.ball, -1)
	r := s.replay()
	checkTrace(t, r)
	var spans [][2]int
	for _, seg := range r.Motion.Segments {
		if seg.Actor == 8 {
			spans = append(spans, [2]int{seg.StartMS - halfMS, seg.EndMS - halfMS})
		}
	}
	if !reflect.DeepEqual(spans, [][2]int{{-200, 0}, {0, 200}, {290, 400}}) {
		t.Fatal("crossed a whistle or lock", spans)
	}
}

func TestDefenseTraceDuel(t *testing.T) {
	for _, kind := range []string{"direct", "ordinary", "beaten", "card", "control", "locked", "cooldown", "too_far", "block"} {
		t.Run(kind, func(t *testing.T) {
			s := tracedDrill()
			s.pos[8] = s.ball.add(point{1, 0})
			s.positions[8] = s.pos[8].wire()
			s.Players[8].Active = true
			s.Players[8].Attributes.Aggression = 400
			s.Players[8].SkillRule = SkillRule{Trigger: "intercept", DirectChance: 100}
			switch kind {
			case "card":
				s.Players[6].VersionID = 103
				s.Players[6].Bonds = []BondSkill{testBond("genius", 103)}
				s.Players[6].Resistance = 0
				s.Players[8].SkillRule.RedBP = 10000
				s.Players[8].SkillRule.Effects = &EffectSet{{Kind: "down", Scope: "opponent", Seconds: 1}}
			case "beaten", "ordinary":
				s.Players[8].Active = false
				s.Players[8].Attributes.Tackling = 0
				if kind == "ordinary" {
					s.Players[8].Attributes.Tackling = 600
				}
			case "control":
				s.Players[8].Resistance = 0
				s.Players[6].Active = true
				s.Players[6].SkillRule = SkillRule{Trigger: "dribble", Control: &DribbleControl{Target: "opponent", Kind: "freeze", Timing: "before", Chance: 100, Seconds: 1}}
			case "locked":
				s.down[8] = 1000
			case "cooldown":
				s.cool[8] = 1
			case "too_far":
				s.pos[8].x += .46
			}
			if kind == "block" {
				s.blockShot(8, 6, true)
			} else {
				s.duel()
			}
			r := s.replay()
			switch kind {
			case "locked", "cooldown", "too_far", "block", "control":
				if r.Motion != nil || kind == "control" && (s.can(8) || r.Events[0].Kind != "dribble") {
					t.Fatal("no defensive attempt here", r.Motion, r.Events)
				}
				return
			}
			checkTrace(t, r)
			index := 0
			if kind == "card" {
				index = 1
				if r.Events[0].Kind != "bond" || r.Events[len(r.Events)-1].Kind != "foul" || s.dead == nil || !s.out[8] {
					t.Fatal("expected same-ms bond, touch and foul", r.Events)
				}
			}
			e := r.Events[index]
			if (e.Kind == "dribble") != (kind == "beaten") || kind == "ordinary" && e.Skill != "" || s.cool[8] != 1800 {
				t.Fatal(kind, e)
			}
			if !reflect.DeepEqual(r.Motion.Attempts, []MotionAttempt{{Actor: 8, MS: 0, Kind: "reach", EventIndex: &index}}) {
				t.Fatal("wrong link", r.Motion.Attempts)
			}
		})
	}
}

func tracePass(t *testing.T, speed int, mode string) Report {
	t.Helper()
	s := tracedDrill()
	s.ms, s.out[8] = 1, true
	s.pos[10] = point{49, 30}
	s.pos[6], s.pos[4], s.pos[9] = point{30, 20}, point{44, 20}, point{36, 23.8}
	s.ball, s.home = s.pos[6], s.pos
	s.Players[6].Active, s.Players[9].Active = true, true
	s.Players[6].SkillRule = SkillRule{Trigger: "pass", Play: PlayRule{Safe: true, Aim: 15}}
	s.Players[9].SkillRule = SkillRule{Trigger: "intercept", DirectChance: 100, Cooldown: 10}
	s.Players[9].Attributes.Speed = speed
	steps := 2
	if mode == "away" {
		steps = 1
		s.velocity[9] = point{0, 4.2}
	}
	if mode == "stationary" {
		s.pos[9].y = 20
	}
	for range steps {
		s.move(200, s.ball, -1)
		requireRole(t, s, "lane", 9)
	}
	aim := s.pos[4]
	switch mode {
	case "wrong":
		aim = point{36, 1}
	case "short":
		aim = point{32, 20}
	case "locked":
		s.down[9] = s.ms + 2000
	case "stationary":
		if s.pos[9] != (point{36, 20}) {
			t.Fatal("not stationary")
		}
		s.Players[9].Active = false
	case "early_cut":
		s.out[8], s.pos[8] = false, point{32, 20}
		s.Players[8].Active = true
		s.Players[8].SkillRule = SkillRule{Trigger: "intercept", DirectChance: 100}
	case "remote_skip", "remote_cooldown", "remote_success", "remote_holder":
		s.Players[9].SkillRule.Live = &LiveSkill{Chance: 10000}
		s.Players[9].SkillRule.Play = PlayRule{Mode: "lane", Radius: 600}
		if mode == "remote_holder" {
			s.Players[9].SkillRule.Play = PlayRule{Mode: "holder", Radius: 800}
		}
		if mode == "remote_skip" || mode == "remote_cooldown" {
			s.Players[6].SkillRule.Play.Unstoppable = true
		}
		if mode == "remote_cooldown" {
			s.ready[9] = 5000
		}
	case "protected":
		s.Players[6].SkillRule.Play.Unstoppable = true
	case "ordinary_miss":
		s.rng = rand.New(rand.NewPCG(11, 7))
		s.Players[6].Active, s.Players[9].Active = false, false
		s.Players[9].Attributes.Tackling = 0
	}
	s.send(4, aim, s.effective(6), "")
	r := s.replay()
	checkTrace(t, r)
	if mode == "protected" && (s.owner != 4 || s.assist[4].Aim != 15 || s.ready[9] != 0) {
		t.Fatal("skill or assist leak", r.Events)
	}
	return r
}

func TestDefenseTraceActualRun(t *testing.T) {
	for _, mode := range []string{"away", "stationary", "early_cut", "remote_skip", "remote_cooldown", "remote_success", "remote_holder"} {
		t.Run(mode, func(t *testing.T) {
			r := tracePass(t, 10, mode)
			a := r.Motion.Attempts
			e := r.Events[1]
			switch mode {
			case "early_cut":
				if e.Kind != "intercept" || e.Actor != 8 || len(a) != 1 || a[0].Actor != 8 || a[0].Kind != "reach" {
					t.Fatal("unused part of flight", e, a)
				}
			case "remote_cooldown", "remote_skip":
				if e.Kind != "pass" || len(a) != 1 || a[0].Kind != "late" || a[0].Actor != 9 {
					t.Fatal("skipped skill is not an attempt", e, a)
				}
			case "remote_success", "remote_holder":
				if e.Kind != "intercept" || e.Actor != 9 || e.Skill == "" || len(a) > 0 {
					t.Fatal("remote interception is not a physical reach", e, a)
				}
			default:
				if e.Kind != "pass" || len(a) > 0 {
					t.Fatal("no approach to corridor", e, a)
				}
			}
		})
	}
}

func TestDefenseTraceYieldAfterArrival(t *testing.T) {
	s := tracedDrill()
	s.ms = 1
	s.pos[6], s.pos[4], s.pos[9] = point{30, 20}, point{44, 20}, point{38, 23.8}
	s.pos[10], s.pos[8], s.drift[8] = point{49, 30}, point{41, 20}, 2001
	s.ball, s.home = s.pos[6], s.pos
	s.home[9] = point{38, 32}
	s.Players[9].Attributes.Speed, s.Players[8].Attributes.Tackling = 300, 400
	s.Players[6].Active = true
	s.Players[6].SkillRule = SkillRule{Trigger: "pass", Play: PlayRule{Safe: true}}
	for range 10 {
		s.move(200, s.ball, -1)
		requireRole(t, s, "lane", 9)
	}
	if s.pos[9].dist(point{38, 20}) > .05 {
		t.Fatal("did not arrive before kick", s.pos[9])
	}
	s.send(4, s.pos[4], s.effective(6), "")
	r := s.replay()
	checkTrace(t, r)
	if !slices.ContainsFunc(r.Motion.Segments, func(seg MotionSegment) bool { return seg.Actor == 8 && seg.Role == "lane" && seg.StartMS == 2001 }) {
		t.Fatal("expected handoff", r.Motion.Segments)
	}
	if len(r.Motion.Attempts) != 0 {
		t.Fatal("arrived then yielded, not late", r.Motion.Attempts)
	}
}

func TestDefenseTracePass(t *testing.T) {
	for _, tc := range []struct {
		speed      int
		mode, kind string
	}{{10, "slow", "late"}, {300, "fast", "reach"}, {300, "ordinary_miss", "reach"}, {300, "protected", ""}, {10, "wrong", ""}, {10, "short", ""}, {10, "locked", ""}} {
		t.Run(tc.mode, func(t *testing.T) {
			r := tracePass(t, tc.speed, tc.mode)
			m := r.Motion
			if len(m.Segments) == 0 || m.Segments[0].Actor != 9 || m.Segments[0].Role != "lane" || m.Segments[0].StartMS != 1 {
				t.Fatal("lost anticipation", m)
			}
			if tc.kind == "" {
				if len(m.Attempts) != 0 {
					t.Fatal("invented attempt", m.Attempts)
				}
				return
			}
			if len(m.Attempts) != 1 || m.Attempts[0].Actor != 9 || m.Attempts[0].Kind != tc.kind {
				t.Fatal("attempt count or kind", m, r.Events)
			}
			a := m.Attempts[0]
			if a.MS <= r.Events[0].MS || a.MS > r.Events[1].MS || (a.EventIndex != nil) != (tc.mode == "fast") || (r.Events[1].Kind == "pass") != (tc.mode != "fast") {
				t.Fatal("attempt timestamp or result", a, r.Events)
			}
			t.Log(tc.mode, a.MS, r.Events[1].Kind, r.Events[1].MS)
		})
	}
}

func TestDefenseTracePacking(t *testing.T) {
	line := [][3]int{{0, 100, 250}, {100, 110, 250}, {200, 120, 250}, {300, 130, 250}, {400, 140, 250}}
	turn := [][3]int{{0, 100, 250}, {100, 110, 250}, {200, 120, 250}, {300, 120, 250}, {400, 110, 250}}
	r := Report{Events: []Event{{MS: 0}, {MS: 400}}}
	tr := &defenseTrace{}
	for i, path := range map[int][][3]int{8: line, 9: turn} {
		r.Events[0].Positions[i] = [2]int{100, 250}
		r.Events[1].Positions[i] = [2]int{path[4][1], 250}
	}
	for n := 1; n < len(line); n++ {
		tr.run(8, defenseTask{role: "cover", target: 0}, line[n-1], line[n])
		tr.run(9, defenseTask{role: "lane", target: 4}, turn[n-1], turn[n])
		tr.run(10, defenseTask{role: "recover_run", target: 4}, turn[n-1], turn[n])
	}
	tr.attempt(9, 300, "reach", -1)
	base := traceJSON(t, r)
	r.Motion = tr.pack(&r, 600000)
	checkTrace(t, r)
	m := r.Motion
	if len(m.Segments) != 3 || len(m.Segments[0].Points) != 0 || *m.Segments[0].Target != 0 || !reflect.DeepEqual(m.Segments[1].Points, turn[2:4]) {
		t.Fatal("missing turn/stop or redundant linear path", m)
	}
	full := len(traceJSON(t, r))
	r.Motion = nil
	for budget := full; budget >= len(base); budget-- {
		got := tr.pack(&r, budget)
		if !reflect.DeepEqual(got, tr.pack(&r, budget)) {
			t.Fatal("unstable trim")
		}
		if budget == full && !reflect.DeepEqual(got, m) || budget == full-1 && (len(got.Segments) != 3 || len(got.Segments[2].Points) != 0) {
			t.Fatal("remove secondary path before dropping entire segment", got)
		}
		if budget >= full-100 && (got == nil || !reflect.DeepEqual(got.Attempts, m.Attempts) || !slices.ContainsFunc(got.Segments, func(seg MotionSegment) bool { return reflect.DeepEqual(seg, m.Segments[1]) })) {
			t.Fatal("dropped critical path or failed attempt", got)
		}
		r.Motion = got
		if got != nil {
			checkTrace(t, r)
		}
		if len(traceJSON(t, r)) > budget {
			t.Fatal("over budget", budget)
		}
		r.Motion = nil
		if !bytes.Equal(base, traceJSON(t, r)) {
			t.Fatal("mutated facts")
		}
	}
}

func TestDefenseTraceIsolation(t *testing.T) {
	p := detailedLineup()
	p[6].VersionID, p[6].Bonds = 103, []BondSkill{testBond("genius", 103)}
	play := func() Report {
		return simulateMatch(clubs, p, 12, nil, ConflictPolicy{}, [2]SetPieces{}, &defenseUnit{trace: &defenseTrace{}})
	}
	r := play()
	checkTrace(t, r)
	full := traceJSON(t, r)
	if len(full) > 600000 || !bytes.Equal(full, traceJSON(t, play())) {
		t.Fatal("not bounded or deterministic", len(full))
	}
	t.Log("bytes", len(full), "segments", len(r.Motion.Segments), "attempts", len(r.Motion.Attempts))
	r.Motion = nil
	if !bytes.Equal(traceJSON(t, r), traceJSON(t, defenseMatch(clubs, p, 12))) {
		t.Fatal("recording changed main report")
	}
}
