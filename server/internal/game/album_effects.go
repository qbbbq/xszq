package game

import (
	"slices"
	"strconv"

	"football/internal/attributes"
	"football/internal/match"
	"gorm.io/gorm"
)

type albumEffects struct {
	fixedCap, percentCap int
	bonuses              []albumBonusGroup
	skills               map[uint64][]AlbumSkill
}

type albumBonusGroup struct {
	name    string
	bonuses []AlbumBonus
}

func (x *Snapshot) loadAlbumEffects(tx *gorm.DB, owner uint64) error {
	x.album = albumEffects{}
	if !tx.Migrator().HasTable(&gameAlbumProgress{}) {
		return nil
	}
	p, err := loadAlbumProgress(tx, owner)
	if err != nil || len(p.Counts) == 0 {
		return err
	}
	c, err := loadAlbumConfig(tx, false)
	if err != nil {
		return err
	}
	x.album = resolveAlbumEffects(c, p, x.Players)
	return nil
}

func resolveAlbumEffects(c AlbumConfig, p AlbumProgress, players []gamePlayer) albumEffects {
	e := albumEffects{fixedCap: c.FixedCap, percentCap: c.PercentCap, skills: make(map[uint64][]AlbumSkill)}
	starting := make(map[uint64]bool, 7)
	for _, player := range players {
		if player.Starter {
			starting[player.VersionID] = true
		}
	}
	equipped := p.Equipped[:min(3, len(p.Equipped))]
	seen := make(map[albumConfigSkillKey]bool)
	for _, b := range c.Bonds {
		level := b.Level(p.Counts)
		if level == 0 {
			continue
		}
		if bonuses := b.Tiers[level-1].Bonuses; len(bonuses) != 0 {
			e.bonuses = append(e.bonuses, albumBonusGroup{b.Name, bonuses})
		}
		if !slices.Contains(equipped, b.Key) {
			continue
		}
		for _, tier := range b.Tiers[:level] {
			for _, s := range tier.Skills {
				if !starting[s.Target] || s.Kind == "duo" && !starting[s.Partner] {
					continue
				}
				key := albumConfigSkillKey{s.Kind, s.Target, s.Partner}
				switch s.Kind {
				case "genius", "king":
					// One of each kind per version; duo does not occupy a personal slot.
					key.partner = 0
				case "duo":
					if key.target > key.partner {
						key.target, key.partner = key.partner, key.target
					}
				default:
					continue
				}
				if !seen[key] {
					seen[key] = true
					e.skills[s.Target] = append(e.skills[s.Target], s)
				}
			}
		}
	}
	return e
}

func bindAlbumSkills(player *match.Player, version uint64, skills map[uint64][]AlbumSkill) {
	if len(skills) == 0 {
		return
	}
	// A duo partner may have no personal skill. Keep instance IDs for set pieces.
	player.VersionID = version
	for _, skill := range skills[version] {
		player.Bonds = append(player.Bonds, match.BondSkill(skill))
	}
}

func simulateRoster(clubs [2]string, players [14]match.Player, seed uint32, shape *match.Shape, policy match.ConflictPolicy, plans [2]match.SetPieces) (match.Report, error) {
	return publicRosterReport(match.SimulateWithSetPieces(clubs, players, seed, shape, policy, plans)), nil
}

func publicRosterReport(report match.Report) match.Report {
	// Skill parameters belong to the private kickoff snapshot, never the report.
	for i := range report.Players {
		report.Players[i].Bonds = nil
		report.Players[i].VersionID = 0
	}
	return report
}

// Each row follows attributeGroups: a summary key and its three traits.
var albumStatKeys = [5][4]string{
	{"attack", "speed", "shooting", "free_kick"},
	{"defense", "aggression", "interference", "tackling"},
	{"organization", "ball_control", "passing", "awareness"},
	{"body", "control", "stamina", "strength"},
	{"goalkeeping", "reaction", "positioning", "handling"},
}

func (e albumEffects) apply(p *gamePlayer, position string) {
	p.BondAttributes, p.BondBonus, p.BondSources = attributes.Values{}, [5]int{}, nil
	if len(e.bonuses) == 0 {
		return
	}
	version := strconv.FormatUint(p.VersionID, 10)
	type bonus struct{ fixed, percent int }
	totals := make(map[string]bonus)
	for _, group := range e.bonuses {
		matched := false
		for _, b := range group.bonuses {
			if !(b.Scope == "all" || b.Scope == "position" && b.Target == position ||
				b.Scope == "version" && b.Target == version || b.Scope == "country" && b.Target == p.Country) {
				continue
			}
			sum := totals[b.Stat]
			totals[b.Stat] = bonus{sum.fixed + b.Fixed, sum.percent + b.Percent}
			matched = true
		}
		if matched {
			p.BondSources = append(p.BondSources, group.name)
		}
	}
	if len(p.BondSources) == 0 {
		return
	}
	before := p.Attributes
	for i, group := range attributeGroups(&p.Attributes) {
		whole := totals[albumStatKeys[i][0]]
		for j, value := range group {
			trait := totals[albumStatKeys[i][j+1]]
			f, pct := whole.fixed+trait.fixed, whole.percent+trait.percent
			if e.fixedCap > 0 {
				f = min(f, e.fixedCap)
			}
			if e.percentCap > 0 {
				pct = min(pct, e.percentCap)
			}
			*value += positionValue(*value, pct) + f
		}
	}
	p.BondAttributes = p.Attributes.Sub(before)
	// The difference of rounded summaries can differ from rounding the difference.
	stats := p.Attributes.Summary()
	for i := range stats {
		p.BondBonus[i] = stats[i] - p.Stats[i]
	}
	p.Stats = stats
}
