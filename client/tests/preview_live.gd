extends "res://tests/flow.gd"

const Motion = preload("res://match_motion.gd")
var countdown_errors:=PackedStringArray()

func _run():
	var port:=test_port(OS.get_environment("CLUB_TEST_PORT"))
	var password:=OS.get_environment("CLUB_TEST_PASSWORD")
	if not check("--live" in OS.get_cmdline_user_args() and port!=0 and not password.is_empty(),"预览联调只能由 TestGodotFlow 的临时服启动"):return
	ui=load("res://main.tscn").instantiate()
	ui.music_settings_path=""
	root.add_child(ui)
	ui.net.address="http://127.0.0.1:%d/v1/"%port
	await process_frame
	soundtrack=ui.music.player
	soundtrack.finished.connect(func():
		finished_tracks+=1
		last_music_time=0.0)
	fill("Username","whysss")
	fill("Password",password)
	await touch("进入俱乐部")
	if failed or not check_home():return
	var saved:Dictionary=ui.team.duplicate(true)
	if not check_grants(saved):return
	await touch("卡片背包")
	for version in [105,301]:
		await check_bag_preview(version,saved)
		if failed:return
	await check_paged_preview(saved)
	if failed:return
	await touch("俱乐部")
	await check_album_preview(saved)
	if failed:return
	await ui.refresh()
	if not check(ui.team==saved,"同步后的真实资产改变"):return
	await touch("退出登录")
	if not check_login("whysss"):return
	fill("Password",password)
	await touch("进入俱乐部")
	if not check_home() or not check(ui.team==saved,"再次登录重复发卡或改变旧资产"):return
	if not check_grants(ui.team):return
	if not check(countdown_errors.is_empty(),"刷新倒计时错误："+"；".join(countdown_errors)):return
	print("PASS: 联网预览、定向发卡、状态刷新及返回隔离")
	await finish_flow()

func check_grants(snapshot:Dictionary) -> bool:
	if not check(snapshot.versions.size()==RUNTIME_VERSIONS and snapshot.version_profiles.size()==RUNTIME_VERSIONS and snapshot.cards.size()==16 and snapshot.players.size()==11,"临时 A 版 whysss 目录或首次发卡数量错误"):return false
	for version in [105,301]:
		var cards:Array=snapshot.cards.filter(func(c):return c.version_id==version)
		if not check(cards.size()==1 and cards[0].level==9 and not cards[0].locked and cards[0].player_id==null,"每个已完成版本必须恰好一张未锁未佩戴 +9"):return false
		if not check(not snapshot.players.any(func(p):return p.version_id==version),"不能自动发球员本体"):return false
	for version in [101,102]:
		var cards:Array=snapshot.cards.filter(func(c):return c.version_id==version)
		if not check(cards.size()==(12 if version==101 else 1) and cards.all(func(c):return c.level==1 and not c.locked and c.player_id==null),"旧梅西卡的版本、数量或状态改变"):return false
	var forward:Dictionary=snapshot.players[0]
	if not check_shearer(snapshot):return false
	if not check(snapshot.equipment.any(func(g):return g.kind=="boots" and g.player_id==forward.id),"A 版球鞋关系丢失"):return false
	if not check(snapshot.equipment.any(func(g):return g.kind=="medal" and g.player_id==null),"暂停开放的勋章不应自动佩戴"):return false
	return true

func press_node(scope:Node,node_name:String):
	var button=scope.find_child(node_name,true,false)
	if not check(button is Button and button.is_visible_in_tree() and not button.disabled,"缺少可用预览按钮："+node_name):return
	await touch(button.text,scope)

func seek(view,second:float) -> Dictionary:
	view.elapsed=second
	view.index=0
	view.update_frame()
	return view.pitch.frame.duplicate(true)

