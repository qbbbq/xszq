package game

import (
	"football/internal/attributes"
	"gorm.io/gorm"
)

type TeamDetail struct {
	Manager   string      `json:"manager"`
	Club      string      `json:"club"`
	Score     int         `json:"score"`
	Formation *Formation  `json:"formation"`
	Members   []botMember `json:"members"`
}

type visitingPlayer struct {
	Attributes  attributes.Values `json:"attributes"`
	Version     gameVersion       `json:"version"`
	Profile     versionProfile    `json:"profile"`
	Stats       [5]int            `json:"stats"`
	Slot        FormationSlot     `json:"slot"`
	GrowthLevel int               `json:"growth_level"`
	CardLevel   int               `json:"card_level"`
	SkillActive bool              `json:"skill_active"`
	FitPercent  int               `json:"fit_percent"`
	GearName    string            `json:"gear_name"`
	GearIcon    string            `json:"gear_icon"`
}

type VisitingTeam struct {
	IsBot     bool              `json:"is_bot"`
	Manager   string            `json:"manager"`
	Club      string            `json:"club"`
	Formation string            `json:"formation"`
	Score     int               `json:"score"`
	Players   [7]visitingPlayer `json:"players"`
}

func (s *Service) VisitTeam(owner, id uint64) (VisitingTeam, error) {
	var view VisitingTeam
	if !safeCatalogID(id) || owner == id {
		return view, ErrInvalid
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		x, err := matchRoster(tx, id)
		// A deleted opponent does not invalidate the visitor's login.
		if err == ErrUnauthorized {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		team, score, err := snapshotTeam(id, x)
		if err != nil {
			return err
		}
		view.IsBot = x.isBot
		view.Manager, view.Club, view.Formation, view.Score = x.Manager, x.Club, team.Formation.Name, score
		byID := make(map[uint64]*visitingPlayer, len(view.Players))
		for i, slot := range team.Formation.Slots {
			p := team.Starters[slot.SlotID-1]
			for _, v := range x.Versions {
				if v.ID == p.VersionID {
					view.Players[i] = visitingPlayer{
						Attributes: p.Player.Attributes, Version: v, Profile: x.VersionProfiles[v.ID],
						Stats: p.Player.Stats, Slot: slot, SkillActive: p.Player.Active,
						FitPercent: positionPercent(p.Positions, slot),
					}
					byID[p.Player.ID] = &view.Players[i]
					break
				}
			}
			if view.Players[i].Version.ID == 0 {
				return ErrInvalid
			}
		}
		for _, p := range x.Players {
			if member := byID[p.ID]; member != nil {
				member.GrowthLevel = p.GrowthLevel
			}
		}
		for _, card := range x.Cards {
			if card.PlayerID != nil {
				if member := byID[*card.PlayerID]; member != nil && member.Version.ID == card.VersionID {
					member.CardLevel = card.Level
				}
			}
		}
		for _, gear := range x.Equipment {
			if gear.PlayerID != nil && (gear.Kind == "boots" || gear.Kind == "gloves") {
				if member := byID[*gear.PlayerID]; member != nil {
					member.GearName, member.GearIcon = gear.Name, gear.Kind
				}
			}
		}
		return nil
	})
	return view, formationStoreError(err)
}

func (s *Service) TeamDetail(owner uint64) (TeamDetail, error) {
	d := TeamDetail{Members: []botMember{}}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var a gameAccount
		if err := tx.Select("id", "manager", "club").First(&a, owner).Error; err != nil {
			return catalogNotFound(err)
		}
		d.Manager, d.Club = a.Manager, a.Club
		line, err := currentLineup(tx, owner)
		if err != nil {
			return err
		}
		var instances []gamePlayer
		if line == nil || !line.Valid {
			if err := tx.Where("owner_id = ? AND starter = ?", owner, true).Order("id").Find(&instances).Error; err != nil {
				return err
			}
		} else {
			d.Formation, d.Score = &line.Formation, line.Score
			var owned []gamePlayer
			if err := tx.Where("owner_id = ? AND id IN ?", owner, line.Slots[:]).Find(&owned).Error; err != nil {
				return err
			}
			byID := map[uint64]gamePlayer{}
			for _, p := range owned {
				byID[p.ID] = p
			}
			for _, id := range line.Slots {
				if !byID[id].Starter {
					return ErrConflict
				}
				instances = append(instances, byID[id])
			}
		}
		var ids []uint64
		for _, p := range instances {
			ids = append(ids, p.VersionID)
		}
		var versions []botMember
		if err := botCatalog(tx).Where("v.id IN ?", ids).Find(&versions).Error; err != nil {
			return err
		}
		byVersion := map[uint64]botMember{}
		for _, v := range versions {
			byVersion[v.ID] = v
		}
		for _, id := range ids {
			m, ok := byVersion[id]
			if !ok {
				return ErrConflict
			}
			d.Members = append(d.Members, m)
		}
		return nil
	})
	return d, formationStoreError(err)
}
