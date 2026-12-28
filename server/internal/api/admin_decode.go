package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"unicode/utf8"

	"football/internal/attributes"
	"football/internal/game"
	"github.com/gin-gonic/gin"
)

// Admin write fields are required by default. Reading tokens first rejects duplicate
// keys, case aliases and null integers that encoding/json otherwise accepts.
func adminDecode(c *gin.Context, dst any, fields []string) bool {
	if c.ContentType() != "application/json" {
		adminFail(c, game.ErrInvalid)
		return false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 8192))
	if err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			c.AbortWithStatusJSON(413, gin.H{"error": "请求体过大"})
		} else {
			adminFail(c, game.ErrInvalid)
		}
		return false
	}
	if !utf8.Valid(raw) {
		adminFail(c, game.ErrInvalid)
		return false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	first, err := d.Token()
	if err != nil || first != json.Delim('{') {
		adminFail(c, game.ErrInvalid)
		return false
	}
	allowed := make(map[string]bool, len(fields))
	for _, name := range fields {
		allowed[name] = true
	}
	seen := map[string]bool{}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			adminFail(c, game.ErrInvalid)
			return false
		}
		name, ok := key.(string)
		named := name == "base_attributes" && allowed["base_stats"]
		portrait := name == "portrait_change" && allowed["portrait_file"]
		selection := name == "skill_choice" && allowed["skill"] && allowed["skill_level"]
		if !ok || (!allowed[name] && !named && !portrait && !selection) || seen[name] {
			adminFail(c, game.ErrInvalid)
			return false
		}
		seen[name] = true
		var value json.RawMessage
		if err := d.Decode(&value); err != nil || (name != "level" && name != "skill_level" && bytes.Equal(bytes.TrimSpace(value), []byte("null"))) {
			adminFail(c, game.ErrInvalid)
			return false
		}
		if named || portrait || selection {
			nested := json.NewDecoder(bytes.NewReader(value))
			nested.UseNumber()
			schema := reflect.TypeOf(attributes.Values{})
			if selection {
				schema = reflect.TypeOf(game.SkillChoice{})
			}
			if portrait {
				schema = reflect.TypeOf(game.PortraitChange{})
			}
			if strictJSONValue(nested, schema, 0) != nil {
				adminFail(c, game.ErrInvalid)
				return false
			}
		}
		if name == "base_stats" {
			var stats []json.RawMessage
			if err := json.Unmarshal(value, &stats); err != nil || len(stats) != 5 {
				adminFail(c, game.ErrInvalid)
				return false
			}
			for _, stat := range stats {
				if bytes.Equal(bytes.TrimSpace(stat), []byte("null")) {
					adminFail(c, game.ErrInvalid)
					return false
				}
			}
		}
	}
	delete(seen, "skill_choice")
	delete(seen, "portrait_change") // Optional only for player writes.
	if seen["base_attributes"] {
		delete(seen, "base_attributes")
		seen["base_stats"] = true
	}
	switch in := dst.(type) {
	case *game.CreatePlayerInput:
		seen["club"] = true // Omitted on create means the empty string.
	case *game.PlayerFields:
		in.PreserveClub = !seen["club"]
		seen["club"] = true
	}
	if _, err := d.Token(); err != nil || len(seen) != len(fields) {
		adminFail(c, game.ErrInvalid)
		return false
	}
	if err := d.Decode(new(any)); err != io.EOF {
		adminFail(c, game.ErrInvalid)
		return false
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		adminFail(c, game.ErrInvalid)
		return false
	}
	return true
}

func adminID(value string) (uint64, error) {
	id, err := strconv.ParseUint(value, 10, 64)
	if err != nil || id == 0 || id > 9007199254740991 {
		return 0, game.ErrInvalid
	}
	return id, nil
}

func adminQuery(c *gin.Context) (game.CatalogQuery, error) {
	q := game.CatalogQuery{Page: 1, PageSize: 20}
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
		case "keyword":
			q.Keyword = value
		case "country":
			q.Country = value
		case "missing_portrait":
			if value != "1" {
				return q, game.ErrInvalid
			}
			q.MissingPortrait = true
		case "player_type":
			q.PlayerType = value
		case "position":
			q.Position = value
		case "page", "page_size", "quality":
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 {
				return q, game.ErrInvalid
			}
			switch key {
			case "page":
				q.Page = n
			case "page_size":
				q.PageSize = n
			case "quality":
				q.Quality = n
			}
		default:
			return q, game.ErrInvalid
		}
	}
	return q, nil
}
