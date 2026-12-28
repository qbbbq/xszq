extends "res://ui.gd"

const Practice=preload("res://practice.gd")
const TITLES={"friendly":"友谊赛","challenge":"玩家挑战赛"}
const MODES=[
	["friendly","友谊赛","EXHIBITION","每场消耗 1 体能，赛后翻牌","正在读取今日场次","匹配对手"],
	["league","联赛","LEAGUE","跟随赛季赛程，争夺积分榜首","查看联赛排名与赛果回放","进入联赛"],
	["nations","国家挑战赛","NATIONAL CHALLENGE","挑战各国代表队，逐关晋级","争取首通奖励，查看挑战排名","选择关卡"],
	["hall","荣耀殿堂","HALL OF FAME","重温球星职业生涯的经典战役","体验球员的传奇历程","暂未开放"],
	["cap","工资帽挑战","SALARY CAP","在工资上限内组建球队","用有限的预算挑战更强的对手","暂未开放"],
	["belt","擂台赛","ARENA","向擂主发起挑战，赢下擂台","守住擂主之位，迎战下一位对手","暂未开放"],
	["cup","杯赛","CUP MATCH","参加淘汰赛，力争每轮胜利","一路闯入决赛，捧起冠军奖杯","暂未开放"],
	["ladder","天梯赛","LADDER","与其他经理的球队同场竞技","赢得积分，提升天梯排名","暂未开放"]
]
var app
var panel:Panel
var body:Control
var filters:={"keyword":"","low":0,"high":6993,"kind":"","desc":true}
var daily_label:Label
var match_buttons:Array[Button]=[]
var recover_button:Button
var can_match:=false
var reading:=false
var next_read:=0
var confirmed_idle_until:=0

func render(host,selection_only:=false):
	app=host
	name="Contests"
	bold_font=app.bold_font
	app.place(app.layer,self,0,0,1280,720)
	var shade:=screen_layer(self,Color("030913dc"))
	if selection_only:
		draw_arena(shade)
		refresh_daily()
		return
	panel=box(shade,60,28,1160,664,Color("10253a"),LINE,16)
	text(panel,"赛事中心",28,12,180,52,26,GOLD,true)
	var tab_button:=button(panel,"友谊赛",178,16,142,44,preview.bind("friendly",0),false,false)
	tab_button.name="FriendlyTab"
	match_buttons.append(tab_button)
	button(panel,"玩家挑战赛",332,16,156,44,opponents.bind(1))
	button(panel,"国家挑战赛",500,16,156,44,nations,true)
	button(panel,"比赛记录",668,16,146,44,history.bind(1))
	button(panel,"每周联赛",826,16,146,44,league)
	button(panel,"关闭",1010,16,120,44,app.clear.bind(app.layer))
	body=Control.new()
	place(panel,body,24,82,1112,560)
	for i in 2:
		var card:=box(body,14+i*552,66,530,380,Color("16354b"),LINE,14)
		var friendly:=i==0
		center(card,"友谊赛" if friendly else "玩家挑战赛",16,48,498,52,28,GOLD,true)
		center(card,"自动匹配实力接近的球队" if friendly else "挑选对手，离线也能挑战",16,120,498,42,19,LIGHT)
		center(card,"匹配成功即开赛，消耗 1 点体能，完赛翻牌" if friendly else "选好对手后，点击挑战直接开赛",16,164,498,38,17,MUTED)
		var entry:=button(card,"匹配对手" if friendly else "挑选对手",150,254,230,56,preview.bind("friendly",0) if friendly else opponents.bind(1),true,not friendly)
		if friendly:
			entry.name="FriendlyMatch"
			match_buttons.append(entry)
			daily_label=center(card,"正在读取今日场次",8,205,514,34,17,GOLD)
	refresh_daily()

