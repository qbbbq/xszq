extends SceneTree

class MockNet extends "res://network.gd":
	signal release_reward
	signal release_replay
	signal release_stamina
	var hold_stamina:=false
	var slow_replay:=false
	var expire_stamina:=false
	var calls:=[]
	var rewards:=[]
	var cards:=[]
	var players:=[]
	var team_error:=false
	var daily:={"played":0,"limit":500,"reset_in":600,"pending":false}
	var replay:Dictionary={"clubs":["长队名".repeat(24),"客队"],"score":[12,3]}
	func send(path:String,data:Dictionary={},_key:="") -> Dictionary:
		calls.append([path,data])
		if path=="contests/friendly-daily":return daily.duplicate()
		if path=="stamina" and hold_stamina:await release_stamina
		if expire_stamina and path=="friendly/reward":
			await release_reward
			return rewards.pop_front()
		await get_tree().process_frame
		if expire_stamina and path=="stamina":return {"status":401,"error":"登录过期"}
		if team_error and path=="team":return {"status":0,"error":"读取超时"}
		match path:
			"contests/replay":
				if slow_replay:await release_replay
				return replay
			"contests/preview":return {"id":42,"clubs":["甲","乙"],"ratings":[1,2],"shapes":["A","B"],"rules":{"left":{"slots":[]},"right":{"slots":[]}}}
			"contests/managers":return {"items":[],"total":0}
			"login":return {"token":"offline"}
			"team":return {"club":"测试队","manager":"经理","players":players.duplicate(true),"cards":cards.duplicate(),"wallet":{"coins":3,"films":2,"vouchers":10}}
			"stamina":return {"energy":19,"remaining_seconds":800,"drinks":2}
		if (path.begins_with("friendly/reward") or path=="contests/start") and rewards.size():return rewards.pop_front()
		return {"error":"unexpected "+path,"status":500}

class Offline extends "res://main.gd":
	func _ready():
		net.free()
		net=MockNet.new()
		music_settings_path=""
		super()

var ui
var failed:=false

func _initialize():run.call_deferred()

func check(ok:bool,msg:String):
	if not ok:
		failed=true
		printerr("FAIL: ",msg)

func node(key:String):return ui.layer.find_child(key,true,false)

func board(report:Dictionary,result:String):
	var reward=node("FriendlyReward")
	var banner=node("FriendlyBoard")
	check(banner!=null and banner.get_global_rect().end.y<=reward.panel.global_position.y,"比分牌应位于抽卡上方")
	check(node("FriendlyScore")!=null and node("FriendlyScore").text=="%d : %d"%report.score and node("FriendlyResult").text==result,"终场比分与胜平负")
	for i in 2:
		var label=node("FriendlyClub%d"%i)
		check(label!=null and label.text==report.clubs[i] and label.clip_text and label.size.x<=360,"队名与场次一致且限宽")

func state(n:int,slot:=-1) -> Dictionary:
	var result:={"state":"pending","contest_id":42,"round":n,"vouchers":10 if n==1 else 0}
	if slot>=0:
		result.merge({"slot":slot,"state":"picked","candidates":[]},true)
		for q in [1,7,2,3,4]:
			result.candidates.append({"version_id":q,"quality":q,"name":"球员%d"%q,"portrait_file":"114.png","portrait_default":false})
	return JSON.parse_string(JSON.stringify(result))

func settle():
	for i in 10:await process_frame

func click(key:String):
	var point:Vector2=node(key).get_global_rect().get_center()
	for down in [true,false]:
		var event:=InputEventMouseButton.new()
		event.button_index=MOUSE_BUTTON_LEFT
		event.position=point
		event.pressed=down
		root.push_input(event,true)
		await process_frame