func check_bag_preview(version:int,saved:Dictionary):
	var card:Dictionary=ui.R.find(ui.team.cards,"version_id",version)
	await touch("可用",ui.page)
	var bag=ui.page.find_child("Bag",true,false)
	var search=bag.find_child("BagSearch",true,false)
	query_bag(search,"梅西" if version==105 else "马尔蒂尼")
	await process_frame
	await touch("选择卡片 #%d"%card.id,bag)
	var state:=[ui.selected,ui.bag_query,ui.bag_filter,ui.offset]
	if not check(not actionable("使用球员卡") and not actionable("佩戴强化卡") and actionable("前往强化"),"没有本体的 +9 卡不能招募或佩戴，但可进入研究所培养"):return
	if version==105:await capture("preview-bag")
	await press_node(bag,"SkillPreviewButton")
	if failed:return
	var popup=ui.layer.find_child("SkillPreview",true,false)
	if not check(popup!=null and popup.version_id==version and popup.source==bag,"背包预览没有保留原来源"):return
	var profile=popup.find_child("PreviewProfile",true,false)
	if not check(profile!=null and has_label(profile,"正式比赛：佩戴同版本 +9 卡激活") and has_label(profile,"固定训练队，不消耗卡片或道具；无需招募球员本体。"),"预览资料缺少门槛或无消耗说明"):return
	var data:Dictionary=saved.version_profiles[str(version)]
	for value in ["梅西(世界冠军)" if version==105 else "马尔蒂尼",data.skill,"评分 %d   等级未知   %s   %s"%[data.rating,data.country,data.club]]:
		if not check(has_label(profile,value),"预览资料缺少："+value):return
	for stat_value in card.growth_panel.stats:
		if not check(has_label(profile,str(int(stat_value))),"预览成长五维错误"):return
	await capture("preview-messi" if version==105 else "preview-maldini")
	# 点击助手会等待网络完成后再过一帧，此时短准备段可能已播完。
	ui.page.child_entered_tree.connect(func(child):
		if child.name=="Practice":child.ready.connect(child.set_process.bind(false)),CONNECT_ONE_SHOT)
	await press_node(popup,"PlaySkillButton")
	if failed:return
	var view=ui.page.find_child("Practice",true,false)
	if not check(view!=null,"真实演练请求没有进入预览"):return
	view.set_process(false)
	if not check(not ui.layer.visible and not popup.visible and bag.is_visible_in_tree(),"播放时未隐藏原弹层或重建了背包"):return
	await check_live_report(view,version,"返回背包")
	if failed:return
	await press_node(view,"PreviewBackButton")
	if failed:return
	if not check(is_instance_valid(bag) and ui.page.find_child("Bag",true,false)==bag and ui.layer.find_child("SkillPreview",true,false)==popup and popup.is_visible_in_tree(),"返回没有恢复同一背包和资料弹窗"):return
	if not check([ui.selected,ui.bag_query,ui.bag_filter,ui.offset]==state and search.text==state[1] and bag.is_visible_in_tree(),"返回丢失选卡、查询、筛选或页码"):return
	await press_node(popup,"ClosePreviewButton")
	if not check(bag.is_visible_in_tree() and [ui.selected,ui.bag_query,ui.bag_filter,ui.offset]==state,"关闭资料改变背包状态"):return
	if not check_music():return
	var remote:Dictionary=await ui.net.send("team")
	if not check(ui.team==saved and remote==saved,"预览修改本地或数据库资产"):return
	print("PASS: 背包 +9 版本 ",version," 真实战报、资料及原节点恢复")

