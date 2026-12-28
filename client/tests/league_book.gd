extends "res://tests/stadium_mouse.gd"
const Contests=preload("res://competitions.gd")

class Local extends RefCounted:
	var token:=""
	var requests:=[]
	var replies:={}
	func send(path:String,data:Dictionary={}) -> Dictionary:
		requests.append([path,data])
		if not replies.has(path):
			push_error("unexpected request "+path)
			return {}
		return JSON.parse_string(JSON.stringify(replies[path]))

class Club extends "res://tests/defense_host.gd":
	var net:=Local.new()
	var layer:=Control.new()
	var busy:=false
	var team:={}
	var notice:=""
	func _ready():
		super._ready()
		place(self,layer,0,0,1280,720)
	func wait_for_server(value:bool):busy=value
	func toast(value:String,_ok:bool):notice=value
	func sync_wallet_labels():pass

func _initialize():run.call_deferred()

func sample() -> Dictionary:
	var players:=[]
	var positions:=[]
	for i in 14:
		players.append({"name":"球员%d"%i})
		positions.append([80+i*60,300])
	var start:={"second":0,"kind":"kickoff","actor":6,"target":6,"score":[0,0],"ball":[500,300],"skill":"","positions":positions}
	return {"players":players,"clubs":["北港","南城"],"score":[0,0],"shots":[0,0],"saves":[0,0],"events":[start,start.merged({"second":5400,"kind":"end"},true)]}