func run():
	create_timer(12).timeout.connect(func():printerr("friendly test timeout");quit(1))
	ui=Offline.new()
	ui.music_settings_path=""
	root.add_child(ui)
	var net=ui.net
	net.rewards=[state(1)]
	await ui.sign_in({"username":"offline","password":"offline"})
	check(ui.Wallet.SOURCE_LABELS.get("friendly_extra")=="友谊赛额外抽取","流水来源")
	check(node("FriendlyPick4")!=null,"登录恢复待选")
	if failed:
		quit(1)
		return
	var editor=ui.tactics
	await settle()
	board(net.replay,"我方胜")
	var bgm=ui.music.player.stream
	net.cards=[{"id":91}]
	net.rewards=[state(1,3)]
	var before:int=net.calls.size()
	node("FriendlyPick3").pressed.emit()
	node("FriendlyPick1").pressed.emit()
	check(net.calls.slice(before)==[["friendly/reward/pick",{"contest_id":42,"round":1,"slot":3}]],"锁定五格，提交一次")
	await create_timer(0.85).timeout
	check(node("FriendlyWinner")!=null and node("FriendlyExtra")!=null and node("FriendlyFace4")!=null,"翻牌、对勾和首轮按钮")
	check(ui.team.cards==net.cards and ui.tactics==editor,"同步背包保留阵容")
	board(net.replay,"我方胜")
	check(node("FriendlySound").playing and is_equal_approx(snappedf(node("FriendlySound").stream.get_length(),0.01),1.32) and ui.music.player.stream==bgm,"橙卡独立音效")
	ui.music.toggle.pressed.emit()
	await settle()
	check(not node("FriendlySound").playing,"播放中静音")
	ui.music.toggle.pressed.emit()
	before=net.calls.size()
	check("10点券" in node("FriendlyExtra").text,"再抽必须明示价格")
	net.rewards=[{"status":409,"error":"点券不足"},state(1,3)]
	node("FriendlyExtra").pressed.emit()
	node("FriendlyExtra").pressed.emit()
	check(net.calls.slice(before)==[["friendly/reward/extra",{"contest_id":42,"round":1}]],"再抽直接提交，连点只发送一次")
	if failed:
		quit(1)
		return
	await settle()
	check(node("FriendlyFinish")!=null and not node("FriendlySound").playing,"不足仍可结束，恢复不重播")
	net.rewards=[{"status":0,"error":"超时"},state(2)]
	before=net.calls.size()
	await click("FriendlyExtra")
	await settle()
	check(net.calls[before]==["friendly/reward/extra",{"contest_id":42,"round":1}] and net.calls[before+1]==["friendly/reward",{}],"超时先查状态")
	check(node("FriendlyPick0")!=null and not node("FriendlyExtra") and ui.team.wallet.vouchers==0,"付费恢复")
	board(net.replay,"我方胜")
	check(net.calls.count(["contests/replay",{"id":42}])==1,"两轮只读一次本场战报")
	ui.music.toggle.pressed.emit()
	net.cards.append({"id":92})
	net.rewards=[state(2,4)]
	node("FriendlyPick4").pressed.emit()
	await create_timer(0.85).timeout
	check(not node("FriendlySound").playing and node("FriendlyRare")!=null and not node("FriendlyExtra"),"静音元老特效，无第三轮")
	net.rewards=[{"state":"idle","vouchers":0}]
	node("FriendlyFinish").pressed.emit()
	await settle()
	check(node("Contests")!=null and ui.team.cards==net.cards and ui.team.wallet.vouchers==0,"确定返回赛事")
	ui.music.toggle.pressed.emit()
	await check_contests(net)
	ui.team=await net.send("team")
	net.token="offline"
	ui.show_tab(0)
	ui.open_contests()
	await settle()
	net.team_error=true
	await node("Contests").sync_growth(func():check(false,"同步失败不展示旧快照"))
	for b in ui.overlay.find_children("*","Button",true,false):
		if b.text=="退出登录":b.pressed.emit()
	check(not ui.busy and ui.overlay.get_child_count()==0 and net.token=="","赛后同步失败可安全退出")
	ui.queue_free()
	await create_timer(0.16).timeout
	if not failed:print("friendly rewards PASS")
	quit(int(failed))

