extends "res://tests/stadium_mouse.gd"

class Wire extends "res://network.gd":
	var team:Dictionary
	var editor:Dictionary
	var writes:=[]
	var fail:=0
	var save_error:="保存失败"
	var reads:=0
	var fail_read:=false
	var stale_teams:=[]
	var practices:=0
	var requests:=[]
	var actions:=[]
	var return_keys:=[]
	var conflict:=false
	var covers:=0
	var drill_reply:Dictionary
	var mismatch:=""
	func covered(_child):covers+=1
	func send(path:String,data:Dictionary={},_key:="") -> Dictionary:
		requests.append(path)
		await get_tree().process_frame
		if path=="team":return stale_teams.pop_front() if stale_teams else team.duplicate(true)
		if path in ["crown-drill","red-black-drill"]:return drill_reply
		if path=="practice":
			practices+=1
			return {"status":400,"error":"比赛失败"}
		if path=="actions":
			actions.append(data)
			if data.kind=="return_player":return_keys.append(_key)
			if conflict:return {"status":409,"error":"报价已变化"}
			if data.kind in ["equip","unequip"]:
				for card in team.cards:
					if card.id==data.card_id:card.player_id=data.player_id if data.kind=="equip" else null
			if data.kind=="return_player":return {"kind":data.kind,"card_id":9988}
			return {"kind":data.kind}
		if path!="lineup":return {"status":400,"error":"unexpected "+path}
		if data.is_empty():
			reads+=1
			if fail_read:return {"error":"回读超时","status":0}
			return JSON.parse_string(JSON.stringify(editor))
		writes.append(data.duplicate(true))
		if fail:return {"status":fail,"error":save_error}
		if data.revision!=editor.revision or data.fingerprint!=editor.fingerprint:return {"status":409,"error":"版本冲突"}
		editor.merge(data.duplicate(true),true)
		editor.revision+=1
		editor.fingerprint+="x"
		if mismatch=="revision":editor.revision+=1
		if mismatch=="bench":editor.bench.reverse()
		team.lineup={"formation":editor.formations[data.formation_id-1],"bench":editor.bench,"slots":data.slots,"valid":true,"score":700}
		for p in team.players:p.starter=p.id in data.slots
		if mismatch=="receipt":return {"score":700,"slots":data.slots.duplicate().slice(1)}
		return {"score":700}

func _initialize():_run.call_deferred()

var failures:=PackedStringArray()

func check(ok:bool,reason:String):
	if not ok:failures.append(reason)

func check_recovery(wire:Wire):
	for mode in ["conflict","revision","bench","receipt"]:
		await drag("Bench7","Bench8")
		var draft:Dictionary=app.tactics.current.duplicate(true)
		var base=app.tactics
		var count:=wire.writes.size()
		if mode=="conflict":
			wire.editor.revision+=1
			wire.editor.fingerprint+="remote"
		wire.mismatch=mode
		await app.save_lineup(app.start_practice)
		check(app.tactics==base and base.dirty() and base.current==draft and wire.practices==2 and wire.writes.size()==count+1,mode+" 应保留草稿、停止比赛")
		var choices:Array=app.layer.find_children("*","Button",true,false).map(func(b):return b.text)
		check("保留草稿" in choices and "重新加载" in choices,mode+" 缺少恢复选择")
		if "重新加载" in choices:
			if mode=="conflict":
				await press("保留草稿")
				check(app.tactics==base and base.current==draft and base.state.revision<wire.editor.revision and wire.writes.size()==count+1,"保留不可偷换基准或重提")
				await app.save_lineup()
				count+=1
			await press("重新加载")
			check(not app.tactics.dirty() and app.tactics.state.revision==wire.editor.revision and app.tactics.current.bench==wire.editor.bench and wire.writes.size()==count+1,"重载仅读取最新阵容")
		else:await app.refresh({"kind":"resync"})
	wire.mismatch=""

func contains_label(parent:Control,part:String) -> bool:
	return parent.find_children("*","Label",true,false).any(func(label):return part in label.text)

