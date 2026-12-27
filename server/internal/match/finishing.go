package match

import (
	"math"
	"math/rand/v2"
	"strings"
)

func rawSaveRate(reaction, position, difficulty, kph float64) float64 {
	actual := 40 + (difficulty-40)*200/(200+position)
	return .75 + .003*reaction - .003*actual - .0025*kph
}

// Preserve the exact clamp and arithmetic of V0–V3 kickoffs.
func saveRate(reaction, position, difficulty, kph float64) float64 {
	return min(.98, max(.02, rawSaveRate(reaction, position, difficulty, kph)))
}

// Only the ordinary save roll is tapered. Reaction beyond 200 still helps,
// but tends to 300 effective points. The second knee keeps shot placement
// and power relevant instead of flattening all four zones at 98%.
func balancedSaveRate(reaction, position, difficulty, kph float64) float64 {
	if extra := reaction - 200; extra > 0 {
		reaction = 200 + 100*extra/(100+extra)
	}
	rate := rawSaveRate(reaction, position, difficulty, kph)
	if extra := rate - .92; extra > 0 {
		rate = .92 + .06*extra/(.06+extra)
	}
	return max(.02, rate)
}

func (s *simulation) placement(x float64, bonus int, penalty bool) int {
	onPenalty := curve(x, 60, 75, 86, 92, 96, 98, 99)
	x = max(50, x)
	miss := curve(x-50, 35, 25, 18, 12, 8, 5, 3, 2)
	on := 1 - miss
	if penalty {
		on = onPenalty
	}
	if s.rng.Float64() >= on+float64(bonus)/100 {
		return 0
	}
	roll := s.rng.Float64() * (1 - miss)
	for i, weight := range []float64{curve(x-50, 35, 30, 23, 17, 12, 8, 5, 3), curve(x-50, 23, 30, 32, 30, 26, 21, 16, 10), curve(x-50, 6, 12, 20, 28, 34, 38, 40, 40)} {
		roll -= weight
		if roll < 0 {
			return i + 1
		}
	}
	return 4
}

// Sample in normalized goal coordinates; edge cells split at their mid-depth.
func (s *simulation) landing(team, zone int) (point, int) {
	signed := func(f float64) float64 {
		if s.rng.IntN(2) == 0 {
			return -f
		}
		return f
	}
	x, y := signed(s.rng.Float64()/3), signed(s.rng.Float64()/3)
	switch zone {
	case 0:
		x = signed(1.05 + s.rng.Float64())
	case 2, 3:
		x = signed((float64(zone-1) + s.rng.Float64()) / 3)
		if s.rng.IntN(2) == 0 {
			x, y = y, x
		}
	case 4:
		x = signed((1 + 2*s.rng.Float64()) / 3)
		y = signed((1 + 2*s.rng.Float64()) / 3)
	}
	return goal(team).add(point{0, 3.66 * x}), int(math.Round(122 * (y + 1)))
}

func (s *simulation) shootBall(v ability, kind string, extra bool, wall int) {
	s.buildUntil = 0
	a := s.owner
	team := a / 7
	k := (1 - team) * 7
	rule := s.Players[a].SkillRule
	boost, name := 0, ""
	assist := s.assist[a]
	if !extra {
		boost, name = s.bonus(a, "shot")
	}
	flying := name != "" && s.liveChance(rule.Special.Flying*100)
	power := v.strength
	accuracy := v.shoot
	penalty := kind == "penalty"
	if penalty {
		accuracy = max(accuracy, v.free)
	} else if kind == "direct_free_kick" {
		accuracy = v.free
	}
	s.triggerBond(a, "king")
	accuracy *= 1 + float64(s.bondPercent(a, "king"))/100
	aimBonus, goalBonus := assist.Aim, assist.Goal
	if name != "" {
		aimBonus += rule.OnTargetBonus
		goalBonus += rule.GoalBonus
		accuracy += float64(boost)
	}
	start := s.ball
	distance := start.dist(goal(team))
	accuracy *= max(.5, 1-.02*max(0, distance-16))
	blocked := !flying && wall > 0 && s.rng.Float64() >= curve(v.free, 10, 25, 45, 65, 80, 90, 95, 97, 98)
	zone := 1
	if !flying && !blocked {
		zone = s.placement(accuracy, aimBonus, penalty)
	}
	end, height := s.landing(team, zone)
	speed := 55 + .30*power
	flight := max(1, int(math.Round(3600*start.dist(end)/speed)))
	// Snapshot the keeper before the shot's new stat effects, but check incapacity again at contact.
	contact := flight
	if end.x != start.x && zone != 0 && !flying && !blocked && s.can(k) {
		fraction := min(1, max(.01, (s.pos[k].x-start.x)/(end.x-start.x)))
		contact = max(1, int(float64(flight)*fraction))
	}
	oldMS := s.ms
	s.ms = min(s.limit, s.ms+contact)
	keeper := s.effective(k)
	s.ms = oldMS
	s.Shots[team]++
	e := s.emit("shot", a, k, name)
	e.Rebound = extra || s.followUp
	e.Aim = end.wire()
	e.Height = height
	e.Speed = int(math.Round(speed))
	e.Detail = []string{"miss", "center", "normal", "difficult", "corner"}[zone]
	s.owner = -1
	s.followUp = false
	if blocked {
		e.Detail = "wall"
		flight = max(1, int(float64(flight)*min(.6, 7/max(distance, 1))))
		end = start.add(end.sub(start).mul(min(.6, 7/max(distance, 1))))
		contact = flight
	}
	impact := start.add(end.sub(start).mul(float64(contact) / float64(flight)))
	defender := s.shotFlight(impact, contact, k, !flying && !blocked && zone != 0)
	if s.ms >= s.limit {
		return
	}
	if defender >= 0 {
		s.blockShot(defender, a, extra)
		return
	}
	if blocked {
		if i := s.nearest(1-team, end, k); i >= 0 {
			s.blockShot(i, a, extra)
			return
		}
	}
	if zone == 0 {
		s.emit("miss", a, k, "")
		if !extra && s.skillRebound(a, "miss") {
			return
		}
		s.goalKick(1 - team)
		return
	}
	if !flying && s.can(k) && s.trySave(a, k, zone, goalBonus, keeper, speed, power, penalty, extra, name) {
		return
	}
	if contact < flight {
		s.shotFlight(end, flight-contact, k, false)
	}
	if s.ms < s.limit {
		s.award(a, k, flying)
	}
}