func check_arena(net):
	net.daily.played=499
	ui.open_contests(true)
	await process_frame
	var arena=node("Contests")
	check(arena.panel.has_node("Arena0/Detail"),"缺少赛事卡")
	if failed:return
	check(arena.panel.get_node("Arena0/Detail").text=="今日已参加 499 / 500 场","当日场次")
	var sent:int=net.calls.size()
	for i in range(3,8):
		var b:Button=arena.panel.get_node("Arena%d/Action"%i)
		b.name="Locked%d"%i
		await click(str(b.name))
	check(net.calls.size()==sent and node("Contests")==arena,"未开放按钮不能发请求或跳转")
	net.daily.played=500
	ui.open_contests(true)
	var capped:Button=node("Contests").panel.get_node("Arena0/Action")
	check(capped.disabled and capped.text=="今日已达上限","中心球场达限")
	sent=net.calls.size()
	await node("Contests").preview("friendly",0)
	check(net.calls.size()==sent,"到限不预览")
	ui.open_contests()
	check(node("FriendlyTab").disabled and node("FriendlyMatch").disabled,"底栏两个入口同时受限")
	net.daily.pending=true
	node("Contests").refresh_daily()
	net.rewards=[state(1)]
	await click("FriendlyRecover")
	await settle()
	check(node("FriendlyPick0")!=null,"到限仍能恢复")
	net.daily.pending=false
	net.daily.played=0
	ui.open_contests()
	check(not node("FriendlyMatch").disabled and not node("FriendlyTab").disabled,"次日重新开放")
	net.daily.played=500
	net.rewards=[{"state":"idle","vouchers":10},{"status":409,"error":"今日友谊赛已达上限，请明天再试"},{"state":"idle","vouchers":10}]
	await node("Contests").preview("friendly",0)
	check(node("FriendlyMatch").disabled and not ui.busy,"并发达限应锁定")
	sent=net.calls.size()
	await node("Contests").preview("friendly",0)
	check(sent==net.calls.size(),"禁止重复匹配")
	node("Contests").apply_daily({"error":"超时","status":0})
	check(node("FriendlyMatch").disabled,"失败不能按零场开放")
	net.daily.played=0
	node("Contests").next_read=1
	await settle()
	check(not node("FriendlyMatch").disabled and net.calls.back()[0]=="contests/friendly-daily","跨日只重查场次")

