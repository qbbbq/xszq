extends "res://tests/flow.gd"

var final_report:Dictionary

func check_board() -> bool:
	return check(reward_node("FriendlyScore")!=null and reward_node("FriendlyScore").text=="%d : %d"%final_report.score and reward_node("FriendlyClub0").text==final_report.clubs[0] and reward_node("FriendlyClub1").text==final_report.clubs[1],"比分牌与战报不符")

func reward_node(key:String):
	return ui.layer.find_child(key,true,false)

func wait_for(key:String) -> bool:
	var deadline:=Time.get_ticks_msec()+10000
	while not failed and Time.get_ticks_msec()<deadline:
		await process_frame
		if not ui.busy and reward_node(key)!=null:return true
	return check(false,"等待友谊赛控件超时："+key)

func press_reward(key:String):
	var button:=reward_node(key) as Button
	if not check(button!=null and button.is_visible_in_tree() and not button.disabled,"缺少可用按钮："+key):return
	var point:=button.get_global_rect().get_center()
	for down in [true,false]:
		var event:=InputEventMouseButton.new()
		event.position=point
		event.button_index=MOUSE_BUTTON_LEFT
		event.pressed=down
		root.push_input(event,true)
	await process_frame

func pick(n:int,slot:int,shot:="friendly-backs") -> bool:
	if not await wait_for("FriendlyPick4"):return false
	if not check_board():return false
	var reward=reward_node("FriendlyReward")
	var balance:=10 if n==1 else 0
	var before:Array=ui.team.cards.duplicate(true)
	if not check(reward.state.round==n and reward.state.state=="pending" and not reward.state.has("candidates") and ui.team.wallet.vouchers==balance and before.size()==15+n,"轮次、暗牌、背包或点券异常"):return false
	for i in 5:
		if not check(reward_node("FriendlyPick%d"%i)!=null and not reward_node("FriendlyFace%d"%i),"未选时应有五张暗牌"):return false
	if n==1 and not shot.is_empty():await capture(shot)
	await press_reward("FriendlyPick%d"%slot)
	if not await wait_for("FriendlyFinish"):return false
	if not check_board():return false
	var winner=reward_node("FriendlyWinner")
	if not check(winner!=null and winner.get_parent()==reward.cards[slot] and reward.state.slot==slot and reward.state.round==n,"翻牌选中位置错误"):return false
	for i in 5:
		if not check(reward_node("FriendlyFace%d"%i)!=null and (reward.cards[i].modulate==Color.WHITE)==(i==slot),"五张卡应亮一暗四"):return false
	var cards:Array=ui.team.cards
	if not check(cards.size()==before.size()+1 and cards.slice(0,before.size())==before and ui.team.wallet.vouchers==balance,"翻牌应只新增一张卡且不扣款"):return false
	var card:Dictionary=cards.back()
	if not check(card.version_id==reward.state.candidates[slot].version_id and card.level==1 and not card.locked and card.get("player_id")==null,"入包卡与选中结果不符"):return false
	print("第%d轮：卡片 %d -> %d，实例 %d，版本 %d"%[n,before.size(),cards.size(),card.id,card.version_id])
	return check((reward_node("FriendlyExtra")!=null)==(n==1),"只有首轮可以再抽")

func login_friendly():
	var port:=test_port(OS.get_environment("CLUB_TEST_PORT"))
	var password:=OS.get_environment("CLUB_TEST_PASSWORD")
	if not check("--live" in OS.get_cmdline_user_args() and port!=0 and not password.is_empty(),"必须使用隔离服务及临时账号"):return
	root.size=Vector2i(1280,720)
	ui=load("res://main.tscn").instantiate()
	ui.music_settings_path=""
	ui.net.address="http://127.0.0.1:%d/v1/"%port
	root.add_child(ui)
	await process_frame
	soundtrack=ui.music.player
	soundtrack.finished.connect(func():
		finished_tracks+=1
		last_music_time=0.0)
	fill("Username","whysss")
	fill("Password",password)
	await touch("进入俱乐部")
	if failed or not check_home():return
	if not check(ui.stamina.energy==20 and ui.team.wallet.vouchers==10 and not ui.friendly_unsettled,"临时账号初始状态错误"):return

func start_arena_friendly():
	await touch("中心球场")
	var deadline:=Time.get_ticks_msec()+10000
	var match_button:Button=reward_node("Contests").panel.get_node("Arena0/Action")
	while match_button.disabled and Time.get_ticks_msec()<deadline:await process_frame
	if not check(not match_button.disabled and reward_node("Contests").panel.get_node("Arena0/Detail").text=="今日已参加 0 / 500 场","临时账号场次未就绪"):return
	await touch("匹配对手",ui.layer)

func _run():
	await login_friendly()
	if failed:return
	await capture("friendly-home")
	await start_arena_friendly()
	if failed:return
	var view=ui.page.get_node_or_null("Practice")
	if not check(view!=null and ui.friendly_unsettled,"友谊赛未播放"):return
	var report:Dictionary=view.report.duplicate(true)
	final_report=report
	if not check(view.speed==1,"友谊赛未从标准速度开始"):return
	await capture("friendly-normal-speed")
	await touch("跳过")
	if not await pick(1,2):return
	if not check(ui.stamina.energy==19,"开赛未扣一点体能"):return
	await capture("friendly-picked")
	if not check("10点券" in reward_node("FriendlyExtra").text,"再抽缺少价格"):return
	await press_reward("FriendlyExtra")
	if not await pick(2,3):return
	var cards:Array=ui.team.cards.duplicate(true)
	await press_reward("FriendlyFinish")
	if not await wait_for("Contests"):return
	if not check(not ui.friendly_unsettled and not ui.page.has_node("Practice") and ui.stamina.energy==19,"结束后未正常返回赛事"):return
	await touch("比赛记录",ui.layer)
	if not await wait_for("Replay0"):return
	await touch("回放",ui.layer)
	view=ui.page.get_node_or_null("Practice")
	if not check(view!=null and view.report==report,"历史回放战报不符"):return
	await touch("跳过")
	var remote:Dictionary=await ui.net.send("team")
	if not check(has_label(view,"全场结束") and not reward_node("FriendlyReward") and not ui.friendly_unsettled and remote.get("cards")==cards and remote.wallet.vouchers==0,"回放触发奖励或改变资产"):return
	print("PASS: 真实友谊赛两轮翻牌与回放")
	await finish_flow()
