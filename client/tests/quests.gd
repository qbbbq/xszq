extends SceneTree

const App=preload("res://main.gd")
const Quests=preload("res://quests.gd")
const Draw=preload("res://quests_draw.gd")
const LOGIN={"kind":"vouchers","amount":10}
const CARD={"id":105,"level":1,"quality":3}

class Offline extends "res://network.gd":
	var requests:Array=[]
	var replies:Array=[]
	func send(path:String,data:Dictionary={},key:="") -> Dictionary:
		requests.append([path,data.duplicate(true),key])
		await get_tree().process_frame
		if replies.is_empty():return {"status":500,"error":"未预期的请求："+path}
		return JSON.parse_string(JSON.stringify(replies.pop_front()))

var net:=Offline.new()
var ui:=preload("res://main.tscn").instantiate() as App
var failures:=0

func _initialize():
	run.call_deferred()

func check(value:bool,reason:String):
	if not value:
		failures+=1
		printerr("FAIL: ",reason)

func settle():
	for i in 6:await process_frame
	check(not ui.busy,"同步遮罩未解除")

func press(caption:String,scope:Node=null):
	if not scope:scope=ui.layer
	for button in scope.find_children("*","Button",true,false):
		if button.text==caption and not button.disabled:
			button.pressed.emit()
			return
	check(false,"未找到按钮："+caption)

func click_at(surface:Control,point:Vector2):
	var pos:=surface.get_global_transform_with_canvas()*point
	check(root.get_visible_rect().has_point(pos),"点击位置不在窗口内："+str(pos))
	var motion:=InputEventMouseMotion.new()
	motion.position=pos
	root.push_input(motion,true)
	for down in [true,false]:
		var event:=InputEventMouseButton.new()
		event.position=pos
		event.button_index=MOUSE_BUTTON_LEFT
		event.pressed=down
		root.push_input(event,true)
	await settle()

func capture(key:String):
	var folder:=OS.get_environment("CLUB_SHOTS")
	if folder.is_empty() or DisplayServer.get_name()=="headless":return
	await RenderingServer.frame_post_draw
	check(root.get_texture().get_image().save_png(folder.path_join("club-"+key+".png"))==OK,key)

