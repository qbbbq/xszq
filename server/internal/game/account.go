package game

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"football/internal/attributes"
	"football/internal/match"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
	"github.com/ncruces/go-sqlite3"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrInvalid             = errors.New("invalid request")
	ErrItemUnavailable     = errors.New("item unavailable")
	ErrPoolUnavailable     = errors.New("card pool unavailable")
	ErrConflict            = errors.New("conflict")
	ErrUnauthorized        = errors.New("unauthorized")
	ErrNotFound            = errors.New("not found")
	ErrProtected           = errors.New("protected version")
	ErrInsufficientBalance = errors.New("insufficient balance")
	ErrWalletFull          = errors.New("wallet balance limit exceeded")
	errInternal            = errors.New("internal game error")
)

func publicError(err error) error {
	switch err {
	case ErrBenchFull:
		return err
	case ErrItemUnavailable, ErrPoolUnavailable:
		return err
	case nil, ErrInvalid, ErrConflict, ErrUnauthorized, ErrNotFound, ErrProtected, ErrInsufficientBalance, ErrWalletFull, ErrCatalogUpgradeRequired, ErrUnsupportedCatalogUpgrade, ErrItemUpgradeRequired:
		return err
	}
	return errInternal
}

type Service struct {
	shopNow    func() time.Time
	contestNow func() time.Time
	db         *gorm.DB
	demo       bool
	roll       func() (int, error)
}

func New(db *gorm.DB, demo bool) *Service {
	return &Service{db: db, demo: demo, roll: serverRoll, shopNow: time.Now, contestNow: time.Now}
}

func (s *Service) Register(username, password, manager, club string) error {
	return s.RegisterWithLineup(username, password, manager, club, false)
}

func (s *Service) RegisterWithLineup(username, password, manager, club string, useLineupA bool) error {
	squad := starters[:]
	if useLineupA {
		if !s.demo {
			return ErrInvalid
		}
		squad = lineupA[:]
	}
	username, manager, club = strings.TrimSpace(username), strings.TrimSpace(manager), strings.TrimSpace(club)
	for _, field := range []string{username, manager, club} {
		if field == "" || !utf8.ValidString(field) || utf8.RuneCountInString(field) > 64 {
			return ErrInvalid
		}
	}
	if strings.TrimSpace(password) == "" || len(password) > 72 {
		return ErrInvalid
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return errInternal
	}
	a := gameAccount{Username: username, PasswordHash: string(hash), Manager: manager, Club: club}
	return publicError(s.db.Transaction(func(tx *gorm.DB) error {
		// Acquire the kit before version locks, in the same order as PUT.
		if tx.Dialector.Name() == "sqlite" {
			if err := tx.Exec("UPDATE game_starter_kits SET revision = revision WHERE id = 1").Error; err != nil {
				return err
			}
		}
		kit, err := readStarterKit(tx.Clauses(clause.Locking{Strength: "SHARE"}), s.demo)
		if err != nil {
			return err
		}
		a.StarterRevision = kit.Revision
		for _, v := range squad {
			if _, err := lockCatalogVersion(tx, v.ID); err != nil {
				return err
			}
		}
		if err := expectRows(tx.Create(&a), 1); err != nil {
			var my *mysql.MySQLError
			if errors.Is(err, gorm.ErrDuplicatedKey) || errors.Is(err, sqlite3.CONSTRAINT_UNIQUE) || (errors.As(err, &my) && my.Number == 1062) {
				return ErrConflict
			}
			return err
		}
		rules, err := readBenchRules(tx, true)
		if err != nil {
			return err
		}
		if err := tx.Create(&gameBenchSeat{OwnerID: a.ID, Base: max(rules.Initial, len(squad)-len(starters))}).Error; err != nil {
			return err
		}
		if err := registerQuestBeginner(tx, a.ID); err != nil {
			return err
		}
		players := make([]gamePlayer, len(squad))
		for i, v := range squad {
			players[i] = gamePlayer{OwnerID: a.ID, VersionID: v.ID, Starter: i < len(starters)}
		}
		if err := expectRows(tx.Create(&players), len(players)); err != nil {
			return err
		}
		var wearer *gamePlayer
		if useLineupA {
			wearer = &players[0]
		}
		return kit.grant(tx, a.ID, wearer)
	}))
}