func draw_arena(shade:Control):
	panel=box(shade,55,12,1170,696,Color("1c1c20"),Color("bcbdbf"),13)
	box(panel,4,4,1162,688,Color("26272b"),Color("53555c"),11)
	box(panel,6,6,1158,54,Color("313135"),Color("606164"),8)
	center(panel,"赛事选择",312,10,540,46,28,Color("ffe3a1"),true)
	button(panel,"关闭",1055,14,90,36,app.clear.bind(app.layer)).name="CloseArena"
	var actions:Array[Callable]=[preview.bind("friendly",0),league,nations]
	var silver:=GradientTexture2D.new()
	silver.gradient=Gradient.new()
	silver.gradient.colors=PackedColorArray([Color("a7abad"),Color("f8f8f6")])
	silver.fill_to=Vector2.DOWN
	for i in MODES.size():
		var m:Array=MODES[i]
		var card:=box(panel,18+i%4*285,70+floori(i/4.0)*308,275,299,Color("1d1d20"),Color("88888a"),9)
		card.name="Arena%d"%i
		image(card,silver,6,6,263,160)
		var icon:TextureRect=image(card,load("res://assets/arena/%s.png"%m[0]),50,8,175,103)
		icon.name="Icon"
		icon.stretch_mode=TextureRect.STRETCH_KEEP_ASPECT_CENTERED
		center(card,m[2],6,111,263,22,16,Color("232442"),true).name="English"
		center(card,m[1],6,133,263,31,22,Color("232326"),true).name="Title"
		center(card,m[3],1,173,273,25,16)
		var detail:Label=center(card,m[4],1,199,273,26,16,GOLD if i==0 else MUTED)
		detail.name="Detail"
		var action:=button(card,m[5],38,241,199,42,actions[i] if i<3 else Callable(),i<3,i==1 or i==2,18)
		action.name="Action"
		if i==0:
			daily_label=detail
			match_buttons.append(action)

func _process(_delta:float):
	if next_read>0 and Time.get_ticks_msec()>=next_read and not app.busy:refresh_daily()

func refresh_daily():
	if reading or app.net.token.is_empty():return
	next_read=0
	reading=true
	app.net.message_request("contests/friendly-daily",{},apply_daily)

func apply_daily(reply:Dictionary):
	reading=false
	if not is_instance_valid(match_buttons[0]) or not match_buttons[0].is_inside_tree():return
	if reply.get("status")==401:
		app.session_expired(reply.get("error","登录过期"))
		return
	var valid:bool=not reply.has("error") and reply.get("pending") is bool and reply.get("limit")==500
	for key in ["played","reset_in"]:
		var value=reply.get(key)
		valid=valid and (value is int or value is float) and value>=0 and value==int(value)
	valid=valid and reply.reset_in>=1 and reply.reset_in<=86400
	can_match=valid and reply.played<reply.limit
	confirmed_idle_until=Time.get_ticks_msec()+10000 if valid and not reply.pending else 0
	next_read=Time.get_ticks_msec()+1000*(int(reply.reset_in) if valid else 5)
	for b in match_buttons:
		if not is_instance_valid(b) or not b.is_inside_tree():continue
		b.disabled=not can_match
		b.mouse_default_cursor_shape=Control.CURSOR_POINTING_HAND if can_match else Control.CURSOR_ARROW
		if b.name!="FriendlyTab":b.text="今日已达上限" if valid and not can_match else "匹配对手"
	if not is_instance_valid(daily_label) or not daily_label.is_inside_tree():return
	daily_label.text="今日已参加 %d / %d 场"%[reply.played,reply.limit] if valid else "读取失败，稍后重试"
	if not valid:return
	# 领奖不能依赖已被日上限禁用的匹配按钮。
	if is_instance_valid(recover_button):
		recover_button.visible=reply.pending
	elif reply.pending:
		if body==null:recover_button=button(panel,"领取奖励",24,14,150,36,recover_current,true)
		else:recover_button=button(daily_label.get_parent(),"领取奖励",150,320,230,42,recover_current,true)
		recover_button.name="FriendlyRecover"

func recover_current():
	if app.busy:return
	if not await app.recover_friendly() and is_inside_tree():refresh_daily()