func check_contests(net):
	var fixture:=preload("res://tests/preview.gd").new()
	var report:=fixture.fixture()
	fixture.free()
	for kind in ["friendly","challenge"]:
		var before:int=net.calls.size()
		net.players=[{"id":81,"growth_level":2,"experience":1000}]
		net.replay=report
		net.rewards=[report]
		await node("Contests").play(42,kind,kind=="friendly")
		ui.page.get_node("Practice").advance(10000)
		await settle()
		var paths:Array=net.calls.slice(before).map(func(call):return call[0])
		check(paths==(["contests/replay"] if kind=="friendly" else ["contests/start","team"]) and not node("FriendlyReward"),"回放和挑战不查奖励，仅正式赛同步球队："+kind)
		if kind=="challenge":check(ui.team.players==net.players,"挑战赛同步成长")
		ui.show_tab(0)
		ui.open_contests()
		await settle()
	await check_arena(net)
	if failed:return
	net.rewards=[{"status":409,"error":"体能不足"}]
	await node("Contests").play(42,"friendly",false)
	check(is_instance_valid(ui.stamina.modal) and net.calls.back()[0]=="stamina","不足提示饮料")
	ui.stamina.close()
	net.rewards=[{"status":409,"error":"待领取"},state(2,4)]
	net.hold_stamina=true
	node("Contests").play(42,"friendly",false)
	await settle()
	check(ui.busy and net.calls.back()[0]=="stamina","恢复体能期间必须保持防连点")
	var recovering:int=net.calls.size()
	node("Contests").preview("friendly",0)
	check(net.calls.size()==recovering,"恢复期间重复匹配")
	net.hold_stamina=false
	net.release_stamina.emit()
	await settle()
	check(node("FriendlyWinner")!=null and not node("FriendlyRare") and not node("FriendlyExtra"),"冲突恢复已选，无重播")
	ui.open_contests()
	net.replay={"clubs":["仅一队"],"score":[1]}
	net.rewards=[state(2)]
	node("Contests").confirmed_idle_until=0
	await node("Contests").preview("friendly",0)
	await settle()
	check(node("FriendlyPick3")!=null and net.calls.back()==["contests/replay",{"id":42}],"预览前恢复")
	check(node("FriendlyUnavailable")!=null and not node("FriendlyScore"),"少数据不显示旧比分且可领奖")
	ui.open_contests()
	# 模拟上次待翻牌已结清，场次接口给出了最新的空闲状态。
	ui.friendly_unsettled=false
	net.players[0].experience=1100
	var merged:Dictionary=report.duplicate(true)
	merged.team_snapshot={"manager":"经理","club":"测试队","players":net.players.duplicate(true),"versions":[],"cards":[],"wallet":{"vouchers":10,"coins":3,"films":2}}
	net.rewards=[merged,state(1),state(1,4)]
	var start:int=net.calls.size()
	var contests=node("Contests")
	contests.preview("friendly",0)
	contests.preview("friendly",0)
	await settle()
	check(net.calls.slice(start).map(func(c):return c[0])==["contests/preview","contests/start","stamina"] and net.calls[start+1][1]=={"id":42} and not node("StartMatch"),"连点只匹配并直达开赛一次")
	if not ui.page.has_node("Practice"):return
	check(ui.team.players==net.players,"友谊赛结算同步成长")
	check(net.calls.back()[0]=="stamina" and not node("FriendlyReward"),"新友谊赛开赛先刷新体能")
	ui.page.get_node("Practice").finish()
	await settle()
	board(report,"我方平")
	check(net.calls.back()[0]=="friendly/reward","跳过复用战报")
	node("FriendlyPick4").pressed.emit()
	await create_timer(0.85).timeout
	check(node("FriendlyRare").silver and node("FriendlySound").playing and is_equal_approx(node("FriendlySound").stream.get_length(),2.14),"跳过后翻元老卡")
	net.rewards=[{"state":"idle","vouchers":10}]
	node("FriendlyFinish").pressed.emit()
	await settle()
	check(node("Contests")!=null and not ui.page.has_node("Practice"),"首轮结束返回赛事")
	ui.team.wallet.vouchers=10.0
	var snapshot:Dictionary=ui.team.duplicate(true)
	net.rewards=[{"state":"idle","vouchers":10.0}]
	await ui.recover_friendly()
	check(ui.team==snapshot,"无待领奖励时保持网络快照数值类型")
	net.rewards=[{"status":404,"error":"旧服务端"}]
	await node("Contests").preview("friendly",0)
	check(not node("FriendlyReward") and ui.team.wallet.vouchers==10 and not ui.busy,"旧服务端无收费入口")
	net.rewards=[report,state(1),{"status":0,"error":"超时"},state(1,3)]
	net.replay={"clubs":["恢复队","对方"],"score":[0,4]}
	ui.auto_skip_matches=true
	await node("Contests").play(43,"friendly",false)
	check(ui.page.get_node("Practice").summary.get_child_count()>0,"自动跳过友谊赛后直接结算")
	ui.auto_skip_matches=false
	await settle()
	board(net.replay,"我方负")
	ui.open_contests()
	net.rewards.push_front(state(1))
	net.rewards.push_front(report)
	await node("Contests").play(42,"friendly",false)
	ui.show_tab(0)
	await settle()
	net.slow_replay=true
	start=net.calls.size()
	await ui.refresh()
	check(node("FriendlyPick3")!=null,"中途回主城后同步恢复")
	if not node("FriendlyPick3"):return
	await click("FriendlyPick3")
	await settle()
	check(node("FriendlyWinner")!=null and not node("FriendlyRare") and not node("FriendlySound").playing,"提交丢响应恢复结果，不重播")
	check(net.calls.slice(start).count(["contests/replay",{"id":42}])==1,"延迟战报不阻塞翻牌且不重复查询")
	net.slow_replay=false
	net.release_replay.emit()
	board(net.replay,"我方负")
	await check_stamina_expiry(net,report)

func check_stamina_expiry(net,report:Dictionary):
	ui.open_contests()
	net.expire_stamina=true
	var editor=ui.tactics
	editor.current={"slots":[7,8]}
	await ui.refresh_stamina()
	check(ui.tactics==editor and editor.current=={"slots":[7,8]} and node("Contests")!=null,"体能401保留未保存阵容和当前页面")
	editor.current=editor.confirmed.duplicate(true)
	net.rewards=[report,state(1)]
	await node("Contests").play(42,"friendly",false)
	ui.page.get_node("Practice").finish()
	check(ui.busy and ui.overlay.get_child_count()>0 and node("FriendlyReward")!=null,"快速跳过时奖励查询仍在等待")
	await process_frame
	check(net.token=="" and ui.team.is_empty() and not node("FriendlyReward"),"体能401先于奖励响应重置登录")
	check(not ui.busy and ui.overlay.get_child_count()==0 and ui.login_form.fields.Username.editable,"登录页立即解除遮罩并允许输入")
	ui.wait_for_server(true)
	var cover=ui.overlay.get_child(0)
	net.release_reward.emit()
	await process_frame
	check(ui.busy and ui.overlay.get_child(0)==cover and ui.team.is_empty() and not node("FriendlyReward"),"迟到的奖励响应不能解除新请求遮罩或恢复旧奖励")
	ui.wait_for_server(false)
