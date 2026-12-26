package match

import "testing"

func TestPassCastAtKick(t *testing.T) {
	for _, resist := range []int{0, 10000} {
		s := drill()
		s.ms = 1990
		s.second = 1
		s.pos[4] = point{30, 20}
		s.pos[8] = point{40, 20}
		s.positions[4] = s.pos[4].wire()
		s.positions[8] = s.pos[8].wire()
		s.Players[6].Active = true
		s.Players[6].SkillRule = SkillRule{Trigger: "pass", Cooldown: 3, Bonus: 10, Play: PlayRule{Safe: true, Order: "lane", Control: "freeze", Count: 1, Radius: 100, Seconds: 1, Aim: 15}}
		s.Players[8].Active = true
		s.Players[8].Resistance = resist
		s.Players[8].SkillRule = SkillRule{Trigger: "intercept", DirectChance: 100}
		s.send(4, s.pos[4], s.effective(6), "")
		if s.Events[0].Skill != s.Players[6].Skill || s.Events[1].Skill == s.Players[6].Skill {
			t.Fatal(s.Events)
		}
		if resist == 0 && (s.owner != 4 || len(s.Statuses) != 1 || s.assist[4].Aim != 15) || resist != 0 && (s.owner != 8 || s.assist[4].Aim != 0) {
			t.Fatal(resist, s.Events, s.Statuses)
		}
		for _, at := range []int{4989, 4990} {
			s.ms = at
			s.second = at / 1000
			_, name := s.bonus(6, "pass")
			if (name != "") != (at == 4990) {
				t.Fatal("cooldown", at)
			}
		}
	}
}

func TestFractionalStatus(t *testing.T) {
	s := drill()
	s.ms = 1990
	s.second = 1
	s.startEffect(8, 8, Effect{Scope: "self", Kind: "freeze", Seconds: 1})
	s.startEffect(8, 8, Effect{Scope: "self", Kind: "stat", Stat: 0, Percent: 100, Seconds: 1})
	s.move(900, s.ball, -1)
	if s.can(8) || s.effective(8).speed < 150 {
		t.Fatal("expired before 2990", s.Statuses)
	}
	p := s.pos[8]
	s.move(200, s.ball, -1)
	if !s.can(8) || s.effective(8).speed > 80 || s.pos[8] == p || s.pos[8].dist(p) > .56 {
		t.Fatal("step must split on expiry", s.pos[8], p)
	}
}

func TestFirstCrossing(t *testing.T) {
	for _, c := range []struct {
		from, to, hit point
		kind          string
	}{{point{59.9, 39.5}, point{60.5, 40.1}, point{60, 39.6}, "goal_kick"}, {point{59.5, 39.9}, point{60.1, 40.5}, point{59.6, 40}, "throw_in"}, {point{59.9, 23.5}, point{60.5, 24.1}, point{60, 23.6}, "kickoff"}, {point{59.9, 23.8}, point{60.5, 23.2}, point{60, 23.7}, "goal_kick"}} {
		s := drill()
		s.ball = c.from
		s.deflect(6, c.to)
		if s.dead == nil || s.dead.kind != c.kind || s.ball.dist(c.hit) > 1e-8 || s.ms != 16 {
			t.Errorf("%v: ball=%v at %d restart=%+v", c, s.ball, s.ms, s.dead)
		}
	}
}

func TestOffsideAtKick(t *testing.T) {
	for _, kind := range []string{"", "goal_kick", "throw_in", "corner"} {
		s := drill()
		s.pos[4] = point{52, 20}
		s.Players[6].Active = true
		s.Players[6].SkillRule = SkillRule{Trigger: "pass", Play: PlayRule{Safe: true}}
		s.send(4, s.pos[4], s.effective(6), kind)
		if kind == "" {
			if s.dead == nil || s.dead.team != 1 || s.dead.kind != "indirect_free_kick" || s.dead.spot != s.pos[4] || s.Events[1].Actor != 4 {
				t.Fatal(s.Events, s.dead)
			}
		} else if s.dead != nil || s.owner != 4 {
			t.Fatal(kind, s.Events)
		}
	}
}

func TestReplayClock(t *testing.T) {
	s := drill()
	s.ms = 1990
	s.second = 1
	s.startEffect(6, 6, Effect{Scope: "self", Kind: "stat", Stat: 1, Percent: 10, Seconds: 1})
	s.startTransfer(6, 8, TransferRule{Stat: 0, Percent: 25, Seconds: 1, From: "opponent", To: "self", Ratio: 100}, &activation{})
	s.projectTransfers()
	s.incident(10, "yellow")
	s.Players[8].Active = true
	s.Players[8].SkillRule = SkillRule{Trigger: "mark", Live: &LiveSkill{Chance: 10000}, Play: PlayRule{Mode: "offball", Radius: 150}}
	s.markOffBall(6)
	s.startDomain(0, 1)
	s.protect(6, &DribbleProtection{Seconds: 1})
	if s.domainEnd[0] != 2990 || s.protectedUntil[6] != 2990 || s.ready[8] != 2701990 {
		t.Fatal(s.domainEnd, s.protectedUntil, s.ready)
	}
	s.ms = 2989
	s.second = 2
	if s.effective(6).speed < 99 {
		t.Fatal("transfer expired")
	}
	s.ms++
	if s.effective(6).speed > 80 {
		t.Fatal("transfer still active")
	}
	r := s.replay()
	interval := [2]int{1990, 2990}
	if len(r.StatusMS) != 2 || r.StatusMS[0] != interval || len(r.TransferMS) != 1 || r.TransferMS[0] != interval || len(r.MarkMS) != 1 || r.MarkMS[0] != 1990 || len(r.IncidentMS) != 1 || r.IncidentMS[0] != 1990 || r.Statuses[0].Start != 1 || r.Statuses[0].End != 2 {
		t.Fatal(r.StatusMS, r.TransferMS, r.MarkMS, r.IncidentMS)
	}
}
