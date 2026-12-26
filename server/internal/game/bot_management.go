package game

import (
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Competition writers must lock the account and add a reference in the same
// transaction as entry or history creation. Historical references never expire.
type gameTeamReference struct {
	OwnerID uint64 `gorm:"primaryKey;autoIncrement:false"`
	Source  string `gorm:"primaryKey;size:96"`
}

func (s *Service) ManageBots(ids []uint64, remove bool) ([]botResult, error) {
	if len(ids) == 0 || len(ids) > 100 {
		return nil, ErrInvalid
	}
	seen := make(map[uint64]bool, len(ids))
	for _, id := range ids {
		if !safeCatalogID(id) || seen[id] {
			return nil, ErrInvalid
		}
		seen[id] = true
	}
	results := make([]botResult, len(ids))
	for i, id := range ids {
		results[i].ID = id
		err := s.db.Transaction(func(tx *gorm.DB) error {
			return manageBot(tx, id, remove)
		})
		switch {
		case err == nil:
		case errors.Is(err, ErrProtected):
			results[i].Error = "真实玩家、有关联资产或赛事记录的球队不能操作"
		case errors.Is(err, gorm.ErrRecordNotFound):
			results[i].Error = "球队或阵容不存在，请刷新列表"
		case errors.Is(err, ErrInvalid):
			results[i].Error = "当前分数没有可用的替代阵容，原阵容已保留"
		default:
			results[i].Error = "操作失败，请刷新后重试"
		}
	}
	return results, nil
}

func manageBot(tx *gorm.DB, owner uint64, remove bool) error {
	var a gameAccount
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "is_bot").First(&a, owner).Error; err != nil {
		return err
	}
	if !a.IsBot {
		return ErrProtected
	}
	if err := lockFormations(tx); err != nil {
		return err
	}
	for _, table := range []any{&gameTeamReference{}, &gameCard{}, &gameGear{}, &gamePreviewGrant{}, &gameSession{}, &gameLog{}, &gameItem{}, &exchangeReceipt{}} {
		var count int64
		if err := tx.Model(table).Where("owner_id = ?", owner).Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return ErrProtected
		}
	}
	var refs int64
	if err := tx.Model(&Trade{}).Where("buyer_id = ? OR seller_id = ?", owner, owner).Count(&refs).Error; err != nil {
		return err
	}
	if refs != 0 {
		return ErrProtected
	}
	if err := tx.Model(&Listing{}).Where("seller_id = ?", owner).Count(&refs).Error; err != nil {
		return err
	}
	if refs != 0 {
		return ErrProtected
	}
	var line gameLineup
	if err := tx.Where("owner_id = ?", owner).Take(&line).Error; err != nil {
		return err
	}
	var members []gamePlayer
	if err := tx.Where("owner_id = ?", owner).Find(&members).Error; err != nil {
		return err
	}
	if len(members) != 7 {
		return ErrProtected
	}
	var draft botDraft
	if !remove {
		var score int
		if err := tx.Table("game_players p").Select("SUM(v.rating)").Joins("JOIN game_version_profiles v ON v.version_id = p.version_id").Where("p.owner_id = ?", owner).Scan(&score).Error; err != nil {
			return err
		}
		pool, err := loadBotPool(tx)
		if err != nil {
			return err
		}
		draft, err = pool.pick(score, score, 0, "", 0)
		if err != nil {
			return err
		}
	}
	if err := expectRows(tx.Where("owner_id = ? AND id IN ? AND starter = ?", owner, line.Slots[:], true).Delete(&gamePlayer{}), 7); err != nil {
		return err
	}
	if !remove {
		line.FormationID = draft.Formation.ID
		_, err := writeBotRoster(tx, line, draft)
		return err
	}
	if err := expectRows(tx.Where("owner_id = ?", owner).Delete(&gameLineup{}), 1); err != nil {
		return err
	}
	return expectRows(tx.Where("id = ? AND is_bot = ?", owner, true).Delete(&gameAccount{}), 1)
}
