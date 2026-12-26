package game

import (
	"encoding/json"
	"reflect"
	"strings"
	"time"
	"unicode/utf8"

	"football/internal/cards"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type DrawInput struct {
	Op       string `json:"-"`
	Pool     string `json:"pool"`
	Revision uint64 `json:"revision"`
	RoundID  uint64 `json:"round_id" optional:"true"`
	Slot     *int   `json:"slot" optional:"true"`
	// Omitting zero keeps the original receipt digest for existing requests.
	LastRoundID uint64 `json:"last_round_id,omitempty"`
}

type drawQuote struct {
	Pool        string `json:"pool"`
	Name        string `json:"name"`
	Enabled     bool   `json:"enabled"`
	Revision    uint64 `json:"revision"`
	SinglePrice int64  `json:"single_price"`
	TenPrice    int64  `json:"ten_price"`
}
type drawRecovery struct {
	Pool     string `json:"pool"`
	Revision uint64 `json:"revision"`
	DrawReply
}
type DrawState struct {
	OwnerID        uint64        `json:"owner_id"`
	LastRoundID    uint64        `json:"last_round_id"`
	ReceiptRoundID uint64        `json:"receipt_round_id"`
	Pools          []drawQuote   `json:"pools"`
	Vouchers       int64         `json:"vouchers"`
	Pending        *drawRecovery `json:"pending"`
	Result         *drawRecovery `json:"result"`
}

func (s *Service) DrawState(owner uint64) (DrawState, error) {
	return s.DrawStateForKey(owner, "")
}

// Called under the account lock. Shown rounds still fence delayed payments.
func lastDrawRound(tx *gorm.DB, owner uint64) (uint64, error) {
	var r gameDrawRound
	err := tx.Select("id").Where("owner_id=?", owner).Order("id DESC").Limit(1).Find(&r).Error
	return r.ID, err
}

func (s *Service) DrawStateForKey(owner uint64, key string) (DrawState, error) {
	var out DrawState
	if key != "" && (strings.TrimSpace(key) == "" || len(key) > 128 || !utf8.ValidString(key)) {
		return out, ErrInvalid
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		a, err := questAccount(tx, owner)
		if err != nil {
			return err
		}
		out.OwnerID = a.ID
		out.LastRoundID, err = lastDrawRound(tx, owner)
		if err != nil {
			return err
		}
		if key != "" {
			var receipt gameDrawReceipt
			if err := tx.Where("owner_id=? AND request_hash=?", owner, digest(key)).Limit(1).Find(&receipt).Error; err != nil {
				return err
			}
			out.ReceiptRoundID = receipt.Result.RoundID
		}
		out.Vouchers = a.Vouchers
		for _, key := range []string{"orange", "veteran"} {
			row, err := readDrawPool(tx, key, false)
			if err != nil {
				return err
			}
			c := row.Config
			if c.Enabled {
				_, err := publishedDraw(tx, row, false)
				if err != nil && err != ErrPoolUnavailable {
					return err
				}
				c.Enabled = err == nil
			}
			out.Pools = append(out.Pools, drawQuote{c.Pool, c.Name, c.Enabled, c.Revision, c.SinglePrice, c.TenPrice})
		}
		for _, status := range []string{"pending", "result"} {
			var r gameDrawRound
			if err := tx.Where("owner_id=? AND status=?", owner, status).Order("id DESC").Limit(1).Find(&r).Error; err != nil {
				return err
			}
			if r.ID == 0 {
				continue
			}
			view := &drawRecovery{r.Pool, r.Revision, DrawReply{RoundID: r.ID}}
			if status == "pending" {
				view.Backs = 5
				out.Pending = view
			} else {
				view.Cards = r.Cards
				out.Result = view
			}
		}
		return nil
	})
	return out, publicError(err)
}

