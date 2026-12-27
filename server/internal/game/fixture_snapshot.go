package game

import (
	"encoding/json"
	"slices"

	"football/internal/attributes"
	"football/internal/match"
)

const attributeRules = "attributes-v1"

type fixtureStarter struct {
	Resistance int          `json:"resistance,omitempty"`
	VersionID  uint64       `json:"version_id"`
	Identity   uint64       `json:"player_id"`
	Rating     int          `json:"rating"`
	Positions  []string     `json:"positions"`
	Player     match.Player `json:"player"`
}

type fixtureTeam struct {
	Bonds     map[uint64][]AlbumSkill `json:"bonds,omitempty"`
	SetPieces match.SetPieces         `json:"set_pieces,omitzero"`
	OwnerID   uint64                  `json:"owner_id"`
	Club      string                  `json:"club"`
	Formation Formation               `json:"formation"`
	Starters  [7]fixtureStarter       `json:"starters"` // index = slot_id - 1
}

// Missing means the original engine. An explicit null must not select it.
type defenseModel int

func (m *defenseModel) UnmarshalJSON(raw []byte) error {
	var value *int
	if err := json.Unmarshal(raw, &value); err != nil || value == nil {
		return ErrInvalid
	}
	*m = defenseModel(*value)
	return nil
}

type fixtureSnapshot struct {
	DefenseModel defenseModel `json:"defense_model,omitempty"`

	RuleVersion string               `json:"rule_version,omitempty"`
	Policy      match.ConflictPolicy `json:"skill_conflicts"`
	Competition string               `json:"competition"`
	StartedAt   int64                `json:"started_at"`
	Seed        uint32               `json:"seed"`
	Teams       [2]fixtureTeam       `json:"teams"`
	Ratings     [2]int               `json:"ratings"`
	Rules       FormationPreview     `json:"rules"`
	Shape       match.Shape          `json:"shape"`
	Order       [14]int              `json:"slot_ids"`
}

func fixtureRules(teams [2]fixtureTeam) FormationPreview {
	var preview FormationPreview
	for i, out := range []*FormationSidePreview{&preview.Left, &preview.Right} {
		team := &teams[i]
		var values [7]attributes.Values
		for _, slot := range team.Formation.Slots {
			idx := slot.SlotID - 1
			p := team.Starters[idx]
			base := p.Player.Attributes
			if base == (attributes.Values{}) {
				base = attributes.Uniform(p.Player.Stats)
			}
			values[idx] = base.Percent(positionPercent(p.Positions, slot))
		}
		*out = formationAttributeSide(team.Formation, teams[1-i].Formation, values)
	}
	return preview
}

// Only server-loaded teams enter this boundary, never client-supplied stats.
func freezeFixture(kind string, startedAt int64, seed uint32, teams [2]fixtureTeam) ([]byte, error) {
	return freezeWithPolicy(kind, startedAt, seed, teams, match.ConflictPolicy{})
}

func freezeWithPolicy(kind string, startedAt int64, seed uint32, teams [2]fixtureTeam, policy match.ConflictPolicy) ([]byte, error) {
	if teams[0].OwnerID == teams[1].OwnerID || startedAt <= 0 || !slices.Contains([]string{"friendly", "challenge", "league"}, kind) {
		return nil, ErrInvalid
	}
	s := fixtureSnapshot{Competition: kind, StartedAt: startedAt, Seed: seed, Teams: teams}
	s.Policy = policy
	s.RuleVersion = attributeRules
	s.DefenseModel = 4
	for side, team := range teams {
		f := team.Formation
		if team.OwnerID == 0 || team.Club == "" || f.ID == 0 || !f.Enabled {
			return nil, ErrInvalid
		}
		if _, err := validateFormation(f.FormationInput); err != nil {
			return nil, err
		}
		var slots [7]FormationSlot
		seen, instances := map[uint64]bool{}, map[uint64]bool{}
		for _, slot := range f.Slots {
			idx := slot.SlotID - 1
			p := team.Starters[idx]
			if p.Identity == 0 || p.VersionID == 0 || p.Player.ID == 0 || p.Player.Name == "" || p.Rating < 1 || seen[p.Identity] || instances[p.Player.ID] {
				return nil, ErrInvalid
			}
			percent := positionPercent(p.Positions, slot)
			if percent == 0 {
				return nil, formationError(ErrInvalid, "第 %d 个站位不符合阵型要求", slot.SlotID)
			}
			seen[p.Identity], instances[p.Player.ID] = true, true
			s.Ratings[side] += positionValue(p.Rating, percent)
			slots[idx] = slot
		}
		n := side * 7
		for i, zone := range []string{"goalkeeper", "back", "midfield", "front"} {
			for idx, slot := range slots {
				if slot.Zone != zone {
					continue
				}
				s.Teams[side].Starters[idx].Player.Position = [...]string{"GK", "DF", "MF", "FW"}[i]
				s.Order[n] = slot.SlotID
				for _, place := range formationPlaces {
					if place.Code == slot.Place {
						s.Shape[n] = match.Place{Row: place.Row, Column: place.Column}
						break
					}
				}
				n++
			}
		}
	}
	s.Rules = fixtureRules(teams)
	return json.Marshal(s)
}