func digest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func (s *Service) Login(username, password string) (string, error) {
	var a gameAccount
	err := s.db.Select("id", "username", "password_hash", "starter_revision").Where("username = ? AND is_bot = ?", strings.TrimSpace(username), false).Take(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", ErrUnauthorized
	}
	if err != nil {
		return "", errInternal
	}
	if len(password) > 72 || bcrypt.CompareHashAndPassword([]byte(a.PasswordHash), []byte(password)) != nil {
		return "", ErrUnauthorized
	}
	var raw [32]byte
	rand.Read(raw[:])
	token := hex.EncodeToString(raw[:])
	session := gameSession{OwnerID: a.ID, Digest: digest(token), ExpiresAt: time.Now().Add(24 * time.Hour).Unix()}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if a.StarterRevision <= 1 && s.demo && tx.Dialector.Name() == "sqlite" && a.Username == "whysss" {
			if err := grantPreviews(tx, a.ID); err != nil {
				return err
			}
		}
		if _, err := questAccount(tx, a.ID); err != nil {
			return err
		}
		now := time.Now()
		if err := questEvent(tx, a.ID, "login", 1, now); err != nil {
			return err
		}
		if _, err := questState(tx, a.ID, now); err != nil {
			return err
		}
		return expectRows(tx.Create(&session), 1)
	})
	if err != nil {
		return "", errInternal
	}
	// A settlement outage must not lock the owner out. Reward and history
	// requests retry again if the failure outlasts this login.
	_ = s.resumeContests(a.ID, "")
	return token, nil
}

func (s *Service) Authenticate(token string) (uint64, error) {
	if len(token) != 64 {
		return 0, ErrUnauthorized
	}
	var session gameSession
	err := s.db.Joins("JOIN game_accounts a ON a.id = game_sessions.owner_id AND a.is_bot = ?", false).
		Where("digest = ? AND expires_at > ?", digest(token), time.Now().Unix()).Take(&session).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, ErrUnauthorized
	}
	if err != nil {
		return 0, errInternal
	}
	return session.OwnerID, nil
}

type Snapshot struct {
	isBot          bool
	album          albumEffects
	QuestReady     bool `json:"quest_ready"`
	gearAttributes map[string]attributes.Values
	BenchCapacity  BenchCapacity `json:"bench_capacity"`
	Items          []ItemStock   `json:"items"`
	UnreadMessages int64         `json:"unread_messages"`
	live           map[uint64]match.SkillRule
	resistance     map[uint64]int
	Lineup         *SavedLineup `json:"lineup,omitempty"`
	Manager        string       `json:"manager"`
	Club           string       `json:"club"`
	Wallet         struct {
		Coins    int64 `json:"coins"`
		Vouchers int64 `json:"vouchers"`
		Films    int   `json:"films"`
	} `json:"wallet"`
	Players                   []gamePlayer  `json:"players"`
	Equipment                 []gameGear    `json:"equipment"`
	Cards                     []gameCard    `json:"cards"`
	Versions                  []gameVersion `json:"versions"`
	EnhancementChances        [8]int        `json:"enhancement_chances"`
	GearEnhancementChances    [9]int        `json:"gear_enhancement_chances"`
	SupremeEnhancementChances [8]int        `json:"supreme_enhancement_chances"`
	DismantlePerLevel         int64         `json:"dismantle_per_level"`

	VersionProfiles map[uint64]versionProfile `json:"version_profiles"`
}

func loadAccount(tx *gorm.DB, owner uint64) (gameAccount, error) {
	var a gameAccount
	err := tx.Select("id", "username", "manager", "club", "coins", "vouchers", "films", "is_bot").Where("id = ?", owner).Take(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return a, ErrUnauthorized
	}
	return a, err
}