func run():
	ui.net.free()
	ui.net=net
	ui.music_settings_path=""
	root.add_child(ui)
	net.token="offline"
	var team:={"manager":"绿茵传奇冠军经理人","club":"海滨城市足球俱乐部","quest_ready":true,"wallet":{"coins":1200,"vouchers":30},"versions":[{"id":105,"name":"前锋"}]}
	ui.team=team.duplicate(true)
	ui.stamina.apply_state({"energy":20,"drinks":0,"remaining_seconds":0})
	ui.show_tab(0,0,true)
	await settle()
	var home:=ui.page.get_child(0) as App.Home
	var profile:=home.board.get_node_or_null("HomeProfile") as Button
	var wallet:=home.board.get_node("HomeWalletCoins") as Button
	check(profile and profile.get_rect().end.y<=75 and profile.get_rect().end.x<=wallet.position.x and profile.tooltip_text.contains(team.manager) and profile.tooltip_text.contains(team.club),"顶部信息热区与全文")
	for key in ["HomeAvatar","HomeManager","HomeClub","HomeWalletVouchers","HomeDrink"]:
		var node:=home.board.get_node_or_null(key) as Control
		check(node and node.get_rect().get_center().y==wallet.get_rect().get_center().y,key+" 垂直居中")
	await capture("home-aligned")
	var rail:=home.rails[0]
	var dot:=ui.page.find_child("HomeQuestDot",true,false) as Panel
	var entry:=rail.get_node_or_null("HomeQuests") as Button
	check(entry and entry.get_rect()==Rect2(14,130,98,95) and entry.tooltip_text=="任务中心","左上问号替代帮助")
	check(entry and dot.get_parent()==entry and dot.is_visible_in_tree() and Rect2(Vector2.ZERO,entry.size).encloses(dot.get_rect()),"红点位于左上问号内")
	for y in [290,378,466]:
		await click_at(rail,Vector2(65,y))
		check(not ui.layer.has_node("Quests") and net.requests.is_empty(),"左侧旧入口应无响应 y="+str(y))
	await click_at(home.board,Vector2(610,666))
	check(not ui.layer.has_node("Quests") and net.requests.is_empty(),"底栏旧任务入口应无响应")
	var row:={"id":"login","name":"每日签到","metric":"login","category":"daily","claimed":false,"locked":false,"period":"20261223","progress":1,"target":1,"rewards":[LOGIN]}
	var chest:=row.merged({"id":"chest","name":"50 活跃","category":"daily_chest","metric":"activity","progress":10,"target":50,"rewards":[{"kind":"vouchers","amount":20}]},true)
	var weekly:=row.merged({"id":"week","category":"weekly","name":"每周登录","rewards":[{"kind":"vouchers","amount":30}]},true)
	var claimed:=row.merged({"id":"past","name":"保存阵容","claimed":true},true)
	var draw:={"enabled":true,"count":5,"weights":[55,35,10,0,0,0,0,0],"quality":3,"guarantees":1,"mode":"independent"}
	var state:={"now":1000,"daily_reset":61000,"weekly_reset":86401000,"daily_activity":10,"weekly_activity":20,"beginner":true,"tasks":[claimed,chest,row],"draw":draw,"cards":[],"remaining":0}
	check(Quests.duration(86400001)=="1天 00:00:01" and Quests.duration(-1)=="00:00:00","倒计时取整")
	check(Draw.guarantee(draw).contains("橙卡") and Draw.guarantee({"mode":"fixed","positions":[1,3],"quality":2}).contains("1、3"),"动态保底")
	net.replies=[state,team]
	await click_at(rail,Vector2(63,177))
	var view:=ui.layer.get_node_or_null("Quests") as Quests
	if not view or not view.scroll:
		printerr("任务中心未打开")
		quit(1)
		return
	check(view.category=="daily" and net.requests.size()==2 and net.requests[0][0]=="quests" and net.requests[1][0]=="team","问号默认打开日常且只加载一次")
	var list:=view.scroll.get_child(0)
	check(list.get_child(0).name=="Task_login" and list.get_child(1).name=="Task_chest" and list.get_child(2).name=="Task_past","可领优先、宝箱、已领置后")
	check(view.clocks[0][0].text.contains("00:01:00"),"按服务器时间显示重置")
	net.replies=[{"status":0,"error":"超时"},state,team]
	press("领取")
	press("一键领取")
	await settle()
	var request:Array=net.requests[2]
	check(net.requests.size()==5 and net.requests[-2][0]=="quests" and net.requests[-1][0]=="team" and request[0]=="quests/claim" and request[1]=={"id":"login","period":"20261223"} and not request[2].is_empty(),"防连点及超时先核对")
	net.replies=[{"rewards":[LOGIN],"cards":null},{"status":503,"error":"刷新失败"}]
	press("重试原操作")
	await settle()
	check(net.requests.back()[0]=="quests" and net.requests[-2]==request,"重试复用幂等键和原请求")
	row.claimed=true
	team.wallet.vouchers=40
	team.quest_ready=false
	net.replies=[state,team]
	press("重新同步")
	await settle()
	check(net.requests[-2][0]=="quests" and not dot.visible and ui.page.find_child("HomeVouchers",true,false).text=="40","只重读且更新主页")
	check(view.get_child_count()==1 and view.find_child("Task_login",true,false).find_children("*","Button",true,false)[0].text=="已领取","单领原位更新无弹窗")
	var match_task:=row.merged({"id":"match","name":"完成比赛","metric":"match","claimed":false,"rewards":[{"kind":"vouchers","amount":15}]},true)
	state.tasks.append(match_task)
	net.replies=[state,team]
	press("刷新")
	await settle()
	var single:Button=view.find_child("Task_match",true,false).find_children("*","Button",true,false)[0]
	match_task.claimed=true
	team.wallet.vouchers=55
	state.daily_activity=50
	chest.progress=50
	net.replies=[{"rewards":match_task.rewards},state,team]
	await click_at(single,single.size/2)
	check(net.requests[-3][1].get("id")=="match" and view.get_child_count()==1 and view.find_child("QuestVouchers",true,false).text=="点券  55" and dot.visible,"直接单领更新余额并点亮宝箱")
	state.tasks.append(weekly)
	net.replies=[state,team]
	view.started-=61000
	await settle()
	check(dot.visible and net.replies.is_empty(),"到期自动刷新宝箱和红点")
	await capture("quest-direct")
	chest.claimed=true
	weekly.claimed=true
	team.wallet.vouchers=105
	state.remaining=2
	net.replies=[{"rewards":chest.rewards+weekly.rewards},state,team]
	var all:=view.find_child("QuestClaimAll",true,false) as Button
	await click_at(all,all.size/2)
	check(net.requests[-3][1]=={"id":"","period":""} and dot.visible,"全领与抽卡红点")
	check(view.get_child_count()==1 and view.find_child("QuestClaimAll",true,false).disabled and ui.page.find_child("HomeVouchers",true,false).text=="105" and ui.page.find_child("HomeCoins",true,false).text=="1200","全领无弹窗且只增加点券")
	for key in ["daily","weekly","draw"]:
		check(view.find_child("QuestTab_"+key,true,false).get_child_count()==(1 if key=="draw" else 0),key+" 全领后红点")
	press("免费抽卡")
	var odds:=view.find_child("DrawOdds",true,false) as Label
	check(odds and odds.text.contains("绿卡 55%") and odds.text.contains("紫卡 35%") and odds.text.contains("橙卡 10%"),"概率展示")
	var before:=net.requests.size()
	net.replies=[{"status":409,"error":"进度已变化"},state,team]
	press("免费抽 1 次")
	await settle()
	check(net.requests.size()==before+3 and net.requests[-2][0]=="quests" and net.requests[-1][0]=="team" and view.category=="draw","并发冲突刷新但不自动重抽")
	state.cards=[CARD]
	state.remaining=1
	net.replies=[{"cards":[CARD]},state,team]
	press("免费抽 1 次")
	await settle()
	check(net.requests[-3][0]=="quests/draw" and net.requests[-3][1]=={"count":1,"offset":0},"单抽协议")
	var face:=view.find_child("QuestCard1",true,false) as Panel
	check(face and face.get_theme_stylebox("panel").border_width_left==3,"橙卡高亮")
	await create_timer(1.1).timeout
	check(face and is_equal_approx(face.scale.x,1.0),"翻牌完成")
	state.remaining=3
	net.replies=[state,team]
	press("刷新")
	await settle()
	state.remaining=0
	state.cards=[CARD,CARD,CARD,CARD]
	net.replies=[{"cards":[CARD,CARD,CARD]},state,team]
	press("全部抽取 (3)")
	await settle()
	check(net.requests[-3][1]=={"count":3,"offset":1} and view.find_children("QuestCard*","Panel",true,false).size()==4 and not dot.visible,"全抽累计与重复卡")
	view.go("friendly")
	check(ui.layer.has_node("Contests"),"前往友谊赛")
	net.replies=[{"status":404,"error":"旧服"}]
	ui.open_quests()
	await settle()
	press("关闭")
	check(ui.layer.get_child_count()==0,"旧服可关闭")
	state.beginner=false
	state.cards=null
	state.tasks=null
	net.replies=[state,team]
	ui.open_quests()
	await settle()
	check(not ui.layer.find_child("QuestTab_draw",true,false),"老账号隐藏抽卡")
	state.tasks=[row.merged({"id":"recycle","name":"分解球员卡","metric":"dismantle","claimed":false,"progress":0},true)]
	team.cards=[]
	net.replies=[state,team]
	press("刷新")
	await settle()
	var go:Button=ui.layer.find_child("Task_recycle",true,false).find_children("*","Button",true,false)[0]
	await click_at(go,go.size/2)
	check(ui.tab==3 and ui.page.find_child("Dismantle",true,false)!=null,"分解任务应直达研究所分解页")
	ui.show_tab(0,0,true)
	net.replies=[state,team]
	ui.open_quests()
	await settle()
	net.replies=[state]
	press("刷新")
	ui.login_screen()
	await settle()
	check(ui.team.is_empty() and ui.layer.get_child_count()==0,"退出后丢弃旧回包")
	ui.queue_free()
	await create_timer(0.2).timeout
	print("quests offline failures: ",failures)
	quit(1 if failures else 0)