func check_worn(wire:Wire):
	var best:Dictionary=app.R.find(wire.team.cards,"id",1059)
	best.locked=true
	app.player_id=1000
	await app.refresh()
	check(node("WornPlayerCard")==null,"空槽不应显示卡面")
	await press("强化卡槽")
	await press("佩戴 +8")
	var board:Control=app.page.get_child(0).board
	var mini=board.find_child("WornPlayerCard",true,false)
	if not require(mini!=null and mini.get_meta("card_id")==1058,"缺少实际佩戴的 +8 卡 #1058"):return
	var slot:Button=board.find_children("*","Button",true,false).filter(func(b):return b.text=="强化卡槽").front()
	check(slot.get_rect()==Rect2(602,257,54,55) and slot.get_global_rect().encloses(mini.get_global_rect()) and mini.scale.x==mini.scale.y,"卡面等比且不超出原热区")
	var level:Label=mini.get_node("WornLevel")
	check(level.text=="+8" and not mini.get_node("WebStatusArrow").visible and level.get_rect().end.y<=mini.get_node("WebPlayerName").position.y,"等级替换箭头且不遮姓名")
	check(mini.get_node("WebPlayerName").text==app.version(best).name.left(6) and mini.get_node("WebCardBackground").texture.resource_path.ends_with("mini_moment.png"),"版本姓名与品质底图")
	check(mini.get_node("PortraitClip/PlayerPortrait105").texture==node("LineupFace").texture,"佩戴卡头像")
	await move(level.get_global_rect().get_center())
	check(root.gui_get_hovered_control()==slot,"等级处应命中强化卡槽")
	var writes:=wire.writes.size()
	await press("FormationNext")
	app.pick_player(202)
	check(node("WornPlayerCard")==null,"换人后不得残留卡面")
	app.pick_player(1000)
	check(node("WornPlayerCard").get_meta("card_id")==1058 and app.tactics.dirty() and wire.writes.size()==writes,"切阵保留佩戴和未保存草稿")
	await press("撤销调整")
	await press("强化卡槽")
	await press("卸下强化卡")
	check(wire.actions.back()=={"kind":"unequip","player_id":1000,"card_id":1058} and node("WornPlayerCard")==null,"卸下实际佩戴卡后恢复空槽")
	best.locked=false

