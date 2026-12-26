extends "res://ui.gd"

const Draw = preload("res://quests_draw.gd")
const TABS={"daily":"日常任务","weekly":"周任务","achievement":"成就","limited":"限时活动","beginner":"新手引导","draw":"免费抽卡"}
const EDGE=Color("65666b")
var app
var session:String
var category:String
var state:Dictionary={}
var pending:=false
var started:int
var deadline:=0
var clocks:Array=[]
var last_second:=-1
var scroll:ScrollContainer

func render(host,initial:String):
	app=host
	session=app.net.token
	category=initial
	name="Quests"
	bold_font=app.bold_font
	place(app.layer,self,0,0,1280,720)
	sync()

func _exit_tree():
	if pending and app.is_inside_tree():app.wait_for_server(false)

func active() -> bool:
	return is_inside_tree() and session==app.net.token and app.tab==0 and not app.team.is_empty()

func finish():
	pending=false
	app.wait_for_server(false)

func close():
	if not pending and is_inside_tree():app.clear(app.layer)

func fail(reply:Dictionary,retry:Callable,uncertain:=false):
	finish()
	deadline=0
	clocks.clear()
	var status:=int(reply.get("status",0))
	var reason:=str(reply.get("error","任务数据不完整，请重新同步"))
	if status==401:app.session_expired(reason)
	elif status in [404,405]:
		app.team.quest_ready=false
		app.dialog("任务中心暂不可用","请更新并重启服务端。","关闭",close,"",Callable(),self)
	elif uncertain:
		app.dialog("操作结果未确认","重试将使用原请求，也可重新同步查看最新进度。","重试原操作",retry,"重新同步",sync,self)
	else:app.dialog("任务同步未完成",reason,"重新同步",retry,"关闭",close,self)

func submit(action:String,data:Dictionary,key:=""):
	if not active() or app.busy or pending:return
	if key.is_empty():key=Crypto.new().generate_random_bytes(16).hex_encode()
	pending=true
	app.wait_for_server(true)
	app.net.quest_request("quests/"+action,data,key,submitted.bind(action,data,key))

func submitted(reply:Dictionary,action:String,data:Dictionary,key:String):
	if not active():return finish()
	var status:=int(reply.get("status",0))
	if reply.has("error"):
		if status in [401,404,405]:return fail(reply,sync)
		if status in [0,408] or status>=500:return uncertain_result(action,data,key)
		finish()
		sync({"reason":str(reply.error)})
		return
	var field:="cards" if action=="draw" else "rewards"
	if not reply.get(field) is Array or (action=="draw" and reply.cards.size()!=data.count):
		return uncertain_result(action,data,key)
	finish()
	sync(reply)

func uncertain_result(action:String,data:Dictionary,key:String):
	var retry:=submit.bind(action,data,key)
	if action!="claim":return fail({},retry,true)
	# 全领只核对提交时可领的任务，避免把新解锁的下一阶段当成失败。
	var expected:={}
	for row in state.tasks:
		if rank_task(row)==0 and (data.id=="" or row.id==data.id):expected[row.id]=row.period
	finish()
	sync({"expected":expected,"retry":retry})

func sync(payout:Dictionary={}):
	if not active() or pending or app.busy:return
	pending=true
	app.wait_for_server(true)
	app.net.quest_request("quests",{},"",received_state.bind(payout))

func received_state(snapshot:Dictionary,payout:Dictionary):
	if not active():return finish()
	if snapshot.has("error") or not snapshot.has_all(["now","daily_reset","weekly_reset","tasks","draw","remaining","beginner","cards"]) or not snapshot.draw is Dictionary:
		return fail(snapshot,sync.bind(payout))
	for key in ["tasks","cards"]:
		if snapshot[key]==null:snapshot[key]=[]
		if not snapshot[key] is Array:return fail({},sync.bind(payout))
	for row in snapshot.tasks:
		if not row is Dictionary or not row.has_all(["id","category","name","metric","target","period","progress","claimed","locked"]):return fail({},sync.bind(payout))
	var received:=Time.get_ticks_msec()
	# 到期结算可能产生补发邮件，球队快照必须在任务之后读取。
	app.net.quest_request("team",{},"",received_team.bind(snapshot,payout,received))

