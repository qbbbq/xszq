package game

import (
	"reflect"
	"strings"
	"testing"
)

func TestAdminCardGrantsConcurrent(t *testing.T) {
	db := database(t)
	s := New(db, true)
	id := register(t, s, "grantConcurrent")
	in := CardGrantInput{VersionID:103, Level:1, Quantity:100, Reason:strings.Repeat("字",200)}
	before, err := s.Wallet(id,"coins","all",1,50)
	check(t,err)
	type result struct { grant CardGrant; err error }
	results := make(chan result,8)
	for i:=0;i<cap(results);i++ {
		go func(){ g,e:=s.AdminGrantCards(id,"operator","retry",in); results<-result{g,e} }()
	}
	first:=<-results
	check(t,first.err)
	for i:=1;i<cap(results);i++ {
		r:=<-results
		check(t,r.err)
		if !reflect.DeepEqual(r.grant,first.grant) { t.Fatal("different grants") }
	}
	g:=first.grant
	var cards []gameCard
	check(t,db.Where("id IN ?",g.CardIDs).Find(&cards).Error)
	if len(cards)!=100 || len(g.CardIDs)!=100 || g.Name=="" { t.Fatalf("grant: %+v",g) }
	for _,c:=range cards {
		if c.OwnerID!=id || c.VersionID!=103 || c.Level!=1 || c.Locked || c.PlayerID!=nil || c.Experience!=0 { t.Fatal(c) }
	}
	var msgs []gameMessage
	check(t,db.Where("owner_id=? AND category=?",id,"announcement").Find(&msgs).Error)
	if len(msgs)!=1 || !strings.Contains(msgs[0].Body,g.Name) || msgs[0].ReadAt!=nil || len(msgs[0].Attachments)!=0 { t.Fatal(msgs) }
	after,err:=s.Wallet(id,"coins","all",1,50)
	check(t,err)
	if !reflect.DeepEqual(before,after) { t.Fatal("wallet changed") }
	check(t,db.Model(&gameVersion{}).Where("id=?",103).UpdateColumn("tombstoned",true).Error)
	replay,err:=s.AdminGrantCards(id,"operator","retry",in)
	check(t,err)
	if !reflect.DeepEqual(g,replay) { t.Fatal("lost snapshot") }
	_,err=s.AdminGrantCards(id,"operator","new",in)
	wantError(t,err,ErrNotFound)
}

func TestAdminCardGrantsRollback(t *testing.T) {
	db:=database(t)
	s:=New(db,true)
	id:=register(t,s,"grantRollback")
	in:=CardGrantInput{VersionID:103,Level:9,Quantity:2,Reason:"test"}
	check(t,db.Model(&gameAccount{}).Where("id=?",id).UpdateColumn("is_bot",true).Error)
	_,err:=s.AdminGrantCards(id,"operator","key",in)
	wantError(t,err,ErrNotFound)
	_,err=s.AdminCardGrants(id,1,10)
	wantError(t,err,ErrNotFound)
	check(t,db.Model(&gameAccount{}).Where("id=?",id).UpdateColumn("is_bot",false).Error)
	counts:=func() [4]int64 {
		var n [4]int64
		for i,m:=range []any{&gameCard{},&gameMessage{},&CardGrant{},&exchangeReceipt{}} { check(t,db.Model(m).Count(&n[i]).Error) }
		return n
	}
	before:=counts()
	for _,table:=range []string{"game_messages","game_exchange_receipts"} {
		check(t,db.Exec("CREATE TRIGGER reject_insert BEFORE INSERT ON "+table+" BEGIN SELECT RAISE(ABORT,'fail'); END").Error)
		if _,err:=s.AdminGrantCards(id,"operator","key",in); err==nil || counts()!=before { t.Fatal("partial grant",table) }
		check(t,db.Exec("DROP TRIGGER reject_insert").Error)
	}
	_,err=s.AdminGrantCards(id,"operator","key",in)
	check(t,err)
	if got:=counts();got!=[4]int64{before[0]+2,before[1]+1,before[2]+1,before[3]+1} { t.Fatal(got) }
}
