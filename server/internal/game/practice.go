package game

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"

	"football/internal/attributes"
	"football/internal/match"
	"gorm.io/gorm"
)

func drillPlayers() [14]match.Player {
	var players [14]match.Player
	for i := range players {
		role := starters[i%7].Position
		players[i] = match.Player{
			Name:     fmt.Sprintf("%s队%d号", []string{"红", "蓝"}[i/7], i%7+1),
			Position: role, Stats: [5]int{80, 80, 80, 80, 80}, SkillRule: match.PositionRule("training", role),
		}
		players[i].Attributes = attributes.Uniform(players[i].Stats)
	}
	return players
}

func (s *Service) RedBlackDrill() (match.Report, error) {
	players := drillPlayers()
	if err := s.bindDrill(&players[1], 301); err != nil {
		return match.Report{}, err
	}
	r := match.Simulate([2]string{"红方训练队", "蓝方训练队"}, players, 2338)
	r.Rules += "红黑之魂演练：固定训练队，不改变俱乐部。试用规则：35% 直接断球，失败仍可普通拦截。仅直接断球成功后冷却 900 秒，己方全队防守、身体各 +6% 持续 900 秒，对方全队 300 秒内降低射门倾向。"
	return r, nil
}

func (s *Service) CrownDrill() (match.Report, error) {
	players := drillPlayers()
	if err := s.bindDrill(&players[6], 105); err != nil {
		return match.Report{}, err
	}
	r := match.Simulate([2]string{"红方训练队", "蓝方训练队"}, players, 2)
	r.Rules += "蓝白加冕演练：固定通用训练队，不改变俱乐部或资产。试用规则：射正加成 15 个百分点，进球加成 +13 个百分点；己方全队攻击 +4% 持续 900 秒，技能冷却 300 秒。"
	return r, nil
}

func (s *Service) bindDrill(player *match.Player, id uint64) error {
	p, err := s.CatalogPlayer(id)
	if err != nil {
		return err
	}
	if p.PreviewKey == "" {
		return ErrNotFound
	}
	player.Stats, player.Skill, player.Active = [5]int(p.BaseStats), p.Skill, true
	player.Attributes = *p.BaseAttributes
	player.SkillRule = versionSkillRule(id, player.Position)
	player.SkillRule.ShotImpact = shotImpact(id, true, player.SkillRule)
	return nil
}

// SkillDrill exercises the real simulator without granting skills to account players.
func SkillDrill() match.Report {
	players := drillPlayers()
	assign := func(i int, name, action string, effects ...match.Effect) {
		p := &players[i]
		set := match.EffectSet(effects)
		p.Active, p.Skill = true, name
		p.SkillRule = match.SkillRule{
			ID: fmt.Sprintf("drill_%d", i), Trigger: action, Effect: action,
			Bonus: 10, Cooldown: 720, Effects: &set,
		}
	}
	assign(6, "集结号", "pass",
		match.Effect{Scope: "allies", Kind: "stat", Stat: 0, Percent: 25, Seconds: 360},
		match.Effect{Scope: "enemies", ExcludeKeeper: true, Kind: "confuse", Seconds: 180})
	assign(13, "震荡传球", "pass",
		match.Effect{Scope: "enemies", ExcludeKeeper: true, Kind: "stun", Seconds: 120},
		match.Effect{Scope: "allies", Kind: "stat", Stat: 2, Percent: 30})
	for _, i := range []int{3, 4, 5} {
		assign(i, "冲锋", "dribble",
			match.Effect{Scope: "self", Kind: "stat", Stat: 0, Percent: 40},
			match.Effect{Scope: "opponent", Kind: "down", Seconds: 145})
	}
	for _, i := range []int{10, 11, 12} {
		assign(i, "压迫", "pass",
			match.Effect{Scope: "enemies", Kind: "stat", Stat: 1, Percent: -20, Seconds: 210})
	}
	r := match.Simulate([2]string{"红方训练队", "蓝方训练队"}, players, 17)
	r.Rules += "技能演练：固定训练队与测试参数，不改变俱乐部。计时效果按比赛秒失效，控球效果在发动方丢球或比赛中断时结束。"
	return r
}