func check_bench(wire:Wire):
	var old_team:=wire.team.duplicate(true)
	var old_editor:=wire.editor.duplicate(true)
	wire.actions.clear()
	wire.editor.slots=[1000,202,203,204,205,206,207]
	wire.editor.bench=[201,1001,1002,1003,1005,1004]
	wire.team.lineup={"valid":true,"formation":wire.editor.formations[wire.editor.formation_id-1],"slots":wire.editor.slots,"bench":wire.editor.bench}
	wire.team.bench_capacity={"used":6,"capacity":10,"step":2,"price":350,"maximum":13,"revision":81}
	wire.team.wallet={"vouchers":900}
	wire.editor.recruits=[{"id":1051,"version_id":105,"positions":["CF"],"rating":112,"identity":10}]
	wire.team.equipment=[{"id":55,"kind":"medal","name":"荣耀勋章","player_id":1004,"level":3,"locked":true}]
	wire.team.cards.append({"id":99,"player_id":1004,"version_id":105,"level":7,"locked":true})
	app.R.find(wire.team.players,"id",1004).merge({"growth_level":4,"experience":3200},true)
	app.offset=0
	app.player_id=202
	await app.refresh()
	if not require(node("BenchCapacity")!=null and node("BenchCapacity").text=="6/10","全队容量"):return
	check(app.tactics.players.size()==app.team.players.size() and not app.tactics.players.has(-1051),"旧服务的候选卡不应进入球员表")
	check(app.tactics.swapped(-1051,1000).is_empty(),"旧卡号不能换入首发")
	var stale:=wire.team.duplicate(true)
	stale.cards=stale.cards.filter(func(c):return c.id!=1051)
	wire.stale_teams=[stale]
	var reads:=wire.reads
	await app.refresh()
	check(wire.reads==reads+1 and app.tactics.current.bench==wire.editor.bench,"旧候选卡与背包不一致时不应重读或阻止布阵")
	check(node("EmptySkill")!=null and node("SkillIcon")==null and not contains_label(app.layer,"技能"),"无技能只显示空槽")
	await press("技能设置")
	check(app.layer.get_child_count()==0,"无技能不能打开空详情")
	await press("勋章槽")
	check(contains_label(app.notice,"暂未开放") and app.layer.get_child_count()==0,"勋章不得进入佩戴")
	app.pick_player(1000)
	var gray:Image=node("SkillIcon").texture.get_image()
	check(gray.get_pixel(26,25).s<0.01,"未激活技能灰色")
	app.R.find(app.team.players,"id",1000).skill_active=true
	app.pick_player(1000)
	check(node("SkillIcon").texture.get_image().get_pixel(26,25).s>0.1,"激活技能彩色")
	await drag("Return7","Bench8")
	check(not app.tactics.dirty() and app.player_id==1000 and app.layer.get_child_count()==0,"从红叉拖出不换位")
	await drag("Bench7","Bench8")
	for key in ["Return7","ExpandBench"]:
		await press(key)
		check(contains_label(app.notice,"保存或撤销") and app.tactics.dirty() and app.layer.get_child_count()==0,"草稿保护 "+key)
	wire.fail=409
	wire.save_error="替补席已满，请扩充席位或退回球员"
	await press("SaveLineup")
	check(contains_label(app.notice,wire.save_error) and app.tactics.dirty(),"满员提示不被版本冲突遮盖")
	wire.fail=0
	wire.save_error="保存失败"
	await press("撤销调整")
	await press("门将")
	check(node("Bench7")==null and contains_label(app.page,"该位置暂无替补") and not app.page.find_children("*","Button",true,false).any(func(b):return b.text=="去招募"),"仅筛选无结果时不应显示全队空替补或招募入口")
	await press("前锋")
	await press("下一页")
	check(node("BenchCapacity").text=="6/10" and node("Bench7").get_meta("instance_id")==1004 and node("Bench8")==null and node("Return0")==null,"第二页只显示第五名前锋，未使用卡不占位置")
	check(wire.actions.is_empty(),"拖动或未保存调整不得退回")
	var rev:int=wire.editor.revision
	wire.editor.revision+=1
	wire.editor.bench.erase(1004)
	wire.editor.players=wire.editor.players.filter(func(p):return p.id!=1004)
	wire.team.players=wire.team.players.filter(func(p):return p.id!=1004)
	wire.team.bench_capacity.used=5
	wire.team.cards.back().player_id=null
	wire.team.cards.append({"id":9988,"version_id":105,"level":1,"player_id":null,"locked":false,"experience":3200})
	wire.editor.recruits.append(wire.editor.recruits[0].merged({"id":9988},true))
	wire.team.equipment[0].player_id=null
	await preload("res://tests/screen_tap.gd").tap(node("Return7"))
	while app.busy:await process_frame
	if not require(app.layer.get_child_count()==0 and wire.return_keys.size()==1 and wire.return_keys[0]!="","触控退回应直接提交一次，不弹确认框"):return
	check(app.team.cards[-2].id==99 and app.team.cards[-2].player_id==null and app.team.cards[-2].locked and app.team.equipment[0].player_id==null,"佩戴卡与装备应独立返还")
	check(wire.actions==[{"kind":"return_player","player_id":1004,"revision":rev}] and node("BenchCapacity").text=="5/10" and app.offset==0 and app.bench_position=="FW","退回使用阵容版本，保留筛选并回到有效页")
	var visible:Array=app.page.find_children("Bench*","Button",true,false).map(func(b):return b.get_meta("instance_id"))
	check(contains_label(app.notice,"#9988") and app.team.cards.back().experience==3200 and visible==[201,1002,1003,1005],"返还卡只回背包，剩余替补顺序不变")
	check(not app.page.find_children("*","Button",true,false).any(func(b):return b.text=="下一页") and not contains_label(app.page,"可招募"),"返还卡不产生额外页面或招募标记")
	check(wire.writes.all(func(body):return not body.has("recruits")),"保存阵容不得携带卡号")
	await press("ExpandBench")
	for part in ["10","12","350","900"]:check(contains_label(app.layer,part),"缺少报价 "+part)
	wire.conflict=true
	wire.team.bench_capacity.revision=82
	await press("确认扩充")
	check(wire.actions.back()=={"kind":"expand_bench","revision":81,"capacity":10} and wire.actions.size()==2 and app.team.bench_capacity.revision==82 and contains_label(app.notice,"重新确认"),"报价冲突只刷新")
	wire.conflict=false
	await press("ExpandBench")
	wire.team.bench_capacity.capacity=12
	wire.team.wallet.vouchers=550
	await press("确认扩充")
	check(wire.actions.back().revision==82 and node("BenchCapacity").text=="5/12" and app.team.wallet.vouchers==550 and contains_label(app.notice,"扩充成功"),"扩充回读")
	await press("ExpandBench")
	check(app.layer.get_child_count()==0 and wire.actions.size()==3,"不足一步不能扩充")
	wire.team=old_team
	wire.editor=old_editor
	app.bench_position=""
	await app.refresh()

