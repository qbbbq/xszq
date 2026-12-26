package game

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"time"

	"football/internal/match"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Pending rows belong only to the initiating account. A completed row is also
// the idempotency receipt: replay the recorded output, never run a new engine.
type gameContest struct {
	ID          uint64
	OwnerID     uint64 `gorm:"not null;index"`
	Opponent    uint64 `gorm:"not null;index"`
	Kind        string `gorm:"size:16;not null;index"`
	CreatedAt   int64
	StartedAt   int64  `gorm:"not null;index"`
	Fingerprint string `gorm:"size:64"`
	Snapshot    []byte `gorm:"type:longblob"`
	Report      []byte `gorm:"type:longblob"`
	Summary     []byte `gorm:"type:text"`
}

type ContestSummary struct {
	ID        uint64    `json:"id"`
	Kind      string    `json:"kind"`
	Opponent  uint64    `json:"opponent"`
	Clubs     [2]string `json:"clubs"`
	Ratings   [2]int    `json:"ratings"`
	Shapes    [2]string `json:"shapes"`
	Score     [2]int    `json:"score"`
	StartedAt int64     `json:"started_at"`
}

type ContestPreview struct {
	ContestSummary
	Names [2][7]string     `json:"names"`
	Rules FormationPreview `json:"rules"`
	Quota *ChallengeQuota  `json:"quota,omitempty"`
}

type ChallengeQuota struct {
	Daily  int `json:"daily"`
	Target int `json:"target"`
}

// Kickoff reserves quota even if settlement needs a retry. Lock the initiating
// account when starting a match, before any non-locking read of the transaction.
func challengeQuota(tx *gorm.DB, owner, opponent uint64, now time.Time) (*ChallengeQuota, error) {
	day := now.In(beijing)
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, beijing)
	var used ChallengeQuota
	err := tx.Model(&gameContest{}).Select("COUNT(*) AS daily, COUNT(CASE WHEN opponent = ? THEN 1 END) AS target", opponent).
		Where("owner_id = ? AND kind = ? AND started_at >= ? AND started_at < ?", owner, "challenge", start.Unix(), start.AddDate(0, 0, 1).Unix()).Scan(&used).Error
	return &ChallengeQuota{Daily: max(0, 20-used.Daily), Target: max(0, 3-used.Target)}, err
}

func friendlyRank(a, b int) int {
	d := max(a-b, b-a)
	for rank, bound := range []int{10, 30, 50} {
		if d <= bound {
			return rank
		}
	}
	return 3 + d
}

func friendlyOpponent(tx *gorm.DB, owner uint64, score int) (uint64, error) {
	var last gameContest
	if err := tx.Select("opponent").Where("owner_id = ? AND kind = ? AND started_at > 0", owner, "friendly").Order("started_at DESC, id DESC").Limit(1).Find(&last).Error; err != nil {
		return 0, err
	}
	var count int64
	if err := tx.Model(&gameAccount{}).Where("is_bot = ?", true).Count(&count).Error; err != nil || count == 0 {
		return 0, err
	}
	query := tx.Table("game_accounts a").Joins("JOIN game_lineups l ON l.owner_id = a.id").Where("a.is_bot = ?", true)
	best := 10000
	var choices []uint64
	err := scanTeamScores(tx, query, 0, func(team TeamSummary) {
		if team.Score == 0 {
			return
		}
		rank := friendlyRank(score, team.Score)
		if rank < best {
			best, choices = rank, nil
		}
		if rank == best {
			choices = append(choices, team.ID)
		}
	})
	if err != nil {
		return 0, err
	}
	if len(choices) == 0 {
		return 0, formationError(ErrInvalid, "电脑玩家暂无有效阵容，请稍后再试")
	}
	if len(choices) > 1 {
		for i, id := range choices {
			if id == last.Opponent {
				choices = append(choices[:i], choices[i+1:]...)
				break
			}
		}
	}
	return choices[rand.IntN(len(choices))], nil
}