// Practice is read-only. Every playback uses the same returned snapshot, not a new roll.
func (s *Service) Practice(owner uint64) (match.Report, error) {
	var x Snapshot
	var plans [2]match.SetPieces
	var policy match.ConflictPolicy
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var err error
		x, err = matchRoster(tx, owner)
		if err != nil {
			return err
		}
		plans[0], err = loadTactics(tx, owner)
		if err != nil {
			return err
		}
		policy, err = conflictPolicy(tx)
		return err
	})
	var players [14]match.Player
	if err != nil {
		return match.Report{}, publicError(err)
	}
	if x.Lineup != nil {
		return practiceSavedLineup(x, policy, plans)
	}
	if err := practiceRoster(x, &players); err != nil {
		return match.Report{}, err
	}
	var raw [4]byte
	rand.Read(raw[:])
	return publicRosterReport(match.SimulatePractice([2]string{x.Club, "海风练习队"}, players, binary.LittleEndian.Uint32(raw[:]), nil, policy, plans)), nil
}

func practiceRoster(x Snapshot, players *[14]match.Player) error {
	versions := make(map[uint64]gameVersion, len(x.Versions))
	for _, v := range x.Versions {
		versions[v.ID] = v
	}
	// Database order differs for regular, preview and substituted lineups.
	slots := map[string][]int{"GK": {0}, "DF": {1, 2}, "MF": {3, 4, 5}, "FW": {6}}
	seen := make(map[uint64]bool, 7)
	for _, p := range x.Players {
		if !p.Starter {
			continue
		}
		v := versions[p.VersionID]
		available := slots[v.Position]
		// A configured profile may legitimately contain five zero stats. Missing
		// configuration is tracked by presence, not by an otherwise legal value.
		_, configured := x.VersionProfiles[p.VersionID]
		if len(available) == 0 || p.ID == 0 || seen[p.ID] || !configured {
			return ErrInvalid
		}
		seen[p.ID] = true
		slots[v.Position] = available[1:]
		players[available[0]] = match.Player{
			ID: p.ID, Name: v.Name, Position: v.Position, Stats: p.Stats, Attributes: p.Attributes, Resistance: x.resistance[v.ID],
			Active: p.SkillActive, Skill: p.Skill, SkillRule: p.SkillRule,
		}
		bindAlbumSkills(&players[available[0]], v.ID, x.album.skills)
	}
	if len(seen) != 7 {
		return ErrInvalid
	}
	academyPlayers(players)
	return nil
}

func academyPlayers(players *[14]match.Player) {
	// Fixed academy opposition: no account IDs, substitutes, equipment or rewards.
	for i, name := range [...]string{"石磊", "陈旭", "吴林", "方浩", "季风", "张弛", "周锐"} {
		v := starters[i]
		players[7+i] = match.Player{Name: name, Position: v.Position, Stats: [5]int{65, 65, 65, 65, 65}, SkillRule: match.PositionRule("training", v.Position)}
		players[7+i].Attributes = attributes.Uniform(players[7+i].Stats)
	}
}

func practiceSavedLineup(x Snapshot, policy match.ConflictPolicy, plans [2]match.SetPieces) (match.Report, error) {
	line := x.Lineup
	if !line.Valid || len(line.SlotAttributes) != 7 {
		return match.Report{}, ErrInvalid
	}
	var players [14]match.Player
	var shape match.Shape
	owned := make(map[uint64]gamePlayer, 7)
	for _, p := range x.Players {
		if p.Starter {
			owned[p.ID] = p
		}
	}
	names := make(map[uint64]string, len(x.Versions))
	for _, version := range x.Versions {
		names[version.ID] = version.Name
	}
	n := 0
	for i, zone := range []string{"goalkeeper", "back", "midfield", "front"} {
		for j, slot := range line.Formation.Slots {
			if slot.Zone != zone {
				continue
			}
			p, ok := owned[line.Slots[slot.SlotID-1]]
			if !ok || names[p.VersionID] == "" {
				return match.Report{}, ErrInvalid
			}
			values := line.SlotAttributes[j].FinalAttributes
			players[n] = match.Player{ID: p.ID, Name: names[p.VersionID], Position: [...]string{"GK", "DF", "MF", "FW"}[i], Stats: values.Summary(), Attributes: values, Active: p.SkillActive, Skill: p.Skill, SkillRule: p.SkillRule}
			players[n].Resistance = x.resistance[p.VersionID]
			bindAlbumSkills(&players[n], p.VersionID, x.album.skills)
			for _, place := range formationPlaces {
				if place.Code == slot.Place {
					shape[n] = match.Place{Row: place.Row, Column: place.Column}
				}
			}
			n++
		}
	}
	academyPlayers(&players)
	for i, column := range []int{2, 1, 3, 0, 2, 4, 2} {
		shape[7+i] = match.Place{Row: 1, Column: column}
	}
	var raw [4]byte
	rand.Read(raw[:])
	return publicRosterReport(match.SimulatePractice([2]string{x.Club, "海风练习队"}, players, binary.LittleEndian.Uint32(raw[:]), &shape, policy, plans)), nil
}