func received_team(team:Dictionary,snapshot:Dictionary,payout:Dictionary,received:int):
	if not active():return finish()
	if team.has("error") or not team.has_all(["manager","club"]):return fail(team,sync.bind(payout))
	app.team=team
	app.sync_wallet_labels()
	var home=app.page.get_child(0)
	if home.has_method("set_unread") and team.has("unread_messages"):home.set_unread(int(team.unread_messages))
	state=snapshot
	started=received
	finish()
	var cards:Array=payout.cards if payout.get("cards") is Array else []
	show_category(category,cards)
	if payout.has("reason"):app.toast(payout.reason,false)
	if payout.has("expected"):
		for row in snapshot.tasks:
			if rank_task(row)==0 and payout.expected.get(row.id)==row.period:
				return fail({},payout.retry,true)

static func rank_task(row:Dictionary) -> int:
	if row.claimed:return 2
	return 0 if not row.locked and row.progress>=row.target else 1

static func ordered(a:Dictionary,b:Dictionary) -> bool:
	var diff:=rank_task(a)-rank_task(b)
	if diff!=0:return diff<0
	if a.get("sort",0)!=b.get("sort",0):return a.get("sort",0)<b.get("sort",0)
	return a.id<b.id

static func duration(ms:int) -> String:
	var seconds:=ceili(maxi(ms,0)/1000.0)
	var days:=floori(seconds/86400.0)
	return ("%d天 "%days if days else "")+"%02d:%02d:%02d"%[floori(seconds/3600.0)%24,floori(seconds/60.0)%60,seconds%60]

func track(at:int):
	if at>state.now and (deadline==0 or at<deadline):deadline=at

func _process(_delta:float):
	if pending or deadline==0 or app.busy:return
	var elapsed:=Time.get_ticks_msec()-started
	var now:=int(state.now)+elapsed
	if now>=deadline:
		deadline=0
		sync()
		return
	var second:=floori(elapsed/1000.0)
	if second==last_second:return
	last_second=second
	for clock in clocks:clock[0].text=clock[1]+duration(clock[2]-now)

func show_category(next:String,new_cards:Array=[]):
	if not active() or pending:return
	var offset:=scroll.scroll_vertical if category==next and is_instance_valid(scroll) else 0
	scroll=null
	category=next
	clear(self)
	clocks.clear()
	deadline=0
	last_second=-1
	track(int(state.daily_reset))
	track(int(state.weekly_reset))
	var ready:={}
	var rows:Array=[]
	for row in state.tasks:
		var group:=str(row.category).trim_suffix("_chest")
		if group=="beginner" and not state.beginner:continue
		track(int(row.get("expires",0)))
		if rank_task(row)==0:ready[group]=true
		if category==group:rows.append(row)
	var can_draw:bool=state.beginner and state.draw.get("enabled",false) and state.remaining>0
	app.team.quest_ready=not ready.is_empty() or can_draw
	var shade:=screen_layer(self,Color("05080dcc"))
	var p:=box(shade,90,36,1100,648,Color("303135"),Color("b7b9bf"),12)
	box(p,4,4,1092,60,Color("191a1d"),EDGE,9)
	text(p,"任务中心",28,8,180,50,26,GOLD,true)
	text(p,"今日活跃  %d       本周活跃  %d"%[state.get("daily_activity",0),state.get("weekly_activity",0)],226,8,324,50,19,LIGHT,true)
	var wallet:Dictionary=app.team.wallet if app.team.get("wallet") is Dictionary else {}
	text(p,"点券  %d"%wallet.get("vouchers",0),556,8,254,50,19,GOLD,true).name="QuestVouchers"
	button(p,"刷新",820,14,116,38,sync,false,true,17)
	button(p,"关闭",952,14,120,38,close,false,true,17)
	var i:=0
	for key in TABS:
		if key=="beginner" and not state.beginner:continue
		if key=="draw" and not state.beginner and state.cards.is_empty():continue
		var tab:=button(p,TABS[key],24,84+64*i,166,48,show_category.bind(key),category==key,true,19)
		tab.name="QuestTab_"+key
		if ready.has(key) or (key=="draw" and can_draw):box(tab,148,1,14,14,Color("ef3535"),Color("720d12"),7)
		i+=1
	button(p,"一键领取",24,575,166,48,submit.bind("claim",{"id":"","period":""}),true,not ready.is_empty(),19).name="QuestClaimAll"
	var body:=box(p,210,82,866,544,Color("191a1d"),EDGE,8)
	if category=="draw":
		Draw.new().render(self,body,new_cards,can_draw)
		return
	var hint:String={"achievement":"永久累计  ·  同系列成就按阶段领取","limited":"限时开放  ·  请在倒计时结束前领取","beginner":"按顺序完成并领取全部任务，解锁免费抽卡"}.get(category,"活跃达标即可领取宝箱，无需先领取任务奖励")
	text(body,hint,18,5,550,44,17,MUTED)
	if category in ["daily","weekly"]:
		clocks.append([center(body,"",560,5,290,44,17,GOLD),"重置倒计时  ",int(state[category+"_reset"])])
	scroll=ScrollContainer.new()
	place(body,scroll,12,56,842,474)
	scroll.mouse_filter=Control.MOUSE_FILTER_STOP
	var list:=VBoxContainer.new()
	scroll.add_child(list)
	rows.sort_custom(ordered)
	for row in rows:task_row(list,row)
	if rows.is_empty():center(body,"暂无开放任务",0,205,866,90,21,MUTED)
	elif offset>0:scroll.set_deferred("scroll_vertical",offset)
	_process(0)