func competitionTeam(tx *gorm.DB, owner uint64) (fixtureTeam, int, error) {
	if owner == 0 {
		var squad [14]match.Player
		academyPlayers(&squad)
		f := Formation{ID: 9007199254740992, Name: "训练队", FormationInput: formationPresets()[0]}
		team := fixtureTeam{OwnerID: f.ID, Club: "海风练习队", Formation: f}
		for i, slot := range f.Slots {
			p := squad[7+i]
			p.ID = uint64(i + 1)
			team.Starters[i] = fixtureStarter{VersionID: p.ID, Identity: p.ID, Rating: 65, Positions: slot.AllowedPositions, Player: p}
		}
		return team, 455, nil
	}
	var team fixtureTeam
	x, err := matchRoster(tx, owner)
	if err != nil {
		return team, 0, err
	}
	team, score, err := snapshotTeam(owner, x)
	if err != nil {
		return team, 0, err
	}
	team.SetPieces, err = loadTactics(tx, owner)
	return team, score, err
}

func snapshotTeam(owner uint64, x Snapshot) (fixtureTeam, int, error) {
	var team fixtureTeam
	line := x.Lineup
	if line == nil || !line.Valid {
		return team, 0, formationError(ErrInvalid, "球队阵容无效，请先在阵型设置中保存七名首发")
	}
	team.OwnerID, team.Club, team.Formation = owner, x.Club, line.Formation
	team.Bonds = x.album.skills
	versions := map[uint64]gameVersion{}
	for _, v := range x.Versions {
		versions[v.ID] = v
	}
	for _, p := range x.Players {
		if !p.Starter {
			continue
		}
		v := versions[p.VersionID]
		for i, id := range line.Slots {
			if id == p.ID {
				team.Starters[i] = fixtureStarter{VersionID: v.ID, Identity: v.PlayerID, Rating: p.EffectiveRating, Positions: p.Positions, Resistance: x.resistance[v.ID],
					Player: match.Player{ID: id, Name: v.Name, Stats: p.Stats, Attributes: p.Attributes, Active: p.SkillActive, Skill: p.Skill, SkillRule: p.SkillRule}}
			}
		}
	}
	return team, line.Score, nil
}

func contestState(tx *gorm.DB, row *gameContest, choose bool) ([2]fixtureTeam, ContestPreview, string, error) {
	var teams [2]fixtureTeam
	var preview ContestPreview
	var err error
	teams[0], preview.Ratings[0], err = competitionTeam(tx, row.OwnerID)
	if err == nil && choose && row.Kind == "friendly" {
		row.Opponent, err = friendlyOpponent(tx, row.OwnerID, preview.Ratings[0])
	}
	if err == nil {
		teams[1], preview.Ratings[1], err = competitionTeam(tx, row.Opponent)
		if err == ErrUnauthorized {
			err = ErrNotFound
		}
	}
	if err != nil {
		return teams, preview, "", err
	}
	preview.ID, preview.Kind, preview.Opponent = row.ID, row.Kind, row.Opponent
	for i, team := range teams {
		preview.Clubs[i], preview.Shapes[i] = team.Club, team.Formation.Name
		for _, slot := range team.Formation.Slots {
			j := slot.SlotID - 1
			starter := team.Starters[j]
			preview.Names[i][j] = starter.Player.Name
		}
	}
	preview.Rules = fixtureRules(teams)
	// Private balance changes must not invalidate a player's preview ticket.
	visible := teams
	for i := range visible {
		visible[i].Bonds = nil
		visible[i].SetPieces = match.SetPieces{}
		for j := range visible[i].Starters {
			visible[i].Starters[j].Resistance = 0
			if visible[i].Starters[j].Player.SkillRule.Live != nil {
				visible[i].Starters[j].Player.SkillRule = match.SkillRule{}
			}
		}
	}
	data, err := json.Marshal(visible)
	return teams, preview, digest(string(data)), err
}

func (s *Service) PreviewContest(owner uint64, kind string, opponent uint64) (ContestPreview, error) {
	var preview ContestPreview
	if !safeCatalogID(owner) || owner == opponent || !(kind == "friendly" && opponent == 0 || kind == "challenge" && safeCatalogID(opponent)) {
		return preview, ErrInvalid
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		now := s.contestNow()
		if err := tx.Where("started_at = 0 AND created_at < ?", now.Unix()-900).Delete(&gameContest{}).Error; err != nil {
			return err
		}
		row := gameContest{OwnerID: owner, Opponent: opponent, Kind: kind, CreatedAt: now.Unix()}
		_, view, hash, err := contestState(tx, &row, true)
		if err != nil {
			return err
		}
		row.Fingerprint = hash
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		preview, preview.ID = view, row.ID
		if kind == "challenge" {
			preview.Quota, err = challengeQuota(tx, owner, opponent, now)
		}
		return err
	})
	return preview, formationStoreError(err)
}

