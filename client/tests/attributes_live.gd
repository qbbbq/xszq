extends "res://tests/friendly_live.gd"

const MatchCamera=preload("res://match_camera.gd")

func details():
	await touch("球队阵容")
	await touch(ui.version(ui.team.players[0]).name,ui.page)
	await touch("属性明细",ui.page)
	if failed:return
	var p:Dictionary=ui.R.find(ui.team.players,"id",ui.player_id)
	var slot:int=ui.Tactics.ids(ui.team.lineup.slots).find(ui.player_id)+1
	var snapshot:Dictionary=ui.R.find(ui.team.lineup.slot_attributes,"slot_id",slot)
	if not check(slot>0 and has_label(ui.layer,"上阵") and p.attributes.size()==15,"缺少首发属性或阵型列"):return
	var labels:Array=ui.layer.find_children("*","Label",true,false)
	for key in p.attributes:
		var title:String=ui.R.ATTR_NAMES[key]
		var i:=labels.find_custom(func(l):return l.is_visible_in_tree() and l.text==title)
		var expected:=[title,"%d"%p.base_attributes[key],"%+d"%p.growth_attributes[key],"%+d"%p.gear_attributes[key],
			"%+d"%p.card_attributes[key],"%d"%p.attributes[key],"%d"%snapshot.final_attributes[key]]
		if not check(i>=0 and labels.slice(i,i+7).map(func(l):return l.text)==expected,"属性明细不符："+title):return
	await capture("attributes-player")
	await touch("关闭",ui.layer)

func choose(menu:OptionButton,value):
	var index:=-1
	for i in menu.item_count:
		if menu.get_item_metadata(i)==value:index=i
	if not check(index>0,"缺少选项："+str(menu.name)):return
	var popup:=menu.get_popup()
	for down in [true,false]:
		var click_event:=InputEventMouseButton.new()
		click_event.button_index=MOUSE_BUTTON_LEFT
		click_event.button_mask=MOUSE_BUTTON_MASK_LEFT if down else 0
		click_event.position=menu.get_global_rect().get_center()
		click_event.pressed=down
		Input.parse_input_event(click_event)
		await process_frame
	await process_frame
	if not check(popup.visible,"下拉框未展开：%s 行 %d"%[menu.name,menu.selected]):return
	var point:=Vector2(popup.size.x/2.0,popup.size.y*(index+0.5)/menu.item_count)
	for down in [true,false]:
		var event:=InputEventMouseButton.new()
		event.position=Vector2(popup.position)+point
		event.button_index=MOUSE_BUTTON_LEFT
		event.pressed=down
		root.push_input(event,true)
	await process_frame
	if not check(menu.get_selected_metadata()==value,"%s 期望行 %d 实际行 %d"%[menu.name,index,menu.selected]):return

func tactics_roundtrip():
	var s:Array=ui.Tactics.ids(ui.team.lineup.slots)
	var values:={"Penalty1":s[6],"Penalty2":s[5],"Direct1":s[4],"Direct2":s[3],"Indirect":s[2],
		"LeftCorner":s[3],"RightCorner":s[4],"ThrowIn":s[1],"CornerPlan":"short"}
	for reading in [false,true]:
		await touch("阵型设置",ui.page)
		await touch("主罚与角球",ui.layer)
		if not await wait_for("SavePieces"):return
		for key in values:
			var menu:OptionButton=reward_node(key)
			if reading:
				if not check(menu.get_selected_metadata()==values[key],"战术读回不符："+key):return
			else:
				if not check(menu.selected==0,"新账号应默认自动选择"):return
				await choose(menu,values[key])
				if failed:return
		if not reading:
			await touch("保存战术",ui.layer)
			var deadline:=Time.get_ticks_msec()+10000
			while ui.tactics.saving and Time.get_ticks_msec()<deadline:await process_frame
			if not check(has_label(ui.layer,"战术已保存"),"保存未确认"):return
			await capture("attributes-tactics")
		if not check(reward_node("SavePieces").disabled,"已保存方案不应再次提交"):return
		await touch("关闭",ui.layer)
	await touch("俱乐部")

func replay():
	await start_arena_friendly()
	if failed:return
	var view=ui.page.get_node_or_null("Practice")
	if not check(view!=null and view.report.rules.begins_with("attributes-v1"),"未进入新版比赛"):return
	var report:Dictionary=view.report.duplicate(true)
	if not check(view.actions!=null and view.speed==1 and view.pitch.frame.has("camera"),"友谊赛未加载新版动作或默认速度异常"):return
	final_report=report
	if not check(report.players.size()==14 and report.players.all(func(p):return p.attributes.size()==15 and not p.has("resistance")),"公开战报球员字段错误"):return
	await touch("跳过")
	if not await pick(1,2,""):return
	await press_reward("FriendlyFinish")
	if not await wait_for("Contests"):return
	await touch("比赛记录",ui.layer)
	if not await wait_for("Replay0"):return
	await touch("回放",ui.layer)
	view=ui.page.get_node_or_null("Practice")
	if not check(view!=null and view.report==report,"回放与开赛战报不一致"):return
	if not check(view.actions!=null and view.speed==1 and view.pitch.frame.has("camera"),"回放未启用新版动作和镜头"):return
	await touch("暂停",view)
	var events:Array=report.events
	var i:=events.find_custom(func(e):return e.kind=="save")
	if i<0:
		if not check(report.saves[0]+report.saves[1]==0,"有扑救统计但没有事件"):return
		i=events.find_custom(func(e):return e.kind=="pass")
	if not check(view.paused and i>0 and events[i-1].kind==("shot" if events[i].kind=="save" else "pass_start"),"未找到完整球路"):return
	var launch:Dictionary=events[i-1]
	var contact:Dictionary=events[i]
	# 整毫秒采样，同刻最后一条决定球的位置。
	var last:=i
	while last+1<events.size() and events[last+1].ms==events[i].ms:last+=1
	var duration:int=int(contact.ms)-int(launch.get("ms",0))
	var offset:=floori(duration*0.5)
	view.elapsed=(launch.get("ms",0)+offset)/1000.0
	view.update_frame()
	var end:=Vector2(events[last].ball[0],events[last].ball[1])
	var midpoint:=Vector2(launch.ball[0],launch.ball[1]).lerp(end,offset/float(duration))
	var frame:Dictionary=view.pitch.frame
	if not check(view.index==i-1 and frame.ball_wire.is_equal_approx(midpoint) and frame.ball.is_equal_approx(MatchCamera.screen(midpoint,frame.camera)),"球路未按实际接触点插值"):return
	view.elapsed=contact.ms/1000.0
	view.update_frame()
	frame=view.pitch.frame
	if not check(frame.ball_wire.is_equal_approx(end) and frame.ball.is_equal_approx(MatchCamera.screen(end,frame.camera)),"球路落点不符"):return
	await capture("attributes-replay")
	for n in events.size()-1:
		if events[n].kind!="goal" or events[n+1].kind!="kickoff":continue
		for fraction in [0.24,0.40,0.92]:
			view.elapsed=lerpf(events[n].ms,events[n+1].ms,fraction)/1000.0
			view.update_frame()
			await capture("goal-%d"%roundi(fraction*100))
		break
	await touch("跳过",view)
	if not check(view.score.text=="%d : %d"%report.score and view.index==events.size()-1 and view.report==report,"终场与原战报不一致"):return

func _run():
	await login_friendly()
	if failed:return
	await details()
	if failed:return
	await tactics_roundtrip()
	if failed:return
	await replay()
	if failed:return
	print("PASS: 十五项、主罚读回与毫秒回放")
	await finish_flow()