func check_paged_preview(saved:Dictionary):
	# 与 flow 的分页边界一致，只扩展客户端副本，绝不提交展示用实例。
	var original:Array=ui.team.cards
	var crown:Dictionary=ui.R.find(original,"version_id",105)
	ui.team.cards=original.filter(func(c):return c.id!=crown.id).duplicate(true)
	for i in 6:
		var extra:Dictionary=original[0].duplicate(true)
		extra.id=1000000+i
		ui.team.cards.append(extra)
	ui.team.cards.append(crown)
	ui.show_tab(2)
	var bag=ui.page.find_child("Bag",true,false)
	var search=bag.find_child("BagSearch",true,false)
	query_bag(search,"梅西")
	await process_frame
	await touch("下一页",bag)
	await touch("选择卡片 #%d"%crown.id,bag)
	var state:=[ui.selected,ui.bag_query,ui.bag_filter,ui.offset]
	if not check(ui.offset==18 and ui.bag_filter==1,"预览分页边界没有定位到第二页可用卡"):return
	await press_node(bag,"SkillPreviewButton")
	var popup=ui.layer.find_child("SkillPreview",true,false)
	await press_node(popup,"PlaySkillButton")
	var view=ui.page.find_child("Practice",true,false)
	if not check(view!=null and ui.Practice.has_preview(view.report,105),"第二页没有请求真实专属战报"):return
	view.set_process(false)
	await press_node(view,"PreviewBackButton")
	if not check(bag==ui.page.find_child("Bag",true,false) and popup==ui.layer.find_child("SkillPreview",true,false) and popup.is_visible_in_tree() and [ui.selected,ui.bag_query,ui.bag_filter,ui.offset]==state and search.text=="梅西","第二页预览返回丢失原节点或非零 offset"):return
	await press_node(popup,"ClosePreviewButton")
	ui.team.cards=original
	ui.show_tab(2)
	var remote:Dictionary=await ui.net.send("team")
	if not check(ui.team==saved and remote==saved,"分页展示副本泄漏至真实资产"):return
	if not check_music():return
	print("PASS: 第二页预览返回保留原节点、查询、筛选、选卡和 offset=18，展示副本未写库")

func check_live_report(view,version:int,label:String):
	var report:Dictionary=view.report.duplicate(true)
	if not check(view.drill and view.preview_version==version and view.back_label==label and ui.Practice.has_preview(report,version),"真实 Go 战报未通过 has_preview 或预览模式错误"):return
	if not check(report.seed==(2 if version==105 else 2338),"专属演练不是固定种子"):return
	var actor:=6 if version==105 else 1
	var first:Dictionary={}
	var previous:Dictionary={}
	for i in range(1,report.events.size()):
		var event:Dictionary=report.events[i]
		if event.actor==actor and not event.skill.is_empty():
			first=event
			previous=report.events[i-1]
			break
	if not check(not first.is_empty() and first.ms==(375283 if version==105 else 4391335) and first.kind==("shot" if version==105 else "intercept") and first.skill==report.players[actor].skill,"首次专属事件与真实固定战报不符：%s"%first.get("ms")):return
	var cast:float=first.ms/1000.0
	var start:float=lerpf(previous.second,first.second,Motion.CHARGE_START*0.75) if version==105 else first.second-45.0
	if not check(is_equal_approx(view.preview_start,start) and view.elapsed>=start and view.elapsed<cast,"预览没有从首次技能前开始：%s"%[[start,view.preview_start,view.elapsed,cast]]):return
	await press_node(view,"ReplaySkillButton")
	var initial:Dictionary=view.pitch.frame.duplicate(true)
	if not check(view.elapsed==start and view.index>=0 and view.speed==1 and not view.paused,"重播技能未回到准备阶段"):return
	if version==105:
		await check_crown_status(view,cast)
		if failed:return
		await check_live_miss(view)
		if failed:return
		var outcome:Dictionary=report.events[report.events.find(first)+1]
		for stage in ["flight","charge"]:
			var frame:=seek(view,lerpf(previous.ms/1000.0,cast,0.6) if stage=="charge" else (first.ms+outcome.ms)/2000.0)
			if not check(frame.fx.get("effect")=="blue_white_crown" and frame.fx.get("stage")==stage and frame.fx.get("actor")==6,"蓝白加冕蓄力或球路与事件不符"):return
			await capture("crown-"+stage)
	else:
		var frame:=seek(view,cast)
		if not check(frame.fx.get("effect")=="red_black_soul" and frame.fx.get("actor")==1,"红黑之魂没有真实拦截演出"):return
		for target in 7:
			var buff:Dictionary={} if frame.out.has(target) else {1:6,3:6}
			var suppression:bool=frame.statuses.any(func(s):return s.target==target+7 and s.kind=="shot_chance" and s.percent==-8 and s.end==first.second+300)
			if not check(frame.totals.get(target,{})==buff and suppression==not frame.out.has(target+7),"红黑之魂缺少双方完整状态"):return
		await capture("preview-red-black")
	if failed:return
	var frozen:=seek(view,cast)
	var cursor:=display_cursor(view)
	await press_node(view,"PauseButton")
	view.advance(1.0)
	if not check(view.paused and view.elapsed==cast and view.pitch.frame==frozen,"暂停未冻结真实预览"):return
	await press_node(view,"SpeedButton")
	if not check(view.speed==2 and view.pitch.frame==frozen,"暂停倍速改变画面"):return
	await press_node(view,"PauseButton")
	view.advance(0.1)
	var at:float=view.elapsed
	var doubled:Dictionary=view.pitch.frame.duplicate(true)
	if not check(is_equal_approx(display_cursor(view),cursor+9.0) and doubled==seek(view,at),"二倍速与相同时间采样不确定"):return
	await press_node(view,"SpeedButton")
	if not check(view.speed==4,"预览缺少四倍速"):return
	await press_node(view,"SpeedButton")
	if not check(view.speed==1,"预览倍速没有循环回一倍"):return
	await press_node(view,"ReplaySkillButton")
	if not check(view.report==report and view.elapsed==start and view.speed==1 and not view.paused and view.pitch.frame==initial,"重播改变战报或没有确定性复位"):return
	if not check(seek(view,cast)==frozen,"重播没有复现同一技能与状态"):return
	if not check_music():return
	print("PASS: 真实预览 ",version," has_preview、暂停倍速、确定性重播")

