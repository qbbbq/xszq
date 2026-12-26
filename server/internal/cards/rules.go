package cards

type Card struct {
	ID, Owner, Version uint64
	Level              int
	Locked, Equipped   bool
}

func CanEquip(owner, version uint64, c Card) bool {
	return c.ID != 0 && owner != 0 && c.Owner == owner &&
		version != 0 && c.Version == version && c.Level >= 1 && c.Level <= 9 &&
		!c.Locked && !c.Equipped
}

type Change struct {
	Level                        int
	ConsumeMaterial, ConsumeFilm bool
}

// Enhance returns a plan for a valid attempt, even when the upgrade fails.
// Card versions, stock, chance and roll must come from the server.
func Enhance(owner uint64, main, material Card, film bool, stock, chance, roll int) (Change, bool) {
	if !CanEquip(owner, main.Version, main) || !CanEquip(owner, main.Version, material) {
		return Change{}, false
	}
	if main.ID == material.ID || main.Level == 9 || material.Level != 1 {
		return Change{}, false
	}
	return enhancement(main, film, stock, chance, roll)
}

const (
	NormalItem  = 101
	SupremeItem = 102
)

func EnhanceWithItem(owner uint64, main Card, quality Quality, item int, film bool, stock, chance, roll int) (Change, bool) {
	if !CanEquip(owner, main.Version, main) || main.Level == 9 || quality < Green || quality > Supreme || (item != NormalItem && item != SupremeItem) {
		return Change{}, false
	}
	return enhancement(main, film, stock, chance, roll)
}

func enhancement(main Card, film bool, stock, chance, roll int) (Change, bool) {
	if (film && stock < 1) || chance < 0 || chance > 10000 || roll < 0 || roll >= 10000 {
		return Change{}, false
	}
	if roll < chance {
		return Change{Level: main.Level + 1, ConsumeMaterial: true}, true
	}
	return Change{Level: main.Level, ConsumeMaterial: !film, ConsumeFilm: film}, true
}