func reward_text(reward:Dictionary) -> String:
	return R.reward_text(app.team,reward)

func task_row(list:Control,row:Dictionary):
	var rank:=rank_task(row)
	var tile:=box(list,0,0,816,110,Color("303136"),GOLD if rank==0 else EDGE,7)
	tile.custom_minimum_size=Vector2(816,110)
	tile.name="Task_"+str(row.id)
	var prefix:="宝箱  " if row.metric=="activity" else ""
	if row.get("chain","")!="":prefix="第%d阶段  "%row.get("stage",1)
	var title:=text(tile,prefix+row.name,16,6,390,30,19,GOLD if rank==0 else LIGHT,true)
	title.mouse_filter=Control.MOUSE_FILTER_PASS
	var desc:=text(tile,str(row.get("description","")),16,38,490,28,16,MUTED)
	desc.mouse_filter=Control.MOUSE_FILTER_PASS
	var rewards:=PackedStringArray()
	if row.get("activity",0)>0:rewards.append("活跃 +%d"%row.activity)
	if row.get("rewards") is Array:
		for item in row.rewards:rewards.append(reward_text(item))
	var detail:=text(tile,"    ".join(rewards),16,70,644,30,16,GOLD)
	detail.mouse_filter=Control.MOUSE_FILTER_PASS
	detail.tooltip_text="\n".join(rewards)
	if row.category=="limited" and row.get("expires",0)>0:
		clocks.append([center(tile,"",405,6,254,30,16,GOLD),"剩余 ",int(row.expires)])
	center(tile,"%d / %d"%[row.progress,row.target],518,34,140,28,16,LIGHT,true)
	box(tile,524,63,128,5,Color("131417"))
	box(tile,524,63,128*clampf(float(row.progress)/maxi(1,row.target),0,1),5,GOLD)
	var caption:="前往"
	var action:=go.bind(row.metric)
	if rank==0:
		caption="领取"
		action=submit.bind("claim",{"id":row.id,"period":row.period})
	elif row.claimed:caption="已领取"
	elif row.locked:caption="未解锁"
	elif row.metric=="login":caption="等待登录"
	elif row.metric=="activity":caption="活跃不足"
	button(tile,caption,675,33,126,44,action,rank==0,caption in ["领取","前往"],18)
	if row.claimed:tile.modulate=Color("acacac")

func go(metric:String):
	if not active() or app.busy:return
	close()
	match metric:
		"lineup":app.show_tab(1)
		"enhance":app.show_tab(3)
		"recruit":app.show_tab(2)
		"dismantle":app.switch_lab(app.Lab.Mode.DISMANTLE)
		"train":
			app.show_tab(2)
			app.page.find_child("Bag",true,false).change_kind("item")
		"trade":app.page.get_child(0).open_exchange()
		"friendly","match","goal","win":app.open_contests(metric=="friendly")
