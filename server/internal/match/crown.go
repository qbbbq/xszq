package match

func (g *game) shootCrown() bool {
	return g.aimedShot(false)
}

func (g *game) aimedShot(rebound bool) bool {
	a := g.owner
	team, keeper := a/7, (1-a/7)*7
	from := g.positions[a]
	rule := g.Players[a].SkillRule
	boost, shotSkill := 0, ""
	if !rebound {
		boost, shotSkill = g.bonus(a, "shot")
	}
	if shotSkill != "" && g.liveChance(rule.Special.Flying*100) {
		end := [2]int{attackX(team, 1000), 300}
		g.Shots[team]++
		g.record("shot", a, keeper, [2]int{(from[0] + end[0]) / 2, (from[1] + end[1]) / 2}, shotSkill)
		g.second += 4
		return g.finishGoal(a, keeper, end, true)
	}
	assist := g.assist[a]
	onTargetChance := 80 + assist.Aim
	if shotSkill != "" {
		onTargetChance += rule.OnTargetBonus
	}
	onTarget := g.rng.IntN(100) < onTargetChance
	scored, saveSkill := false, ""
	direct := false
	destination := [2]int{attackX(team, 1000), 460}
	// Both rolls and the keeper's impact-time state precede newly recorded effects.
	if onTarget {
		block, skill := g.bonusAt(keeper, "save", g.second+4)
		saveSkill = skill
		attack := g.stateAt(a, g.second).stats[0]
		keeping := g.stateAt(keeper, g.second+4).stats[4]
		chance := 32 + (attack+boost-keeping-block)/2 + (attackX(team, from[0])-750)/10
		chance = min(85, max(5, chance))
		if shotSkill != "" {
			chance = min(100, chance+rule.GoalBonus)
		}
		direct = g.directSave(keeper, saveSkill)
		scored = !direct && g.rng.IntN(100) < min(100, chance+assist.Goal)
		destination = g.positions[keeper]
		if scored {
			destination = [2]int{attackX(team, 1000), 300}
		}
	}
	g.Shots[team]++
	flight := [2]int{(from[0] + destination[0]) / 2, (from[1] + destination[1]) / 2}
	g.record("shot", a, keeper, flight, shotSkill)
	g.Events[len(g.Events)-1].Rebound = rebound
	if g.out[keeper] || g.stateAt(keeper, g.second+4).frozen {
		return g.openGoal(a, keeper, onTarget)
	}
	g.second += 4
	if !onTarget {
		g.record("miss", a, keeper, destination, "")
		if taken, goal := g.tryRebound(a, "miss"); taken {
			return goal
		}
		g.second += 2
		g.owner = keeper
		g.record("goal_kick", keeper, keeper, g.positions[keeper], "")
		return false
	}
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
