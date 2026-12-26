package catalogio

import (
	"errors"
	"os"

	"football/internal/game"
	"gorm.io/gorm"
)

func ConvertItems(path string) error {
	path, err := local(path)
	if err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return errors.New("expected existing nonempty SQLite file")
	}
	return database(path, "rw", func(db *gorm.DB) error {
		if err := integrity(db); err != nil {
			return err
		}
		return game.ConvertLegacyItems(db)
	})
}
