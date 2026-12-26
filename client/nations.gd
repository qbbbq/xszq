extends "res://ui.gd"

const Practice=preload("res://practice.gd")
const Quests=preload("res://quests.gd")
const LEVELS=["普通","困难","精英","大师","传奇"]
const DAY=86400000
const BEIJING=28800000

var app
var lobby
var panel:Panel
var modal:=Control.new()
var state:Dictionary
var season:Dictionary
var difficulty:=1
var received:=0
var deadline:=0
var clock:Label
var history:Dictionary
var view:Control

func render(host):
	lobby=host
	app=host.app
	name="Nations"
	bold_font=app.bold_font
	lobby.hide()
	place(app.layer,self,0,0,1280,720)
	panel=box(screen_layer(self,Color("030913dc")),60,28,1160,664,Color("10253a"),LINE,16)
	place(self,modal,0,0,1280,720)
	refresh()

func close():
	lobby.show()
	get_parent().remove_child(self)
	queue_free()

func request(path:String,data:Dictionary,after:Callable,key:=""):
	if app.busy:return
	clear(modal)
	var session:String=app.net.token
	app.wait_for_server(true)
	var reply:Dictionary=await app.net.send(path,data,key)
	if not is_inside_tree() or session!=app.net.token:return
	app.wait_for_server(false)
	if reply.has("error"):
		deadline=0
		var status:=int(reply.get("status",0))
		var retry:=request.bind(path,data,after,key)
		if status==401:app.session_expired(reply.error)
		elif key.is_empty():
			if path=="nations":app.dialog("读取失败",reply.error,"重试",retry,"返回赛事",close,modal)
			else:app.dialog("读取失败",reply.error,"重试",retry,"返回挑战",refresh,modal)
		elif status in [0,408] or status>=500:
			app.dialog("操作结果未确认","重试将使用原请求，不重复扣费或扣次。","重试原操作",retry,"重新同步",lobby.sync_growth.bind(refresh),modal)
		else:
			app.toast(reply.error,false)
			refresh()
		return
	after.call(reply)

func refresh():
	deadline=0
	request("nations",{},received_state)

func received_state(snapshot:Dictionary):
	var active=snapshot.get("season")
	var teams=snapshot.get("teams")
	var levels=active.get("levels") if active is Dictionary else null
	if not snapshot.has("season") or (active!=null and (not teams is Array or teams.size()!=5 or not levels is Array or levels.size()!=5)):
		app.dialog("国家挑战赛","赛事资料不完整，请重新获取。","重试",refresh,"返回赛事",close,modal)
		return
	state=snapshot
	received=Time.get_ticks_msec()
	var previous:=int(season.get("id",0))
	season=state.season if state.get("season") is Dictionary else {}
	if not season.is_empty():
		if previous!=int(season.id):difficulty=mini(5,int(state.cleared)+1)
		deadline=mini(int(season.end),int(state.now)+DAY-(int(state.now)+BEIJING)%DAY)
	show_level(difficulty)

func _process(_delta:float):
	if not deadline or not visible:return
	var now:=int(state.now)+Time.get_ticks_msec()-received
	if now>=deadline and not app.busy:
		refresh()
	elif is_instance_valid(clock) and clock.is_inside_tree():
		clock.text="距离结束  "+Quests.duration(int(season.end)-now)

func header(title:String,id:=-1):
	clear(panel)
	text(panel,title,26,12,540,50,25,GOLD,true)
	button(panel,"刷新" if id<0 else "返回挑战",572,16,130,42,refresh)
	button(panel,"排行榜",716,16,124,42,load_history.bind(true) if id<0 else show_history.bind(true,id,0))
	button(panel,"个人记录",854,16,128,42,load_history.bind(false) if id<0 else show_history.bind(false,id,0))
	button(panel,"返回赛事",996,16,136,42,close)

func rewards(items) -> String:
	var names:=PackedStringArray()
	if items is Array:
		for item in items:names.append(R.reward_text(app.team,item))
	return "、".join(names) if names.size() else "无"

func detail_line(parent,value:String,x:int,y:int,w:int):
	var label:=text(parent,value,x,y,w,34,17,LIGHT)
	label.mouse_filter=Control.MOUSE_FILTER_PASS
	label.tooltip_text=value

