package game

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var questVoucherDefaults = map[string]int64{
	"daily_login": 10, "daily_lineup": 10, "daily_match": 15, "daily_goal": 15,
	"daily_chest_50": 20, "daily_chest_100": 30,
	"weekly_login": 30, "weekly_win": 50, "weekly_train": 30, "weekly_chest_300": 100,
	"goals_10": 50, "goals_50": 100, "goals_100": 200,
	"first_login": 50, "first_match": 50, "first_friendly": 50, "opening_week": 100,
}

func questVouchers(id string) []QuestReward {
	return []QuestReward{{Kind: WalletCurrencyVouchers, Amount: questVoucherDefaults[id]}}
}

func questCoin(r QuestReward) bool { return r.Kind == WalletCurrencyCoins }

// The snapshot version cannot distinguish a former default from an explicit reward.
func resolveQuestRewards(id string, rewards []QuestReward, _ bool) []QuestReward {
	if !slices.ContainsFunc(rewards, questCoin) {
		return rewards
	}
	var out []QuestReward
	if !slices.ContainsFunc(rewards, func(r QuestReward) bool { return r.Kind == WalletCurrencyVouchers }) {
		if questVoucherDefaults[id] == 0 {
			return nil // Hold the entire bundle until an administrator replaces the coins.
		}
		out = questVouchers(id)
	}
	for _, r := range rewards {
		if !questCoin(r) {
			out = append(out, r)
		}
	}
	return out
}

func (c QuestConfig) replacementRewards(id string, earned []QuestReward) []QuestReward {
	for _, q := range c.Tasks {
		if q.ID != id || len(q.Rewards) == 0 {
			continue
		}
		// A replacement may already include some or all of the frozen extras.
		out := slices.Clone(q.Rewards)
		remaining := slices.Clone(q.Rewards)
		for _, r := range earned {
			if questCoin(r) {
				continue
			}
			if i := slices.Index(remaining, r); i >= 0 {
				remaining = slices.Delete(remaining, i, i+1)
			} else {
				out = append(out, r)
			}
		}
		return out
	}
	return nil
}

type gameQuestConfig struct {
	ID       int         `gorm:"primaryKey;autoIncrement:false"`
	Revision uint64      `gorm:"not null"`
	Tasks    []QuestTask `gorm:"serializer:json;type:longtext;not null"`
	Draw     QuestDraw   `gorm:"serializer:json;type:longtext;not null"`
}

func migrateQuestConfig(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&gameQuestConfig{}); err != nil {
		return err
	}
	row := gameQuestConfig{ID: 1, Revision: 1, Draw: QuestDraw{
		Enabled: true, Count: 5, Rounds: 1, Level: 1, Repeat: true,
		Mode: "independent", Quality: 3, Guarantees: 1, Positions: []int{},
		Weights: []int{55, 35, 10, 0, 0, 0, 0, 0}, Pool: []uint64{},
	}}
	add := func(id, category, name, description, metric string, target, points int) {
		row.Tasks = append(row.Tasks, QuestTask{
			ID: id, Category: category, Name: name, Description: description,
			Metric: metric, Target: target, Activity: points, Sort: (len(row.Tasks) + 1) * 10,
			Enabled: true, Resend: category != "beginner" && category != "achievement",
			Stage: 1, Rewards: questVouchers(id),
		})
	}
	add("daily_login", "daily", "每日签到", "登录游戏 1 天", "login", 1, 20)
	add("daily_lineup", "daily", "排兵布阵", "保存阵容 1 次", "lineup", 1, 20)
	add("daily_match", "daily", "绿茵热身", "完成 1 场比赛", "match", 1, 30)
	add("daily_goal", "daily", "破门得分", "累计打进 2 球", "goal", 2, 30)
	add("daily_chest_50", "daily_chest", "每日活跃宝箱", "今日活跃达到 50", "activity", 50, 0)
	add("daily_chest_100", "daily_chest", "每日满勤宝箱", "今日活跃达到 100", "activity", 100, 0)
	add("weekly_login", "weekly", "常来训练", "本周登录 3 天", "login", 3, 50)
	add("weekly_win", "weekly", "连战告捷", "本周赢得 3 场比赛", "win", 3, 50)
	add("weekly_train", "weekly", "强化训练", "本周训练 3 次", "train", 3, 50)
	add("weekly_chest_300", "weekly_chest", "每周活跃宝箱", "本周活跃达到 300", "activity", 300, 0)
	for i, milestone := range []struct {
		id, name string
		goals    int
	}{{"goals_10", "锋线新秀", 10}, {"goals_50", "得分能手", 50}, {"goals_100", "百球射手", 100}} {
		add(milestone.id, "achievement", milestone.name, "累计进球达到目标", "goal", milestone.goals, 0)
		task := &row.Tasks[len(row.Tasks)-1]
		task.Chain = "goals"
		task.Stage = i + 1
	}
	add("first_login", "beginner", "初来乍到", "登录游戏", "login", 1, 0)
	add("first_match", "beginner", "初登赛场", "完成 1 场比赛，无需获胜", "match", 1, 0)
	add("first_friendly", "beginner", "以球会友", "完成 1 场友谊赛，无需获胜", "friendly", 1, 0)
	add("opening_week", "limited", "开赛集结", "活动期间完成 3 场比赛", "match", 3, 0)
	event := &row.Tasks[len(row.Tasks)-1]
	now := time.Now()
	event.Start = now.UnixMilli()
	event.End = now.Add(7 * 24 * time.Hour).UnixMilli()
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error
}

