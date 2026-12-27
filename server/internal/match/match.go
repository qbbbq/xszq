// Package match simulates a seeded seven-a-side practice match.
package match

import (
	"math/rand/v2"
	"strings"

	"football/internal/attributes"
)

type SkillRule struct {
	ShotImpact    int                `json:"shot_impact,omitempty"` // Percent; absent in legacy fixtures.
	ShortCooldown bool               `json:"short_cooldown,omitempty"`
	Control       *DribbleControl    `json:"control,omitempty"`
	Protection    *DribbleProtection `json:"protection,omitempty"`
	DirectSave    int                `json:"direct_save,omitempty"`
	Transfer      TransferRule       `json:"transfer,omitzero"`
	Play          PlayRule           `json:"play,omitzero"`
	Rebound       ReboundRule        `json:"rebound,omitzero"`
	Special       Special            `json:"special,omitzero"`
	Live          *LiveSkill         `json:"live,omitempty"`
	YellowBP      int                `json:"yellow_bp,omitempty"`
	RedBP         int                `json:"red_bp,omitempty"`
	ID            string             `json:"id"`
	Trigger       string             `json:"trigger"`
	Bonus         int                `json:"bonus"`
	DirectChance  int                `json:"direct_chance,omitempty"`
	OnTargetBonus int                `json:"on_target_bonus,omitempty"`
	GoalBonus     int                `json:"goal_bonus,omitempty"`
	Cooldown      int                `json:"cooldown"` // Match seconds from the recorded event.
	Effect        string             `json:"effect"`
	Dedicated     bool               `json:"dedicated"`
	Effects       *EffectSet         `json:"effects,omitempty"`
}

func PositionRule(id, position string) SkillRule {
	var action string
	switch position {
	case "FW":
		action = "shot"
	case "MF":
		action = "pass"
	case "DF":
		action = "intercept"
	case "GK":
		action = "save"
	default:
		return SkillRule{}
	}
	return SkillRule{ID: id, Trigger: action, Bonus: 20, Cooldown: 300, Effect: action}
}

type Player struct {
	Attributes attributes.Values `json:"attributes,omitzero"`
	Resistance int               `json:"-"`
	ID         uint64            `json:"id"`
	VersionID  uint64            `json:"version_id,omitempty"`
	Bonds      []BondSkill       `json:"bonds,omitempty"`
	Name       string            `json:"name"`
	Position   string            `json:"position"`
	Stats      [5]int            `json:"stats"`
	Active     bool              `json:"active"`
	Skill      string            `json:"skill"`
	SkillRule  SkillRule         `json:"skill_rule"`
}

type Report struct {
	ContactResults []ContactResult    `json:"contact_results,omitempty"`
	StatusMS       [][2]int           `json:"status_ms,omitempty"`
	TransferMS     [][2]int           `json:"transfer_ms,omitempty"`
	MarkMS         []int              `json:"mark_ms,omitempty"`
	IncidentMS     []int              `json:"incident_ms,omitempty"`
	Transfers      []TransferInterval `json:"transfers,omitempty"`
	Marks          []Mark             `json:"marks,omitempty"`
	Incidents      []Incident         `json:"incidents,omitempty"`
	Clubs          [2]string          `json:"clubs"`
	Players        [14]Player         `json:"players"`
	Seed           uint32             `json:"seed"`
	Rules          string             `json:"rules"`
	Score          [2]int             `json:"score"`
	Shots          [2]int             `json:"shots"`
	Saves          [2]int             `json:"saves"`
	Events         []Event            `json:"events"`
	Statuses       []Status           `json:"statuses,omitempty"`
	Motion         *Motion            `json:"motion,omitempty"`
}

