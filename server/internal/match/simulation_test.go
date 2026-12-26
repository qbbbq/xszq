package match

import (
	"math"
	"math/rand/v2"
	"testing"
)

func drill() *simulation {
	s := &simulation{game: &game{precise: true, Report: Report{Players: detailedLineup()}, owner: 6, rng: rand.New(rand.NewPCG(11, 7))}, last: 6, limit: halfMS}
	for i := range s.pos {
		s.pos[i] = point{5, 2}
		s.Players[i].Active = false
	}
	s.pos[6] = point{45, 20}
	s.pos[7] = point{58, 20}
	s.ball = s.pos[6]
	s.home = s.pos
	for i, p := range s.pos {
		s.positions[i] = p.wire()
	}
	return s
}

func TestAttributeKeeperContact(t *testing.T) {
	s := drill()
	s.Players[6].Active = true
	s.Players[6].SkillRule.OnTargetBonus = 100
	s.Players[7].Active = true
	s.Players[7].SkillRule.DirectSave = 100
	s.shootBall(s.effective(6), "", false, 0)
	shot, save := s.Events[0], s.Events[1]
	if !save.DirectSave || save.MS <= shot.MS || save.Ball[0] >= 1000 || save.Ball[0] > save.Positions[7][0] || shot.Aim[0] != 1000 {
		t.Fatal(shot, save)
	}
	if shot.Speed != 79 || s.Saves[1] != 1 {
		t.Fatal(shot)
	}
	if save.Detail == "held" && s.challenge < s.next {
		t.Fatal("held ball vulnerable to tackle")
	}
}

func TestAttributeAssistSurvivesFailedTackle(t *testing.T) {
	s := drill()
	s.assist[6] = PlayRule{Goal: 25}
	s.emit("dribble", 6, 9, "")
	s.emit("inertia", 9, 9, "")
	if s.assist[6].Goal != 25 {
		t.Fatal("same possession lost assist")
	}
}

func TestBuildUpClock(t *testing.T) {
	s := drill()
	s.last = 8
	s.take(6)
	if s.next < 5000 || s.ms != 0 {
		t.Fatal("instant transition", s.next, s.ms)
	}
	s.drift[8] = 1000
	s.velocity[8] = point{2, 0}
	start := s.pos[8]
	s.move(stepMS, s.ball, -1)
	if s.ms != stepMS || s.pos[8].x <= start.x || s.pos[8].x >= start.x+.4 || s.can(8) {
		t.Fatal("inertia skipped")
	}
	s = drill()
	s.last = 7
	s.followUp = true
	s.take(6)
	if s.next > 1500 {
		t.Fatal("rebound must remain live")
	}
}

func TestLooseBallArrival(t *testing.T) {
	for _, first := range []int{6, 13} {
		s := drill()
		s.owner = -1
		s.ball = point{30, 20}
		s.last = 7
		s.pos[first] = point{30.4, 20}
		s.pos[19-first] = point{29.1, 20}
		s.chase()
		if s.owner != first {
			t.Fatal("wrong runner", s.owner, first)
		}
	}
}

func TestCounterWindowAndFlight(t *testing.T) {
	s := drill()
	s.last = 8
	s.take(6)
	until := s.buildUntil
	s.take(8)
	if s.buildUntil != until {
		t.Fatal("turnovers postponed release")
	}
	s.ms = until + 1
	s.second = s.ms / 1000
	s.take(6)
	if s.next-s.ms != 1500 || s.buildUntil != until {
		t.Fatal("counter window lost")
	}
	s.ms = until + counterWindowMS
	s.second = s.ms / 1000
	s.take(8)
	if s.buildUntil < s.ms+buildMinMS {
		t.Fatal("no reorganization")
	}
	s = drill()
	s.regroup()
	s.pos[4] = point{30, 20}
	s.Players[6].Active = true
	s.Players[6].SkillRule = SkillRule{Trigger: "pass", Play: PlayRule{Safe: true}}
	s.send(4, s.pos[4], s.effective(6), "")
	// 15 m at 14.8 m/s, with up to 0.95 m early reception.
	if s.owner != 4 || s.ms < 949 || s.ms > 1014 {
		t.Fatal("flight changed by build-up", s.ms, s.owner)
	}
}

func TestAttributeStatusPressure(t *testing.T) {
	s := drill()
	s.startEffect(6, 6, Effect{Scope: "self", Kind: "stat", Stat: 0, Percent: 50, Seconds: 2})
	for i := 8; i < 14; i++ {
		s.pos[i] = s.ball
		s.Players[i].Attributes.Interference = 400
	}
	v := s.pressured(6)
	if math.Abs(v.shoot-48) > .001 || v.speed != 120 || v.free != 120 || v.ball != 80 || v.pass != 32 || v.mind != 32 {
		t.Fatal(v)
	}
	for i := 8; i < 14; i++ {
		s.drift[i] = 1500
	}
	if s.pressured(6).shoot != 120 {
		t.Fatal("drift still interferes")
	}
	s.startEffect(6, 8, Effect{Scope: "opponent", Kind: "freeze", Seconds: 50})
	if s.stateAt(8, 0).frozen {
		t.Fatal("resistance")
	}
	s.Players[8].Resistance = 0
	s.startEffect(6, 8, Effect{Scope: "opponent", Kind: "freeze", Seconds: 50})
	p := s.pos[8]
	s.move(200, s.ball, -1)
	if s.pos[8] != p || s.can(8) {
		t.Fatal("freeze")
	}
}

