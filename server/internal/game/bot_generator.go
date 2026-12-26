package game

import (
	"cmp"
	"crypto/rand"
	"football/internal/attributes"
	random "math/rand/v2"
	"reflect"
	"slices"
	"strings"

	"gorm.io/gorm"
)

var botStyles = []string{"攻守均衡", "进攻强势", "防守铁壁", "中场控制", "边路突破", "巨星带队"}

type botMember struct {
	BaseAttributes attributes.Values `gorm:"serializer:json" json:"base_attributes"`
	ID             uint64            `json:"version_id"`
	PlayerID       uint64            `json:"player_id"`
	Name           string            `json:"name"`
	Rating         int               `json:"rating"`
	Stats          [5]int            `gorm:"serializer:json" json:"stats"`
	Positions      []string          `gorm:"serializer:json" json:"positions"`
}

type botDraft struct {
	Manager   string       `json:"manager"`
	Club      string       `json:"club"`
	Style     string       `json:"style"`
	Target    int          `json:"target"`
	Score     int          `json:"score"`
	Formation Formation    `json:"formation"`
	Members   [7]botMember `json:"members"`
}

type botPool struct {
	names   botNamePool
	players []botMember
	forms   []Formation
}

func botCatalog(tx *gorm.DB) *gorm.DB {
	return tx.Table("game_versions v").Select("v.id, v.player_id, v.name, p.rating, p.positions, p.base_stats AS stats, a.attributes AS base_attributes").
		Joins("JOIN game_version_attributes a ON a.version_id=v.id").
		Joins("JOIN game_version_profiles p ON p.version_id=v.id").Where("v.tombstoned = ? AND p.rating BETWEEN 1 AND 999", false)
}

func loadBotPool(tx *gorm.DB) (botPool, error) {
	pool := botPool{names: botNamePool{}}
	if err := legacyPool(botCatalog(tx)).Find(&pool.players).Error; err != nil {
		return pool, err
	}
	var ids []uint64
	if err := tx.Model(&gameFormation{}).Where("enabled = ?", true).Pluck("id", &ids).Error; err != nil {
		return pool, err
	}
	for _, id := range ids {
		f, err := loadFormation(tx, id)
		if err != nil {
			return pool, err
		}
		if _, err := validateFormation(f.FormationInput); err != nil {
			return pool, err
		}
		pool.forms = append(pool.forms, f)
	}
	return pool, nil
}

func styleWeight(style string, slot FormationSlot, star int) int {
	switch style {
	case "进攻强势":
		if slot.Zone == "front" {
			return 12
		}
	case "防守铁壁":
		if slot.Zone == "back" || slot.Zone == "goalkeeper" {
			return 8
		}
	case "中场控制":
		if slot.Zone == "midfield" {
			return 10
		}
	case "边路突破":
		if strings.Contains(slot.Place, "wide") {
			return 12
		}
	case "巨星带队":
		if slot.SlotID == star {
			return 24
		}
	}
	return 0
}

func styleFit(style string, f Formation) int {
	total := 0
	for _, slot := range f.Slots {
		total += styleWeight(style, slot, 0)
	}
	return total
}

func (pool botPool) pick(low, high, tolerance int, style string, formationID uint64) (botDraft, error) {
	if low < 7 || low > high || high > 6993 || tolerance < 0 || tolerance > 6993 || style != "" && !slices.Contains(botStyles, style) {
		return botDraft{}, ErrInvalid
	}
	if style == "" {
		style = botStyles[random.IntN(len(botStyles))]
	}
	forms := slices.Clone(pool.forms)
	random.Shuffle(len(forms), func(i, j int) { forms[i], forms[j] = forms[j], forms[i] })
	slices.SortStableFunc(forms, func(a, b Formation) int { return cmp.Compare(styleFit(style, b), styleFit(style, a)) })
	target := low + random.IntN(high-low+1)
	minScore, maxScore := target-tolerance, target+tolerance
	if low != high {
		minScore, maxScore = max(low, minScore), min(high, maxScore)
	}
	var choices []*botSearch
	available := false
	for _, f := range forms {
		if formationID != 0 && f.ID != formationID {
			continue
		}
		available = true
		if search := pool.prepare(f, style, target); search != nil {
			choices = append(choices, search)
		}
	}
	if !available {
		return botDraft{}, formationError(ErrInvalid, "没有可用的启用阵型")
	}
	if len(choices) == 0 {
		return botDraft{}, formationError(ErrInvalid, "图鉴中缺少匹配阵型的球员位置")
	}
	exhausted := false
	for delta := 0; delta <= tolerance; delta++ {
		for _, score := range []int{target - delta, target + delta} {
			if score < minScore || score > maxScore {
				continue
			}
			for _, search := range choices {
				if search.solve(0, score) {
					d := search.draft
					d.Score = score
					d.Manager, d.Club = pool.names.next(botManager), pool.names.next(botClub)
					return d, nil
				}
				exhausted = exhausted || search.budget <= 0
			}
			if delta == 0 {
				break
			}
		}
	}
	if exhausted {
		return botDraft{}, formationError(ErrInvalid, "已达到选人搜索上限，请重试或调整目标分数")
	}
	return botDraft{}, formationError(ErrInvalid, "在允许误差内无法组成符合分数的七人阵容")
}