type Event struct {
	MS           int        `json:"ms,omitempty"`
	UntilMS      int        `json:"until_ms,omitempty"`
	Aim          [2]int     `json:"aim,omitzero"`
	Height       int        `json:"height,omitempty"`
	Speed        int        `json:"speed,omitempty"`
	Detail       string     `json:"detail,omitempty"`
	Wall         int        `json:"wall,omitempty"`
	DirectSave   bool       `json:"direct_save,omitempty"`
	DribbleSkill string     `json:"dribble_skill,omitempty"`
	Rebound      bool       `json:"rebound,omitempty"`
	Second       int        `json:"second"`
	Kind         string     `json:"kind"`
	Actor        int        `json:"actor"`
	Target       int        `json:"target"`
	Ball         [2]int     `json:"ball"`
	Positions    [14][2]int `json:"positions"`
	Score        [2]int     `json:"score"`
	Skill        string     `json:"skill"`
}

type game struct {
	precise               bool
	ms                    int
	down, drift           [14]int
	protectedUntil        [14]int
	contestGuard          int // player index + 1; zero when inactive
	transfers             []transfer
	playRNG               *rand.Rand
	assist                [14]PlayRule
	reboundReady          [14]int
	reboundRNG            *rand.Rand
	policy                ConflictPolicy
	domainEnd, domainUsed [2]int
	contact               *rand.Rand
	Report
	out, yellow     [14]bool
	checks, referee *rand.Rand
	shape           *Shape
	rng             *rand.Rand
	positions       [14][2]int
	owner           int
	second          int
	ready           [14]int
	active          [14][]activeStatus
}

// Simulate expects two lineups in GK, DF, DF, MF, MF, MF, FW order.
func Simulate(clubs [2]string, players [14]Player, seed uint32) Report {
	return simulate(clubs, players, seed, nil)
}

func simulate(clubs [2]string, players [14]Player, seed uint32, shape *Shape) Report {
	return SimulateWithPolicy(clubs, players, seed, shape, ConflictPolicy{})
}

func SimulateWithPolicy(clubs [2]string, players [14]Player, seed uint32, shape *Shape, policy ConflictPolicy) Report {
	return SimulateWithSetPieces(clubs, players, seed, shape, policy, [2]SetPieces{})
}

// SimulateWithSetPieces uses the legacy engine only for an entirely legacy lineup.
func SimulateWithSetPieces(clubs [2]string, players [14]Player, seed uint32, shape *Shape, policy ConflictPolicy, plans [2]SetPieces) Report {
	return simulateMatch(clubs, players, seed, shape, policy, plans, nil)
}

// SimulateWithDefenseV1 keeps decisions and motion recording local to one frozen fixture.
func SimulateWithDefenseV1(clubs [2]string, players [14]Player, seed uint32, shape *Shape, policy ConflictPolicy, plans [2]SetPieces) Report {
	return simulateMatch(clubs, players, seed, shape, policy, plans, &defenseUnit{trace: &defenseTrace{}})
}

// SimulateWithProgression preserves frozen V1 fixtures while new teams build forward.
func SimulateWithProgression(clubs [2]string, players [14]Player, seed uint32, shape *Shape, policy ConflictPolicy, plans [2]SetPieces) Report {
	return simulateFixture(clubs, players, seed, shape, policy, plans, &defenseUnit{trace: &defenseTrace{}}, fixtureOptions{progressive: true})
}

// SimulateWithRuns enables attribute-driven movement for newly frozen V3 fixtures.
func SimulateWithRuns(clubs [2]string, players [14]Player, seed uint32, shape *Shape, policy ConflictPolicy, plans [2]SetPieces) Report {
	return simulateFixture(clubs, players, seed, shape, policy, plans, &defenseUnit{trace: &defenseTrace{}}, fixtureOptions{progressive: true, runs: true})
}

// SimulateWithFinishing keeps V3 movement and records motion for new V4 fixtures.
func SimulateWithFinishing(clubs [2]string, players [14]Player, seed uint32, shape *Shape, policy ConflictPolicy, plans [2]SetPieces) Report {
	return simulateFixture(clubs, players, seed, shape, policy, plans, &defenseUnit{trace: &defenseTrace{}}, fixtureOptions{progressive: true, runs: true, balancedSaves: true})
}

// SimulatePractice uses current saves without enabling extra movement recording.
func SimulatePractice(clubs [2]string, players [14]Player, seed uint32, shape *Shape, policy ConflictPolicy, plans [2]SetPieces) Report {
	return simulateFixture(clubs, players, seed, shape, policy, plans, nil, fixtureOptions{balancedSaves: true})
}

