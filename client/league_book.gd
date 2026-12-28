extends "res://ui.gd"

# Published season rows only. Never reconstruct history from today's team.
const ROWS:=8
const GREEN:=Color("7ce4b6")
const RED:=Color("ff9c8c")
const MEDALS:=[GOLD,Color("c7ddf2"),Color("f4ab7f")]
var lobby
var archive:Dictionary
var season:Dictionary
var ranks:Control
var games:Control

const TIERS:=["","乙级","甲级","超级"]
var group_page:=1
var overall:=false
var switch_board:Button
var rank_title:Label

static func rule(level:int,slots:int) -> String:
	if level<1 or level>3 or slots<=0:return ""
	var details:=[]
	if level<3:details.append("前 %d 名升入%s"%[slots,TIERS[level+1]])
	if level>1:details.append("后 %d 名降入%s"%[slots,TIERS[level-1]])
	return "%s联赛   ·   小组%s，其他名次保级"%[TIERS[level],"，".join(details)]

static func change(m:Dictionary) -> String:
	var now:=int(m.get("current",0))
	var later:=int(m.get("next",0))
	if now<1 or now>3 or later<1 or later>3:return ""
	if later==now:return TIERS[now]+" · 保级"
	return TIERS[now]+(" · 升入" if later>now else " · 降入")+TIERS[later]

func toggle_board():
	overall=not overall
	switch_board.text="小组积分榜" if overall else "同级八强"
	rank_title.text="同级八强" if overall else "小组积分榜"
	rank_rows(1 if overall else group_page)

func mount(host):
	lobby=host
	bold_font=host.bold_font
	name="LeagueBook"
	place(host.body,self,0,0,1112,560)

func nav(parent:Control,x:int,y:int,width:int,n:int,total:int,action:Callable,key:String):
	button(parent,"上一页",x,y,111,42,action.bind(n-1),false,n>1,17).name=key+"Prev"
	center(parent,"%d / %d"%[n,maxi(total,1)],x+112,y,width-224,42,18,LIGHT,true).name=key+"Page"
	button(parent,"下一页",x+width-111,y,111,42,action.bind(n+1),false,n<total,17).name=key+"Next"

func medal(rank:int) -> Color:
	return MEDALS[rank-1] if rank>=1 and rank<=3 else LIGHT

func show_history(data:Dictionary):
	clear(self)
	archive=data
	season={}
	var h:Dictionary=data.honors
	text(self,"联赛荣誉室",6,0,210,46,24,GOLD,true)
	text(self,"仅统计已公布的参赛记录，名次按所在小组计算。",205,0,710,46,17,MUTED)
	button(self,"返回联赛",946,0,160,44,lobby.league,false,true,18)
	if data.items.is_empty():
		center(self,"还没有已公布的联赛成绩",0,198,1112,58,25,LIGHT,true)
		center(self,"参加每周联赛，赛季统一公布后就能在这里查看排名和回放。",0,258,1112,44,19,MUTED)
		return
	var titles:=["参赛赛季","小组冠军","小组亚军","小组季军","最佳名次","累计胜 / 平 / 负"]
	var values:=[str(int(h.seasons)),str(int(h.first)),str(int(h.second)),str(int(h.third)),"第 %d 名"%h.best,"%d / %d / %d"%[h.wins,h.draws,h.losses]]
	for i in titles.size():
		var w:=161 if i<5 else 255
		var tile:=box(self,6+i*169,60,w,90,Color("1b394f"),LINE,9)
		center(tile,titles[i],0,5,w,32,16,MUTED)
		center(tile,values[i],0,34,w,47,24,medal(i) if i<=3 else GREEN,true).name="Honor%d"%i
	for col in [["赛季",12,259],["小组",276,95],["名次",375,115],["胜 / 平 / 负",495,161],["进 : 失",664,120],["积分",790,108]]:
		center(self,col[0],col[1],154,col[2],39,16,MUTED)
	for i in data.items.size():
		var r:Dictionary=data.items[i]
		var y:int=194+i*60
		var row:=box(self,6,y,1100,55,Color("19364c") if i%2==0 else Color("142f44"),Color.TRANSPARENT,7)
		var outcome:=change(r.get("movement",{}))
		if outcome.is_empty():text(row,r.name,18,0,242,55,18,LIGHT,true)
		else:
			text(row,r.name,18,2,242,27,17,LIGHT,true)
			var color:=GREEN if r.movement.next>r.movement.current else (RED if r.movement.next<r.movement.current else MUTED)
			text(row,outcome,18,28,242,23,15,color).name="Change%d"%r.season_id
		center(row,"第%d组"%r.group,270,0,95,55,17,MUTED)
		center(row,"%d / %d"%[r.place,r.size],369,0,115,55,20,medal(int(r.place)),true)
		center(row,"%d / %d / %d"%[r.wins,r.draws,r.losses],489,0,161,55,18)
		center(row,"%d : %d"%[r.goals,r.against],658,0,120,55,18)
		center(row,str(int(r.points)),784,0,108,55,19,GOLD,true)
		button(row,"排名与回放",916,6,170,43,lobby.league_results.bind(int(r.season_id),data),false,true,17).name="LeagueSeason%d"%r.season_id
	nav(self,366,510,380,int(data.page),int(data.pages),lobby.league_history,"History")

