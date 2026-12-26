package api

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"football/internal/game"
	"github.com/gin-gonic/gin"
)

type listingRequest struct {
	Kind       string `json:"kind"`
	InstanceID uint64 `json:"instance_id" optional:"true"`
	Item       int    `json:"item" optional:"true"`
	Quantity   int64  `json:"quantity"`
	UnitPrice  int64  `json:"unit_price"`
}
type cancelRequest struct {
	ListingID uint64 `json:"listing_id"`
}
type grantRequest struct {
	OwnerID  uint64 `json:"owner_id"`
	Item     int    `json:"item"`
	Quantity int64  `json:"quantity"`
}

func exchangeResponse(c *gin.Context, out any, err error) {
	if err == game.ErrConflict {
		c.AbortWithStatusJSON(409, gin.H{"error": "交易状态已变化或请求编号冲突，请刷新后确认"})
		return
	}
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, out)
}

func exchangeWriteHandler[I, O any](run func(*gin.Context, string, I) (O, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
		if c.Request.URL.RawQuery != "" || len(c.Request.Header.Values("Idempotency-Key")) != 1 || key == "" || len(key) > 128 || !utf8.ValidString(key) {
			fail(c, game.ErrInvalid)
			return
		}
		var in I
		if !strictDecode(c, &in, fail, "交易请求体超过 32 KiB") {
			return
		}
		out, err := run(c, key, in)
		exchangeResponse(c, out, err)
	}
}

func exchangeFilter(c *gin.Context, scope string) (game.ExchangeFilter, error) {
	var f game.ExchangeFilter
	values, err := httpQuery(c)
	if err != nil {
		return f, err
	}
	for k, v := range values {
		if len(v) != 1 || !utf8.ValidString(v[0]) {
			return f, game.ErrInvalid
		}
		value := v[0]
		switch k {
		case "name":
			f.Name = value
		case "kind":
			f.Kind = value
		case "position":
			f.Position = value
		case "status":
			if scope != "admin_listings" && scope != "shop" {
				return f, game.ErrInvalid
			}
			f.Status = value
		case "direction":
			if scope != "history" {
				return f, game.ErrInvalid
			}
			f.Direction = value
		case "seller_id", "buyer_id":
			if scope == "mine" || scope == "shop" || k == "buyer_id" && scope != "history" {
				return f, game.ErrInvalid
			}
			id, err := strconv.ParseUint(value, 10, 63)
			if err != nil || id == 0 {
				return f, game.ErrInvalid
			}
			if k == "seller_id" {
				f.SellerID = id
			} else {
				f.BuyerID = id
			}
		case "page", "page_size", "quality", "level", "min_price", "max_price":
			n, err := strconv.ParseInt(value, 10, 64)
			if err != nil || n < 1 {
				return f, game.ErrInvalid
			}
			switch k {
			case "page":
				f.Page = int(n)
			case "page_size":
				f.PageSize = int(n)
			case "level":
				f.Level = int(n)
			case "quality":
				f.Quality = int(n)
			case "min_price":
				f.MinPrice = n
			case "max_price":
				f.MaxPrice = n
			}
		default:
			return f, game.ErrInvalid
		}
	}
	return f, nil
}

