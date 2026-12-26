package game

import (
	"fmt"
	"sort"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type gameQuestPlayer struct {
	OwnerID        uint64 `gorm:"primaryKey;autoIncrement:false"`
	Beginner       bool
	Unlocked       bool
	LoginReset     int64
	DailyReset     int64
	WeeklyReset    int64
	DailyActivity  int
	WeeklyActivity int
}

type gameQuestProgress struct {
	OwnerID  uint64 `gorm:"primaryKey;autoIncrement:false"`
	TaskID   string `gorm:"primaryKey;size:40"`
	Period   string `gorm:"primaryKey;size:64"`
	Expires  int64
	Metric   string `gorm:"size:16"`
	Progress int
	Claimed  bool
	Complete bool `gorm:"->;-:migration"`
	// Freeze earned rewards, including the resend policy, independently of later edits.
	Earned         *QuestTask `gorm:"serializer:json;type:longtext"`
	RewardsCurrent bool
}

type gameQuestBatch struct {
	OwnerID uint64      `gorm:"primaryKey;autoIncrement:false"`
	Draw    QuestDraw   `gorm:"serializer:json;type:longtext"`
	Cards   []QuestCard `gorm:"serializer:json;type:longtext"`
	Taken   int
}

func migrateQuestProgress(tx *gorm.DB) error {
	return tx.AutoMigrate(&gameQuestPlayer{}, &gameQuestProgress{}, &gameQuestBatch{})
}

func questHuman(tx *gorm.DB, owner uint64) (bool, error) {
	var account gameAccount
	r := tx.Select("id").Where("id = ? AND is_bot = ?", owner, false).Limit(1).Find(&account)
	return r.RowsAffected == 1, r.Error
}

func registerQuestBeginner(tx *gorm.DB, owner uint64) error {
	if ok, err := questHuman(tx, owner); err != nil || !ok {
		return err
	}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&gameQuestPlayer{OwnerID: owner, Beginner: true}).Error
}

var questZone = time.FixedZone("CST", 8*3600)

func questWindow(q QuestTask, s QuestState) (string, int64) {
	switch q.Category {
	case "daily", "daily_chest":
		return fmt.Sprintf("day:%d", s.DailyReset), s.DailyReset
	case "weekly", "weekly_chest":
		return fmt.Sprintf("week:%d", s.WeeklyReset), s.WeeklyReset
	case "limited":
		return fmt.Sprintf("limited:%d:%d", q.Start, q.End), q.End
	default:
		return q.Category, 0
	}
}

func questEvent(tx *gorm.DB, owner uint64, metric string, amount int, now time.Time) error {
	if amount <= 0 || metric == "" || metric == "activity" {
		return nil
	}
	_, err := syncQuestProgress(tx, owner, metric, amount, now)
	return err
}

type questProgressKey struct{ id, period string }

func loadQuestProgress(tx *gorm.DB, owner uint64, now time.Time, event bool, cfg QuestConfig) (map[questProgressKey]gameQuestProgress, error) {
	var saved []gameQuestProgress
	query := tx.Where("owner_id = ?", owner)
	if event {
		// No need to deserialize reward snapshots on the hot path.
		query = query.Select("task_id, period, metric, progress, claimed, earned IS NOT NULL AS complete").Where("expires = 0 OR expires > ?", now.UnixMilli())
	}
	if err := query.Find(&saved).Error; err != nil {
		return nil, err
	}
	index := make(map[questProgressKey]gameQuestProgress, len(saved))
	expired := false
	var pending []questProgressKey
	for _, r := range saved {
		if !r.Claimed && r.Earned != nil {
			earned := r.Earned.Rewards
			r.Earned.Rewards = resolveQuestRewards(r.TaskID, earned, r.RewardsCurrent)
			if len(r.Earned.Rewards) == 0 {
				r.Earned.Rewards = cfg.replacementRewards(r.TaskID, earned)
			}
		}
		if r.Expires > 0 && r.Expires <= now.UnixMilli() {
			expired = true
			if !r.Claimed && r.Earned != nil && r.Earned.Resend {
				if len(r.Earned.Rewards) == 0 {
					pending = append(pending, questProgressKey{r.TaskID, r.Period})
					continue
				}
				row := QuestRow{QuestTask: *r.Earned, Period: r.Period, Expires: r.Expires, Progress: r.Progress}
				if err := sendQuestMail(tx, owner, row, now); err != nil {
					return nil, err
				}
			}
			continue
		}
		index[questProgressKey{r.TaskID, r.Period}] = r
	}
	if expired {
		cleanup := tx.Where("owner_id = ? AND expires > 0 AND expires <= ?", owner, now.UnixMilli())
		for _, key := range pending {
			cleanup = cleanup.Where("NOT (task_id = ? AND period = ?)", key.id, key.period)
		}
		if err := cleanup.Delete(&gameQuestProgress{}).Error; err != nil {
			return nil, err
		}
	}
	return index, nil
}

