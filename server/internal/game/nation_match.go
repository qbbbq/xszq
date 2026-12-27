package game

import (
	"football/internal/attributes"
	"football/internal/cards"
	"football/internal/match"
	"gorm.io/gorm"
)

func nationMatchFormation(tx *gorm.DB, name string) (Formation, error) {
	var row gameFormation
	if err := tx.Where("name = ? AND enabled = ?", name, true).Find(&row).Error; err != nil {
		return Formation{}, err
	}
	if row.ID == 0 || row.Name != name {
		return Formation{}, ErrInvalid
	}
	f, err := loadFormation(tx, row.ID)
	if err != nil {
		return Formation{}, err
	}
	_, err = validateFormation(f.FormationInput)
	return f, err
}

// loadFormation returns slot ID order; the engine groups those slots by line.
func nationMatchSlots(f Formation) (slots []FormationSlot) {
	for _, zone := range []string{"goalkeeper", "back", "midfield", "front"} {
		for _, slot := range f.Slots {
			if slot.Zone == zone {
				slots = append(slots, slot)
			}
		}
	}
	return slots
}

func buildNation(tx *gorm.DB, s NationSeason, difficulty int) (NationTeam, error) {
	if difficulty < 1 || difficulty > 5 || difficulty > len(s.Levels) || len(s.Players) != 7 || s.Country == "" {
		return NationTeam{}, ErrInvalid
	}
	level := s.Levels[difficulty-1]
	if level.Enhance < 1 || level.Enhance > 9 || level.Skill < 1 || level.Skill > 9 || level.Fixed < 0 || level.Fixed > 1000 || level.Percent < 0 || level.Percent > 500 {
		return NationTeam{}, ErrInvalid
	}
	f, err := nationMatchFormation(tx, s.Formation)
	if err != nil {
		return NationTeam{}, err
	}
	var x Snapshot
	for _, id := range s.Players {
		x.Players = append(x.Players, gamePlayer{ID: id, VersionID: id})
	}
	if err := x.loadPlayerStats(tx, s.Players); err != nil {
		return NationTeam{}, err
	}
	versions := make(map[uint64]gameVersion, 7)
	for _, v := range x.Versions {
		versions[v.ID] = v
	}
	team := NationTeam{Shape: f, Formation: f.Name, Country: s.Country}
	seen := make(map[uint64]bool, 7)
	for i, slot := range nationMatchSlots(f) {
		p := x.Players[i]
		v := versions[p.VersionID]
		if v.PlayerID == 0 || seen[v.PlayerID] || v.Quality < cards.Purple || v.Quality == cards.Blue || v.Quality > cards.Supreme || !FormationSlotAccepts(p.Positions, slot.AllowedPositions) {
			return NationTeam{}, ErrInvalid
		}
		seen[v.PlayerID] = true
		base := p.BaseAttributes.Growth(30, level.Enhance, p.GrowthFactor)
		// Apply the floored five-stat bonus without flattening individual traits.
		bonus := base.Summary()
		for k, stat := range bonus {
			bonus[k] = stat*level.Percent/100 + level.Fixed
		}
		values := base.Add(attributes.Uniform(bonus))
		position := map[string]string{"goalkeeper": "GK", "back": "DF", "midfield": "MF", "front": "FW"}[slot.Zone]
		player := match.Player{ID: v.ID, Name: v.Name, Position: position, Stats: values.Summary(), Attributes: values,
			Resistance: x.resistance[v.ID]}
		// Only a compiled, enabled skill belongs in the frozen national lineup.
		// A description alone must not affect either positioning or skill casts.
		if rule := x.live[v.ID]; p.Skill != "" && rule.ID != "" && rule.Live != nil && p.SkillLevel != nil && *p.SkillLevel >= 1 && *p.SkillLevel <= 9 {
			// Nation skills start unlocked. Scale activation, not strength or cooldown.
			live := *rule.Live
			live.Chance = (live.Chance*level.Skill + 8) / 9
			rule.Live = &live
			rule.Rebound.Chance = (rule.Rebound.Chance*level.Skill + 8) / 9
			player.Active, player.Skill, player.SkillRule = true, p.Skill, rule
		}
		team.Squad[i] = player
		team.Players = append(team.Players, NationPlayer{ID: v.ID, Name: v.Name, Position: position, Quality: int(v.Quality), Stats: player.Stats, Skill: player.Skill})
		for _, stat := range player.Stats {
			team.Rating += stat
		}
	}
	team.Rating /= 5
	return team, nil
}

func simulateNation(tx *gorm.DB, owner uint64, team NationTeam, seed int64) (match.Report, error) {
	if owner == 0 || team.Country == "" {
		return match.Report{}, ErrInvalid
	}
	home, _, err := competitionTeam(tx, owner)
	if err != nil {
		return match.Report{}, err
	}
	f := team.Shape
	if f.Name != team.Formation || len(f.Slots) != 7 {
		return match.Report{}, ErrInvalid
	}
	// The national lineup's preview is final. Use its shape, not a second
	// attribute pass with opponent-dependent bonuses or reductions.
	f.Bonuses, home.Formation.Counters = nil, nil
	away := fixtureTeam{OwnerID: ^uint64(0), Club: team.Country, Formation: f}
	for i, slot := range nationMatchSlots(f) {
		p := team.Squad[i]
		away.Starters[slot.SlotID-1] = fixtureStarter{Player: p, VersionID: p.ID, Identity: p.ID,
			Resistance: p.Resistance, Positions: slot.AllowedPositions, Rating: team.Rating}
	}
	raw, err := freezeCurrentFixture(tx, "challenge", 1, uint32(seed), [2]fixtureTeam{home, away})
	if err != nil {
		return match.Report{}, err
	}
	return playFixture(raw)
}