func check_crown_status(view,cast:float):
	var report:Dictionary=view.report
	var frame:=seek(view,cast)
	if not check(frame.statuses.size()==7 and frame.totals.size()==7,"蓝白加冕首次出脚必须全队含门将生效"):return
	for target in 7:
		if not check(frame.totals.get(target,{})=={0:4},"全队进攻 +4% 不能遗漏门将或叠加"):return
	var note=view.find_child("PreviewStatus",true,false)
	if not check(note is Label and note.text.contains("95%") and note.text.contains("13") and note.text.contains("15:00"),"射正、条件进球或倒计时文案缺失"):return
	await capture("crown-status")
	var refreshed:=0
	if not check(report.get("status_ms",[]).size()==report.statuses.size(),"状态与毫秒区间数量不符"):return
	for i in report.statuses.size():
		var status:Dictionary=report.statuses[i]
		var span:Array=report.status_ms[i]
		if status.source!=6 or status.target!=0 or span[1]==5400000 or span[1]>=span[0]+900000:continue
		var prior:float=(span[1]-1)/1000.0
		var before:=seek(view,prior)
		var after:=seek(view,span[1]/1000.0)
		for target in 7:
			if not check(before.totals.get(target,{})=={0:4} and after.totals.get(target,{})=={0:4},"真实重复发动叠加或丢失团队状态"):return
		var duration:=ceili(minf(900,5400-span[1]/1000.0))
		if not check(before.status_ms.size()==7 and before.status_ms.all(func(t):return t==span) and after.status_ms.size()==7 and after.status_ms.all(func(t):return t[0]==span[1]),"刷新边界毫秒区间错位"):return
		if not check(after.statuses.size()==7 and after.statuses.all(func(s):return s.source==6 and s.start==status.end),"刷新时未替换旧区间"):return
		var expected:="%02d:%02d"%[duration/60,duration%60]
		if not note.text.contains(expected):countdown_errors.append("%d ms 应为 %s，实际 %s"%[span[1],expected,note.text])
		var remaining:=ceili(minf(5400,span[0]/1000.0+900)-prior)
		seek(view,prior)
		if not check(note.text.contains("%02d:%02d"%[remaining/60,remaining%60]),"真实战报倒计时泄露未来刷新点"):return
		refreshed+=1
	if not check(refreshed>0,"固定真实战报没有覆盖状态刷新"):return
	seek(view,5400)
	if not check(view.pitch.frame.statuses.is_empty(),"终场不应残留预览状态"):return
	print("真实 Go 蓝白加冕状态刷新 ",refreshed," 次，全队含门将不叠加，倒计时异常数 ",countdown_errors.size())