// Replay only the frozen values, even if the catalog or formation has changed.
func playFixture(raw []byte) (match.Report, error) {
	var s fixtureSnapshot
	if err := json.Unmarshal(raw, &s); err != nil {
		return match.Report{}, err
	}
	if s.RuleVersion != "" && s.RuleVersion != attributeRules {
		return match.Report{}, ErrInvalid
	}
	if s.DefenseModel != 0 && ((s.DefenseModel != 1 && s.DefenseModel != 2 && s.DefenseModel != 3 && s.DefenseModel != 4) || s.RuleVersion != attributeRules) {
		return match.Report{}, ErrInvalid
	}
	var players [14]match.Player
	for side, rules := range []FormationSidePreview{s.Rules.Left, s.Rules.Right} {
		bySlot := make(map[int]FormationSlotPreview, 7)
		for _, slot := range rules.Slots {
			bySlot[slot.SlotID] = slot
		}
		for i := side * 7; i < side*7+7; i++ {
			id := s.Order[i]
			slot, ok := bySlot[id]
			if !ok || id < 1 || id > 7 {
				return match.Report{}, ErrInvalid
			}
			delete(bySlot, id)
			starter := s.Teams[side].Starters[id-1]
			players[i] = starter.Player
			players[i].Resistance = starter.Resistance
			players[i].Stats = slot.FinalStats
			players[i].Attributes = attributes.Values{}
			if s.RuleVersion == attributeRules {
				if slot.FormationAttributes == nil || slot.FinalAttributes.Summary() != slot.FinalStats {
					return match.Report{}, ErrInvalid
				}
				players[i].Attributes = slot.FinalAttributes
				bindAlbumSkills(&players[i], starter.VersionID, s.Teams[side].Bonds)
			}
		}
	}
	clubs := [2]string{s.Teams[0].Club, s.Teams[1].Club}
	if s.RuleVersion == "" {
		return match.SimulateWithPolicy(clubs, players, s.Seed, &s.Shape, s.Policy), nil
	}
	plans := [2]match.SetPieces{s.Teams[0].SetPieces, s.Teams[1].SetPieces}
	if s.DefenseModel == 4 {
		return publicRosterReport(match.SimulateWithFinishing(clubs, players, s.Seed, &s.Shape, s.Policy, plans)), nil
	}
	if s.DefenseModel == 3 {
		return publicRosterReport(match.SimulateWithRuns(clubs, players, s.Seed, &s.Shape, s.Policy, plans)), nil
	}
	if s.DefenseModel == 2 {
		return publicRosterReport(match.SimulateWithProgression(clubs, players, s.Seed, &s.Shape, s.Policy, plans)), nil
	}
	if s.DefenseModel == 1 {
		return publicRosterReport(match.SimulateWithDefenseV1(clubs, players, s.Seed, &s.Shape, s.Policy, plans)), nil
	}
	return simulateRoster(clubs, players, s.Seed, &s.Shape, s.Policy, plans)
}
