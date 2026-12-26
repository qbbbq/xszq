extends "res://reward_cards.gd"

const PATH="friendly/reward"
const CHIMES={3:preload("res://assets/friendly_amber.res"),4:preload("res://assets/friendly_platinum.res")}
var app
var session:String
var after_match:bool
var state:Dictionary={}
var locked:=false
var sound:=AudioStreamPlayer.new()
var content:=Control.new()
var modal:=Control.new()
var panel:Panel
var board:Panel
var board_id:=0
var message:Label
var cards:Array[Control]=[]

func open(host,finished:bool) -> bool:
	app=host
	session=app.net.token
	after_match=finished
	name="FriendlyReward"
	bold_font=app.bold_font
	place(app.layer,self,0,0,1280,720)
	place(self,content,0,0,1280,720)
	place(self,modal,0,0,1280,720)
	modal.z_index=2
	sound.name="FriendlySound"
	sound.volume_db=linear_to_db(0.68)
	add_child(sound)
	return await request()

func _process(_delta:float):
	if sound.playing and not app.music.enabled:sound.stop()

func integer(n) -> bool:
	return (n is int or n is float) and n>=0 and n==int(n)

func valid(reply:Dictionary) -> bool:
	if not integer(reply.get("vouchers")):return false
	if reply.get("state")=="idle":return true
	if not integer(reply.get("contest_id")) or reply.contest_id==0:return false
	if not integer(reply.get("round")) or int(reply.round) not in [1,2]:return false
	if reply.get("state")=="pending":return true
	if reply.get("state")!="picked" or not integer(reply.get("slot")) or reply.slot>=5:return false
	if not reply.get("candidates") is Array or reply.candidates.size()!=5:return false
	for c in reply.candidates:
		if not c is Dictionary or not integer(c.get("quality")) or not FRAMES.has(int(c.quality)) or not c.get("name") is String:return false
	return true

func request(action:="",slot:=-1) -> bool:
	if locked or app.busy or not is_inside_tree() or app.net.token!=session:return true
	if action=="extra" and (state.get("state")!="picked" or state.round!=1 or modal.get_child_count()>0):return true
	locked=true
	clear(modal)
	sound.stop()
	var payload:={}
	if action!="":
		payload={"contest_id":int(state.contest_id),"round":int(state.round)}
		if action=="pick":payload.slot=slot
	app.wait_for_server(true)
	var reply:Dictionary=await app.net.send(PATH if action=="" else PATH+"/"+action,payload)
	if not is_inside_tree() or app.net.token!=session:return true
	var fresh:=action=="pick"
	var warning:=""
	# A lost write response is ambiguous. Never replay a charge or pick to find out.
	if action!="" and not valid(reply) and reply.get("status") not in [401,404,405]:
		warning="点券不足" if "点券不足" in reply.get("error","") else "操作结果已重新同步，请核对"
		fresh=false
		reply=await app.net.send(PATH)
		if not is_inside_tree() or app.net.token!=session:return true
	app.wait_for_server(false)
	if not valid(reply):
		locked=false
		if reply.get("status")==401:
			app.session_expired(reply.error)
			return true
		clear(content)
		if reply.get("status") in [404,405] or not reply.has("error"):
			leave()
			app.toast("翻牌功能不可用，请更新服务端",false)
		else:
			app.friendly_unsettled=true
			app.dialog("奖励同步未完成","请重新查询本场奖励，未领取的球员卡不会丢失。","重新同步",request,"稍后再试",leave,modal)
		return true
	app.friendly_unsettled=reply.state!="idle"
	# 保留 JSON 数值类型，避免只读同步改变球队快照。
	app.team.wallet.vouchers=reply.vouchers
	app.sync_wallet_labels()
	if warning!="":app.toast(warning,false)
	if reply.state=="idle":
		var returning:=after_match or not state.is_empty()
		leave()
		return returning
	fresh=fresh and reply.state=="picked" and reply.contest_id==state.contest_id and reply.round==state.round and reply.slot==slot
	state=reply
	if fresh:
		message.text="正在翻牌…"
		await flip(0.0)
	build_table()
	if state.state=="picked":
		if fresh:await flip(1.0)
		reveal(fresh)
		var team:Dictionary=await app.net.send("team")
		if not is_inside_tree() or app.net.token!=session:return true
		if team.get("status")==401:
			app.session_expired(team.error)
			return true
		if not team.get("cards") is Array:
			locked=false
			app.dialog("背包同步未完成","领取结果已保存，请重新同步背包。","重新同步",request,"稍后再试",leave,modal)
			return true
		for key in ["cards","versions","version_profiles"]:
			if team.has(key):app.team[key]=team[key]
		show_actions()
	locked=false
	return true