type botSearch struct {
	draft      botDraft
	order      [7]int
	candidates [7][]botMember
	min, max   [8]int
	used       map[uint64]bool
	budget     int
}

func (pool botPool) prepare(f Formation, style string, target int) *botSearch {
	s := &botSearch{draft: botDraft{Style: style, Target: target, Formation: f}, used: make(map[uint64]bool), budget: 50000}
	star := 1 + random.IntN(7)
	var weights [7]int
	sum := 0
	for _, slot := range f.Slots {
		idx := slot.SlotID - 1
		weights[idx] = styleWeight(style, slot, star) + random.IntN(7) - 3
		sum += weights[idx]
	}
	for _, slot := range f.Slots {
		i := slot.SlotID - 1
		s.order[i] = i
		var options []botMember
		for _, p := range pool.players {
			if slices.ContainsFunc(p.Positions, func(code string) bool { return slices.Contains(slot.AllowedPositions, code) }) {
				options = append(options, p)
			}
		}
		if len(options) == 0 {
			return nil
		}
		ideal := (target-sum)/7 + weights[i]
		random.Shuffle(len(options), func(a, b int) { options[a], options[b] = options[b], options[a] })
		slices.SortStableFunc(options, func(a, b botMember) int {
			return cmp.Compare(max(a.Rating-ideal, ideal-a.Rating), max(b.Rating-ideal, ideal-b.Rating))
		})
		s.candidates[i] = options
	}
	slices.SortFunc(s.order[:], func(a, b int) int { return cmp.Compare(len(s.candidates[a]), len(s.candidates[b])) })
	for k := 6; k >= 0; k-- {
		lo, hi := 999, 0
		for _, p := range s.candidates[s.order[k]] {
			lo, hi = min(lo, p.Rating), max(hi, p.Rating)
		}
		s.min[k], s.max[k] = lo+s.min[k+1], hi+s.max[k+1]
	}
	return s
}

func (s *botSearch) solve(depth, remaining int) bool {
	if remaining < s.min[depth] || remaining > s.max[depth] {
		return false
	}
	if depth == 7 {
		return remaining == 0
	}
	i := s.order[depth]
	for _, p := range s.candidates[i] {
		if s.budget <= 0 {
			return false
		}
		s.budget--
		if s.used[p.PlayerID] {
			continue
		}
		s.used[p.PlayerID] = true
		s.draft.Members[i] = p
		if s.solve(depth+1, remaining-p.Rating) {
			return true
		}
		delete(s.used, p.PlayerID)
	}
	return false
}

// Persist only a server-generated draft, inside the caller's per-team transaction.
func createBotTeam(tx *gorm.DB, draft botDraft) (uint64, error) {
	if err := lockFormations(tx); err != nil {
		return 0, err
	}
	f, err := loadFormation(tx, draft.Formation.ID)
	if err != nil {
		return 0, err
	}
	if !f.Enabled || !reflect.DeepEqual(f, draft.Formation) {
		return 0, ErrConflict
	}
	var ids []uint64
	for _, p := range draft.Members {
		ids = append(ids, p.ID)
	}
	var rows []botMember
	if err := botCatalog(tx).Where("v.id IN ?", ids).Find(&rows).Error; err != nil {
		return 0, err
	}
	byID := map[uint64]botMember{}
	for _, p := range rows {
		byID[p.ID] = p
	}
	for _, p := range draft.Members {
		if !reflect.DeepEqual(byID[p.ID], p) {
			return 0, ErrConflict
		}
	}
	a := gameAccount{IsBot: true, Username: "bot-" + rand.Text(), PasswordHash: "!", Manager: draft.Manager, Club: draft.Club, AvatarSeed: botAvatarSeed()}
	if err := tx.Create(&a).Error; err != nil {
		return 0, err
	}
	line := gameLineup{OwnerID: a.ID, FormationID: f.ID}
	return writeBotRoster(tx, line, draft)
}

func writeBotRoster(tx *gorm.DB, line gameLineup, draft botDraft) (uint64, error) {
	for i, p := range draft.Members {
		player := gamePlayer{OwnerID: line.OwnerID, VersionID: p.ID}
		if err := tx.Create(&player).Error; err != nil {
			return 0, err
		}
		line.Slots[i] = player.ID
	}
	score, err := saveTeamLineup(tx, line)
	if err != nil {
		return 0, err
	}
	if score != draft.Score {
		return 0, ErrConflict
	}
	return line.OwnerID, nil
}
