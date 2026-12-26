package game

import (
	"regexp"
	"time"

	"gorm.io/gorm"
)

type gameDrinkUse struct {
	OwnerID   uint64 `gorm:"primaryKey;autoIncrement:false"`
	RequestID string `gorm:"primaryKey;size:64"`
}

type StaminaView struct {
	Energy    int64 `json:"energy"`
	Drinks    int64 `json:"drinks"`
	Remaining int64 `json:"remaining_seconds"`
}

func migrateStamina(db *gorm.DB) error {
	return db.AutoMigrate(&gameStamina{}, &gameDrinkUse{}, &gameFriendlyCurrent{}, &gameFriendlyRound{}, &gameFriendlyRef{})
}

type gameStamina struct {
	OwnerID uint64 `gorm:"primaryKey;autoIncrement:false"`
	Energy  int64  `gorm:"not null"`
	Drinks  int64  `gorm:"not null"`
	NextAt  int64  `gorm:"not null"`
}

func (s *gameStamina) settle(now int64) {
	if s.Energy >= 20 {
		s.NextAt = 0
		return
	}
	if s.NextAt == 0 {
		s.NextAt = now + 900
		return
	}
	if now < s.NextAt {
		return
	}
	n := 1 + (now-s.NextAt)/900
	if n >= 20-s.Energy {
		s.Energy = 20
		s.NextAt = 0
		return
	}
	s.Energy += n
	s.NextAt += n * 900
}

// The caller holds the account lock and saves the settled state in the same transaction.
func loadStamina(tx *gorm.DB, owner uint64, now int64) (gameStamina, error) {
	var s gameStamina
	err := tx.Where("owner_id = ?", owner).Attrs(gameStamina{OwnerID: owner, Energy: 20, Drinks: 3}).FirstOrCreate(&s).Error
	if err == nil {
		s.settle(now)
	}
	return s, err
}

var drinkKey = regexp.MustCompile(`^[a-z0-9_-]{1,64}$`)

func (s *Service) Stamina(owner uint64) (StaminaView, error) {
	return s.stamina(owner, "")
}

func (s *Service) Drink(owner uint64, key string) (StaminaView, error) {
	if !drinkKey.MatchString(key) {
		return StaminaView{}, ErrInvalid
	}
	return s.stamina(owner, key)
}

func (svc *Service) stamina(owner uint64, key string) (StaminaView, error) {
	var out StaminaView
	err := svc.db.Transaction(func(tx *gorm.DB) error {
		if tx.Dialector.Name() == "sqlite" {
			if err := tx.Exec("UPDATE game_accounts SET id=id WHERE id=? AND is_bot=0", owner).Error; err != nil {
				return err
			}
		}
		var account gameAccount
		if err := lockedWalletAccountQuery(tx, owner).Select("id").Take(&account).Error; err != nil {
			return catalogNotFound(err)
		}
		now := time.Now().Unix()
		s, err := loadStamina(tx, owner, now)
		if err != nil {
			return err
		}
		if key != "" {
			use := gameDrinkUse{OwnerID: owner, RequestID: key}
			var count int64
			if err := tx.Model(&gameDrinkUse{}).Where(&use).Count(&count).Error; err != nil {
				return err
			}
			if count == 0 {
				if s.Drinks == 0 {
					return ErrInvalid
				}
				if err := tx.Create(&use).Error; err != nil {
					return err
				}
				s.Drinks--
				s.Energy += 5
				s.settle(now)
			}
		}
		if err := tx.Save(&s).Error; err != nil {
			return err
		}
		out = StaminaView{s.Energy, s.Drinks, max(int64(0), s.NextAt-now)}
		return nil
	})
	return out, publicError(err)
}