func leave():
	get_parent().remove_child(self)
	queue_free()
	if after_match:app.show_tab(0)
	if after_match or not state.is_empty():app.open_contests()

func flip(target:float):
	var tween:=create_tween()
	for card in cards:card.scale.x=1.0-target
	turn_cards(tween,cards,target)
	await tween.finished

func load_score(id:int):
	board_id=id
	var view=app.page.get_node_or_null("Practice")
	if view and view.get_meta("friendly_id",0)==id:
		# 抽卡上方已有明亮的结算牌，避免背景重复显示比赛中的小比分牌。
		view.score.get_parent().hide()
		show_score(view.report,id)
	else:
		center(board,"正在读取终场比分…",0,0,986,116,23,MUTED)
		app.net.message_request("contests/replay",{"id":id},show_score.bind(id))

func show_score(report:Dictionary,id:int):
	if id!=board_id or not is_instance_valid(board) or not board.is_inside_tree():return
	clear(board)
	var clubs=report.get("clubs")
	var score=report.get("score")
	var valid_score:bool=not report.has("error") and report.get("contest_id",id)==id and report.get("id",id)==id \
		and clubs is Array and clubs.size()==2 and score is Array and score.size()==2 \
		and clubs.all(func(c):return c is String and not c.strip_edges().is_empty()) \
		and score.all(func(n):return integer(n) and n<=5400)
	if not valid_score:
		center(board,"比分暂不可用",0,0,986,116,23,MUTED).name="FriendlyUnavailable"
		return
	var outcome:="我方胜" if score[0]>score[1] else ("我方负" if score[0]<score[1] else "我方平")
	for i in 2:
		var x:=15+i*600
		center(board,"我方" if i==0 else "对手",x,13,356,30,17,MUTED)
		var club:Label=center(board,clubs[i],x,43,356,54,clampi(342/maxi(1,clubs[i].length()),17,28),LIGHT,true)
		club.name="FriendlyClub%d"%i
		club.max_lines_visible=1
		club.mouse_filter=Control.MOUSE_FILTER_PASS
	box(board,374,8,238,100,Color("101113"),Color("525357"),8)
	center(board,"%d : %d"%score,374,8,238,65,40 if score.max()>=100 else 50,GOLD,true).name="FriendlyScore"
	center(board,outcome,374,72,238,32,20,LIGHT,true).name="FriendlyResult"

func build_table():
	cards.clear()
	# A replay may still be loading when the cards flip or the paid round opens.
	if board_id==state.contest_id and content.get_child_count()>0:
		clear(panel)
	else:
		clear(content)
		var shade:=screen_layer(content,Color("060910bf"))
		board=box(shade,147,58,986,116,Color("242529"),Color("b6bac0"),10)
		board.name="FriendlyBoard"
		load_score(int(state.contest_id))
		panel=box(shade,147,188,986,474,Color("111214"),Color("b6bac0"),10)
	draw_header(panel,"友谊赛 · 翻牌奖励",state.vouchers).name="FriendlyVouchers"
	message=center(panel,"请选择一张球员卡" if state.round==1 else "第二轮 · 请选择一张球员卡",20,62,946,46,21,LIGHT,true)
	message.name="FriendlyMessage"
	draw_table(panel,132)
	for i in 5:
		var card:=make_card(panel,LEFT+i*STEP,132)
		card.z_index=1
		cards.append(card)
		if state.state=="pending":
			draw_back(card,request.bind("pick",i)).name="FriendlyPick%d"%i
		else:
			draw_face(card,state.candidates[i],"FriendlyFace%d"%i)
			if i!=state.slot:card.modulate=DIM

func reveal(fresh:bool):
	var slot:=int(state.slot)
	var chosen:Dictionary=state.candidates[slot]
	var quality:=int(chosen.quality)
	var card:=cards[slot]
	panel.move_child(card,-1)
	highlight(card,quality,fresh,"FriendlyWinner","FriendlyRare")
	message.text="恭喜获得  %s"%chosen.name
	if not fresh or not CHIMES.has(quality):return
	var silver:=quality==4
	message.text=("★ 足坛元老 ★" if silver else "★ 球星登场 ★")+"    "+chosen.name
	message.add_theme_color_override("font_color",Color("e6f3ff") if silver else Color("ffdc78"))
	if app.music.enabled:
		sound.stream=CHIMES[quality]
		sound.play()

func show_actions():
	button(panel,"确定",275 if state.round==1 else 411,410,164,46,request.bind("finish")).name="FriendlyFinish"
	if state.round==1:
		button(panel,"再抽一次（10点券）",455,410,256,46,request.bind("extra"),true).name="FriendlyExtra"