func (s *Service) Snapshot(owner uint64) (Snapshot, error) {
	if owner == 0 {
		return Snapshot{}, ErrUnauthorized
	}
	var x Snapshot
	err := s.db.Transaction(func(tx *gorm.DB) error {
		a, err := loadAccount(tx, owner)
		if err != nil {
			return err
		}
		x.Manager, x.Club = a.Manager, a.Club
		x.QuestReady, err = questReady(tx, owner, time.Now())
		if err != nil {
			return err
		}
		if err := unreadMessages(tx, owner, &x.UnreadMessages); err != nil {
			return err
		}
		x.Lineup, err = currentLineup(tx, owner)
		if err != nil {
			return err
		}
		x.Wallet.Coins, x.Wallet.Vouchers, x.Wallet.Films = a.Coins, a.Vouchers, a.Films
		x.EnhancementChances, x.DismantlePerLevel = enhancementChances, dismantlePerLevel
		x.SupremeEnhancementChances = supremeEnhancementChances
		x.GearEnhancementChances = gearChances
		if err := tx.Where("owner_id = ?", owner).Order("id").Find(&x.Players).Error; err != nil {
			return err
		}
		used := 0
		for _, p := range x.Players {
			if !p.Starter {
				used++
			}
		}
		x.BenchCapacity, err = benchQuote(tx, owner, used, false)
		if err != nil {
			return err
		}
		if err := tx.Where("owner_id = ?", owner).Order("id").Find(&x.Cards).Error; err != nil {
			return err
		}
		if err := tx.Where("owner_id = ?", owner).Order("id").Find(&x.Equipment).Error; err != nil {
			return err
		}
		if err := x.loadInventory(tx, owner); err != nil {
			return err
		}
		if err := x.loadAlbumEffects(tx, owner); err != nil {
			return err
		}
		return x.loadPlayerStats(tx, nil)
	})
	if err != nil {
		return Snapshot{}, publicError(err)
	}
	return x, nil
}

func (x *Snapshot) loadPlayerStats(tx *gorm.DB, ids []uint64) error {
	q := activeCatalogVersions(tx)
	if len(ids) > 0 {
		q = q.Where("v.id IN ?", ids)
	}
	if err := q.Order("v.id").Scan(&x.Versions).Error; err != nil {
		return err
	}
	if err := x.loadHidden(tx); err != nil {
		return err
	}
	profiles, err := loadCatalogProfiles(tx, ids...)
	if err != nil {
		return err
	}
	var custom []gameCustomGrowth
	query := tx
	if len(ids) > 0 {
		query = query.Where("version_id IN ?", ids)
	}
	if err := query.Find(&custom).Error; err != nil {
		return err
	}
	for _, row := range custom {
		if profile, ok := profiles[row.VersionID]; ok {
			profile.GrowthFactor = row.Factor
			profiles[row.VersionID] = profile
		}
	}
	x.gearAttributes, err = loadGearAttributes(tx)
	if err != nil {
		return err
	}
	x.populateStats(profiles)
	return x.loadSkills(tx, profiles)
}

// Match preparation must not fetch the entire album and inventory per side.
func matchRoster(tx *gorm.DB, owner uint64) (Snapshot, error) {
	var x Snapshot
	a, err := loadAccount(tx, owner)
	if err != nil {
		return x, err
	}
	x.Club, x.Manager, x.isBot = a.Club, a.Manager, a.IsBot
	x.Lineup, err = currentLineup(tx, owner)
	if err != nil {
		return x, err
	}
	if err := tx.Where("owner_id = ? AND starter = ?", owner, true).Order("id").Find(&x.Players).Error; err != nil {
		return x, err
	}
	if len(x.Players) != 7 {
		return x, ErrInvalid
	}
	var ids, versions []uint64
	for _, p := range x.Players {
		ids = append(ids, p.ID)
		versions = append(versions, p.VersionID)
	}
	for _, items := range []any{&x.Cards, &x.Equipment} {
		if err := tx.Where("owner_id = ? AND player_id IN ?", owner, ids).Order("id").Find(items).Error; err != nil {
			return x, err
		}
	}
	if err := x.loadAlbumEffects(tx, owner); err != nil {
		return x, err
	}
	err = x.loadPlayerStats(tx, versions)
	return x, err
}
