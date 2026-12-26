package api

import (
	"strconv"

	"football/internal/game"
	"github.com/gin-gonic/gin"
)

type walletLedgerQuery struct {
	Currency string
	Type     string
	Page     int
	PageSize int
}

func parseWalletLedgerQuery(c *gin.Context) (walletLedgerQuery, error) {
	q := walletLedgerQuery{Currency: game.WalletCurrencyCoins, Type: "all", Page: 1, PageSize: 10}
	values, err := httpQuery(c)
	if err != nil {
		return q, err
	}
	for key, list := range values {
		if len(list) != 1 {
			return q, game.ErrInvalid
		}
		value := list[0]
		switch key {
		case "currency":
			if value == "" {
				return q, game.ErrInvalid
			}
			q.Currency = value
		case "type":
			if value == "" {
				return q, game.ErrInvalid
			}
			q.Type = value
		case "page", "page_size":
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 {
				return q, game.ErrInvalid
			}
			if key == "page" {
				q.Page = n
			} else {
				if n > 50 {
					return q, game.ErrInvalid
				}
				q.PageSize = n
			}
		default:
			return q, game.ErrInvalid
		}
	}
	return q, nil
}