func show_level(number:int):
	difficulty=number
	header("国家挑战赛")
	if season.is_empty():
		center(panel,"敬请期待",0,260,1160,70,32,GOLD,true)
		center(panel,"暂无进行中的国家挑战赛，可查询往期排行和个人记录",0,338,1160,44,19,MUTED)
		return
	var team:Dictionary=state.teams[number-1]
	var level:Dictionary=season.levels[number-1]
	if season.flag=="JP":
		box(panel,28,84,45,30,Color.WHITE,Color.TRANSPARENT,1)
		box(panel,42,90,18,18,Color("bc002d"),Color.TRANSPARENT,9)
	else:center(panel,season.flag,22,76,62,46,18,GOLD,true)
	text(panel,"第%d期   %s"%[season.id,season.name],90,76,660,46,23,LIGHT,true)
	clock=text(panel,"",770,76,370,46,20,GOLD,true,HORIZONTAL_ALIGNMENT_RIGHT)
	for i in 5:
		var mark:=" · 已通关" if i<state.cleared else (" · 锁定" if i>state.cleared else "")
		button(panel,LEVELS[i]+mark,26+i*224,134,210,46,show_level.bind(i+1),number==i+1,true,18)
	var field:=box(panel,26,198,598,438,Color("11453f"),Color("508679"),12)
	center(field,"%s   %s     实力 %d    ·    点击球员查看属性与技能"%[team.country,team.formation,team.rating],8,4,582,36,17,LIGHT,true)
	box(field,14,44,570,380,Color("ffffff06"),Color("ffffff44"),2)
	box(field,14,233,570,2,Color("ffffff44"))
	box(field,249,184,100,100,Color.TRANSPARENT,Color("ffffff44"),50)
	for row in 4:
		var pos:String=["FW","MF","DF","GK"][row]
		var players:Array=team.players.filter(func(p):return p.position==pos)
		for j in players.size():
			var player:Dictionary=players[j]
			var x:=299+(j-(players.size()-1)*0.5)*minf(148,564.0/players.size())
			var y:=50+row*94
			var profile:=R.profile_for(app.team.get("version_profiles"),player.id)
			var face:=face_texture(profile)
			if not face:face=face_texture({"portrait_file":"face_default.png"})
			var hit:=Button.new()
			place(field,hit,x-67,y,134,88)
			hit.flat=true
			hit.mouse_filter=Control.MOUSE_FILTER_STOP
			hit.mouse_default_cursor_shape=Control.CURSOR_POINTING_HAND
			hit.tooltip_text=player.name+" · "+player.skill
			hit.pressed.connect(player_info.bind(player,level,profile))
			image(hit,face,38,0,58,58)
			box(hit,0,58,134,29,Color("092521"),Color(R.COLORS[int(player.quality)]),5)
			center(hit,player.name,3,58,128,29,16,LIGHT,true)
	var info:=box(panel,642,198,490,438,Color("16354b"),LINE,12)
	text(info,"%s  ·  全员 LV30   强化 +%d   技能 Lv.%d"%[LEVELS[number-1],level.enhance,level.skill],20,10,454,42,20,GOLD,true)
	text(info,"五项属性 +%d%% 再 +%d   ·   不消耗体能"%[level.percent,level.fixed],20,54,450,30,17,MUTED)
	detail_line(info,"首通奖励   "+rewards(level.first),20,96,450)
	detail_line(info,"重复奖励   "+rewards(level.repeat),20,134,450)
	button(info,"排名奖励",20,182,148,40,rank_prizes,false,true,17)
	text(info,"仅统计传奇胜场，取最佳单场",180,182,300,40,16,MUTED)
	box(info,20,238,450,1,LINE)
	text(info,"剩余 %d 次   每日免费 %d   已购 %d/%d"%[state.remaining,season.free,state.bought,season.limit],20,248,454,38,19,LIGHT,true)
	text(info,"点券余额  %d"%app.team.wallet.get("vouchers",0),20,296,210,42,18,GOLD)
	button(info,"购买 1 次 · %d 点券"%season.price,226,296,244,42,confirm_buy,false,state.bought<season.limit,17)
	var locked:bool=number>state.cleared+1
	var caption:="请先通关上一难度" if locked else ("开始挑战" if state.remaining>0 else "今日次数已用完")
	button(info,caption,20,364,450,54,submit.bind(number),true,not locked and state.remaining>0)

func player_info(p:Dictionary,level:Dictionary,profile:Dictionary):
	var card:=box(screen_layer(modal,Color("000000aa")),390,144,500,432,Color("10253a"),LINE)
	center(card,"%s  ·  %s  ·  %s"%[p.name,R.POSITION[p.position],R.QUALITY[int(p.quality)]],12,12,476,44,22,GOLD,true)
	for i in 5:
		center(card,"%s  %d"%[R.STAT_NAMES[i],p.stats[i]],12,62+i*34,476,34,18)
	center(card,"%s   Lv.%d"%[p.skill,level.skill],12,238,476,36,19,GOLD,true)
	if profile.get("skill")==p.skill:
		var desc:=text(card,profile.get("live_description",profile.get("skill_description","")),24,278,452,88,16)
		desc.autowrap_mode=TextServer.AUTOWRAP_WORD_SMART
		desc.mouse_filter=Control.MOUSE_FILTER_PASS
	button(card,"返回",160,376,180,42,clear.bind(modal))