func show_season(data:Dictionary,history:Dictionary,game_page:int):
	season=data
	archive=history
	overall=false
	var change_text:=change(data.get("movement",{}))
	var title:="%s  ·  第%d组"%[data.name,data.group]
	if not change_text.is_empty():title+="  ·  "+change_text
	text(self,title,6,0,480,46,19 if change_text else 21,GOLD,true)
	var rank_page:=1
	for i in data.ranks.size():
		var r:Dictionary=data.ranks[i]
		if not r.get("mine",false):continue
		rank_page=1+floori(i/float(ROWS))
		center(self,"小组排名  %d / %d     ·     %d 分     ·     净胜 %+d"%[r.place,data.ranks.size(),r.points,r.goals-r.against],484,0,442,46,18,GREEN,true).name="MyRank"
		break
	var back:Callable=show_history.bind(archive) if not archive.is_empty() else lobby.league_history.bind(1)
	button(self,"联赛荣誉室",940,0,166,44,back,false,true,18)
	var rules:Array=data.get("scoring",[])
	var score_text:="胜 %d  /  平 %d  /  负 %d 分"%rules if rules.size()==3 else "按赛季规则计分"
	rank_title=text(self,"小组积分榜",8,51,138,39,19,LIGHT,true)
	if data.has("board"):
		switch_board=button(self,"同级八强",146,47,136,43,toggle_board,false,true,16)
		switch_board.name="SwitchBoard"
	text(self,score_text,286,51,261,39,16,MUTED,false,HORIZONTAL_ALIGNMENT_RIGHT)
	text(self,"我的比赛",574,51,150,39,19,LIGHT,true)
	text(self,"点击回放可观看比赛和集锦",745,51,357,39,16,MUTED,false,HORIZONTAL_ALIGNMENT_RIGHT)
	box(self,557,56,1,485,LINE)
	for col in [["名次",0,56],["球队",60,150],["胜 / 平 / 负",215,121],["进失球",338,80],["净胜",418,62],["积分",480,71],["轮次",566,73],["主队",639,126],["比分",765,79],["客队",844,126],["战果",970,53]]:
		center(self,col[0],col[1],92,col[2],35,15,MUTED)
	ranks=Control.new()
	games=Control.new()
	place(self,ranks,0,128,550,430)
	place(self,games,566,128,546,430)
	rank_rows(rank_page)
	game_rows(game_page)

func rank_rows(n:int):
	clear(ranks)
	if not overall:group_page=n
	var items:Array=season.board.top if overall else season.ranks
	for i in ROWS:
		var k:=(n-1)*ROWS+i
		if k>=items.size():break
		var r:Dictionary=items[k]
		var mine:bool=r.get("mine",false)
		var row:=box(ranks,0,i*46,550,43,Color("1c504e") if mine else (Color("1b394f") if i%2==0 else Color("142f44")),Color.TRANSPARENT,5)
		center(row,str(int(r.place)),0,0,56,43,18,medal(int(r.place)),true)
		text(row,r.club,60,0,151,43,16,GREEN if mine else LIGHT,mine)
		center(row,"%d / %d / %d"%[r.wins,r.draws,r.losses],215,0,121,43,16)
		center(row,"%d:%d"%[r.goals,r.against],338,0,80,43,16)
		center(row,str(int(r.goals-r.against)),418,0,62,43,16)
		center(row,str(int(r.points)),480,0,71,43,17,GOLD,true)
	if overall:
		center(ranks,"同级排名  %d / %d   ·   升降级按小组名次"%[season.board.rank,season.board.total],0,382,550,42,17,GOLD,true).name="DivisionRank"
	else:nav(ranks,89,382,370,n,ceili(season.ranks.size()/float(ROWS)),rank_rows,"Rank")

func game_rows(n:int):
	clear(games)
	for i in ROWS:
		var k:=(n-1)*ROWS+i
		if k>=season.games.size():break
		var g:Dictionary=season.games[k]
		# New servers omit away_side for home fixtures and always supply scoring.
		var known:bool=season.has("scoring") or g.has("away_side")
		var away:bool=g.get("away_side",false)
		var diff:=int(g.score[0])-int(g.score[1])
		if away:diff=-diff
		var row:=box(games,0,i*46,546,43,Color("1b394f") if i%2==0 else Color("142f44"),Color.TRANSPARENT,5)
		center(row,"第%d轮"%g.round,0,0,73,43,15,MUTED)
		center(row,g.home,73,0,126,43,16,GREEN if known and not away else LIGHT)
		center(row,"%d:%d"%g.score,199,0,79,43,18,GOLD,true)
		center(row,g.away,278,0,126,43,16,GREEN if away else LIGHT)
		var outcome:="胜" if diff>0 else ("负" if diff<0 else "平")
		var tint:=GREEN if diff>0 else (RED if diff<0 else MUTED)
		center(row,outcome if known else "-",404,0,53,43,17,tint if known else MUTED,true).name="Outcome%d"%g.round
		button(row,"回放",460,1,82,41,lobby.league_replay.bind(int(season.season_id),int(g.round)),false,true,17).name="LeagueReplay%d"%g.round
	nav(games,88,382,370,n,ceili(season.games.size()/float(ROWS)),game_rows,"Game")