func readQuestConfig(tx *gorm.DB) (QuestConfig, error) {
	var row gameQuestConfig
	if err := tx.First(&row, 1).Error; err != nil {
		return QuestConfig{}, err
	}
	for i := range row.Tasks {
		q := &row.Tasks[i]
		q.Rewards = resolveQuestRewards(q.ID, q.Rewards, false)
		if len(q.Rewards) == 0 {
			q.Enabled = false
		}
	}
	return QuestConfig{Revision: row.Revision, Tasks: row.Tasks, Draw: row.Draw}, nil
}

func (s *Service) QuestConfig() (QuestConfig, error) {
	c, err := readQuestConfig(s.db)
	return c, publicError(err)
}

func (s *Service) SaveQuestConfig(in QuestConfig) (QuestConfig, error) {
	if in.Revision >= 9007199254740991 {
		return QuestConfig{}, ErrInvalid
	}
	if in.Tasks == nil {
		in.Tasks = []QuestTask{}
	}
	if in.Draw.Positions == nil {
		in.Draw.Positions = []int{}
	}
	if in.Draw.Pool == nil {
		in.Draw.Pool = []uint64{}
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		row := gameQuestConfig{Revision: in.Revision + 1, Tasks: in.Tasks, Draw: in.Draw}
		op := tx.Model(&gameQuestConfig{}).Where("id = 1 AND revision = ?", in.Revision).Select("revision", "tasks", "draw").Updates(row)
		if op.Error != nil {
			return op.Error
		}
		if op.RowsAffected != 1 {
			return ErrConflict
		}
		// Validate against the same catalog snapshot; a failure rolls back the revision too.
		return validateQuestConfig(tx, in)
	})
	if err != nil {
		return QuestConfig{}, publicError(err)
	}
	in.Revision++
	return in, nil
}

var questKey = regexp.MustCompile(`^[a-z0-9_]{1,40}$`)

func validateQuestConfig(tx *gorm.DB, c QuestConfig) error {
	ids := map[string]bool{}
	stages := map[string]map[int]bool{}
	cards := map[uint64]bool{}
	for _, q := range c.Tasks {
		if !questKey.MatchString(q.ID) || ids[q.ID] || strings.TrimSpace(q.Name) == "" || !utf8.ValidString(q.Name) || !utf8.ValidString(q.Description) {
			return ErrInvalid
		}
		if q.Target < 1 || q.Target > 1000000 || q.Sort < 0 || q.Sort > 100000 || q.Stage < 1 || len(q.Rewards) == 0 {
			return ErrInvalid
		}
		ids[q.ID] = true
		switch q.Category {
		case "daily", "weekly", "achievement", "beginner", "limited", "daily_chest", "weekly_chest":
		default:
			return ErrInvalid
		}
		switch q.Metric {
		case "login", "lineup", "match", "friendly", "win", "goal", "recruit", "enhance", "dismantle", "train", "trade", "activity":
		default:
			return ErrInvalid
		}
		chest := q.Category == "daily_chest" || q.Category == "weekly_chest"
		if chest != (q.Metric == "activity") || q.Activity < 0 || q.Activity > 1000 || q.Activity != 0 && q.Category != "daily" && q.Category != "weekly" {
			return ErrInvalid
		}
		if q.Category == "limited" {
			if q.Start < 0 || q.End <= q.Start || q.End > 9007199254740991 {
				return ErrInvalid
			}
		} else if q.Start != 0 || q.End != 0 {
			return ErrInvalid
		}
		if q.Chain != "" {
			if q.Category != "achievement" || !questKey.MatchString(q.Chain) || stages[q.Chain][q.Stage] {
				return ErrInvalid
			}
			if stages[q.Chain] == nil {
				stages[q.Chain] = map[int]bool{}
			}
			stages[q.Chain][q.Stage] = true
		}
		for _, r := range q.Rewards {
			if r.Amount < 1 || r.Amount > walletMaxAmount || r.Kind != "card" && r.Level != 0 {
				return ErrInvalid
			}
			switch r.Kind {
			case "vouchers":
				if r.ID != 0 {
					return ErrInvalid
				}
			case "item":
				if !safeCatalogID(r.ID) || !validItem(int(r.ID)) {
					return ErrInvalid
				}
			case "card":
				if !safeCatalogID(r.ID) || r.Level < 1 || r.Level > 9 || r.Amount > 100 {
					return ErrInvalid
				}
				cards[r.ID] = true
			default:
				return ErrInvalid
			}
		}
	}
	catalog, err := questCatalog(tx)
	if err != nil {
		return err
	}
	for id := range cards {
		if catalog[id] == 0 {
			return ErrInvalid
		}
	}
	_, err = questDrawPool(c.Draw, catalog)
	if err == ErrPoolUnavailable {
		return ErrInvalid
	}
	return err
}