func check_live_miss(view):
	var events:Array=view.report.events
	var shot_index:=events.find_custom(func(e):return e.get("ms")==4804471)
	if not check(shot_index>=0 and events[shot_index].kind=="shot" and events[shot_index+1].ms==4805032 and events[shot_index+1].kind=="miss" and events[shot_index+2].ms==4828032 and events[shot_index+2].kind=="goal_kick","固定射偏重启链错误"):return
	var kick:Dictionary=events[shot_index+2]
	var flying:=seek(view,4804.8)
	var missed:=seek(view,4805.032)
	var dead:=seek(view,4816.532)
	if not check(flying.ball.x<missed.ball.x and missed.ball==Motion.project([1000,200]) and dead.ball==Motion.project([(1000+kick.ball[0])/2.0,(200+kick.ball[1])/2.0]) and missed.carrier==-1 and dead.carrier==-1,"射偏球路倒飞或提前交给门将"):return
	if not check(missed.poses[7].hold==0 and dead.poses[7].hold==0 and dead.poses[7].dive==0 and view.action.text.contains("射偏出界"),"射偏被表现为扑救抱球"):return
	await capture("crown-miss")
	var restart:=seek(view,4828.032)
	var release:Dictionary=events[shot_index+3]
	if not check(kick.actor==7 and release.ms==kick.ms and release.kind=="pass_start" and release.actor==7 and restart.carrier==-1 and restart.ball==Motion.project(kick.positions[7]) and view.action.text.contains("门将球门球"),"门将球门球没有衔接重启"):return
	print("PASS: 真实射偏与门将同毫秒重启出球")

func check_album_preview(saved:Dictionary):
	await touch("球员图鉴",ui.page)
	await album_search("梅西(世界冠军)")
	if not check_album_page([105]):return
	await touch("查看版本 #105",ui.layer)
	var detail=ui.layer.find_child("AlbumDetail",true,false)
	var album=detail.get_parent()
	if not check(has_label(detail,"蓝白加冕"),"图鉴新版本详情缺失"):return
	await press_node(detail,"CrownDrillButton")
	var view=ui.page.find_child("Practice",true,false)
	if not check(view!=null,"图鉴蓝白加冕入口没有启动预览"):return
	view.set_process(false)
	if not check(view.preview_version==105 and view.back_label=="返回图鉴" and ui.Practice.has_preview(view.report,105),"图鉴使用错误的预览或返回标签"):return
	await press_node(view,"PreviewBackButton")
	if not check(is_instance_valid(detail) and detail.is_visible_in_tree() and detail.get_parent()==album and ui.team==saved,"图鉴返回未恢复原详情或改变资产"):return
	await touch("返回图鉴",ui.layer)
	if not check_album_page([105]):return
	if not check(album.search.text=="梅西(世界冠军)","图鉴预览丢失搜索"):return
	await touch("关闭图鉴",ui.layer)
	if not check_music():return
	print("PASS: 图鉴 #105 真实预览返回原详情及筛选")
