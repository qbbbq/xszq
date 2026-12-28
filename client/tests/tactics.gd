extends "res://tests/stadium.gd"

func expected_score(state:Dictionary) -> int:
	var f:Dictionary=app.R.find(state.formations,"id",state.formation_id)
	var total:=0
	for spot in f.slots:
		var player:Dictionary=app.R.find(state.players,"id",state.slots[int(spot.slot_id)-1])
		if player.is_empty():return -1
		total+=app.Tactics.effective(player.rating,app.Tactics.fit(player.positions,spot))
	return total

func check_pitch(formations:Array) -> bool:
	var view=preload("res://lineup.gd").new()
	view.app=app
	var found:=false
	var sizes:={}
	for f in formations:
		var rects:Dictionary=view.layout(f)
		if not require(rects.size()==7,"首发数量错误："+f.name):return false
		var first:Rect2=rects[0]
		sizes[f.name]=first.size.x
		for i in 7:
			var r:Rect2=rects[i]
			if not require(r.position.x>=185 and r.end.x<=533,"卡片超出球场区域："+f.name):return false
			if not require(r.size==Vector2(75,67),"%s 首发尺寸错误：%s"%[f.name,r.size]):return false
			if not require(r.position.y>=61 and r.end.y<=376,"卡片或选中框压住球门线："+f.name):return false
			for j in i:
				if not require(not r.grow(2).intersects(rects[j].grow(2)),"选中框重叠："+f.name):return false
		if f.name=="4-1-1A":
			found=true
			if not require(first.size.x>=65,"四后卫阵型卡片过小"):return false
	view.free()
	print("各阵型首发卡宽：",sizes)
	if not require(sizes.values().all(func(w):return w==75),"切阵不应缩小标准首发卡"):return false
	return require(found,"缺少四后卫测试阵型")

func check_live_cards() -> bool:
	for f in app.tactics.state.formations:
		if not require(node("FormationName").text==f.name,"切阵结果错位："+f.name):return false
		var view=app.page.get_child(0)
		for i in 7:
			var btn:=node("Starter%d"%i)
			if not require(btn!=null,"缺少首发："+f.name):return false
			var tile:Control=view.targets[btn].tile
			if not require(tile.scale==Vector2.ONE and btn.size==Vector2(75,67) and tile.position==btn.position,"卡面与热区尺寸不符："+f.name):return false
			await move(btn.get_global_rect().get_center())
			if not require(root.gui_get_hovered_control()==btn,"首发热区被遮挡："+f.name):return false
		await move(Vector2(1,1))
		if f.name in ["1-2-3A","2-3-1C","4-1-1A","3-2-1B"]:await capture(f.name)
		await press("FormationNext")
	if app.tactics.dirty():await press("ResetLineup")
	return true