func run():
	app=Club.new()
	root.add_child(app)
	# Mirror the centred 1280×720 Club root used by main.tscn on wide devices.
	app.size=Vector2(1280,720)
	app.set_anchors_and_offsets_preset(Control.PRESET_CENTER,Control.PRESET_MODE_KEEP_SIZE)
	if not require(absf(app.get_global_rect().get_center().x-root.get_visible_rect().get_center().x)<1.0,"centred layout"):return
	# Allow the initial viewport layout and native window focus events to settle.
	await process_frame
	if DisplayServer.get_name()!="headless":await RenderingServer.frame_post_draw
	await process_frame
	var lobby:=Contests.new()
	lobby.render(app,true)
	var net:Local=app.net
	net.replies["contests/league"]={"message":"比赛进行中","schedule":"北京时间\n报名：周一至周五\n首轮开赛：周六 09:00\n预计结束：周六 23:30\n结果公布：周日 00:00"}
	var data:={"page":1,"pages":2,"honors":{"seasons":6,"first":1,"second":2,"third":1,"best":1,"wins":104,"draws":39,"losses":37},"items":[]}
	for i in 5:
		var wins:int=[23,20,18,16,12][i]
		data.items.append({"season_id":6-i,"name":"第%d赛季联赛"%(6-i),"group":i+1,"place":[1,2,2,3,5][i],"size":16,"wins":wins,"draws":6,"losses":24-wins,"goals":67-i*6,"against":20+i*4,"points":wins*3+6})
	net.replies["contests/league/history"]=data
	await lobby.league()
	await process_frame
	if DisplayServer.get_name()!="headless":await RenderingServer.frame_post_draw
	await process_frame
	if not require(net.requests.size()==1 and not node("LeagueBook"),"status cannot load hidden standings"):return
	await press("联赛荣誉室")
	if not require(node("Honor1")!=null and node("Honor1").text=="1" and node("HistoryPrev").disabled and node("LeagueSeason6")!=null,"history honors"):return
	await capture("honors")
	var last:Dictionary=data.duplicate(true)
	last.page=2
	last.items=[{"season_id":1,"name":"第1赛季联赛","group":2,"place":9,"size":16,"wins":15,"draws":9,"losses":6,"points":54,"goals":42,"against":31}]
	net.replies["contests/league/history"]=last
	await press("HistoryNext")
	if not require(net.requests.back()[1]=={"page":2} and node("HistoryNext").disabled,"second page"):return
	var result:={"season_id":1,"group":2,"name":"第1赛季联赛","scoring":[3,1,0],"games":[],"ranks":[]}
	var clubs:=["海风竞技","西岸联队","蓝鲸体育","港湾之星","江河足球队","南岭青年","云山","金桥","热血新星","春城联队","晨曦竞技","南城","北港","落日飞鹰","长河队","东湖竞技"]
	for i in 16:
		var w:int=23-i
		var d:int=mini(9,30-w)
		result.ranks.append({"place":i+1,"club":clubs[i],"mine":i==8,"wins":w,"draws":d,"losses":30-w-d,"goals":66-3*i,"against":15+2*i,"points":w*3+d})
	for i in 30:
		var opp:String=clubs[(i%15)+(1 if i%15>=8 else 0)]
		var away:bool=i%2==1
		var score:Array=[[2,1],[0,0],[0,1],[1,3],[3,0],[2,2],[1,1],[0,2]][i%8]
		result.games.append({"round":i+1,"home":opp if away else clubs[8],"away":clubs[8] if away else opp,"away_side":away,"score":score})
	net.replies["contests/league/results"]=result
	await press("LeagueSeason1")
	if not require(net.requests.back()[1]=={"season_id":1} and node("RankPage").text=="2 / 2" and node("GamePage").text=="1 / 4","locate my ranking"):return
	if not require(node("Outcome1").text=="胜" and node("Outcome2").text=="平" and node("Outcome3").text=="负" and node("Outcome4").text=="胜","home/away outcomes"):return
	await capture("standings")
	var first=node("LeagueReplay1")
	await press("RankPrev")
	if not require(is_instance_valid(first) and first==node("LeagueReplay1"),"rank change rebuilt games"):return
	var left=node("RankPage")
	for i in 3:await press("GameNext")
	if not require(left==node("RankPage") and left.text=="1 / 2" and node("GamePage").text=="4 / 4" and node("GameNext").disabled and net.requests.size()==4,"independent local paging"):return
	await capture("round30")
	net.replies["contests/league/replay"]={"error":"回放暂不可用","status":404}
	await press("LeagueReplay30")
	if not require(lobby.visible and app.notice=="回放暂不可用" and not app.busy,"retry in place"):return
	var args:=OS.get_cmdline_user_args()
	net.replies["contests/league/replay"]=sample() if args.is_empty() else JSON.parse_string(FileAccess.get_file_as_string(args[0]))
	await press("LeagueReplay30")
	if not require(net.requests.back()[1]=={"season_id":1,"round":30} and not lobby.visible and node("Practice")!=null,"bound season and round"):return
	await press("跳过")
	if not args.is_empty():
		if not require(node("Highlights")!=null and node("MatchMVP")!=null,"engine report and highlights"):return
		await press("Highlights")
		await press("退出集锦")
		await press("重播")
		await press("跳过")
	await press("PreviewBackButton")
	if not require(lobby.visible and node("Practice")==null and left==node("RankPage") and node("LeagueReplay30")!=null,"return to same pages"):return
	await press("联赛荣誉室")
	if not require(node("HistoryPage").text=="2 / 2" and net.requests.size()==6,"return to archive without request"):return
	await press("返回联赛")
	net.replies["contests/league/history"]={"honors":{},"page":1,"pages":0,"items":[]}
	await press("联赛荣誉室")
	if not require(node("LeagueSeason1")==null and node("HistoryNext")==null,"empty history"):return
	# Older servers supply only a scoreboard. Never guess the side from a club name.
	var old:Dictionary=result.duplicate(true)
	old.erase("scoring")
	for game in old.games:game.erase("away_side")
	lobby.show_results(1,old)
	if not require(node("Outcome4").text=="-" and node("LeagueReplay4")!=null,"legacy neutral score"):return
	var signup:={"message":"联赛报名","schedule":net.replies["contests/league"].schedule,"season_id":9,"division":2,"slots":2}
	lobby.show_league(signup)
	if not require(node("TierRules").text.contains("前 2 名升入超级") and node("TierRules").text.contains("后 2 名降入乙级") and node("TierBots").text.contains("名额不顺延"),"tier rules"):return
	await capture("signup")
	# S1–3 predate divisions. Promotion, relegation and promotion carry across S4–6.
	data.items[0].movement={"current":1,"next":2,"slots":2}
	data.items[1].movement={"current":2,"next":1,"slots":2}
	data.items[1].merge({"place":15,"wins":7,"draws":6,"losses":17,"points":27,"goals":29,"against":54},true)
	data.items[2].movement={"current":1,"next":2,"slots":2}
	data.honors.merge({"second":1,"wins":91,"losses":50},true)
	net.replies["contests/league/history"]=data
	await lobby.league_history(1)
	if not require(node("Change6").text=="乙级 · 升入甲级" and node("Change5").text=="甲级 · 降入乙级" and not node("Change3"),"historical status"):return
	await capture("movement")
	result.season_id=7
	result.name="第7赛季联赛"
	result.movement={"current":2,"next":2,"slots":2}
	result.board={"rank":17,"total":32,"top":result.ranks.slice(0,8)}
	lobby.show_results(4,result,data)
	if not require(node("MyRank").text.begins_with("小组排名") and node("LeagueBook").change(result.movement)=="甲级 · 保级","distinguish group and tier"):return
	var last_game=node("LeagueReplay30")
	var reads:=net.requests.size()
	await press("SwitchBoard")
	if not require(node("DivisionRank").text.contains("17 / 32") and not node("RankPage") and last_game==node("LeagueReplay30"),"same tier ranking"):return
	await capture("division")
	await press("SwitchBoard")
	if not require(node("RankPage").text=="2 / 2" and last_game==node("LeagueReplay30") and net.requests.size()==reads,"local board restore"):return
	app.queue_free()
	await process_frame
	await process_frame
	print("PASS: published honors, paging, WDL, replay, retry, restore, empty history, division rules, board toggles")
	quit()