func (in DrawInput) valid() bool {
	if drawQuality(in.Pool) == 0 || !safeCatalogID(in.Revision) {
		return false
	}
	switch in.Op {
	case "single", "ten":
		return in.RoundID == 0 && in.Slot == nil && (in.LastRoundID == 0 || safeCatalogID(in.LastRoundID))
	case "choose":
		return in.LastRoundID == 0 && safeCatalogID(in.RoundID) && in.Slot != nil && *in.Slot >= 0 && *in.Slot < 5
	case "shown":
		return in.LastRoundID == 0 && safeCatalogID(in.RoundID) && in.Slot == nil
	}
	return false
}

func (s *Service) Draw(owner uint64, key string, in DrawInput) (DrawReply, error) {
	if !in.valid() || strings.TrimSpace(key) == "" || len(key) > 128 || !utf8.ValidString(key) {
		return DrawReply{}, ErrInvalid
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return DrawReply{}, ErrInvalid
	}
	receipt := gameDrawReceipt{OwnerID: owner, RequestHash: digest(key), Input: digest(in.Op + ":" + string(raw))}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		// Serialise all pools for one account. Replay before checking current prices or status.
		a, err := questAccount(tx, owner)
		if err != nil {
			return err
		}
		var saved gameDrawReceipt
		if err := tx.Where("owner_id=? AND request_hash=?", owner, receipt.RequestHash).Limit(1).Find(&saved).Error; err != nil {
			return err
		}
		if saved.OwnerID != 0 {
			if saved.Input != receipt.Input {
				return ErrConflict
			}
			receipt.Result = saved.Result
			return nil
		}
		now := time.Now().UnixMilli()
		switch in.Op {
		case "single", "ten":
			receipt.Result, err = startDraw(tx, a, in, now)
		case "choose", "shown":
			receipt.Result, err = finishDraw(tx, owner, in, now)
		}
		if err != nil {
			return err
		}
		return expectRows(tx.Create(&receipt), 1)
	})
	if err != nil {
		return DrawReply{}, publicError(err)
	}
	return receipt.Result, nil
}

func publishedDraw(tx *gorm.DB, row gameDrawPool, lock bool) (drawPool, error) {
	c := row.Config
	opts, err := drawOptions(tx, c.Pool, c.VersionIDs, lock)
	if err != nil {
		return drawPool{}, err
	}
	p, err := compileDraw(c, opts)
	if err != nil || !reflect.DeepEqual(p.ids, row.Members) {
		return drawPool{}, ErrPoolUnavailable
	}
	return p, nil
}

func startDraw(tx *gorm.DB, a gameAccount, in DrawInput, now int64) (DrawReply, error) {
	var empty DrawReply
	last, err := lastDrawRound(tx, a.ID)
	if err != nil {
		return empty, err
	}
	if last != in.LastRoundID {
		return empty, ErrConflict
	}
	var pending int64
	if err := tx.Model(&gameDrawRound{}).Where("owner_id=? AND status='pending'", a.ID).Count(&pending).Error; err != nil {
		return empty, err
	}
	if pending != 0 {
		return empty, ErrConflict
	}
	row, err := readDrawPool(tx, in.Pool, true)
	if err != nil {
		return empty, err
	}
	c := row.Config
	if !c.Enabled || c.Revision != in.Revision {
		return empty, ErrConflict
	}
	p, err := publishedDraw(tx, row, true)
	if err != nil {
		return empty, err
	}
	price, n, status := c.SinglePrice, 5, "pending"
	if in.Op == "ten" {
		price, n, status = c.TenPrice, 10, "result"
	}
	if a.Vouchers < price {
		return empty, ErrInsufficientBalance
	}
	candidates := make([]gameDrawCandidate, n)
	for i := range candidates {
		vid, err := p.pick(questRandom)
		if err != nil {
			return empty, err
		}
		candidates[i] = gameDrawCandidate{Slot: i, VersionID: vid, Face: p.options[vid]}
	}
	balance, err := setLockedWalletBalance(tx, a.ID, WalletCurrencyVouchers, a.Vouchers, a.Vouchers-price)
	if err != nil {
		return empty, err
	}
	entry := gameWalletEntry{OwnerID: a.ID, Currency: WalletCurrencyVouchers, Delta: -price, BalanceAfter: balance, Source: "shop_draw", Reason: "商城抽卡", CreatedAt: now}
	if err := recordWalletChange(tx, &entry); err != nil {
		return empty, err
	}
	r := gameDrawRound{OwnerID: a.ID, Username: a.Username, Club: a.Club, Pool: c.Pool, Revision: c.Revision, Mode: in.Op, Status: status, At: now, Cost: price, WalletEntryID: entry.ID, Cards: []DrawCard{}}
	if err := expectRows(tx.Create(&r), 1); err != nil {
		return empty, err
	}
	if in.Op == "ten" {
		return awardDraw(tx, r, candidates, now)
	}
	for i := range candidates {
		candidates[i].RoundID = r.ID
	}
	if err := expectRows(tx.Create(&candidates), 5); err != nil {
		return empty, err
	}
	return DrawReply{RoundID: r.ID, Backs: 5}, nil
}