func exchangeRead[O any](scope string, run func(uint64, game.ExchangeFilter) (O, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		f, err := exchangeFilter(c, scope)
		if err != nil {
			fail(c, err)
			return
		}
		out, err := run(c.GetUint64("owner"), f)
		exchangeResponse(c, out, err)
	}
}
func adminRead[O any](scope string, run func(game.ExchangeFilter) (O, error)) gin.HandlerFunc {
	return exchangeRead(scope, func(_ uint64, f game.ExchangeFilter) (O, error) { return run(f) })
}
func exchangeSettings[O any](run func() (O, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.URL.RawQuery != "" {
			fail(c, game.ErrInvalid)
			return
		}
		out, err := run()
		exchangeResponse(c, out, err)
	}
}
func registerExchange(g *gin.RouterGroup, s *game.Service) {
	g.GET("/rules", exchangeSettings(s.ExchangeRules))
	g.GET("/listings", exchangeRead("listings", s.Listings))
	g.GET("/mine", exchangeRead("mine", s.MyListings))
	g.GET("/history", exchangeRead("history", s.ExchangeHistory))
	g.GET("/shop", exchangeRead("shop", s.Shop))
	g.POST("/list", exchangeWriteHandler(func(c *gin.Context, key string, in listingRequest) (game.Listing, error) {
		if in.InstanceID > 1<<63-1 {
			return game.Listing{}, game.ErrInvalid
		}
		return s.CreateListing(c.GetUint64("owner"), key, game.ListingInput{Asset: game.Asset{Kind: in.Kind, InstanceID: in.InstanceID, Item: in.Item}, Quantity: in.Quantity, UnitPrice: in.UnitPrice})
	}))
	g.POST("/cancel", exchangeWriteHandler(func(c *gin.Context, key string, in cancelRequest) (game.Listing, error) {
		return s.CancelListing(c.GetUint64("owner"), key, in.ListingID)
	}))
	g.POST("/buy", exchangeWriteHandler(func(c *gin.Context, key string, in game.Purchase) (game.Trade, error) {
		return s.BuyListing(c.GetUint64("owner"), key, in)
	}))
	g.POST("/shop/buy", exchangeWriteHandler(func(c *gin.Context, key string, in game.ShopPurchase) (game.Trade, error) {
		return s.BuyProduct(c.GetUint64("owner"), key, in)
	}))
}

func registerAdminExchange(g *gin.RouterGroup, s *game.Service) {
	g.GET("/item-permissions", exchangeSettings(s.AdminItemPermissions))
	g.POST("/item-permissions", exchangeWriteHandler(func(c *gin.Context, key string, in game.ItemPermission) (game.ItemInfo, error) {
		return s.AdminSetItemPermission(c.GetString("adminOperator"), key, in)
	}))
	g.GET("/rules", exchangeSettings(s.ExchangeRules))
	g.GET("/daily", exchangeSettings(s.DailyConfig))
	g.GET("/listings", adminRead("admin_listings", s.AdminListings))
	g.GET("/history", adminRead("history", s.AdminExchangeHistory))
	g.GET("/shop", adminRead("shop", s.AdminShop))
	g.GET("/items/:id", func(c *gin.Context) {
		id, err := adminID(c.Param("id"))
		if err != nil || c.Request.URL.RawQuery != "" {
			fail(c, game.ErrInvalid)
			return
		}
		items, err := s.AdminItems(id)
		exchangeResponse(c, gin.H{"items": items}, err)
	})
	g.POST("/rules", exchangeWriteHandler(func(c *gin.Context, key string, in game.ExchangeRules) (game.ExchangeRules, error) {
		if in.ID > 1 {
			return in, game.ErrInvalid
		}
		return s.AdminSetExchangeRules(c.GetString("adminOperator"), key, in)
	}))
	g.POST("/daily", exchangeWriteHandler(func(c *gin.Context, key string, in game.DailyConfig) (game.DailyConfig, error) {
		return s.AdminSetDailyConfig(c.GetString("adminOperator"), key, in)
	}))
	g.POST("/product", exchangeWriteHandler(func(c *gin.Context, key string, in game.ShopInput) (game.ShopProduct, error) {
		return s.AdminSaveProduct(c.GetString("adminOperator"), key, in)
	}))
	g.POST("/refresh", exchangeWriteHandler(func(c *gin.Context, key string, _ struct{}) (game.ShopBatch, error) {
		return s.AdminRefreshShop(c.GetString("adminOperator"), key)
	}))
	g.POST("/cancel", exchangeWriteHandler(func(c *gin.Context, key string, in cancelRequest) (game.Listing, error) {
		return s.AdminCancelListing(c.GetString("adminOperator"), key, in.ListingID)
	}))
	g.POST("/grant", exchangeWriteHandler(func(c *gin.Context, key string, in grantRequest) (game.ItemStock, error) {
		if in.OwnerID == 0 || in.OwnerID > 1<<63-1 {
			return game.ItemStock{}, game.ErrInvalid
		}
		return s.AdminGrantItem(in.OwnerID, c.GetString("adminOperator"), key, in.Item, in.Quantity)
	}))
}
