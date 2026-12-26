package game

import "testing"

func TestStaminaStorage(t *testing.T) {
	db := walletFileDB(t)
	check(t, db.Exec(`INSERT INTO game_accounts (id,is_bot,username,password_hash,manager,club,coins,films,vouchers) VALUES (1,0,'energy','hash','manager','club',0,0,0)`).Error)
	svc := New(db, false)
	for _, c := range []struct {
		key  string
		e, d int64
	}{
		{"", 20, 3}, {"a", 25, 2}, {"a", 25, 2}, {"b", 30, 1}, {"c", 35, 0}, {"a", 35, 0},
	} {
		got, err := svc.stamina(1, c.key)
		check(t, err)
		if got.Energy != c.e || got.Drinks != c.d || got.Remaining != 0 {
			t.Fatalf("key %q: %+v", c.key, got)
		}
	}
	if _, err := svc.stamina(1, "d"); err != ErrInvalid {
		t.Fatalf("empty inventory: %v", err)
	}
	check(t, Migrate(db))
	got, err := svc.stamina(1, "")
	check(t, err)
	if got.Drinks != 0 || got.Energy != 35 {
		t.Fatal(got)
	}
}

func TestStaminaConcurrentDrink(t *testing.T) {
	db := walletFileDB(t)
	check(t, db.Exec(`INSERT INTO game_accounts (id,is_bot,username,password_hash,manager,club,coins,films,vouchers) VALUES (1,0,'drink','hash','manager','club',0,0,0)`).Error)
	svc := New(db, false)
	done := make(chan error, 8)
	for i := 0; i < 8; i++ {
		go func() {
			_, err := svc.Drink(1, "once")
			done <- err
		}()
	}
	for i := 0; i < 8; i++ {
		check(t, <-done)
	}
	got, err := svc.Stamina(1)
	check(t, err)
	if got.Energy != 25 || got.Drinks != 2 {
		t.Fatal(got)
	}
}

func TestStaminaClock(t *testing.T) {
	for _, c := range [][5]int64{
		{16, 1900, 1899, 16, 1900}, {16, 1900, 1900, 17, 2800},
		{16, 1900, 2801, 18, 3700}, {16, 1900, 99999, 20, 0},
		{25, 0, 99999, 25, 0}, {19, 0, 1000, 19, 1900},
		{19, 1900, 1900, 20, 0}, {24, 1900, 1200, 24, 0},
	} {
		s := gameStamina{Energy: c[0], NextAt: c[1]}
		s.settle(c[2])
		if s.Energy != c[3] || s.NextAt != c[4] {
			t.Fatalf("%v: %+v", c, s)
		}
	}
}