func nations():
	if not app.busy:preload("res://nations.gd").new().render(self)

func prepare_body(title:String):
	if body:
		clear(body)
		return
	# 选择模式只在请求成功后展开，失败时保留入口以便重试。
	next_read=0
	clear(panel)
	panel.position=Vector2(60,28)
	panel.size=Vector2(1160,664)
	text(panel,title,28,12,300,52,26,GOLD,true)
	button(panel,"关闭",1010,16,120,44,app.clear.bind(app.layer))
	body=Control.new()
	place(panel,body,24,82,1112,560)

func send(action:String,data:Dictionary,friendly_start:=false) -> Dictionary:
	if app.busy:return {}
	var session:String=app.net.token
	app.wait_for_server(true)
	var result:Dictionary=await app.net.send("contests/"+action,data)
	if session!=app.net.token or not is_inside_tree():return {}
	var recovering:bool=friendly_start and result.has("error") and ("待领取" in result.error or result.status==0 or result.status>=500)
	if recovering:
		await app.refresh_stamina()
		if session!=app.net.token or not is_inside_tree():return {}
	app.wait_for_server(false)
	if result.has("error"):
		if result.status==401:app.session_expired(result.error)
		elif friendly_start and result.status==409 and "今日友谊赛已达上限" in result.error:
			can_match=false
			for b in match_buttons:
				if is_instance_valid(b):b.disabled=true
			refresh_daily()
			app.toast(result.error,false)
			await app.recover_friendly()
			return {}
		elif friendly_start and "体能不足" in result.error:
			await app.prompt_stamina_drink()
			return {}
		elif recovering:
			if await app.recover_friendly():return {}
		app.toast(result.error,false)
		return {}
	if result.is_empty() and action in ["preview","start"]:
		app.toast("比赛数据不完整，请重试",false)
	return result

func league(season_id:=0):
	var result:=await send("league/join",{"season_id":season_id}) if season_id else await send("league",{})
	if not result.is_empty():show_league(result)

func show_league(result:Dictionary):
	prepare_body("每周联赛")
	var graded:=result.has("division")
	center(body,result.message,0,28 if graded else 64,1112,64,30,GOLD,true)
	if graded:
		center(body,LeagueBook.rule(int(result.division),int(result.slots)),0,85,1112,37,19,Color("7ce4b6"),true).name="TierRules"
		center(body,"按完整小组榜升降。电脑队占名次，名额不顺延；电脑队下季不保留级别。",0,123,1112,34,17,MUTED).name="TierBots"
	var schedule:Label=center(body,result.schedule,0,155 if graded else 144,1112,232,22)
	schedule.add_theme_constant_override("line_spacing",12)
	if result.has("season_id"):
		button(body,"报名参赛",441,397,230,53,league.bind(int(result.season_id)),true)
	elif result.message=="联赛结果已公布":
		button(body,"查看我的联赛成绩",421,397,270,53,league_results,true)
	button(body,"联赛荣誉室",441,466,230,49,league_history.bind(1),false,true,18)

const LeagueBook=preload("res://league_book.gd")

func league_history(n:int):
	var result:=await send("league/history",{"page":n})
	if result.is_empty():return
	clear(body)
	var book:=LeagueBook.new()
	book.mount(self)
	book.show_history(result)

func league_results(id:=0,history:Dictionary={}):
	var result:=await send("league/results",{"season_id":id} if id else {})
	if result.is_empty():return
	if id:
		show_results(1,result,history)
	else:
		await sync_growth(show_results.bind(1,result,history))

func show_results(n:int,result:Dictionary,history:Dictionary={}):
	clear(body)
	var book:=LeagueBook.new()
	book.mount(self)
	book.show_season(result,history,n)

func league_replay(season_id:int,round_number:int):
	var report:=await send("league/replay",{"season_id":season_id,"round":round_number})
	if report.is_empty():return
	if not Practice.playable(report):
		app.toast("战报不完整，请稍后重试",false)
		return
	var view:=Practice.new()
	view.contest_title="联赛回放"
	view.back_label="返回联赛"
	view.back_to_album=return_league.bind(view)
	hide()
	view.render_validated(app,report)