func questClock(now time.Time) QuestState {
	local := now.In(questZone)
	midnight := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, questZone)
	return QuestState{
		Now: now.UnixMilli(), Tasks: []QuestRow{}, Cards: []QuestCard{},
		DailyReset:  midnight.AddDate(0, 0, 1).UnixMilli(),
		WeeklyReset: midnight.AddDate(0, 0, 7-(int(local.Weekday())+6)%7).UnixMilli(),
	}
}

// Caller serializes the account. Events only advance progress; inbox delivery is
// deferred to a state sync so unrelated business operations need no mail writes.
func syncQuestProgress(tx *gorm.DB, owner uint64, metric string, amount int, now time.Time) (QuestState, error) {
	s := questClock(now)
	if ok, err := questHuman(tx, owner); err != nil || !ok {
		return s, err
	}
	var p gameQuestPlayer
	if err := tx.Where("owner_id = ?", owner).Limit(1).Find(&p).Error; err != nil {
		return s, err
	}
	p.OwnerID = owner
	before := p
	if metric == "login" {
		if p.LoginReset >= s.DailyReset {
			return s, nil
		}
		amount = 1
		p.LoginReset = s.DailyReset
	}
	cfg, err := readQuestConfig(tx)
	if err != nil {
		return s, err
	}
	s.Beginner = p.Beginner
	s.Draw = cfg.Draw
	if p.DailyReset != s.DailyReset {
		p.DailyActivity = 0
	}
	if p.WeeklyReset != s.WeeklyReset {
		p.WeeklyActivity = 0
	}
	index, err := loadQuestProgress(tx, owner, now, metric != "", cfg)
	if err != nil {
		return s, err
	}
	// Resolve ordinary tasks before chests, regardless of their display order.
	sort.SliceStable(cfg.Tasks, func(i, j int) bool {
		a, b := cfg.Tasks[i], cfg.Tasks[j]
		if (a.Metric == "activity") != (b.Metric == "activity") {
			return b.Metric == "activity"
		}
		return a.Sort < b.Sort
	})
	var changed []gameQuestProgress
	hasBeginner, blocked := false, false
	for _, q := range cfg.Tasks {
		if !q.Enabled || q.Category == "beginner" && !p.Beginner || q.Category == "limited" && (s.Now < q.Start || s.Now >= q.End) {
			continue
		}
		if metric != "" && q.Metric != metric && q.Metric != "activity" && q.Category != "beginner" {
			continue
		}
		period, expires := questWindow(q, s)
		r := index[questProgressKey{q.ID, period}]
		locked := false
		if q.Category == "beginner" {
			hasBeginner = true
			locked = blocked && !r.Claimed
			blocked = blocked || !r.Claimed
		}
		if r.Complete {
			continue
		}
		if r.Earned != nil {
			// Ordering and stage dependencies follow the current template.
			sortOrder, chain, stage := q.Sort, q.Chain, q.Stage
			q = *r.Earned
			q.Sort, q.Chain, q.Stage = sortOrder, chain, stage
		} else {
			previous := r.Progress
			if r.Metric != q.Metric {
				r.Progress = 0
			}
			switch {
			case q.Category == "daily_chest":
				r.Progress = p.DailyActivity
			case q.Category == "weekly_chest":
				r.Progress = p.WeeklyActivity
			case metric == q.Metric && !locked:
				r.Progress += min(amount, q.Target)
			}
			if r.Progress >= q.Target {
				r.Progress = q.Target
				r.Earned = &q
				r.RewardsCurrent = true
				if q.Activity > 0 {
					if q.Category == "daily" {
						p.DailyReset = s.DailyReset
						p.DailyActivity += q.Activity
					}
					p.WeeklyReset = s.WeeklyReset
					p.WeeklyActivity += q.Activity
				}
			}
			// Partial chest progress is derived from activity, never stored separately.
			if r.Earned != nil || q.Metric != "activity" && (r.Progress != previous || previous > 0 && r.Metric != q.Metric) {
				r.OwnerID = owner
				r.TaskID = q.ID
				r.Period = period
				r.Expires = expires
				r.Metric = q.Metric
				changed = append(changed, r)
			}
		}
		if metric == "" {
			s.Tasks = append(s.Tasks, QuestRow{QuestTask: q, Period: period, Expires: expires, Progress: r.Progress, Claimed: r.Claimed, Locked: locked})
		}
	}
	if len(changed) > 0 {
		if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).CreateInBatches(&changed, 80).Error; err != nil {
			return s, err
		}
	}
	if hasBeginner && !blocked {
		p.Unlocked = true
	}
	if p != before {
		if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&p).Error; err != nil {
			return s, err
		}
	}
	s.DailyActivity = p.DailyActivity
	s.WeeklyActivity = p.WeeklyActivity
	if p.Unlocked && cfg.Draw.Enabled {
		s.Remaining = cfg.Draw.Count * cfg.Draw.Rounds
	}
	return s, nil
}

