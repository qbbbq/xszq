package game

import (
	"strings"
	"time"

	"gorm.io/gorm"
)

type ExchangeFilter struct {
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Quality   int    `json:"quality"`
	Position  string `json:"position"`
	Level     int    `json:"level"`
	MinPrice  int64  `json:"min_price"`
	MaxPrice  int64  `json:"max_price"`
	SellerID  uint64 `json:"seller_id"`
	BuyerID   uint64 `json:"buyer_id"`
	Direction string `json:"direction"`
	Status    string `json:"status"`
	Page      int    `json:"page"`
	PageSize  int    `json:"page_size"`
}

type ExchangePage struct {
	Total      int64 `json:"total"`
	Page       int   `json:"page"`
	PageSize   int   `json:"page_size"`
	ServerTime int64 `json:"server_time"`
}
type ListingPage struct {
	ExchangePage
	Listings []Listing `json:"listings"`
}
type TradePage struct {
	ExchangePage
	Trades []Trade `json:"trades"`
}

func (f ExchangeFilter) query(q *gorm.DB, page *ExchangePage) (*gorm.DB, error) {
	if f.Page == 0 {
		f.Page = 1
	}
	if f.PageSize == 0 {
		f.PageSize = 8
	}
	if !validWalletPage(f.Page, f.PageSize) || f.MinPrice < 0 || f.MaxPrice < 0 || f.MaxPrice != 0 && f.MaxPrice < f.MinPrice || f.Level < 0 || f.Level > 9 || f.Quality < 0 || f.Quality > 8 || len(f.Name) > 256 {
		return nil, ErrInvalid
	}
	if f.Kind != "" && f.Kind != "item" && f.Kind != "card" && f.Kind != "gear" {
		return nil, ErrInvalid
	}
	if name := strings.TrimSpace(f.Name); name != "" {
		q = q.Where("INSTR(LOWER(name),LOWER(?)) > 0", name)
	}
	if f.Kind == "item" {
		q = q.Where("kind IN ?", []string{"item", "drink"})
	} else if f.Kind != "" {
		q = q.Where("kind = ?", f.Kind)
	}
	if f.Level != 0 {
		q = q.Where("level = ?", f.Level)
	}
	if f.Quality != 0 {
		q = q.Where("quality = ?", f.Quality)
	}
	if f.Position != "" {
		if legacyPosition(f.Position) == "" && f.Position != "FW" && f.Position != "DF" && f.Position != "MF" {
			return nil, ErrInvalid
		}
		q = q.Where("(position = ? OR position_codes = ? OR position_codes LIKE ? OR position_codes LIKE ? OR position_codes LIKE ?)", f.Position, f.Position, f.Position+"/%", "%/"+f.Position, "%/"+f.Position+"/%")
	}
	if f.MinPrice > 0 {
		q = q.Where("unit_price >= ?", f.MinPrice)
	}
	if f.MaxPrice > 0 {
		q = q.Where("unit_price <= ?", f.MaxPrice)
	}
	if f.SellerID != 0 {
		q = q.Where("seller_id = ?", f.SellerID)
	}
	page.Page, page.PageSize = f.Page, f.PageSize
	if err := q.Count(&page.Total).Error; err != nil {
		return nil, err
	}
	return q.Order("id DESC").Limit(f.PageSize).Offset((f.Page - 1) * f.PageSize), nil
}

func (s *Service) Listings(owner uint64, f ExchangeFilter) (ListingPage, error) {
	return s.listings(owner, f, false)
}
func (s *Service) MyListings(owner uint64, f ExchangeFilter) (ListingPage, error) {
	f.SellerID = owner
	return s.listings(owner, f, false)
}
func (s *Service) AdminListings(f ExchangeFilter) (ListingPage, error) { return s.listings(0, f, true) }

func (s *Service) listings(owner uint64, f ExchangeFilter, admin bool) (ListingPage, error) {
	var p ListingPage
	err := s.db.Transaction(func(tx *gorm.DB) error {
		q := tx.Model(&Listing{})
		if !admin {
			if _, err := loadAccount(tx.Where("is_bot = ?", false), owner); err != nil {
				return err
			}
			f.Status = "active"
			q = q.Where("seller_id IN (?)", tx.Model(&gameAccount{}).Select("id").Where("is_bot = ?", false))
		}
		p.ServerTime = time.Now().UnixMilli()
		switch f.Status {
		case "active":
			q = q.Where("status = 'active' AND expires_at > ?", p.ServerTime)
		case "expired":
			q = q.Where("status = 'active' AND expires_at <= ?", p.ServerTime)
		case "sold", "cancelled", "forced":
			q = q.Where("status = ?", f.Status)
		case "":
		default:
			return ErrInvalid
		}
		q, err := f.query(q, &p.ExchangePage)
		if err != nil {
			return err
		}
		if err := q.Find(&p.Listings).Error; err != nil {
			return err
		}
		for i, l := range p.Listings {
			if l.Status == "active" && l.ExpiresAt <= p.ServerTime {
				p.Listings[i].Status = "expired"
			}
		}
		return nil
	})
	return p, publicError(err)
}

func (s *Service) ExchangeHistory(owner uint64, f ExchangeFilter) (TradePage, error) {
	return s.history(owner, f, false)
}
func (s *Service) AdminExchangeHistory(f ExchangeFilter) (TradePage, error) {
	return s.history(0, f, true)
}
func (s *Service) history(owner uint64, f ExchangeFilter, admin bool) (TradePage, error) {
	var p TradePage
	err := s.db.Transaction(func(tx *gorm.DB) error {
		q := tx.Model(&Trade{})
		if !admin {
			if _, err := loadAccount(tx.Where("is_bot = ?", false), owner); err != nil {
				return err
			}
			q = q.Where("(seller_id = ? OR buyer_id = ?)", owner, owner)
		}
		if f.BuyerID != 0 {
			q = q.Where("buyer_id = ?", f.BuyerID)
		}
		switch f.Direction {
		case "buy":
			q = q.Where("source = 'player'")
			if !admin {
				q = q.Where("buyer_id = ?", owner)
			}
		case "sell":
			q = q.Where("source = 'player'")
			if !admin {
				q = q.Where("seller_id = ?", owner)
			}
		case "system":
			q = q.Where("source = 'system'")
		case "":
		default:
			return ErrInvalid
		}
		p.ServerTime = time.Now().UnixMilli()
		q, err := f.query(q, &p.ExchangePage)
		if err != nil {
			return err
		}
		if err := q.Find(&p.Trades).Error; err != nil {
			return err
		}
		for i := range p.Trades {
			t := &p.Trades[i]
			if t.Source == "system" {
				t.Direction, t.Delta = "system", -t.Total
			} else if owner == t.SellerID || admin && f.Direction == "sell" {
				t.Direction, t.Delta = "sell", t.Net
			} else {
				t.Direction, t.Delta = "buy", -t.Total
			}
		}
		return nil
	})
	return p, publicError(err)
}