func return_league(view:Control):
	if not is_instance_valid(view) or view.get_parent()!=app.page:return
	app.page.remove_child(view)
	view.queue_free()
	show()

func filter_field(key:String,x:int,width:int,hint:String):
	var field:=LineEdit.new()
	place(body,field,x,2,width,42)
	field.mouse_filter=Control.MOUSE_FILTER_STOP
	field.placeholder_text=hint
	field.text=str(filters[key])
	field.max_length=64 if key=="keyword" else 4
	field.text_changed.connect(func(value):filters[key]=value if key=="keyword" else value.to_int())
	field.text_submitted.connect(func(_value):opponents(1))

func opponents(n:int):
	var query:=filters.duplicate()
	query.page=n
	if query.low>query.high:
		app.toast("最低分不能高于最高分",false)
		return
	var result:=await send("opponents",query)
	if result.is_empty():return
	clear(body)
	filter_field("keyword",6,210,"搜索球队名称")
	var kind:=OptionButton.new()
	var kinds:=["","human","bot"]
	for title in ["全部玩家","真实玩家","电脑玩家"]:kind.add_item(title)
	kind.select(kinds.find(filters.kind))
	kind.item_selected.connect(func(index):filters.kind=kinds[index])
	place(body,kind,230,2,155,42)
	kind.mouse_filter=Control.MOUSE_FILTER_STOP
	text(body,"分数",406,2,56,42,17)
	filter_field("low",465,90,"最低")
	center(body,"至",555,2,44,42,16)
	filter_field("high",600,90,"最高")
	button(body,"分数 ↓" if filters.desc else "分数 ↑",710,2,152,42,toggle_sort)
	button(body,"查询",884,2,215,42,opponents.bind(1),true)
	for i in result.items.size():
		var t:Dictionary=result.items[i]
		var row:=box(body,6,65+i*61,1092,56,Color("193950"),LINE,6)
		image(row,app.Home.manager_portrait(t),10,6,44,44)
		text(row,t.club,66,4,228,48,19,LIGHT,true)
		text(row,t.get("manager",""),300,4,174,48,17,MUTED)
		text(row,"%d 分"%t.score,480,4,156,48,20,GOLD,true)
		text(row,t.formation if t.formation!="" else "原首发适配",658,4,170,48,18)
		button(row,"挑战",860,7,214,42,preview.bind("challenge",int(t.id)),false,true,17).name="Opponent%d"%i
	if result.items.is_empty():center(body,"暂无符合条件的对手",0,200,1112,60,20,MUTED)
	pager(n,n*7<result.total,opponents)

func toggle_sort():
	filters.desc=not filters.desc
	await opponents(1)

func pager(n:int,more:bool,load_page:Callable):
	button(body,"上一页",310,510,145,42,load_page.bind(n-1),false,n>1,17)
	center(body,"第 %d 页"%n,464,510,180,42,17)
	button(body,"下一页",655,510,145,42,load_page.bind(n+1),false,more,17)

func integer(value) -> bool:
	return (value is int or value is float) and value==int(value)

func preview(kind:String,opponent:int):
	if app.busy or not is_inside_tree():return
	if kind=="challenge" and opponent<=0:
		app.toast("请选择挑战对手",false)
		return
	if kind=="friendly":
		while reading and is_inside_tree():await get_tree().process_frame
		if not is_inside_tree() or not can_match or app.busy:return
		# 场次响应已同时检查待翻牌。只消费一次；过期、断线和冲突仍走恢复流程。
		var fresh:bool=Time.get_ticks_msec()<confirmed_idle_until and not app.friendly_unsettled
		confirmed_idle_until=0
		if not fresh and (await app.recover_friendly() or not is_inside_tree()):return
	var result:=await send("preview",{"kind":kind,"opponent":opponent})
	if result.is_empty():return
	var id=result.get("id")
	if not integer(id) or id<=0:
		app.toast("匹配结果不完整，请重新匹配",false)
		return
	if kind=="challenge":
		var quota=result.get("quota")
		if result.get("opponent",opponent)!=opponent or result.get("kind",kind)!=kind:
			app.toast("挑战对手不匹配，请重新选择",false)
			return
		if not quota is Dictionary or not integer(quota.get("target")) or not integer(quota.get("daily")):
			app.toast("挑战信息不完整，请重试",false)
			return
		if quota.daily<=0 or quota.target<=0:
			app.toast("今日挑战次数已用完，请明天再试" if quota.daily<=0 else "今日对该经理人的挑战次数已用完，请选择其他对手",false)
			return
	await play(int(id),kind,false)