func questPriority(r QuestRow) int {
	if r.Claimed {
		return 2
	}
	if !r.Locked && r.Progress >= r.Target {
		return 0
	}
	return 1
}

func questState(tx *gorm.DB, owner uint64, now time.Time) (QuestState, error) {
	s, err := syncQuestProgress(tx, owner, "", 0, now)
	if err != nil {
		return s, err
	}
	first := map[string]int{}
	for _, r := range s.Tasks {
		if r.Chain != "" && !r.Claimed && (first[r.Chain] == 0 || r.Stage < first[r.Chain]) {
			first[r.Chain] = r.Stage
		}
	}
	for i, r := range s.Tasks {
		if r.Chain != "" && !r.Claimed {
			s.Tasks[i].Locked = r.Stage != first[r.Chain]
		}
	}
	sort.SliceStable(s.Tasks, func(i, j int) bool {
		a, b := s.Tasks[i], s.Tasks[j]
		if questPriority(a) != questPriority(b) {
			return questPriority(a) < questPriority(b)
		}
		return a.Sort < b.Sort
	})
	_, err = loadQuestBatch(tx, owner, &s)
	return s, err
}

func loadQuestBatch(tx *gorm.DB, owner uint64, s *QuestState) (gameQuestBatch, error) {
	var b gameQuestBatch
	if !s.Beginner {
		return b, nil
	}
	if err := tx.Where("owner_id = ?", owner).Limit(1).Find(&b).Error; err != nil {
		return b, err
	}
	if b.OwnerID != 0 {
		if b.Taken < 1 || b.Taken > len(b.Cards) {
			return b, errInternal
		}
		b.Draw.Enabled = s.Draw.Enabled
		s.Draw = b.Draw
		s.Cards = b.Cards[:b.Taken:b.Taken]
		if s.Draw.Enabled {
			s.Remaining = len(b.Cards) - b.Taken
		}
	}
	return b, nil
}

func questClaim(tx *gorm.DB, owner uint64, id, period string, now time.Time) ([]QuestRow, error) {
	if (id == "") != (period == "") {
		return nil, ErrInvalid
	}
	s, err := questState(tx, owner, now)
	if err != nil {
		return nil, err
	}
	var rows []QuestRow
	// A single claim-all can consume multiple already completed chain stages.
	sort.SliceStable(s.Tasks, func(i, j int) bool { return s.Tasks[i].Stage < s.Tasks[j].Stage })
	blocked := map[string]bool{}
	beginnerLeft, claimedBeginner := false, false
	for _, r := range s.Tasks {
		if r.Claimed {
			continue
		}
		if id == "" && r.Chain != "" {
			r.Locked = blocked[r.Chain]
		}
		if questPriority(r) != 0 || id != "" && (id != r.ID || period != r.Period) {
			blocked[r.Chain] = true
			beginnerLeft = beginnerLeft || r.Category == "beginner"
			continue
		}
		op := tx.Model(&gameQuestProgress{}).Where("owner_id = ? AND task_id = ? AND period = ? AND claimed = ?", owner, r.ID, r.Period, false).Update("claimed", true)
		if err := expectRows(op, 1); err != nil {
			return nil, err
		}
		r.Claimed = true
		claimedBeginner = claimedBeginner || r.Category == "beginner"
		rows = append(rows, r)
	}
	if len(rows) == 0 {
		return nil, ErrConflict
	}
	if claimedBeginner && !beginnerLeft {
		if err := tx.Model(&gameQuestPlayer{OwnerID: owner}).Update("unlocked", true).Error; err != nil {
			return nil, err
		}
	}
	return rows, nil
}

func questDrawCards(tx *gorm.DB, owner uint64, count, offset int, now time.Time) ([]QuestCard, error) {
	if count <= 0 || offset < 0 {
		return nil, ErrInvalid
	}
	s, err := syncQuestProgress(tx, owner, "", 0, now)
	if err != nil {
		return nil, err
	}
	b, err := loadQuestBatch(tx, owner, &s)
	if err != nil {
		return nil, err
	}
	if offset != len(s.Cards) || s.Remaining == 0 {
		return nil, ErrConflict
	}
	if count != 1 && count != s.Remaining {
		return nil, ErrInvalid
	}
	if offset == 0 {
		cards, err := rollQuestCards(tx, s.Draw)
		if err != nil {
			return nil, err
		}
		if len(cards) != s.Remaining {
			return nil, errInternal
		}
		b := gameQuestBatch{OwnerID: owner, Draw: s.Draw, Cards: cards, Taken: count}
		if err := tx.Create(&b).Error; err != nil {
			return nil, err
		}
		return cards[:count:count], nil
	}
	op := tx.Model(&b).Where("taken = ?", offset).Update("taken", offset+count)
	if err := expectRows(op, 1); err != nil {
		return nil, err
	}
	return b.Cards[offset : offset+count : offset+count], nil
}