type fixtureOptions struct {
	progressive, runs, balancedSaves bool
}

func simulateMatch(clubs [2]string, players [14]Player, seed uint32, shape *Shape, policy ConflictPolicy, plans [2]SetPieces, defense *defenseUnit) Report {
	return simulateFixture(clubs, players, seed, shape, policy, plans, defense, fixtureOptions{})
}

func simulateFixture(clubs [2]string, players [14]Player, seed uint32, shape *Shape, policy ConflictPolicy, plans [2]SetPieces, defense *defenseUnit, opts fixtureOptions) Report {
	skillRules := "已激活且就绪的技能只为指定动作的本次判定加成。"
	for i := range players {
		// Positioning reads play modes before a cast. Locked custom skills must
		// not influence it; historical built-in lineups keep their original rules.
		if !players[i].Active && strings.HasPrefix(players[i].SkillRule.ID, "custom_") {
			players[i].SkillRule = SkillRule{}
		}
		if players[i].SkillRule.DirectChance > 0 {
			skillRules = "已激活且就绪的技能按指定动作生效。直接断球技能优先判定，失败后仍可普通拦截。只有直接断球成功才记录该技能、触发附加效果并进入冷却。"
		}
	}
	g := game{
		policy: policy,
		shape:  shape,
		Report: Report{
			Clubs: clubs, Players: players, Seed: seed, Events: make([]Event, 0, 94),
			Rules: "7人制练习赛，半场45分钟，不换边。" + skillRules + "射门出脚即记录，传球、盘带、拦截或扑救成功才记录。门将无对抗传球不发动技能，不消耗冷却。扑救技能按实际扑救时刻（射门后4秒）检查是否就绪。每名球员从记录时起独立冷却，加成点数和冷却时长（比赛秒）以球员技能规则为准。",
		},
		rng: rand.New(rand.NewPCG(uint64(seed), 7)),
	}
	if shape != nil {
		g.Rules = "7人制比赛，阵型增益与克制已计入开场属性。半场45分钟，不换边。" + skillRules
	}
	for _, player := range players {
		r := player.SkillRule
		if r.Protection != nil || r.Control != nil && r.Control.Timing == "before" {
			g.Rules += "突破发动时的控制和防护即使被断球也会记录并进入冷却。"
			break
		}
	}
	for _, p := range players {
		if p.Attributes != (attributes.Values{}) || len(p.Bonds) > 0 {
			return (&simulation{game: &g, plans: plans, defense: defense, progressiveBuild: opts.progressive, runs: opts.runs, balancedSaves: opts.balancedSaves}).run()
		}
	}
	for half, whistle := range []string{"halftime", "end"} {
		start, end := half*2730, (half+1)*2700
		restart := half
		slots := 36 + g.rng.IntN(10)
		for i := 0; i < slots; i++ {
			g.second = start + i*(end-start)/slots
			if !g.ensureOwner() {
				break
			}
			if restart >= 0 {
				g.kickoff(restart)
				restart = -1
				continue
			}
			// Reserve slots for both the shot result and a possible restart.
			if i+2 < slots && g.canShoot() {
				if g.shoot() {
					restart = 1 - g.owner/7
				}
				i++
			} else {
				g.advance()
			}
		}
		g.second = end
		g.record(whistle, g.owner, g.owner, g.positions[g.owner], "")
	}
	for i := range g.Players {
		g.Players[i].Resistance = 0
	}
	return g.Report
}