func _run():
	if "--live" not in OS.get_cmdline_user_args():
		await super._run()
		return
	var port:=OS.get_environment("CLUB_TEST_PORT").to_int()
	if not require(port>0 and port<65536 and port not in [8080,18080],"只能连接临时服务"):return
	app=load("res://main.tscn").instantiate()
	app.music_settings_path=""
	root.add_child(app)
	await process_frame
	app.net.address="http://127.0.0.1:%d/v1/"%port
	var login:={"username":"lineuptest","password":Crypto.new().generate_random_bytes(12).hex_encode(),"lineup_a":true}
	await app.sign_in(login.merged({"manager":"战术教练","club":"测试队"}))
	if not require(app.team.get("players",[]).size()==11,"注册失败"):return
	if not require(app.has_method("open_tactics"),"缺少布阵入口"):return
	await capture("default")
	await press("FormationSettings")
	if not check_pitch(app.tactics.state.formations):return
	var starting:Array=app.tactics.current.slots.duplicate()
	starting.sort()
	await capture("formations")
	await press("CloseFormations")
	if not await check_live_cards():return
	await press("FormationNext")
	var remote:Dictionary=await app.net.send("lineup")
	if not require(remote.revision==0 and app.tactics.dirty() and remote.formation_id!=app.tactics.current.formation_id,"切阵不能自动保存"):return
	await press("SaveLineup")
	var state:Dictionary=await app.net.send("lineup")
	if not require(state.get("revision")==1 and state.formation_id==state.formations[1].id and not state.slots.has(0.0),"WM 应允许同线布阵"):return
	var retained:Array=app.Tactics.ids(state.slots)
	retained.sort()
	if not require(retained==starting and state.score==expected_score(state),"切阵应保留七人并按生效分计分"):return
	await capture("switched")
	await press("FormationPrev")
	await press("SaveLineup")
	await drag("Starter6","Starter0")
	await capture("invalid")
	await drag("Starter6","Starter3","drag")
	if not require(node("Fit3")!=null,"前锋跨线应显示降分标记"):return
	remote=await app.net.send("lineup")
	if not require(remote.revision==2 and remote.score>app.tactics.score() and "未保存" in node("LineupHint").text,"跨线即时降分，不写入"):return
	await capture("unsaved")
	await press("LineupBack")
	await capture("confirm")
	await press("取消")
	await press("FormationSettings")
	await press("UndoLineup")
	if not require(node("SaveLineup").disabled and app.Tactics.ids(remote.slots)==app.tactics.current.slots,"撤销应恢复保存前的站位"):return
	await drag("Starter6","Starter3")
	await press("SaveLineup")
	state=await app.net.send("lineup")
	if not require(node("Fit3")!=null and state.revision==3 and state.score==expected_score(state),"前锋跨线应降分"):return
	await move(node("Starter3").get_global_rect().get_center()+Vector2.ONE)
	await create_timer(0.4).timeout
	await capture("fit")
	await drag("Starter6","Starter3")
	await press("SaveLineup")
	await drag("Bench7","Bench8")
	await press("SaveLineup")
	await capture("bench")
	var old:=int(node("Starter6").get_meta("instance_id"))
	var sub:=int(node("Bench7").get_meta("instance_id"))
	await drag("Bench7","Starter6")
	remote=await app.net.send("lineup")
	if not require(remote.revision==5 and remote.bench[0]==sub and remote.slots[6]==old,"拖动换人不能自动写入"):return
	await press("SaveLineup")
	state=await app.net.send("lineup")
	if not require(state.revision==6 and state.bench[0]==old and state.slots[6]==sub and state.score==expected_score(state) and state.score==app.team.lineup.score and state.slots==app.team.lineup.slots,"重读阵容不一致"):return
	app.login_screen()
	await app.sign_in(login)
	if not require(app.team.lineup.slots==state.slots and app.team.lineup.bench==state.bench and node("Bench7").get_meta("instance_id")==old,"重登后阵容或替补顺序不一致"):return
	await press("FormationSettings")
	await press("FormationChoice3")
	await press("SaveLineup")
	await press("Recommend")
	remote=await app.net.send("lineup")
	if not require(remote.revision==7,"推荐不能自动写入"):return
	var expected_revision:=8 if app.tactics.dirty() else 7
	if app.tactics.dirty():await press("SaveLineup")
	state=await app.net.send("lineup")
	if not require(state.formation_id==state.formations[3].id and state.revision==expected_revision and state.revision==app.tactics.state.revision and state.score==expected_score(state) and not state.slots.has(0.0),"双前锋阵容推荐失败"):return
	if not require(app.page.find_children("Starter*","Button",true,false).size()==7,"双前锋阵容首发显示不全"):return
	var report:Dictionary=await app.net.send("practice")
	if not require(report.has("players") and report.players[5].position=="FW" and report.players[6].position=="FW","比赛未读取双前锋"):return
	if not require(load("res://practice.gd").playable(report),"双前锋战报无法回放"):return
	var four:Dictionary=app.R.find(state.formations,"name","4-1-1A")
	app.tactics.choose(0,state.formations.find(four))
	await press("SaveLineup")
	if not require(app.team.lineup.formation.name=="4-1-1A","四后卫阵容未保存"):return
	var board=app.page.get_child(0)
	for i in 7:
		var btn:=node("Starter%d"%i)
		var tile:Control=board.targets[btn].tile
		if not require(btn.size.is_equal_approx(node("Starter0").size) and tile.get_global_rect().is_equal_approx(btn.get_global_rect()),"保存后卡片与点击区不一致"):return
	await capture("four-back")
	var cards_before:Array=app.team.cards.duplicate(true)
	var order:Array=app.tactics.current.bench.duplicate()
	app.turn(4)
	await process_frame
	if not require(order.size()==4 and app.offset==0 and node("Bench7").get_meta("instance_id")==order[0],"背包卡不能增加替补页数"):return
	await drag("Bench7","Bench8")
	if not require(app.tactics.dirty() and "未保存" in node("LineupHint").text and "使用" not in node("LineupHint").text and app.team.cards==cards_before,"调整替补不应提示扣卡"):return
	await press("ResetLineup")
	if not require(not app.tactics.dirty() and app.tactics.current.bench==order,"撤销未恢复替补顺序"):return
	await drag("Bench7","Bench8")
	await press("SaveLineup")
	order=[order[1],order[0],order[2],order[3]]
	if not require(not app.tactics.dirty() and app.team.players.size()==11 and app.team.cards==cards_before and app.tactics.current.bench==order,"保存替补顺序不应扣卡或招募"):return
	var returned:Dictionary=app.R.find(app.team.players,"id",order[0])
	await press("Return7")
	if not require(app.layer.get_child_count()==0,"退回应直接提交，无二次确认"):return
	var restored:Dictionary=app.team.cards.back()
	if not require(app.tactics.current.bench==order.slice(1) and node("Bench10")==null and app.team.cards.size()==cards_before.size()+1 and restored.version_id==returned.version_id and restored.level==1,"退回只增加一张背包卡，不补回替补列表"):return
	await press("卡片背包")
	await press("选择卡片 #%d"%restored.id)
	await press("使用球员卡")
	await press("球队阵容")
	var joined:Dictionary=app.team.players.back()
	if not require(not joined.starter and joined.version_id==returned.version_id and app.tactics.current.bench==order.slice(1)+[int(joined.id)] and app.R.find(app.team.cards,"id",restored.id).is_empty(),"退回卡经背包确认后应追加到替补末尾"):return
	if not require(app.has_method("open_contests"),"缺少赛事入口"):return
	app.show_tab(0)
	app.open_contests()
	var contests=app.layer.find_child("Contests",true,false)
	if not require(contests.has_method("league"),"缺少联赛入口"):return
	await contests.league()
	var weekly:="常规周赛参考（北京时间，日期待定）\n报名：周一 00:00 至 周五 22:00\n首轮开赛：周六 09:00\n预计结束：周六 23:30\n结果公布：周日 00:00"
	var dated:="北京时间\n报名：2026-12-28 00:00 至 2027-01-01 21:45\n首轮开赛：2027-01-02 07:15\n预计结束：2027-01-02 08:23\n结果公布：2027-01-03 00:00"
	for message in ["联赛尚未开启","联赛报名","已报名","报名已暂停","报名已截止","比赛进行中","联赛结果已公布"]:
		var action:String={"联赛报名":"报名参赛","联赛结果已公布":"查看我的联赛成绩"}.get(message,"")
		if message!="联赛尚未开启":
			var reply:={"message":message,"schedule":dated}
			if message=="联赛报名":reply.season_id=1
			contests.show_league(reply)
		await process_frame
		var rows:Array=contests.body.get_children()
		if not require(rows.size()==(3 if action.is_empty() else 4) and rows[-1].text=="联赛荣誉室" and rows[0].text==message and rows[1].text==(weekly if message=="联赛尚未开启" else dated),"联赛状态或赛程错误："+message):return
		if not require(rows[1].get_visible_line_count()==5 and not rows[0].get_rect().intersects(rows[1].get_rect()),"赛程被遮挡"):return
		if not action.is_empty():
			if not require(rows[2] is Button and rows[2].text==action and not rows[2].disabled and rows[2].position.y>=rows[1].get_rect().end.y and rows[2].get_rect().end.y<=contests.body.size.y,"联赛操作被遮挡"):return
	if not require(contests.has_method("show_results"),"缺少联赛结果入口"):return
	contests.show_results(1,{"name":"第1赛季联赛","group":1,"season_id":1,"ranks":[{"place":1,"club":"主队","points":3,"wins":1,"draws":0,"losses":0,"goals":1,"against":0}],"games":[{"round":1,"home":"主队","away":"客队","score":[1,0]}]})
	if not require(contests.find_child("LeagueReplay1",true,false)!=null,"缺少联赛回放"):return
	await contests.preview("friendly",0)
	await process_frame
	if not require(app.page.find_child("Practice",true,false)!=null,"友谊赛未播放"):return
	var previous_count:int=app.team.cards.size()
	app.page.get_node("Practice").finish()
	var pick=await wait_node(app.layer,"FriendlyPick0")
	if not require(pick!=null,"友谊赛未出现翻牌奖励"):return
	pick.pressed.emit()
	var finish=await wait_node(app.layer,"FriendlyFinish")
	if not require(finish!=null and app.team.cards.size()==previous_count+1,"友谊赛未领取首轮卡片"):return
	finish.pressed.emit()
	contests=await wait_node(app.layer,"Contests")
	if not require(contests!=null and not app.friendly_unsettled,"领取后未返回赛事"):return
	await contests.history(1)
	if not require(contests.find_child("Replay*",true,false)!=null,"未找到历史比赛"):return
	var records:Dictionary=await app.net.send("contests/history",{"page":1})
	await contests.play(int(records.items[0].id),"friendly",true)
	await process_frame
	if not require(app.page.find_child("Practice",true,false)!=null,"历史回放失败"):return
	app.show_tab(0)
	app.open_contests()
	contests=app.layer.find_child("Contests",true,false)
	var reg:Dictionary=await app.net.send("register",{"username":"awaycoach","password":Crypto.new().generate_random_bytes(12).hex_encode(),"manager":"客队教练","club":"客队"})
	if not require(not reg.has("error"),"创建离线对手失败"):return
	for i in range(3,9):
		reg=await app.net.send("register",{"username":"awaycoach%d"%i,"password":Crypto.new().generate_random_bytes(12).hex_encode(),"manager":"教练%d"%i,"club":"球队%d"%i})
		if not require(not reg.has("error"),"创建分页对手失败："+str(reg.get("error",""))):return
	await contests.opponents(1)
	if not require(contests.find_child("Opponent*",true,false)!=null,"缺少挑战对手"):return
	app.show_tab(0)
	var avatar=await wait_node(app.page,"ManagerAvatar2")
	if not require(avatar!=null,"缺少经理人头像"):return
	avatar.pressed.emit()
	var visit=app.page.find_child("VisitManager",true,false)
	var challenge=app.page.find_child("ChallengeManager",true,false)
	if not require(visit!=null and challenge!=null and avatar.get_global_rect().encloses(visit.get_global_rect()) and avatar.get_global_rect().encloses(challenge.get_global_rect()) and visit.position.y<challenge.position.y,"头像内部按钮位置错误"):return
	var own_club=app.team.club
	visit.pressed.emit()
	var away=await wait_node(app.page,"VisitingTeam")
	if not require(away!=null and away.find_children("VisitPlayer*","Button",true,false).size()==7 and app.team.club==own_club,"只读球队错误"):return
	for btn in away.find_children("VisitPlayer*","Button",true,false):
		if not require(btn.size.is_equal_approx(away.find_child("VisitPlayer2",true,false).size),"查看球队时首发大小不一致"):return
	if not require(node("VisitManager2")!=null and not node("SaveLineup") and not node("FormationNext") and not node("Bench7"),"访客入口或权限错误"):return
	var before_visit:Dictionary=app.team.duplicate(true)
	var owner_pick:int=app.player_id
	await press("VisitPlayer2")
	if not require(node("Stat0")!=null and node("LineupFace")!=null and node("VisitPlayer2").get_meta("player_hover").has("profile"),"无法查看首发资料"):return
	await capture("visit")
	await move(node("VisitPlayer3").get_global_rect().get_center())
	await create_timer(0.42).timeout
	if not require(node("PlayerHoverCard").visible and node("PlayerHoverCard").get_meta("version_id")==node("VisitPlayer3").get_meta("player_hover").version.id,"访客悬浮卡未跟随对方球员"):return
	await press("属性明细")
	if not require(app.layer.get_child_count()>0,"访客缺少属性弹窗"):return
	await press("关闭")
	if not require(app.layer.get_child_count()==0,"属性弹窗未关闭"):return
	await drag("VisitPlayer2","VisitPlayer3")
	await away.change_visit(0,{"id":9999999})
	if not require(node("VisitClub")!=null and node("VisitClub").text=="客队" and node("VisitManager2").get_meta("selected") and not app.busy,"失效的对手不应覆盖当前球队"):return
	await press("VisitManager3")
	if not require(node("VisitClub").text=="球队3" and node("VisitManager3").get_meta("selected"),"没有切换并高亮球队：%s %s %s"%[node("VisitClub").text,away.manager.id,node("VisitManager3").get_meta("selected")]):return
	await press("VisitNext")
	await press("VisitManager8")
	if not require(node("VisitClub").text=="球队8" and app.team==before_visit and app.player_id==owner_pick,"访客翻页或本人数据隔离错误"):return
	await press("VisitBack")
	avatar=await wait_node(app.page,"ManagerAvatar2")
	if not require(avatar!=null,"返回主城失败"):return
	avatar.pressed.emit()
	app.page.find_child("ChallengeManager",true,false).pressed.emit()
	if not require(await wait_node(app.page,"Practice")!=null and not node("StartMatch"),"首页挑战未直接开赛"):return
	app.show_tab(0)
	app.open_contests()
	contests=app.layer.find_child("Contests",true,false)
	await contests.opponents(1)
	await press("Opponent0")
	if not require(await wait_node(app.page,"Practice")!=null,"对手列表挑战未直接开赛"):return
	records=await app.net.send("contests/history",{"page":1})
	if not require(records.items.filter(func(r):return r.kind=="challenge").size()==2,"两个入口应各开赛一次"):return
	print("PASS: 真实布阵、双前锋对局、友谊赛、历史回放与离线挑战")
	app.queue_free()
	# 与原有 flow.gd 一样，给音频混合线程留出退出时间。
	await create_timer(0.2).timeout
	quit(0)

func wait_node(parent:Node,key:String):
	for i in 250:
		var found:=parent.find_child(key,true,false)
		if found:return found
		await create_timer(0.02).timeout
	return null