func check_drills(wire:Wire):
	var preview:=preload("res://tests/preview.gd").new()
	var data:=preview.team_fixture()
	var reports:={105:preview.fixture(),301:preview.fixture(301)}
	preview.free()
	await drag("Starter0","Starter1")
	var draft:Dictionary=app.tactics.current.duplicate(true)
	app.team.versions=data.versions+app.team.versions
	app.team.version_profiles.merge(data.version_profiles,true)
	for id in [301,105]:
		for expired in [false,true]:
			var album:=preload("res://album.gd").new()
			album.render(app)
			album.detail(data.versions[0 if id==105 else 1])
			var detail:=node("AlbumDetail")
			wire.requests.clear()
			wire.drill_reply={"status":401,"error":"expired"} if expired else reports[id]
			if id==301:await app.start_practice(true,album)
			else:await app.start_card_preview(105,album,"返回图鉴")
			var view:=node("Practice")
			check(wire.requests==["crown-drill" if id==105 else "red-black-drill"] and (view!=null)==(not expired),str(id)+" 演练只读且不触发离开确认")
			if view:await press("PreviewBackButton")
			check(is_instance_valid(detail) and detail.is_visible_in_tree() and app.tactics.dirty() and app.tactics.current==draft and not app.busy,str(id)+(" 401" if expired else " 返回")+" 保留详情和草稿")
			app.clear(app.layer)
			if app.team.is_empty():return
		var closed:=Control.new()
		app.layer.add_child(closed)
		wire.drill_reply=reports[id]
		if id==301:app.start_practice(true,closed)
		else:app.start_card_preview(105,closed)
		closed.free()
		await process_frame
		check(not app.busy and node("Practice")==null and app.tactics.current==draft,"已关闭的图鉴不得打开演练")