func (g *game) record(kind string, actor, target int, ball [2]int, skill string) {
	if kind != "dribble" && kind != "inertia" {
		g.assist = [14]PlayRule{}
	}
	if len(g.Statuses) > 0 {
		switch kind {
		case "intercept", "save":
			g.endPossession(target / 7)
		case "goal", "miss", "domain", "rewind", "halftime", "end":
			g.endPossession(-1)
		}
	}
	if skill != "" {
		rule := g.Players[actor].SkillRule
		g.ready[actor] = g.now() + g.ticks(min(rule.Cooldown, 5401))
		if rule.Live != nil {
			if rule.Special.Domain > 0 {
				g.startDomain(actor/7, rule.Special.Domain)
			}
			g.ready[actor] = g.now() + g.ticks(rule.liveCooldown())
		}
		g.activate(actor, target, rule)
	}
	g.projectTransfers()
	g.Events = append(g.Events, Event{
		Second: g.second, Kind: kind, Actor: actor, Target: target, Ball: ball,
		Positions: g.positions, Score: g.Score, Skill: skill,
	})
}

func (g *game) bonus(i int, action string) (int, string) {
	return g.bonusAt(i, action, g.now())
}

func (g *game) bonusAt(i int, action string, second int) (int, string) {
	p := g.Players[i]
	if !g.locked(i) && p.Active && p.Skill != "" && second >= g.ready[i] && p.SkillRule.valid() {
		state := g.stateAt(i, second)
		if rule := p.SkillRule; rule.Trigger != "" && rule.Trigger == action && !state.stun && !state.down {
			if rule.Live != nil && (second >= g.ticks(5400) || !g.liveChance(rule.Live.Chance)) {
				return 0, ""
			}
			return rule.Bonus, p.Skill
		}
	}
	return 0, ""
}

// Mirror the horizontal axis so both teams can reason in attacking coordinates.
func attackX(team, x int) int {
	if team == 1 {
		return 1000 - x
	}
	return x
}

func (g *game) kickoff(team int) {
	shape := [7][2]int{{40, 300}, {205, 190}, {205, 410}, {350, 105}, {365, 300}, {350, 495}, {425, 300}}
	for i := range g.positions {
		if g.out[i] {
			continue
		}
		pos := shape[i%7]
		if g.shape != nil {
			pos = g.anchor(i, true)
		}
		pos[0] = attackX(i/7, pos[0])
		g.positions[i] = pos
	}
	g.owner = team*7 + 6
	if g.shape != nil {
		g.owner = g.kicker(team)
	}
	if !g.ensureOwner() {
		return
	}
	g.positions[g.owner] = [2]int{500, 300}
	g.record("kickoff", g.owner, g.owner, g.positions[g.owner], "")
}

// Shift the lines with play, but limit each player's movement between keyframes.
func (g *game) follow(ball [2]int) {
	prior := g.positions
	shape := [7][2]int{{40, 300}, {235, 190}, {235, 410}, {450, 110}, {470, 300}, {450, 490}, {650, 300}}
	for i, old := range g.positions {
		state := g.stateAt(i, g.second)
		if g.out[i] || state.down || state.frozen {
			continue
		}
		team := i / 7
		x, y := shape[i%7][0], shape[i%7][1]
		if g.shape != nil {
			pos := g.anchor(i, false)
			x, y = pos[0], pos[1]
		}
		depth := attackX(team, ball[0]) - 500
		if i%7 == 0 {
			x += depth / 25
			y += (ball[1] - 300) / 5
		} else {
			x += depth/3 + g.rng.IntN(51) - 25
			if team == g.owner/7 {
				x += 70
			}
			y += (ball[1]-300)/4 + g.rng.IntN(61) - 30
		}
		if g.shape != nil {
			x, y = max(10, min(990, x)), max(10, min(590, y))
		}
		g.positions[i] = [2]int{
			old[0] + max(-95, min(95, attackX(team, x)-old[0])),
			old[1] + max(-70, min(70, y-old[1])),
		}
	}
	g.closeSpace(prior)
}