// Only committed kickoffs are recoverable. Never start a preview on behalf
// of a player, or keep a read cursor open while publishing a result.
func (s *Service) resumeContests(owner uint64, kind string) error {
	q := s.db.Model(&gameContest{}).Where("owner_id = ? AND started_at > 0 AND report IS NULL AND snapshot IS NOT NULL", owner)
	if kind != "" {
		q = q.Where("kind = ?", kind)
	}
	var ids []uint64
	if err := q.Order("started_at, id").Pluck("id", &ids).Error; err != nil {
		return publicError(err)
	}
	var first error
	for _, id := range ids {
		if _, err := s.StartContest(owner, id); err != nil && first == nil {
			first = err
		}
	}
	return first
}

func (s *Service) StartContest(owner, id uint64) (match.Report, error) {
	var report match.Report
	var row gameContest
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if tx.Dialector.Name() == "sqlite" {
			if err := tx.Model(&gameContest{}).Where("id = ? AND owner_id = ?", id, owner).UpdateColumn("id", gorm.Expr("id")).Error; err != nil {
				return err
			}
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND owner_id = ?", id, owner).Take(&row).Error; err != nil {
			return catalogNotFound(err)
		}
		if row.StartedAt != 0 {
			return nil
		}
		var accounts []gameAccount
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id IN ?", []uint64{owner, row.Opponent}).Order("id").Find(&accounts).Error; err != nil {
			return err
		}
		if len(accounts) != 2 && (row.Opponent != 0 || len(accounts) != 1 || accounts[0].ID != owner) {
			return ErrConflict
		}
		now := s.contestNow()
		row.StartedAt = now.Unix()
		if row.StartedAt-row.CreatedAt > 900 {
			return ErrConflict
		}
		if row.Kind == "friendly" {
			q, err := dailyStarts(tx, owner, now)
			if err != nil {
				return err
			}
			if q.Played >= q.Limit {
				return formationError(ErrConflict, "今日友谊赛已达上限，请明天再试")
			}
		} else if row.Kind == "challenge" {
			quota, err := challengeQuota(tx, owner, row.Opponent, now)
			if err != nil {
				return err
			}
			if quota.Daily == 0 {
				return formationError(ErrInvalid, "今日已发起20次挑战，请明天再试")
			}
			if quota.Target == 0 {
				return formationError(ErrInvalid, "今日已挑战该经理人3次，请选择其他对手")
			}
		}
		teams, preview, hash, err := contestState(tx, &row, false)
		if err != nil {
			return err
		}
		if hash != row.Fingerprint {
			return ErrConflict
		}
		if row.Kind == "friendly" {
			if err := startFriendlyReward(tx, owner, id, row.StartedAt); err != nil {
				return err
			}
		}
		row.Snapshot, err = freezeCurrentFixture(tx, row.Kind, row.StartedAt, rand.Uint32(), teams)
		if err != nil {
			return err
		}
		preview.StartedAt = row.StartedAt
		// A new friendly kickoff must commit its reward and settlement together.
		if row.Kind == "friendly" {
			report, err = playFixture(row.Snapshot)
			if err != nil {
				return err
			}
			preview.Score = report.Score
			row.Report, err = json.Marshal(report)
			if err != nil {
				return err
			}
		}
		row.Summary, err = json.Marshal(preview.ContestSummary)
		if err != nil {
			return err
		}
		for _, a := range accounts {
			if err := tx.Create(&gameTeamReference{OwnerID: a.ID, Source: fmt.Sprintf("contest:%d", id)}).Error; err != nil {
				return err
			}
		}
		// Use SQL NULL explicitly: a typed nil []byte can bind as an empty blob.
		values := map[string]any{
			"started_at": row.StartedAt, "snapshot": row.Snapshot, "summary": row.Summary, "report": nil,
		}
		if row.Kind == "friendly" {
			values["report"] = row.Report
		}
		if err := expectRows(tx.Model(&row).Where("started_at = 0").Updates(values), 1); err != nil {
			return err
		}
		if row.Kind == "friendly" {
			return finishMatch(tx, owner, row.Opponent, row.Kind, report)
		}
		return nil
	})
	if err != nil {
		return match.Report{}, formationStoreError(err)
	}
	if len(row.Report) != 0 {
		var saved match.Report
		err = json.Unmarshal(row.Report, &saved)
		return saved, formationStoreError(err)
	}
	// Challenges and legacy frozen friendlies may still have a NULL report. Simulate
	// outside the write lock; only the first publisher may award XP and notify.
	report, err = playFixture(row.Snapshot)
	if err != nil {
		return match.Report{}, formationStoreError(err)
	}
	var summary ContestSummary
	if err := json.Unmarshal(row.Summary, &summary); err != nil {
		return match.Report{}, errInternal
	}
	summary.Score = report.Score
	row.Summary, err = json.Marshal(summary)
	if err != nil {
		return match.Report{}, errInternal
	}
	row.Report, err = json.Marshal(report)
	if err != nil {
		return match.Report{}, errInternal
	}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		write := tx.Model(&row).Where("owner_id = ? AND report IS NULL", owner).Select("Summary", "Report").Updates(&row)
		if write.Error != nil {
			return write.Error
		}
		if write.RowsAffected == 0 {
			var saved gameContest
			if err := tx.Select("report").Where("id = ? AND owner_id = ?", id, owner).Take(&saved).Error; err != nil {
				return err
			}
			report = match.Report{}
			return json.Unmarshal(saved.Report, &report)
		}
		return finishMatch(tx, owner, row.Opponent, row.Kind, report)
	})
	if err != nil {
		return match.Report{}, formationStoreError(err)
	}
	return report, nil
}