func finishDraw(tx *gorm.DB, owner uint64, in DrawInput, now int64) (DrawReply, error) {
	var r gameDrawRound
	if err := tx.Where("id=? AND owner_id=? AND pool=? AND revision=?", in.RoundID, owner, in.Pool, in.Revision).Limit(1).Find(&r).Error; err != nil {
		return DrawReply{}, err
	}
	if r.ID == 0 {
		return DrawReply{}, ErrConflict
	}
	if in.Op == "shown" {
		if r.Status == "result" {
			if err := expectRows(tx.Model(&r).Where("status='result'").Update("status", "shown"), 1); err != nil {
				return DrawReply{}, err
			}
		} else if r.Status != "shown" {
			return DrawReply{}, ErrConflict
		}
		return DrawReply{RoundID: r.ID, Shown: true}, nil
	}
	if r.Status != "pending" {
		return DrawReply{}, ErrConflict
	}
	// Paid choices belong to the original round, not the current pool revision.
	var candidate gameDrawCandidate
	if err := tx.Where("round_id=? AND slot=?", r.ID, *in.Slot).Take(&candidate).Error; err != nil {
		return DrawReply{}, err
	}
	if _, err := lockCatalogVersion(tx, candidate.VersionID); err != nil {
		return DrawReply{}, err
	}
	w := tx.Model(&r).Where("owner_id=? AND status='pending'", owner).Update("status", "result")
	if w.Error != nil {
		return DrawReply{}, w.Error
	}
	if w.RowsAffected != 1 {
		return DrawReply{}, ErrConflict
	}
	if err := expectRows(tx.Where("round_id=?", r.ID).Delete(&gameDrawCandidate{}), 5); err != nil {
		return DrawReply{}, err
	}
	return awardDraw(tx, r, []gameDrawCandidate{candidate}, now)
}

func awardDraw(tx *gorm.DB, r gameDrawRound, picks []gameDrawCandidate, now int64) (DrawReply, error) {
	out := DrawReply{RoundID: r.ID}
	for _, v := range picks {
		if v.VersionID != v.Face.VersionID {
			return DrawReply{}, errInternal
		}
		card := gameCard{OwnerID: r.OwnerID, VersionID: v.VersionID, Level: 1}
		if err := expectRows(tx.Create(&card), 1); err != nil {
			return DrawReply{}, err
		}
		award := gameDrawAward{r.ID, v.Slot, card.ID, v.VersionID, now}
		if err := expectRows(tx.Create(&award), 1); err != nil {
			return DrawReply{}, err
		}
		star := v.Face.Quality == cards.Orange && (v.VersionID == 103 || v.VersionID == drawCR)
		out.Cards = append(out.Cards, DrawCard{DrawOption: v.Face, Slot: v.Slot, CardID: card.ID, Level: 1, GrowthLevel: 1, Star: star})
	}
	r.Cards = out.Cards
	return out, expectRows(tx.Model(&r).Select("Cards").Updates(&r), 1)
}

// Called after the catalog row lock. A locking read sees newly paid candidates
// even if a prior consistent read established an older MySQL snapshot.
func drawReferenced(tx *gorm.DB, id uint64) (bool, error) {
	var ref gameDrawCandidate
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("round_id").Where("version_id=?", id).Limit(1).Find(&ref).Error
	return ref.RoundID != 0, err
}