// Stop at the keeper plane first. Only a failed save travels the remaining distance.
func (s *simulation) shotFlight(end point, duration, k int, openBlock bool) int {
	start := s.ball
	s.shotInFlight = true
	defer func() { s.shotInFlight = false }()
	for t := 0; t < duration && s.ms < s.limit; {
		dt := min(60, duration-t, s.limit-s.ms)
		t += dt
		s.move(dt, end, -1)
		s.ball = start.add(end.sub(start).mul(float64(t) / float64(duration)))
		if openBlock && !s.can(k) {
			for i := k + 1; i < k+7; i++ {
				if s.can(i) && s.pos[i].dist(s.ball) < 1.1 {
					return i
				}
			}
		}
	}
	return -1
}

func (s *simulation) trySave(a, k, zone, goalBonus int, keeper ability, speed, power float64, penalty, extra bool, name string) bool {
	block, skill := s.bonus(k, "save")
	direct := s.directSave(k, skill)
	rate := saveRate
	if s.balancedSaves {
		rate = balancedSaveRate
	}
	chance := rate(keeper.reaction, keeper.position, [5]float64{0, 40, 90, 160, 250}[zone], speed)
	// Existing save rules encode one percentage point as two bonus points.
	chance += float64(block) / 200
	if penalty {
		guess := s.rng.IntN(3)
		actual := min(2, int((s.ball.y-16.34)/2.44))
		if guess != actual {
			chance *= .35
		}
	}
	if !direct && s.rng.Float64() >= chance-float64(goalBonus)/100 {
		return false
	}
	s.Saves[k/7]++
	s.take(k)
	save := s.emit("save", k, a, skill)
	save.DirectSave = direct
	impact := .6 * power
	if name != "" {
		rule := s.Players[a].SkillRule
		// Only legacy fixtures lack the compiled multiplier. Replay their frozen name/ID verbatim.
		legacyCannon := rule.ShotImpact == 0 && !strings.HasPrefix(rule.ID, "custom_") && (strings.Contains(name, "重炮") || strings.Contains(rule.ID, "cannon"))
		if rule.ShotImpact == 130 || legacyCannon {
			impact *= 1.3
		}
	}
	held := s.rng.Float64() < P(keeper.handling, impact)
	save.Detail = "held"
	s.next = s.ms + 4000
	s.challenge = s.next + 1
	if !held {
		save.Detail = "spill"
	}
	if !extra && s.skillRebound(a, "save") {
		return true
	}
	if !held {
		s.buildUntil = 0
		dx := 1 + s.rng.Float64()*7
		if s.rng.IntN(5) == 0 {
			dx = -2
		}
		s.deflect(k, s.ball.add(point{float64(1-2*(k/7)) * dx, s.rng.Float64()*14 - 7}))
	}
	return true
}

func (s *simulation) award(a, k int, direct bool) {
	scored := s.finishGoal(a, k, s.ball.wire(), direct)
	e := &s.Events[len(s.Events)-1]
	e.MS = s.ms
	if scored {
		s.stop("kickoff", 1-a/7, point{30, 20})
	} else {
		s.take(s.owner)
		s.ball = s.pos[s.owner]
	}
}

func (s *simulation) blockShot(i, a int, extra bool) {
	s.take(i)
	s.buildUntil = 0
	s.emit("intercept", i, a, "").Detail = "block"
	if !extra && s.skillRebound(a, "intercept") {
		return
	}
	s.deflect(i, s.ball.add(point{float64(2*(a/7)-1) * 4, s.rng.Float64()*8 - 4}))
}

// A rebound skill reserves a return flight, not a teleport of the shooter.
func (s *simulation) skillRebound(a int, kind string) bool {
	for i := a / 7 * 7; i < a/7*7+7; i++ {
		p := s.Players[i]
		r := p.SkillRule.Rebound
		if !p.Active || p.Skill == "" || p.SkillRule.Live == nil || !s.can(i) || !r.allows(kind) || r.Chance <= 0 {
			continue
		}
		duration := max(1000, int(s.ball.dist(s.pos[i])*60))
		at := s.ms + duration
		if at < s.reboundReady[i] || s.ms+duration+3000 >= s.limit {
			continue
		}
		if s.reboundRNG == nil {
			s.reboundRNG = rand.New(rand.NewPCG(uint64(s.Seed), 44))
		}
		if s.reboundRNG.IntN(10000) >= r.Chance {
			continue
		}
		s.owner = -1
		s.emit("deflect", a, i, "").Detail = "skill_rebound"
		for duration > 0 {
			dt := min(duration, stepMS)
			s.move(dt, s.pos[i], i)
			s.ball = s.ball.add(s.pos[i].sub(s.ball).mul(float64(dt) / float64(duration)))
			duration -= dt
		}
		s.take(i)
		s.reboundReady[i] = at + 1000*EffectiveCooldown(r.Cooldown, 0)
		s.shootBall(s.pressured(i), "", true, 0)
		return true
	}
	return false
}