func (g *game) advance() {
	a := g.owner
	team, role := a/7, a%7
	ball := g.positions[a]
	g.follow(ball)
	if g.stateAt(a, g.second).frozen {
		return
	}
	solo := g.teammate(a) < 0
	if role == 0 && !solo {
		if g.shape != nil {
			g.pass(g.receiver(a), "")
			return
		}
		to := team*7 + 1 + g.rng.IntN(2)
		if g.out[to] {
			to = g.teammate(a)
		}
		g.pass(to, "")
		return
	}

	// Play out through midfield, or carry the ball toward the center of goal.
	attacker := g.stateAt(a, g.second)
	canCarry := role >= 3
	if g.shape != nil {
		canCarry = g.Players[a].Position != "DF" || a == g.kicker(team)
	}
	dribble := !attacker.down && canCarry && attackX(team, ball[0]) < 820 && g.rng.IntN(100) < 40
	if len(g.Events) > 0 && g.Events[len(g.Events)-1].Kind == "kickoff" {
		dribble = false
	}
	to := team*7 + 6
	if g.shape != nil {
		to = g.receiver(a)
	} else if role < 3 || role == 6 {
		to = team*7 + 3 + g.rng.IntN(3)
	}
	if solo {
		if attacker.down {
			return
		}
		dribble = true
	} else if g.out[to] || to == a {
		to = g.teammate(a)
	}
	point := g.positions[to]
	if dribble {
		point = [2]int{ball[0] + (1-2*team)*(60+g.rng.IntN(36)), ball[1] + (300-ball[1])/4}
		point[0] = max(10, min(990, point[0]))
		g.positions[a] = point
	}

	g.contest(a, to, dribble, point)
}

func (g *game) nearestMarker(a int, point [2]int) (int, int, [5]int) {
	team := a / 7
	// The nearest opposing outfielder contests the intended destination.
	opp := (1 - team) * 7
	// A solo dribble targets its actor when nobody can contest it.
	marker, distance := a, 2000000
	var def [5]int
	first := opp + 1
	if g.teammate(opp) < 0 {
		first = opp
	}
	for i := first; i < opp+7; i++ {
		if g.out[i] {
			continue
		}
		state := g.stateAt(i, g.second)
		if state.stun || state.down {
			continue
		}
		dx, dy := point[0]-g.positions[i][0], point[1]-g.positions[i][1]
		if d := dx*dx + dy*dy; d < distance {
			marker, distance, def = i, d, state.stats
		}
	}
	return marker, distance, def
}

func (g *game) contest(a, to int, dribble bool, point [2]int) {
	attacker := g.stateAt(a, g.second)
	g.markOffBall(a)
	marker, distance, def := g.nearestMarker(a, point)
	action := "pass"
	if dribble {
		action = "dribble"
	}
	play := g.Players[a].SkillRule.Play
	boost, attackingSkill := 0, ""
	duel := marker
	if dribble && play.Mode == "duel" {
		duel = g.duelTarget(a, play)
		if duel != a {
			boost, attackingSkill = g.bonus(a, action)
		}
	} else if dribble || play.Control == "" || len(g.controlTargets(a, to, play)) > 0 {
		boost, attackingSkill = g.bonus(a, action)
	}
	var control *DribbleControl
	early := false
	if dribble && attackingSkill != "" {
		r := g.Players[a].SkillRule
		g.duelEffects(a, r)
		attacker = g.stateAt(a, g.second)
		control = r.Control
		if r.Protection != nil {
			early = true
			g.protect(a, r.Protection)
			if r.Protection.Seconds == 0 {
				g.contestGuard = a + 1
				defer func() { g.contestGuard = 0 }()
			}
		}
		if control != nil && control.Timing == "before" {
			early = true
			g.dribbleControl(a, duel, control)
			marker, distance, def = g.nearestMarker(a, point)
		}
	}
	protected := !dribble && attackingSkill != ""
	safe := protected && play.Safe
	skipDirect := protected && play.Unstoppable && !g.policy.AllowTackle
	if safe && skipDirect {
		g.pass(to, attackingSkill)
		return
	}
	if i := g.contactDefender(a, to, dribble, safe, skipDirect); i >= 0 {
		marker, distance, def = i, 0, g.stateAt(i, g.second).stats
	}
	if distance < 180*180 {
		rule := g.Players[marker].SkillRule
		block, defensiveSkill := 0, ""
		if (!safe || rule.DirectChance > 0) && (!skipDirect || rule.DirectChance == 0) && g.contactAllowed(marker, a, to, dribble) {
			block, defensiveSkill = g.bonus(marker, "intercept")
		}
		direct := false
		if chance := g.Players[marker].SkillRule.DirectChance; defensiveSkill != "" && chance > 0 {
			direct = g.rng.IntN(100) < chance
			if !direct {
				// A normal interception must not inherit the bonus, effects or cooldown.
				block, defensiveSkill = 0, ""
			}
		}
		att := attacker.stats
		chance := 20 + (def[1]+block-att[2]-boost)/2
		if dribble {
			chance = 30 + (def[1]+block-att[0]-boost+def[3]-att[3])/3
		}
		// A direct win skips the ordinary roll to preserve the seeded sequence.
		if direct || !safe && g.rng.IntN(100) < min(80, max(5, chance)) {
			g.owner = marker
			g.record("intercept", marker, a, g.positions[marker], defensiveSkill)
			if early {
				g.ready[a] = g.second + g.Players[a].SkillRule.liveCooldown()
				g.Events[len(g.Events)-1].DribbleSkill = attackingSkill
			}
			return
		}
	}
	if dribble {
		if control != nil && control.Timing == "after" {
			g.dribbleControl(a, duel, control)
		}
		g.record("dribble", a, duel, point, attackingSkill)
	} else {
		g.pass(to, attackingSkill)
	}
}