func TestAttributeDeadBall(t *testing.T) {
	for _, c := range []struct {
		p        point
		indirect bool
		kind     string
		team     int
	}{{point{61, 20}, true, "goal_kick", 1}, {point{61, 10}, false, "goal_kick", 1}, {point{-1, 13}, false, "corner", 1}, {point{14, 41}, false, "throw_in", 1}} {
		s := drill()
		s.owner = -1
		if !s.ballStep(60, c.p, c.p, -1, c.indirect) || s.dead == nil || s.dead.kind != c.kind || s.dead.team != c.team || s.Score != [2]int{} {
			t.Fatal(c, s.dead)
		}
	}
	for _, c := range []struct {
		x        float64
		indirect bool
		kind     string
	}{{45, false, "direct_free_kick"}, {53, false, "penalty"}, {53, true, "indirect_free_kick"}} {
		s := drill()
		s.pos[6].x = c.x
		s.foul(8, 6, c.indirect)
		if s.dead.kind != c.kind {
			t.Fatal(c)
		}
		for s.dead != nil && s.ms < 30000 {
			s.restartPlay()
		}
		if len(s.Events) < 3 || s.Events[1].Kind != c.kind {
			t.Fatal(c, s.Events)
		}
	}
}

func TestAttributePassSkillAndContact(t *testing.T) {
	for _, allow := range []bool{true, false} {
		s := drill()
		s.policy.AllowTackle = allow
		s.pos[4] = point{30, 20}
		s.pos[8] = point{40, 20}
		s.Players[6].Active = true
		s.Players[6].SkillRule = SkillRule{Trigger: "pass", Play: PlayRule{Safe: true, Unstoppable: true, Aim: 15}}
		s.Players[8].Active = true
		s.Players[8].SkillRule = SkillRule{Trigger: "intercept", DirectChance: 100, Cooldown: 300}
		s.send(4, s.pos[4], s.effective(6), "")
		if s.Events[0].Kind != "pass_start" || s.Events[0].Skill != s.Players[6].Skill || s.Events[1].MS <= 0 || allow && s.Events[1].Skill != s.Players[8].Skill || !allow && s.Events[1].Skill != "" {
			t.Fatal(s.Events)
		}
		if allow && (s.owner != 8 || s.ready[8] != s.Events[1].MS+300000) || !allow && (s.owner != 4 || s.assist[4].Aim != 15) {
			t.Fatal(allow, s.Events)
		}
	}
}

func TestAttributeSpecials(t *testing.T) {
	for _, kind := range []string{"goal", "rewind", "domain"} {
		s := drill()
		s.Players[6].Active = true
		s.Players[6].SkillRule.Special.Flying = 100
		if kind == "rewind" {
			s.Players[9].Active = true
			s.Players[9].SkillRule = SkillRule{Live: &LiveSkill{Chance: 10000}, Special: Special{Rewind: 100}}
		}
		if kind == "domain" {
			s.startDomain(1, 100)
			s.policy.BlockDirect = true
		}
		s.shootBall(s.effective(6), "", false, 0)
		if s.Events[1].Kind != kind {
			t.Fatal(kind, s.Events)
		}
	}
	s := drill()
	s.Players[4].Active = true
	s.Players[4].SkillRule = SkillRule{Live: &LiveSkill{}, Rebound: ReboundRule{Chance: 10000, Save: true}}
	if !s.skillRebound(6, "save") || s.reboundReady[4] < 2700000 || !s.Events[1].Rebound || s.Shots[0] != 1 {
		t.Fatal(s.Events)
	}
}

func TestSpillRecoveryAndLockedSkills(t *testing.T) {
	s := drill()
	s.last = 7
	s.followUp = true
	s.owner = -1
	s.chase()
	if s.owner != 6 || !s.followUp {
		t.Fatal("spill lost rebound", s.Events)
	}
	s.shootBall(s.effective(6), "", false, 0)
	if !s.Events[1].Rebound {
		t.Fatal("unmarked second shot")
	}
	s = drill()
	s.Players[8].Active = true
	s.Players[8].SkillRule = SkillRule{Live: &LiveSkill{Chance: 10000}, Special: Special{Rewind: 100}}
	s.down[8] = 2000
	s.award(6, 7, false)
	if s.Score[0] != 1 {
		t.Fatal("down player reversed goal")
	}
}

func TestAttributeWallAndPenalty(t *testing.T) {
	s := drill()
	for _, c := range []struct {
		d         float64
		low, high int
	}{{16, 4, 4}, {20, 3, 4}, {25, 2, 3}, {30, 1, 2}, {35, 0, 1}} {
		r := restart{kind: "direct_free_kick", spot: point{60 - c.d, 20}}
		s.setup(&r, 6)
		if r.wall < c.low || r.wall > c.high {
			t.Fatal(c, r.wall)
		}
	}
	for i := 8; i < 14; i++ {
		s.out[i] = true
	}
	r := restart{kind: "direct_free_kick", spot: s.ball}
	s.setup(&r, 6)
	if r.wall != 0 {
		t.Fatal("unavailable wall")
	}
	hits := 0
	for range 10000 {
		if s.placement(0, 0, true) != 0 {
			hits++
		}
	}
	if hits < 5800 || hits > 6200 {
		t.Fatal("penalty counted miss twice", hits)
	}
}