func _run():
	var wire:=Wire.new()
	var fixture:=preload("res://tests/hover.gd").new()
	wire.team=fixture.team_fixture()
	fixture.free()
	var f:={"id":1,"name":"2-3-1C","slots":[],"bonuses":[],"counters":[]}
	wire.editor={"formation_id":1,"revision":0,"fingerprint":"fp","slots":[201,202,203,204,205,206,207],"bench":[1000,1001,1002,1003],"players":[],"formations":[f]}
	var codes:=["CF","CM","WM","CDM","CB","LB","GK","LW","CB","CF","CF"]
	for i in codes.size():
		var p:Dictionary=wire.team.players[i]
		var profile:Dictionary=wire.team.version_profiles[str(p.version_id)]
		profile.positions=[codes[i]]
		profile.rating=112
		wire.editor.players.append({"id":p.id,"positions":profile.positions,"rating":112,"identity":10 if i in [7,9,10] else p.id})
		if i<7:f.slots.append({"slot_id":i+1,"zone":["front","midfield","midfield","midfield","back","back","goalkeeper"][i],"place":["mid_center","high_left","high_right","low_center","mid_left","mid_right","mid_center"][i],"allowed_positions":[codes[i]]})
	var second:=f.duplicate(true)
	second.id=2
	second.name="2-3-1B"
	second.slots[1].place="mid_wide_left"
	wire.editor.formations.append(second)
	f.bonuses=[{"scope":"all","stat":"organization","percent":5}]
	f.counters=[{"target_formation_id":2,"scope":"front","stat":"attack","percent":10}]
	for i in range(3,15):wire.editor.formations.append(f.merged({"id":i,"name":"阵型%d"%i},true))
	app=load("res://main.tscn").instantiate()
	app.net.free()
	app.net=wire
	app.music_settings_path=""
	root.add_child(app)
	app.team=wire.team.duplicate(true)
	await app.show_tab(1)
	await process_frame
	wire.requests.clear()
	app.overlay.child_entered_tree.connect(wire.covered)
	var baseline:=wire.reads
	var point:=node("Starter0").get_global_rect().get_center()
	await move(point)
	await mouse(point,true)
	await move(point+Vector2.ONE,true)
	await mouse(point+Vector2.ONE,false)
	if not require(app.player_id==201 and wire.reads==baseline,"阈值内仍是单击"):return
	await mouse(point,true)
	await move(point+Vector2(35,0),true)
	var view=app.page.get_child(0)
	if not require(node("DraggingCard")!=null and app.player_hover.dragging and view.targets[node("Starter0")].tile.modulate.a<0.5 and view.legal(node("Starter1")) and not view.legal(node("Starter6")),"拖动跟手、原卡和目标反馈"):return
	await move(point,true)
	await mouse(point,false)
	await drag("Starter0","Starter6")
	if not require(node("ReturningCard")!=null and not app.player_hover.dragging,"非法落点应回弹并解除拖动"):return
	await create_timer(0.25).timeout
	if not require(node("ReturningCard")==null,"回弹结束移除浮卡"):return
	await drag("Starter0","")
	await drag("Starter0","Starter1","",true)
	if not require(wire.requests.is_empty(),"取消或非法落点不能发请求"):return
	await drag("Starter0","Starter1")
	if not require(wire.requests.is_empty() and wire.covers==0,"首次拖拽不应请求或遮罩："+str(wire.requests)):return
	if not require(baseline==1 and app.tactics.current.slots[1]==201 and wire.editor.slots[1]==202 and not node("SaveLineup").disabled and "750" in node("LineupHint").text,"进入准备、即时评分及草稿隔离"):return
	if not require(node("Fit1")!=null and node("Fit1").get_meta("rating")==95,"112 到中场应为 95"):return
	var arrow:TextureRect=node("Fit1")
	var pixels:=arrow.texture.get_image()
	var ink:=pixels.get_pixel(pixels.get_width()/2,pixels.get_height()/2)
	check(arrow.flip_v and ink.g>ink.r,"错位应显示绿色向下图标")
	app.team.cards.append({"id":8202,"player_id":202,"version_id":202,"level":3,"locked":true})
	app.pick_player(202)
	var worn=node("WornPlayerCard")
	check(node("Fit0").get_meta("rating")==101 and node("Starter0").get_meta("player_hover").profile.rating==101,"112 佩戴 +3 后为119，错位后为101，悬浮应一致")
	if not require(worn!=null and worn.get_meta("card_id")==8202 and worn.get_node("WornLevel").text=="+3" and worn.has_node("PortraitClip/PlayerPortrait202") and worn.get_node("WebRating").get_meta("value")=="112","中场错位仍显示佩戴卡原版评分和等级"):return
	app.team.cards.pop_back()
	app.pick_player(201)
	await move(node("Starter1").get_global_rect().get_center()+Vector2.ONE)
	await create_timer(0.4).timeout
	var hover_card:Control=node("PlayerHoverCard")
	if not require(hover_card.visible and hover_card.size.x==185 and hover_card.size.y>=284 and node("HoverSkillEffects")==null,"布阵悬停仅展示资料卡"):return
	await drag("Starter1","Starter4")
	if not require(node("Fit4").get_meta("rating")==78 and app.team.version_profiles["201"].rating==112,"跨两线且资产不变"):return
	await drag("Starter4","Starter0")
	if not require(node("Fit0")==null,"回本位"):return
	await drag("Bench7","Bench8")
	await drag("Bench8","Starter0")
	if not require(app.tactics.current.bench==[1001,201,1002,1003],"替补顺序或换人错误"):return
	var local:Dictionary=app.tactics.current.duplicate(true)
	var hint:String=node("LineupHint").text
	await drag("Bench9","Starter1")
	check(node("LineupHint").text==hint and "未保存" in hint and "评分" in hint,"非法落点恢复评分及未保存提示")
	await drag("Starter0","Starter1","",true)
	check(node("LineupHint").text==hint,"Esc 恢复评分及未保存提示")
	if not require(app.tactics.current==local,"重复身份不得上场"):return
	await press("FormationNext")
	if not require(app.tactics.current.formation_id==2 and app.tactics.current.slots.has(1000) and not app.tactics.current.slots.has(201) and app.tactics.current.bench==local.bench,"箭头切阵必须沿用本地首发"):return
	await press("FormationSettings")
	if not require(node("FormationChoice13")!=null and "全队组织+5%" in node("FormationChoice0").tooltip_text and "克制 2-3-1B" in node("FormationChoice0").tooltip_text,"开放阵型及加成克制"):return
	var desc:Label=node("FormationChoice0").get_parent().find_children("*","Label",true,false).back()
	if not require(desc.text.ends_with("\n前场进攻-10%") and desc.get_line_count()==3,"克制说明应完整显示在第三行"):return
	if not require(not node("UndoLineup").disabled,"草稿应有一步撤销"):return
	await press("UndoLineup")
	if not require(app.tactics.current==local,"撤销切阵"):return
	await drag("Starter0","Bench8")
	if not require(app.tactics.current.slots[0]==201 and wire.requests.is_empty() and wire.covers==0,"连续调整零读写、零遮罩"):return
	await press("LineupBack")
	await press("取消")
	if not require(app.tab==1 and app.tactics.dirty() and wire.requests.is_empty(),"取消离开保留草稿"):return
	await press("撤销调整")
	if not require(node("SaveLineup").disabled and app.tactics.current==app.tactics.confirmed and wire.requests.is_empty(),"撤销全部不写入"):return
	await drag("Bench7","Bench8")
	await drag("Starter0","Starter1")
	local=app.tactics.current.duplicate(true)
	for status in [400,503]:
		wire.fail=status
		var before:=wire.writes.size()
		await press("比赛")
		await press("保存并继续")
		if not require(wire.practices==0 and app.tactics.current==local and wire.writes.size()==before+1 and wire.writes.back().revision==0 and wire.writes.back().fingerprint=="fp","保存失败必须保留草稿和基准版本，不继续"):return
	wire.fail=0
	var count:=wire.writes.size()
	var save:=node("SaveLineup")
	save.pressed.emit()
	save.pressed.emit()
	while app.busy:await process_frame
	if not require(wire.writes.size()==count+1 and wire.editor.slots==local.slots and wire.editor.bench==local.bench and node("SaveLineup").disabled,"重试及防重复提交"):return
	await drag("Starter0","Starter1")
	await press("比赛")
	await press("放弃修改")
	if not require(wire.practices==1 and app.tactics.current==local and wire.writes.size()==count+1,"放弃恢复确认阵容再继续"):return
	await drag("Starter0","Starter1")
	await press("同步阵容")
	await press("取消")
	if not require(app.tactics.dirty(),"取消同步保留草稿"):return
	await press("比赛")
	await press("保存并继续")
	if not require(wire.practices==2 and wire.writes.size()==count+2 and not app.tactics.dirty(),"保存成功再执行比赛一次"):return
	await drag("Bench7","Bench8")
	app.submit({"kind":"wear_gear","player_id":201,"gear_id":1})
	await press("保存并继续")
	if not require(wire.requests.count("actions")==1 and wire.writes.size()==count+3,"换装需确认后继续"):return
	await press("Starter0")
	wire.editor.players[7].rating=180
	await app.refresh()
	count=wire.writes.size()
	await press("Recommend")
	if not require(app.tactics.current.slots[0]==1000 and wire.writes.size()==count,"推荐按全队生效评分择优，不提交"):return
	await press("撤销调整")
	wire.editor.slots=[0,202,203,204,205,206,207]
	wire.editor.bench=[201,1000,1001,1002,1003]
	wire.team.lineup.valid=false
	await app.refresh()
	await drag("Bench7","Bench8")
	if not require(node("Vacant0")!=null and node("SaveLineup").disabled and wire.writes.size()==count,"缺人不能提交"):return
	await press("LineupBack")
	if not require(app.tab==1 and node("SaveAndContinue").disabled,"缺人离开不能保存并继续"):return
	await press("取消")
	await drag("Bench7","Vacant0")
	await press("保存阵容")
	if not require(wire.writes.size()==count+1 and wire.editor.bench.size()==4,"空缺补位"):return
	var mid:Dictionary=f.slots[2]
	var mixed:=["CWP","GK"]
	if not require(app.Tactics.fit(mixed,f.slots[4].merged({"allowed_positions":["CWP"]},true))==100 and app.Tactics.fit(mixed,f.slots[6])==100 and app.Tactics.fit(mixed,mid)==0 and app.Tactics.fit(mixed,f.slots[4])==0,"复合门将只允许显式位置"):return
	if not require(app.Tactics.fit(["CF","CM"],mid)==100 and app.Tactics.fit(["CF"],mid.merged({"allowed_positions":["CF"]},true))==100 and app.Tactics.fit(["GK"],mid)==0,"多位置、精确命中和门将隔离"):return
	app.login_screen()
	app.tab=1
	var stale:Dictionary=wire.team.duplicate(true)
	stale.lineup.slots=[201,202,203,204,205,206,207]
	stale.lineup.bench=[1001,1000,1002,1003]
	wire.stale_teams=[stale]
	var reads:=wire.reads
	await app.refresh()
	await press("Bench7")
	if not require(wire.reads==reads+2 and app.player_id==wire.editor.bench[0] and node("FormationName").text==f.name,"进入时重读不一致快照"):return
	count=wire.writes.size()
	await drag("Bench7","Bench8")
	if not require(wire.writes.size()==count,"首次编辑前远端已变化，不应覆盖"):return
	await press("撤销调整")
	await press("FormationSettings")
	await press("CloseFormations")
	if not require(wire.writes.size()==count,"关闭不能切阵"):return
	await press("FormationSettings")
	await press("FormationChoice1")
	if not require(app.tactics.current.formation_id==2 and wire.writes.size()==count,"弹窗选阵不写入"):return
	app.bench_position="FW"
	app.show_tab(1)
	var first:=int(node("Bench7").get_meta("instance_id"))
	var second_id:=int(node("Bench8").get_meta("instance_id"))
	var expected:Array=app.tactics.current.bench.duplicate()
	var a:=expected.find(first)
	var b:=expected.find(second_id)
	expected[a]=second_id
	expected[b]=first
	await drag("Bench7","Bench8")
	await press("SaveLineup")
	if not require(wire.editor.bench==expected,"筛选排序不得动隐藏替补"):return
	wire.editor.slots=[201,202,203,204,205,206,207]
	wire.editor.bench=[1000,1001,1002,1003]
	for i in 2:
		wire.team.players.append(wire.team.players[7].merged({"id":1004+i},true))
		wire.editor.players.append(wire.editor.players[7].merged({"id":1004+i},true))
		wire.editor.bench.append(1004+i)
	wire.team.lineup.slots=wire.editor.slots
	wire.team.lineup.bench=wire.editor.bench
	app.bench_position=""
	await app.refresh()
	wire.requests.clear()
	wire.covers=0
	await press("FormationSettings")
	await press("CloseFormations")
	await press("Bench7")
	if not require(app.page.find_children("*","Button",true,false).any(func(b):return b.text=="选择换下的首发"),"阵型设置后仍可使用原换人入口"):return
	await press("选择换下的首发")
	await press("确认换人")
	if not require(app.tactics.current.slots[0]==1000 and app.tactics.current.bench[0]==201 and app.tactics.undo and wire.requests.is_empty() and wire.covers==0,"点击换人仅修改本地"):return
	await press("下一页")
	await capture("bench-page2")
	await drag("Bench7","Bench8")
	if not require(wire.requests.is_empty(),"跨页编辑不得请求"):return
	await press("SaveLineup")
	if not require(wire.editor.bench==[201,1001,1002,1003,1005,1004],"第二页排序应提交完整替补顺序"):return
	for dims in [Vector2i(1280,720),Vector2i(1024,768),Vector2i(1600,540)]:
		root.size=dims
		await process_frame
		if not require(not node("SaveLineup").get_global_rect().intersects(app.music.toggle.get_global_rect()),"保存按钮与音乐开关重叠 "+str(dims)):return
		var rects:=[]
		for i in 7:
			var button:=node("Starter%d"%i)
			var rect:=button.get_global_rect()
			await move(rect.get_center())
			if not require(root.gui_get_hovered_control()==button and not rects.any(func(r):return rect.intersects(r)),"不同窗口的卡位和热区"):return
			rects.append(rect)
	await press("FormationSettings")
	await press("FormationChoice3")
	await press("SaveLineup")
	if not require(wire.editor.formation_id==4,"滚动阵型列表第二行"):return
	stale=wire.team.duplicate(true)
	stale.players.remove_at(7)
	wire.stale_teams=[stale]
	reads=wire.reads
	await app.refresh({"kind":"resync"})
	if not require(wire.reads==reads+2 and node("Starter0")!=null and node("Vacant0")==null,"两次读取间新增球员应重读快照"):return
	stale=wire.team.duplicate(true)
	stale.lineup.formation=f
	wire.stale_teams=[stale,stale]
	reads=wire.reads
	await app.refresh({"kind":"resync"})
	if not require(wire.reads==reads+2 and app.layer.get_child_count()>0 and not app.busy and app.team.lineup.formation.id==4,"持续换阵只重试一次并保留一致页面"):return
	app.clear(app.layer)
	stale.lineup.valid=false
	wire.stale_teams=[stale]
	reads=wire.reads
	await app.refresh()
	if not require(wire.reads==reads+1 and app.tactics.current.formation_id==4,"无效存档应允许编辑器重新排位"):return
	wire.team.erase("lineup")
	await app.refresh()
	if not require(node("FormationName")!=null and node("FormationName").text=="阵型4" and node("Bench7").get_meta("instance_id")==1005,"无 team.lineup 时从 GET lineup 初始化"):return
	await drag("Bench7","Bench8")
	local=app.tactics.current.duplicate(true)
	count=wire.writes.size()
	wire.fail_read=true
	await press("比赛")
	await press("保存并继续")
	if not require(app.tactics.current==local and wire.practices==2 and wire.writes.size()==count+1,"回读失败保留草稿，不执行后续动作"):return
	wire.fail_read=false
	await press("重新同步")
	if not require(app.tactics.confirmed==local and not app.tactics.dirty() and wire.writes.size()==count+1 and wire.practices==2,"重新同步只读不重复提交"):return
	await check_recovery(wire)
	await check_worn(wire)
	await check_bench(wire)
	await check_drills(wire)
	if not require(failures.is_empty(),"\n".join(failures)):return
	app.tactics.reset()
	wire.editor.erase("bench")
	var old_editor=app.Tactics.new()
	old_editor.app=app
	var old_reply=await old_editor.load_editor()
	if not require(old_reply==false and old_editor.state.is_empty(),"旧服务未返回替补顺序时应阻止写入并提示更新"):return
	await app.refresh()
	if not require(node("Starter0")!=null and node("SaveLineup").disabled,"旧服缺 bench 仍可浏览"):return
	wire.editor.formations=[]
	await app.refresh()
	if not require(node("Starter0")!=null and node("SaveLineup").disabled,"未开放阵型仍可浏览"):return
	print("PASS: stadium mouse, fit, drafts, save, retry, bench return, expansion and skills")
	app.queue_free()
	await create_timer(0.2).timeout
	quit()