func (g *game) pass(to int, skill string) {
	g.record("pass", g.owner, to, g.positions[to], skill)
	g.owner = to
}

func (g *game) canShoot() bool {
	x := attackX(g.owner/7, g.positions[g.owner][0])
	if x < 690 {
		return false
	}
	state := g.stateAt(g.owner, g.second)
	striker := g.owner%7 == 6
	if g.shape != nil {
		striker = g.Players[g.owner].Position == "FW" || g.owner == g.kicker(g.owner/7)
	}
	if state.down || state.frozen || (!striker && g.rng.IntN(100) >= 65) {
		return false
	}
	return state.shotChance >= 0 || g.rng.IntN(100) >= -state.shotChance
}

func (g *game) directSave(keeper int, skill string) bool {
	return skill != "" && g.liveChance(g.Players[keeper].SkillRule.DirectSave*100)
}

func (g *game) shoot() bool {
	rule := g.Players[g.owner].SkillRule
	if g.assist[g.owner].Aim+g.assist[g.owner].Goal > 0 || rule.ID == "blue_white_crown" || (rule.Live != nil && rule.Trigger == "shot" && g.Players[g.owner].Active) {
		return g.shootCrown()
	}
	a := g.owner
	team := a / 7
	keeper := (1 - team) * 7
	from := g.positions[a]
	// Resolve the contest before recording the shot so its new effects cannot change this outcome.
	boost, shotSkill := g.bonus(a, "shot")
	g.Shots[team]++
	block, saveSkill := g.bonusAt(keeper, "save", g.second+4)
	attack := g.stateAt(a, g.second).stats[0]
	keeping := g.stateAt(keeper, g.second+4).stats[4]
	advantage := attack + boost - keeping - block
	chance := 32 + advantage/2 + (attackX(team, from[0])-750)/10
	direct := g.directSave(keeper, saveSkill)
	scored := !direct && g.rng.IntN(100) < min(85, max(5, chance))
	// A saved shot must never pass the keeper and then fly backwards.
	destination := g.positions[keeper]
	if scored {
		destination = [2]int{attackX(team, 1000), 300}
	}
	flight := [2]int{(from[0] + destination[0]) / 2, (from[1] + destination[1]) / 2}
	g.record("shot", a, keeper, flight, shotSkill)
	if g.out[keeper] || g.stateAt(keeper, g.second+4).frozen {
		return g.openGoal(a, keeper, g.rng.IntN(100) < 80)
	}
	g.second += 4
	if scored {
		return g.finishGoal(a, keeper, destination, false)
	}
	g.Saves[1-team]++
	g.owner = keeper
	g.record("save", keeper, a, g.positions[keeper], saveSkill)
	g.Events[len(g.Events)-1].DirectSave = direct
	_, scored = g.tryRebound(a, "save")
	return scored
}