func history(n:int):
	var result:=await send("history",{"page":n})
	if result.is_empty():return
	clear(body)
	for i in result.items.size():
		var item:Dictionary=result.items[i]
		var row:=box(body,8,i*49,1096,45,Color("183850"),LINE,6)
		text(row,TITLES.get(item.kind,"联赛"),14,0,128,45,16,MUTED)
		text(row,Time.get_datetime_string_from_unix_time(int(item.started_at)+28800,true).left(16),140,0,200,45,16)
		center(row,item.clubs[0],343,0,230,45,17)
		center(row,"%d : %d"%item.score,575,0,100,45,19,GOLD,true)
		center(row,item.clubs[1],678,0,230,45,17)
		button(row,"回放",934,4,144,37,play.bind(int(item.id),item.kind,true),false,true,16).name="Replay%d"%i
	if result.items.is_empty():center(body,"暂无比赛记录",0,190,1112,60,21,MUTED)
	pager(n,result.items.size()==10,history)
	button(body,"已公布联赛",16,510,180,42,league_results)

func play(id:int,kind:String,replay:bool):
	var friendly:=not replay and kind=="friendly"
	var report:=await send("replay" if replay else "start",{"id":id},friendly)
	if report.is_empty():return
	if replay:
		show_report(report,kind)
		return
	var snapshot=report.get("team_snapshot")
	report.erase("team_snapshot")
	if snapshot is Dictionary and snapshot.get("players") is Array and snapshot.get("wallet") is Dictionary and snapshot.get("versions") is Array:
		app.team=snapshot
		app.sync_wallet_labels()
		show_report(report,kind,id if friendly else 0,true)
	else:
		# 兼容旧服务或结算快照缺失；只重读球队，绝不重新开赛。
		await sync_growth(show_report.bind(report,kind,id if friendly else 0,true))

func sync_growth(after:Callable):
	var session:String=app.net.token
	app.wait_for_server(true)
	var snapshot:Dictionary=await app.net.send("team")
	if not is_inside_tree() or session!=app.net.token:return
	if snapshot.has("error"):
		if snapshot.get("status")==401:app.session_expired(snapshot.error)
		else:app.dialog("赛后同步未完成",snapshot.error,"重新同步",sync_growth.bind(after),"退出登录",app.session_expired.bind("已退出登录"),app.overlay)
		return
	app.team=snapshot
	app.sync_wallet_labels()
	app.wait_for_server(false)
	after.call()

func show_report(report:Dictionary,kind:String,friendly_id:=0,new_match:=false):
	if report.is_empty():return
	var friendly:=friendly_id>0
	if friendly:
		app.friendly_unsettled=true
		app.refresh_stamina()
	if not Practice.playable(report):
		app.toast("战报不完整，请从比赛记录重试",false)
		if friendly:app.recover_friendly()
		return
	app.clear(app.page)
	var view:=Practice.new()
	if friendly:
		view.set_meta("friendly_id",friendly_id)
		view.on_friendly_end=app.recover_friendly.bind(true)
	view.contest_title=TITLES.get(kind,"联赛")
	view.render_validated(app,report)
	app.clear(app.layer)
	# 先收起赛事列表，再触发终场，避免清掉友谊赛翻牌层。
	if new_match and app.auto_skip_matches:view.finish()