func (s *Service) ContestHistory(owner uint64, kind string, page int) ([]ContestSummary, error) {
	if page < 1 || page > 10000000 || kind != "" && kind != "friendly" && kind != "challenge" {
		return nil, ErrInvalid
	}
	if owner != 0 {
		// Keep completed history available even if one settlement still fails.
		_ = s.resumeContests(owner, kind)
	}
	q := s.db.Select("summary").Where("started_at > 0 AND report IS NOT NULL")
	if owner != 0 {
		q = q.Where("(owner_id = ? OR opponent = ?)", owner, owner)
	}
	if kind != "" {
		q = q.Where("kind = ?", kind)
	}
	var records []gameContest
	if err := q.Order("started_at DESC, id DESC").Limit(10).Offset((page - 1) * 10).Find(&records).Error; err != nil {
		return nil, errInternal
	}
	items := make([]ContestSummary, len(records))
	for i, r := range records {
		if err := json.Unmarshal(r.Summary, &items[i]); err != nil {
			return nil, errInternal
		}
	}
	return items, nil
}

func (s *Service) ContestDetails(id uint64) (ContestPreview, error) {
	var record gameContest
	var view ContestPreview
	if err := s.db.Select("summary", "snapshot").Where("id = ? AND started_at > 0 AND report IS NOT NULL", id).Take(&record).Error; err != nil {
		return view, catalogNotFound(err)
	}
	var snap fixtureSnapshot
	if json.Unmarshal(record.Summary, &view.ContestSummary) != nil || json.Unmarshal(record.Snapshot, &snap) != nil {
		return view, errInternal
	}
	view.Rules = snap.Rules
	for i, team := range snap.Teams {
		for j, starter := range team.Starters {
			view.Names[i][j] = starter.Player.Name
		}
	}
	return view, nil
}

func (s *Service) ContestReplay(owner, id uint64) (match.Report, error) {
	var record gameContest
	var report match.Report
	err := s.db.Select("report").Where("id = ? AND started_at > 0 AND report IS NOT NULL AND (owner_id = ? OR opponent = ?)", id, owner, owner).Take(&record).Error
	if err != nil {
		return report, catalogNotFound(err)
	}
	return report, publicError(json.Unmarshal(record.Report, &report))
}
