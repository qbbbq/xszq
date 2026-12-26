package game

import "testing"

func TestExchangeMigrationLegacyProductColumns(t *testing.T) {
	db := database(t)
	tables := []string{"game_listings", "game_trades", "game_shop_products"}
	columns := []string{"experience", "attributes", "position_codes", "stats", "portrait_file", "growth_panel"}
	check(t, db.Exec("INSERT INTO game_trades (id, position) VALUES (1, 'MF')").Error)
	for _, table := range tables {
		missing := columns
		if table == "game_shop_products" {
			missing = []string{"experience", "attributes", "growth_panel"}
		}
		for _, column := range missing {
			check(t, db.Exec("ALTER TABLE "+table+" DROP COLUMN "+column).Error)
		}
	}
	for range 2 {
		check(t, sqliteCatalogTransaction(db, migrateExchange))
		for _, table := range tables {
			for _, column := range columns {
				if !db.Migrator().HasColumn(table, column) {
					t.Fatalf("missing %s.%s", table, column)
				}
			}
		}
		var trade Trade
		check(t, db.First(&trade, 1).Error)
		if trade.Position != "MF" || trade.PositionCodes != "" {
			t.Fatal("legacy trade position changed")
		}
	}
}