func rank_prizes():
	var card:=box(screen_layer(modal,Color("000000aa")),300,126,680,468,Color("10253a"),LINE)
	center(card,"排名奖励 · 封榜后通过邮件发放",10,12,660,44,22,GOLD,true)
	var list:=ItemList.new()
	place(card,list,24,68,632,320)
	list.mouse_filter=Control.MOUSE_FILTER_STOP
	if season.get("ranks") is Array:
		for prize in season.ranks:list.add_item("第 %d 至 %d 名    %s"%[prize.from,prize.to,rewards(prize.rewards)])
	if not list.item_count:list.add_item("本期无排名奖励")
	button(card,"返回",250,406,180,42,clear.bind(modal))

func confirm_buy():
	app.dialog("购买挑战次数","花费 %d 点券购买 1 次？\n免费和已购余次均在北京时间零点或本期结束时失效，以较早者为准。"%season.price,"确认购买",submit.bind(0),"取消",Callable(),modal)

func submit(number:int):
	var key:=Crypto.new().generate_random_bytes(16).hex_encode()
	request("nations/buy" if number==0 else "nations/play",{"season":int(season.id),"difficulty":number},settled.bind(number),key)

func settled(result:Dictionary,number:int):
	deadline=0
	# 操作已确认；此后同步失败只重读球队，不重发购买或开赛。
	lobby.sync_growth(after_balance.bind(result,number))

func after_balance(result:Dictionary,number:int):
	if number==0:
		app.toast("购买成功，增加 1 次挑战机会")
		refresh()
	else:
		play_report(result.get("report"),payout(result))

func payout(row:Dictionary) -> String:
	return ("已发邮件：" if row.get("mailed") else "奖励：")+rewards(row.get("rewards"))

func play_report(report,receipt:=""):
	if not report is Dictionary or not Practice.playable(report):
		app.toast("战报不完整，请从个人记录重试",false)
		if receipt!="":refresh()
		return
	hide()
	view=Practice.new()
	view.contest_title="国家挑战赛"
	view.nation_opponent=true
	view.back_label="返回国家赛"
	view.back_to_album=return_from_match.bind(receipt)
	view.render(app,report)
	if receipt!="":
		if app.auto_skip_matches:view.finish()
		app.toast(receipt)

func return_from_match(receipt:String):
	app.page.remove_child(view)
	view.queue_free()
	show()
	if receipt!="":
		refresh()
		app.toast(receipt)

func load_history(board:bool,id:=-1):
	if id<0:id=int(season.get("id",0))
	request("nations/history",{"season":id},received_history.bind(board,id))

func received_history(data:Dictionary,board:bool,id:int):
	history=data
	show_history(board,id,0)

func show_history(board:bool,id:int,index:int):
	deadline=0
	header("国家挑战赛 · "+("排行榜" if board else "个人记录"),id)
	text(panel,"第%d期"%id if id else "最近一期",26,80,160,42,18,GOLD)
	var field:=LineEdit.new()
	place(panel,field,190,80,172,42)
	field.mouse_filter=Control.MOUSE_FILTER_STOP
	field.placeholder_text="最近一期"
	if id:field.text=str(id)
	field.max_length=15
	button(panel,"按期数查询",374,80,158,42,func():
		if field.text!="" and (not field.text.is_valid_int() or field.text.to_int()<0):return app.toast("请输入正确期数",false)
		load_history(board,field.text.to_int()))
	text(panel,"北京时间 · 仅个人记录可回放",774,80,360,42,17,MUTED)
	var rows=history.get("board" if board else "records")
	if not rows is Array:rows=[]
	if rows.is_empty():center(panel,"暂无记录",0,286,1160,60,22,MUTED)
	for i in range(index*8,mini(rows.size(),index*8+8)):
		var r:Dictionary=rows[i]
		var row:=box(panel,26,144+i%8*55,1106,50,Color("183850"),LINE,6)
		text(row,"第 %d 名"%(i+1) if board else LEVELS[int(r.difficulty)-1],16,0,140,50,18,GOLD,true)
		text(row,r.club,160,0,220,50,18)
		center(row,"%d : %d"%r.score,384,0,112,50,20,GOLD,true)
		text(row,Time.get_datetime_string_from_unix_time(int((r.time+BEIJING)/1000),true),516,0,230,50,17)
		if board:
			text(row,"净胜球  %d"%(r.score[0]-r.score[1]),746,0,120,50,18)
			if r.get("mailed"):detail_line(row,payout(r),868,8,226)
		else:
			detail_line(row,payout(r),746,8,226)
			button(row,"回放",986,5,104,40,request.bind("nations/replay",{"id":int(r.id)},play_report),false,true,17)
	button(panel,"上一页",374,596,140,44,show_history.bind(board,id,index-1),false,index>0)
	center(panel,str(index+1),520,596,120,44)
	button(panel,"下一页",646,596,140,44,show_history.bind(board,id,index+1),false,rows.size()>(index+1)*8)
