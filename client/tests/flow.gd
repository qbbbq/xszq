extends SceneTree

# Keep shared playback dependencies alive until this test entry point exits.
const Playback=preload("res://practice.gd")

const SOURCE_VERSIONS=926
const RUNTIME_VERSIONS=SOURCE_VERSIONS+7+1 # 日本队七个版本及商城橙卡 C 罗

var ui
var failed := false
var soundtrack:AudioStreamPlayer
var last_music_time:=0.0
var finished_tracks:=0

func check_music() -> bool:
	if not check(is_instance_valid(soundtrack) and ui.music.player==soundtrack and soundtrack.playing and not soundtrack.stream_paused,"音乐被中断或播放器被替换"):return false
	var players:Array=ui.find_children("*","AudioStreamPlayer",true,false)
	players=players.filter(func(p):return not p.is_in_group(&"match_sound"))
	players.erase(ui.layer.get_node_or_null("FriendlyReward/FriendlySound"))
	if not check(players==[soundtrack] and ui.music.toggle.is_visible_in_tree(),"背景音乐重叠或开关不可见"):return false
	var t:=soundtrack.get_playback_position()
	if not check(t>=last_music_time and soundtrack.stream.resource_path==ui.music.tracks[finished_tracks%5],"切换界面不应重新播放或换歌"):return false
	last_music_time=t
	return true

class OfflineNetwork:
	extends "res://network.gd"
	var requests:=[]
	func send(path:String,data:Dictionary={},_key:="") -> Dictionary:
		requests.append([path,data.duplicate(true)])
		if path=="contests/friendly-daily":return {"played":499,"limit":500,"reset_in":600,"pending":false}
		if path=="friendly/reward":return {"state":"idle","vouchers":0}
		if path=="contests/start":return {"status":409,"error":"离线测试到开赛请求为止"}
		if path=="nations":return {"season":null,"now":1000,"teams":[]}
		if path=="contests/league":return {"season_id":1,"message":"联赛报名","schedule":"北京时间\n报名：周一至周五\n首轮开赛：周六 09:00\n预计结束：周六 23:30\n结果公布：周日 00:00"}
		if path=="contests/preview":
			return {"id":1,"clubs":["主队","客队"],"shapes":["321","321"],"ratings":[100,100],
				"rules":{"left":{"slots":[]},"right":{"slots":[]}}}
		return {"status":404,"error":"演练接口不可用"}

func check(ok: bool, message: String) -> bool:
	if not ok:
		failed = true
		push_error(message)
		quit(1)
	return ok

func _initialize():
	_run.call_deferred()

func finish_flow():
	await preload("res://tests/scene_cleanup.gd").close(self,ui)
	soundtrack=null
	quit(1 if failed else 0)

func test_port(value:String) -> int:
	if value.length()>5 or not value.is_valid_int():return 0
	var port:=int(value)
	return port if port>0 and port<=65535 and port!=8080 and port!=18080 else 0

func check_shearer(snapshot:Dictionary) -> bool:
	var p:Dictionary=snapshot.players[0]
	var worn:Dictionary=ui.R.find(snapshot.cards,"player_id",p.id)
	if not check(p.version_id==201 and worn.get("version_id")==201 and worn.level==8,"希勒未佩戴同版 +8 卡"):return false
	if not check(p.skill=="纽卡之子" and p.skill_level==9 and p.skill_status=="implemented" and not p.skill_active,"希勒 +8 不应激活 +9 技能"):return false
	# LV1 无成长加成；同版 +8 逐项取 16% 并四舍五入后再求综合。
	if not check(p.growth_level==1,"希勒初始等级异常"):return false
	var expected:={"base_stats":[123,44,90,96,29],"card_bonus":[20,7,14,15,5],"gear_bonus":[8,0,3,4,0],"stats":[151,51,107,115,34]}
	for field in expected:
		if not check(p[field].size()==5,"希勒五维长度错误："+field):return false
		for i in 5:
			if not check(p[field][i]==expected[field][i],"希勒 %s 期望 %s，实际 %s"%[field,expected[field],p[field]]):return false
	return true

func _run():
	for unsafe_port in ["", "8080", "18080", "08080", "0", "65536", "bad"]:
		if not check(test_port(unsafe_port)==0,"联调不应接受端口："+unsafe_port):return
	if not check(test_port("52001")==52001,"正常联调端口被拒绝"):return
	print("PASS: 联调端口隔离")
	var rules = load("res://roster.gd")
	if not check(rules != null, "缺少阵容规则"): return
	var cards := []
	for id in range(1,7):
		cards.append({"id":id, "version_id":102 if id == 2 else 101, "level":2 if id == 3 else 1, "locked":id == 4, "player_id":42 if id == 5 else null})
	if not check(rules.materials(cards,cards[0]) == [cards[5]], "材料筛选错误"): return
	if not check(rules.materials(cards,{}).is_empty(), "空选择不应匹配材料"): return
	if not check(rules.materials(cards,cards[4]).is_empty(), "已佩戴卡不能强化"): return
	print("PASS: 同版材料筛选")
	if not check(rules.has_method("collected_versions"),"缺少图鉴持有判定"):return
	var bodies:=[{"version_id":101.0},{"version_id":201.0,"starter":false}]
	var held:=[cards[0],cards[0],{"version_id":102.0,"locked":true},{"version_id":103.0,"player_id":42}]
	if not check(rules.collected_versions(bodies,held)=={101:true,102:true,103:true,201:true},"图鉴必须包括替补、锁定和佩戴卡且按版本去重"):return
	if not check(rules.collected_versions([],[])=={},"失去所有实例不应保留收集进度"):return
	print("PASS: 球员和卡片按当前持有版本合并")
	if not check(rules.has_method("profile_for"),"图鉴缺少空资料保护"):return
	for profiles in [null,{}, {"104":null}]:
		if not check(rules.profile_for(profiles,104).is_empty(),"空版本资料必须视为缺失"):return
	var sample = JSON.parse_string('{"card_id":14}')
	if not check(JSON.stringify(rules.action_payload(sample))=='{"card_id":14}',"Go 接口要求整数 ID"):return
	if not "--live" in OS.get_cmdline_user_args():
		await check_offline_red_black()
		await finish_flow()
		return
	# 不允许联调脚本回退到游戏启动器的数据库。
	var port:=test_port(OS.get_environment("CLUB_TEST_PORT"))
	if not check(port!=0,"缺少独立联调端口，请运行 TestGodotFlow"):return
	var scene = load("res://main.tscn")
	if not check(scene != null, "缺少主界面"): return
	ui = scene.instantiate()
	if not check("music_settings_path" in ui,"登录页缺少独立背景音乐设置"):return
	ui.music_settings_path=""
	root.add_child(ui)
	ui.net.address="http://127.0.0.1:%d/v1/"%port
	await process_frame
	await capture("login")
	soundtrack=ui.music.player
	soundtrack.finished.connect(func():
		finished_tracks+=1
		last_music_time=0.0)
	if not check_music():return
	await touch("关闭音乐")
	if not check(soundtrack.stream_paused,"登录页不能关闭音乐"):return
	await capture("music-muted")
	await touch("开启音乐")
	if not check_music():return
	var preview := "--lineup-a" in OS.get_cmdline_user_args()
	var registration:="体验 A 版阵容" if preview else "注册俱乐部"
	await touch("进入俱乐部")
	if not check(has_label(ui.page,"请输入账号") and ui.team.is_empty() and not ui.busy,"登录页未在表单中提示缺失账号"):return
	await touch(registration)
	if failed:return
	var hint:="初始阵容：7 名首发，4 名替补" if preview else "初始阵容：7 名首发"
	if not check(has_label(ui.page,hint) and ui.page.find_child("Password",true,false).secret,"注册阵容说明或密码遮蔽缺失"):return
	await capture("register-a" if preview else "register")
	var user = "coach" + Crypto.new().generate_random_bytes(8).hex_encode()
	var password = Crypto.new().generate_random_bytes(12).hex_encode()
	fill("Username",user)
	fill("Password",password)
	await touch("创建并进入")
	if not check(has_label(ui.page,"请输入经理人昵称") and not ui.busy,"注册缺失字段没有明确提示"):return
	await touch("返回登录")
	if not check_login(user):return
	await touch(registration)
	if not check(ui.page.find_child("Username",true,false).text==user and ui.page.find_child("Password",true,false).text=="","切换到注册后账号或密码状态异常"):return
	fill("Manager","冠军教头" if preview else "金牌教练")
	fill("Club","北城竞技" if preview else "海港联队")
	fill("Password","测".repeat(25))
	await touch("创建并进入")
	if not check(has_label(ui.page,"密码不能超过 72 字节，请缩短后重试") and ui.team.is_empty(),"注册未按 UTF-8 字节检查长度"):return
	fill("Password",password)
	await touch("创建并进入")
	if failed:return
	if not check_music():return
	if preview:
		if not check(ui.team.get("players",[]).size()==11 and ui.tab==1,"A 版注册未进入阵容"):return
		if not check_shearer(ui.team):return
		await capture("lineup-a")
		await touch("技能详情")
		if not check(confirm_contains_text("纽卡之子") and confirm_contains_text("冷却 50 分钟") and confirm_contains_text("射正 +10") and confirm_contains_text("未激活"),"希勒正式技能说明错误"):return
		await capture("skill-detail")
		await check_drill()
		if failed:return
		await touch("比赛")
		var opening=ui.page.find_child("Practice",true,false)
		if not check(opening!=null and not opening.report.players[6].active and opening.report.players[6].stats[0]==151,"从阵容开赛没有带入希勒强化和装备"):return
		if not check(opening.speed==0.5,"阵容开赛未默认半速"):return
		for rate in [1,2,4]:
			await touch("倍速")
			if not check(opening.speed==rate,"开赛倍速异常：%d"%rate):return
		if not check(opening.report.players[6].skill_rule==ui.team.players[0].skill_rule,"比赛与阵容的技能配置不一致"):return
		opening.set_process(false)
		# 希勒佩戴 +8 卡未达到 +9 门槛，不能借用旧重甲骑兵特效。
		for attempt in 3:
			if opening.report.events.any(func(e):return e.kind=="shot" and e.actor==6):break
			var another:Dictionary=await ui.net.send("practice")
			if not check(ui.Practice.playable(another),"抽查技能时没有返回可播放战报"):return
			opening.report=another
		if not check(not opening.report.events.any(func(e):return e.actor==6 and e.skill!=""),"描述技能不应进入比赛事件"):return
		var checked_shot:=false
		for i in range(1,opening.report.events.size()):
			var shot:Dictionary=opening.report.events[i]
			if shot.kind!="shot" or shot.actor!=6:continue
			for part in [0.6,0.94]:
				opening.index=i
				opening.elapsed=lerpf(shot.ms,opening.report.events[i+1].ms,part)/1000.0
				opening.update_frame()
				var fx:Dictionary=opening.pitch.frame.fx
				if not check(fx.get("effect")!="heavy_cavalry","描述技能错误播放旧专属演出"):return
				await capture("shot-start" if part<0.69 else "shot-flight")
			print("PASS: 希勒普通射门，无旧技能，比赛秒 ",shot.second)
			checked_shot=true
			break
		if not check(checked_shot,"连续四场未抽查到希勒射门"):return
		await touch("返回主城")
		await touch("球队阵容")
		var sub = ui.team.players[10]
		var forward = ui.team.players[0]
		if not check(ui.page.find_children("Starter*","Button",true,false).size()==7 and ui.page.find_children("Bench*","Button",true,false).size()==4,"首发替补数量不符"):return
		if not check(stat(0)==151 and stat(4)==34 and not forward.skill_active,"希勒面板必须来自服务端"):return
		await touch("属性明细")
		await capture("lineup-a-stats")
		await touch("关闭")
		await touch("球鞋槽")
		await touch("卸下球鞋")
		if not check(stat(0)==143 and ui.team.players[0].stats[0]==143,"卸鞋后数值错误"):return
		await touch("球鞋槽")
		await touch("穿戴球鞋")
		await touch("勋章槽")
		if not check(has_label(ui.notice,"暂未开放") and stat(0)==151 and ui.layer.get_child_count()==0,"勋章应停用"):return
		await touch("强化卡槽")
		await touch("卸下强化卡")
		if not check(stat(0)==131 and not ui.team.players[0].skill_active,"卸卡未同步技能及加成"):return
		await touch("强化卡槽")
		await touch("佩戴 +8")
		if not check(stat(0)==151 and not ui.team.players[0].skill_active,"重新佩戴未恢复"):return
		await touch("格雷戈里·库佩")
		if not check(stat(4)==136 and stat(0)==36,"切换守门员后面板未更新"):return
		await touch("手套槽")
		await capture("lineup-a-gloves")
		await touch("穿戴手套")
		if not check(stat(4)==145,"守门加成错误"):return
		await touch("技能详情")
		if not check(confirm_contains_text("里昂铁门") and confirm_contains_text("冷却 50 分钟") and confirm_contains_text("扑救成功率 +11"),"门将不应套用旧位置通用规则"):return
		await touch("关闭")
		print("PASS: 属性明细、穿脱球鞋、勋章停用、强化卡、技能激活及门将手套")
		await touch("前锋")
		var visible:Array=ui.page.find_children("Bench*","Button",true,false).map(func(btn):return btn.get_meta("instance_id"))
		if not check(visible==[int(sub.id)] and not actionable("下一页"),"前锋筛选只能显示已入队替补"):return
		await touch("罗西")
		if not check(ui.player_id==sub.id,"选人错误"):return
		await capture("lineup-a-sub")
		await check_album(true)
		if failed:return
		await touch("选择换下的首发")
		await touch("确认换人")
		if not check(ui.tactics.dirty() and not ui.team.players[10].starter and ui.team.players[0].starter,"换人应仅修改草稿"):return
		await capture("lineup-a-unsaved")
		await touch("保存阵容")
		if not check(ui.team.players[10].starter and not ui.team.players[0].starter,"换人未保存"):return
		await touch("所有")
		await capture("lineup-a-swap")
		await touch("返回")
		if not check_home():return
		await capture("home-a")
		await check_practice(true)
		if failed:return
		await touch("合成研究所")
		if not check(has_label(ui.page,"佩戴中"),"研究所没有标记已佩戴的希勒卡"):return
		await capture("lab-a")
		var worn:=rules.find(ui.team.cards,"player_id",forward.id) as Dictionary
		if not check(not worn.is_empty(),"找不到希勒已佩戴卡片"):return
		await touch("选择卡片 #%d"%worn.id)
		if not check(has_label(ui.notice,"请先卸下这张卡") and ui.selected==0 and not can_enhance(),"已佩戴卡不应进入强化槽"):return
		await touch("俱乐部")
		await touch("退出登录")
		if not check_login(user):return
		fill("Password",password)
		await touch("进入俱乐部")
		if not check_home():return
		await touch("球队阵容")
		if not check(ui.tab==1,"底栏阵容入口失效"):return
		if not check(ui.team.players[10].starter and ui.team.players[0].id==forward.id and not ui.team.players[0].starter,"重登后首发异常"):return
		await touch("格雷戈里·库佩")
		if not check(stat(4)==145 and ui.team.players[0].stats[0]==151 and not ui.team.players[0].skill_active,"重登后装备存档异常"):return
		await touch("卡片背包")
		if not check(ui.tab==2,"阵容到背包的导航异常"):return
		if not check(ui.page.find_child("BagSearch",true,false)!=null,"背包未加载搜索框"):return
		if not check(not has_label(ui.page,"佩戴中") and ui.page.find_child("BagCard%d"%worn.id,true,false)==null and ui.page.find_child("BagCheck%d"%worn.id,true,false)==null and bag_count()==13 and not actionable("卸下卡片"),"背包应整包隐藏佩戴中的希勒卡并移除卸下入口"):return
		await capture("bag-worn")
		await touch("可用")
		if not check(bag_count()==13 and ui.selected!=worn.id,"可用筛选仍含已佩戴卡或数量异常"):return
		await touch("使用球员卡")
		await touch("球队阵容")
		await touch("希勒")
		if not check(ui.player_id==forward.id and stat(0)==151,"首屏没有选中换下的希勒"):return
		await touch("下一页")
		if not check(ui.player_id==ui.team.players.back().id and stat(0)==158,"翻页后仍选中旧替补"):return
		if not check(ui.tactics.current.bench.size()==5 and ui.tactics.current.bench.back()==ui.player_id and not ui.page.find_child("Bench8",true,false) and not actionable("下一页"),"新增的第五名替补应独占末页"):return
		await capture("stadium-bench-page2")
		await touch("上一页")
		var first_sub:Dictionary=rules.find(ui.team.players,"id",ui.team.lineup.bench[0])
		if not check(ui.player_id==first_sub.id and stat(0)==first_sub.stats[0],"上一页没有切回保存顺序中的首名替补"):return
		await touch(ui.version(forward).name)
		await touch("强化卡槽")
		await touch("卸下强化卡")
		if not check(rules.find(ui.team.cards,"player_id",forward.id).is_empty() and not rules.find(ui.team.cards,"id",worn.id).is_empty(),"未能在阵容原入口卸下强化卡"):return
		await touch("卡片背包")
		if not check(ui.tab==2 and ui.page.find_child("BagCard%d"%worn.id,true,false)!=null and not actionable("分解"),"阵容卸下后强化卡未回到背包或残留分解入口"):return
		await touch("球员强化")
		await touch("球员分解")
		await touch("选择卡片 #%d"%worn.id)
		await touch("分解")
		if not check(confirm_contains(worn.id) and confirm_contains_text("800 金币"),"回包后单卡分解确认未显示实例与金币"):return
		await touch("取消")
		if not check(not rules.find(ui.team.cards,"id",worn.id).is_empty(),"取消单卡分解不应删除卡片"):return
		if not failed:print("PASS: A 版注册、首发、位置筛选、选人、替补换人、重登、背包、翻页切换")
		await finish_flow()
		return
	if not check(ui.team.get("players",[]).size()==7,"注册或首发异常"): return
	if not check_home():return
	await capture("home")
	await touch("礼包",ui.page)
	if not check(ui.tab==0 and has_label(ui.notice,"礼包暂未开放"),"礼包被图鉴入口遮挡"):return
	await check_album(false)
	if failed or not check_home():return
	await touch("球队阵容")
	if not check(ui.team.players.all(func(p):return p.skill_status=="none" and not p.skill_active) and ui.page.find_child("EmptySkill",true,false)!=null and not actionable("技能详情"),"普通初始七人应显示空技能槽"):return
	await touch("返回")
	await check_practice(false)
	if failed:return
	await touch("杯赛")
	if not check(ui.tab==0 and has_label(ui.notice,"杯赛暂未开放"),"杯赛提示缺失"):return
	for title in ["游戏交易所","交易"]:
		await touch(title)
		if not check(ui.layer.has_node("Exchange"),title+"未打开交易所"):return
		await touch("关闭",ui.layer)
	var old_coins=ui.page.find_child("HomeCoins",true,false)
	await touch("同步")
	if not check(not is_instance_valid(old_coins),"同步未刷新主城"):return
	if not check_home():return
	var destinations:={"合成研究所":3,"卡片背包":2,"球员强化":3}
	for entry in destinations:
		await touch(entry)
		if not check(ui.tab==destinations[entry],entry+" 导航失败"):return
		if entry=="合成研究所":
			var search=ui.page.find_child("LabSearch",true,false)
			if not check(search is LineEdit,"缺少研究所搜索栏"):return
			if not check(ui.selected==0 and has_label(ui.page,"请从下方选择一张球员卡强化或培养至 LV30") and lab_count()==13,"研究所初始主卡应为空"):return
			var cells=ui.page.find_children("LabCard*","Button",true,false)
			for i in cells.size():
				var rect:Rect2=cells[i].get_global_rect()
				var first:Rect2=cells[0].get_global_rect()
				var expected:=first.position+first.size*Vector2(i%6,i/6)
				if not check(rect.position.distance_to(expected)<1.0,"研究所排列不是每行六张"):return
			await capture("lab-empty")
			search.text="不存在的球员"
			search.text_changed.emit(search.text)
			if not check(lab_count()==0 and has_label(ui.page,"没有匹配的球员卡"),"搜索无结果状态异常"):return
			search.text="梅西"
			search.text_changed.emit(search.text)
			await process_frame
			if not check(lab_count()==13,"搜索未恢复梅西卡片"):return
			await touch("选择卡片 #%d"%ui.team.cards.back().id)
			if not check(has_label(ui.page,"缺少同版 +1 卡") and not can_enhance(),"不同版本被允许强化"):return
			await touch("移除主卡")
			if not check(actionable("球员分解") and actionable("球员合成"),"研究所缺少合成或分解页签"):return
		await touch("俱乐部")
		if not check_home():return
	await check_stadium()
	if failed:return
	await touch("体育场")
	if not check(ui.tab==1 and actionable("比赛"),"体育场未进入球队阵容"):return
	if not check(ui.team.cards.size()==13 and ui.tactics.current.bench.is_empty() and not ui.page.find_child("Bench7",true,false) and not actionable("下一页") and actionable("去招募"),"七名首发且背包有卡时替补席应为空"):return
	print("PASS: 主城账号与资源、好友提示、同步、建筑与底栏导航")
	await capture("lineup")
	await touch("去招募")
	if not check(ui.tab==2 and ui.bag_kind=="card","去招募应直接进入背包的球员卡页"):return
	var bag_search=ui.page.find_child("BagSearch",true,false)
	if not check(bag_search is LineEdit and bag_count()==13,"缺少金属背包搜索框或卡片列表"):return
	await capture("bag")
	query_bag(bag_search,"不存在的卡片")
	if not check(bag_count()==0 and ui.selected==0 and not actionable("分解") and not actionable("使用球员卡"),"搜索空列表时仍能操作旧卡"):return
	query_bag(bag_search,"时刻")
	if not check(bag_count()==1 and ui.selected==ui.team.cards.back().id,"按版本搜索未选择匹配实例"):return
	query_bag(bag_search,"#%d"%ui.team.cards[3].id)
	if not check(bag_count()==1 and ui.selected==ui.team.cards[3].id,"卡号搜索未精确匹配"):return
	await touch("同步")
	bag_search=ui.page.find_child("BagSearch",true,false)
	if not check(bag_count()==1 and ui.selected==ui.team.cards[3].id,"同步后丢失查询或已选卡片"):return
	query_bag(bag_search,"")
	var use_id:=int(ui.team.cards[1].id)
	var same_version_id:=int(ui.team.cards[0].id)
	var original_slots:Array=ui.team.lineup.slots.duplicate()
	await touch("选择卡片 #%d"%use_id)
	await touch("使用球员卡")
	if not check(not actionable("确认使用"),"用卡不应弹出确认"):return
	if not check(rules.find(ui.team.cards,"id",use_id).is_empty(),"消耗了错误实例"):return
	if not check(ui.team.players.size()==8 and ui.team.cards.size()==12 and ui.team.lineup.slots==original_slots and rules.find(ui.team.cards,"id",same_version_id).get("version_id")==ui.team.players.back().version_id,"只应消耗选定的同版卡且不自动上场"):return
	await click("球队阵容")
	var bench_ids:Array=ui.page.find_children("Bench*","Button",true,false).map(func(b):return b.get_meta("instance_id"))
	if not check(bench_ids==[int(ui.team.players.back().id)] and ui.tactics.current.bench==bench_ids and not actionable("去招募") and not actionable("下一页"),"确认使用一张卡后只能出现一名替补"):return
	ui.pick_player(ui.team.players.back().id)
	await click("选择换下的首发")
	await click("确认换人")
	if not check(ui.tactics.dirty() and not ui.team.players.back().starter and ui.team.players[6].starter,"换人前不得改动球队快照"):return
	if not check(ui.tactics.current.bench==[int(ui.team.players[6].id)] and ui.page.find_child("Bench7",true,false).get_meta("instance_id")==ui.team.players[6].id,"被换下的首发应立即显示在草稿替补席"):return
	await touch("保存阵容")
	if not check(ui.team.players.back().starter and not ui.team.players[6].starter and ui.team.cards.size()==12 and ui.team.players.size()==8,"保存只换人、不扣卡或新增球员"):return
	# 普通初始七人没有技能，招募后从实际有技能的球员进入演练。
	await touch(ui.version(ui.team.players.back()).name,ui.page)
	await touch("技能详情")
	if failed:return
	await check_drill()
	if failed:return
	await touch("球员强化")
	var main_id:=int(ui.team.cards[0].id)
	var material_id:=int(ui.team.cards[2].id)
	await touch("选择卡片 #%d"%main_id)
	if not check(has_label(ui.page,"100%") and can_enhance(),"未自动匹配副卡或显示实际概率"):return
	await touch("更换副卡")
	if not check(lab_count()==10,"副卡候选必须排除主卡和其他版本"):return
	await touch("选择卡片 #%d"%material_id)
	await touch("使用保护膜")
	if not check(ui.use_film and has_label(ui.page,"副卡  #%d"%material_id),"手选副卡或保护膜未生效"):return
	await touch("选择卡片 #%d"%main_id)
	if not check(has_label(ui.page,"副卡  #%d"%material_id),"重复点击主卡重置了指定副卡"):return
	# 模拟保留副卡后服务端重新下发同一批实例，页面重建不应改变消费目标。
	await ui.refresh()
	await process_frame
	if not check(has_label(ui.page,"副卡  #%d"%material_id) and ui.use_film,"同步后丢失指定副卡或用膜选择"):return
	await capture("upgrade")
	await touch("开始强化")
	if int(ui.version(ui.team.cards[0]).quality) in [1,7,2]:await touch("确认强化")
	if not check(ui.team.cards.size()==11 and ui.team.cards[0].level==2,"强化失败"): return
	if not check(ui.notice.has_node("EnhanceEffect"),"强化成功后未播放升星动画"):return
	if OS.get_environment("CLUB_SHOTS")!="":
		await create_timer(0.39).timeout
		await capture("enhance-live")
	if not check(rules.find(ui.team.cards,"id",material_id).is_empty() and ui.team.wallet.films==10 and has_label(ui.page,"85%"),"副卡消耗、保护膜或下一等级概率异常"):return
	if not check(ui.selected_material==ui.Lab.RESELECT_MATERIAL and has_label(ui.page,"请重选同版 +1") and not can_enhance(),"副卡消耗后不得自动替换或继续强化"):return
	var next_material:=int(ui.team.cards[1].id)
	await touch("选择同版材料")
	if not check(lab_count()==9,"副卡消耗后候选数量错误"):return
	await touch("选择卡片 #%d"%next_material)
	if not check(ui.selected==main_id and ui.selected_material==next_material and has_label(ui.page,"副卡  #%d"%next_material) and can_enhance(),"手动重选副卡后未恢复强化"):return
	await touch("卡片背包")
	await touch("前往强化")
	if not check(has_label(ui.page,"主卡  #%d"%main_id) and has_label(ui.page,"85%"),"从背包进入未带入所选卡"):return
	await touch("卡片背包")
	if not check(ui.tab==2 and ui.selected==main_id,"返回背包应保留选中主卡"):return
	print("PASS: 研究所搜索、版本限制、指定副卡、保护膜、强化概率与背包双向定位")
	await touch("佩戴强化卡")
	await touch("确认佩戴")
	if not check(ui.team.cards[0].player_id != null,"佩戴失败"): return
	await touch("退出登录")
	if not check_login(user):return
	await touch("注册俱乐部")
	fill("Password",password)
	fill("Manager","金牌教练")
	fill("Club","海港联队")
	await touch("创建并进入")
	if not check(has_label(ui.page,"账号已存在，请直接登录") and not ui.busy and ui.team.is_empty(),"重复注册没有给出可重试提示"):return
	await touch("返回登录")
	if not check_login(user):return
	var retry_field:LineEdit=ui.page.find_child("Password",true,false)
	fill("Password","invalid-test-input")
	await touch("进入俱乐部")
	if not check(has_label(ui.page,"账号密码错误或登录已失效") and ui.team.is_empty() and ui.net.token.is_empty() and not ui.busy,"登录失败未恢复表单"):return
	if not check(is_instance_valid(retry_field) and retry_field.editable and retry_field.is_visible_in_tree(),"原密码输入框无法重试"):return
	fill("Password",password)
	await touch("进入俱乐部")
	if not check(ui.team.cards[0].player_id != null,"重登后佩戴丢失"): return
	print("PASS: 表单校验、注册切换、密码清空、提交只读、重复注册及原表单重试")
	if not check_home():return
	await touch("卡片背包")
	var worn_card:Dictionary=rules.find(ui.team.cards,"id",main_id)
	if not check(ui.tab==2 and worn_card.get("player_id")!=null and bag_count()==10 and ui.page.find_child("BagCard%d"%main_id,true,false)==null and not actionable("卸下卡片"),"背包应隐藏佩戴卡且不提供卸下入口"):return
	await touch("球队阵容")
	var wearer:Dictionary=rules.find(ui.team.players,"id",worn_card.player_id)
	if not check(not wearer.is_empty(),"找不到佩戴强化卡的球员"):return
	await touch(ui.version(wearer).name)
	await touch("强化卡槽")
	await touch("卸下强化卡")
	var returned_card:Dictionary=rules.find(ui.team.cards,"id",main_id)
	if not check(not returned_card.is_empty() and returned_card.get("player_id")==null,"阵容原入口卸下强化卡失败"):return
	await touch("卡片背包")
	if not check(ui.tab==2 and ui.page.find_child("BagCard%d"%main_id,true,false)!=null and not actionable("分解"),"卸下后强化卡未回到背包或残留分解入口"):return
	await touch("球员强化")
	await touch("球员分解")
	await touch("选择卡片 #%d"%main_id)
	await touch("分解")
	if not check(confirm_contains(main_id) and confirm_contains_text("200 金币"),"分解确认未显示卡号与收益"):return
	await capture("lab-dismantle")
	await touch("取消")
	if not check(ui.team.wallet.coins==0 and ui.selected==main_id,"取消分解错误"):return
	await touch("分解")
	await touch("确认分解")
	if not check(ui.team.wallet.coins==200 and ui.team.cards.size()==10,"分解失败"): return
	await touch("俱乐部")
	if not check_home():return
	await capture("home-updated")
	await check_bag_pages()
	if not failed: print("PASS: 注册、首发、用卡、换人、强化、佩戴、重登、卸下、分解")
	await finish_flow()

func check_album_page(ids:Array,current:=1,pages:=1) -> bool:
	if failed:return false
	var cards:Array=ui.layer.find_children("AlbumCard*","Button",true,false).filter(func(b):return b.is_visible_in_tree())
	if not check(cards.size()==ids.size(),"图鉴应显示 %d 张，实际 %d 张"%[ids.size(),cards.size()]):return false
	for i in ids.size():
		if not check(cards[i].name=="AlbumCard%d"%ids[i] and cards[i].text=="查看版本 #%d"%ids[i],"图鉴第 %d 张应为版本 #%d"%[i+1,ids[i]]):return false
	if ids.is_empty():return check(has_label(ui.layer,"没有匹配的球员"),"图鉴未提示无匹配球员")
	if not check(has_label(ui.layer,"%d / %d"%[current,pages]),"图鉴页码错误"):return false
	for title in ["上页","下页"]:
		var disabled:bool=current==1 if title=="上页" else current==pages
		if not check(ui.layer.find_children("*","Button",true,false).any(func(b):return b.text==title and b.is_visible_in_tree() and b.disabled==disabled),"图鉴翻页按钮缺失或禁用状态错误："+title):return false
	return true

func album_search(value:String):
	var search=ui.layer.find_child("AlbumSearch",true,false)
	if not check(search is LineEdit and search.is_visible_in_tree() and search.editable,"缺少可输入的图鉴搜索框"):return
	search.text=value
	search.text_changed.emit(value)
	await process_frame

func check_album_detail(id:int,labels:Array,shot:String):
	await touch("查看版本 #%d"%id,ui.layer)
	if failed:return
	var detail=ui.layer.find_child("AlbumDetail",true,false)
	if not check(detail!=null,"未打开图鉴详情 #%d"%id):return
	for value in labels:
		if not check(has_label(detail,value),"图鉴详情 #%d 缺少：%s"%[id,value]):return
	if not shot.is_empty():await capture(shot)
	await touch("返回图鉴",ui.layer)
	if failed:return
	detail=ui.layer.find_child("AlbumDetail",true,false)
	check(detail==null or not detail.is_visible_in_tree(),"返回图鉴未关闭详情")

func requests_finished() -> bool:
	# 头像同步服务常驻网络节点，只有其下的 HTTPRequest 才是待释放请求。
	var deadline:=Time.get_ticks_msec()+10000
	while not ui.net.find_children("*","HTTPRequest",true,false).is_empty():
		if Time.get_ticks_msec()>=deadline:return false
		await process_frame
	return true

func check_stadium():
	if not check(actionable("体育场") and not actionable("训练场"),"左上建筑应为体育场"):return
	await touch("中心球场")
	var choices:Array=ui.layer.find_children("*","Button",true,false).map(func(b):return b.text)
	if not check(has_label(ui.layer,"赛事选择") and choices.size()==9 and choices.count("暂未开放")==5 and "进入联赛" in choices and "选择关卡" in choices and "关闭" in choices,"中心球场赛事入口异常"):return
	await capture("stadium")
	await touch("关闭",ui.layer)
	if not check(ui.tab==0 and ui.layer.get_child_count()==0,"关闭赛事选择未返回主城"):return
	await touch("赛事")
	var entries:Array=ui.layer.find_children("*","Button",true,false).map(func(b):return b.text)
	for title in ["友谊赛","每周联赛","玩家挑战赛","国家挑战赛","比赛记录"]:
		if not check(title in entries,"底栏赛事缺少"+title):return
	await touch("关闭",ui.layer)
	if not check(await requests_finished(),"关闭赛事后请求未释放"):return
	print("PASS: 中心球场赛事选择和底栏完整赛事入口")

func check_offline_red_black():
	# 用真实图鉴和详情按钮检查请求，离线时不连接启动器或读取玩家存档。
	ui=load("res://main.tscn").instantiate()
	ui.net.free()
	ui.net=OfflineNetwork.new()
	ui.music_settings_path=""
	root.add_child(ui)
	ui.team={"manager":"离线","club":"测试队","players":[],"cards":[],"wallet":{"vouchers":0,"coins":0}}
	ui.show_tab(0)
	await process_frame
	await check_stadium()
	if failed:return
	ui.net.token="offline"
	for title in ["匹配对手","进入联赛","选择关卡"]:
		await touch("中心球场")
		await touch(title,ui.layer)
		var buttons:Array=ui.layer.find_children("*","Button",true,false).filter(func(b):return b.is_visible_in_tree()).map(func(b):return b.text)
		if title=="匹配对手":
			if not check("开始友谊赛" not in buttons,"匹配后不应再次确认"):return
		elif title=="选择关卡":
			if not check("返回赛事" in buttons and has_label(ui.layer,"敬请期待"),"国家挑战赛休赛入口异常"):return
			await touch("返回赛事",ui.layer)
		elif not check("报名参赛" in buttons and "联赛荣誉室" in buttons,"未进入联赛"):return
		await touch("关闭",ui.layer)
	var daily:=["contests/friendly-daily",{}]
	var expected:=[daily,["contests/preview",{"kind":"friendly","opponent":0}],["contests/start",{"id":1}],daily,["contests/league",{}],daily,["nations",{}]]
	if not check(ui.net.requests==expected,"友谊赛匹配后直接开赛一次，联赛和国家挑战赛仅查询"):return
	ui.net.requests.clear()
	ui.tab=1
	var version:={"id":301,"player_id":301,"name":"马尔蒂尼","source_id":"马尔蒂尼","position":"DF","code":"web-301","quality":5}
	var profile:={"rating":104,"level":null,"country":"意大利","club":"传奇巨星","base_stats":[75,139,95,111,32],
		"skill_status":"implemented","preview_key":"red_black","portrait_file":"h171_100.png","source_id":"马尔蒂尼",
		"skill":"红黑之魂","skill_level":9,"skill_rule":{"id":"red_black_soul","trigger":"intercept","effect":"red_black_soul",
		"dedicated":true,"bonus":0,"direct_chance":35,"cooldown":900,"effects":[
			{"scope":"allies","exclude_keeper":false,"kind":"stat","stat":1,"percent":6,"seconds":900},
			{"scope":"allies","exclude_keeper":false,"kind":"stat","stat":3,"percent":6,"seconds":900},
			{"scope":"enemies","exclude_keeper":false,"kind":"shot_chance","stat":0,"percent":-8,"seconds":300}]}}
	var wire=JSON.parse_string(JSON.stringify(profile))
	var fx=load("res://skill_fx.gd")
	if not check(fx.red_black_description(fx.rule_for(wire))==fx.red_black_description(fx.rule_for(profile)),"JSON 数值解码后技能描述不一致，属性索引匹配：%s"%[wire.skill_rule.effects[0].stat in [1,3]]):return
	profile=wire
	ui.team={"players":[],"cards":[],"versions":[version,
		{"id":1000869,"player_id":301,"name":"马尔蒂尼(生涯)","source_id":"马尔蒂尼(生涯)","position":"DF","code":"web-1000869","quality":5}],"version_profiles":{"301":profile}}
	load("res://album.gd").new().render(ui)
	await open_red_black_drill()
	if failed:return
	if not check(ui.net.requests==[["red-black-drill",{}]],"图鉴应仅请求 POST /v1/red-black-drill，使用空对象"):return
	if not check_red_black_detail():return
	if not check(ui.face_texture(profile).resource_path.ends_with("/h171_100.png"),"后卫头像应由资料决定"):return
	var lineup=load("res://lineup.gd").new()
	ui.page.add_child(lineup)
	lineup.app=ui
	lineup.bold_font=ui.bold_font
	lineup.board=Control.new()
	lineup.add_child(lineup.board)
	var player:=profile.duplicate(true).merged({"id":99,"version_id":301,"skill_active":true,"stats":profile.base_stats})
	ui.team.cards=[{"player_id":99,"level":9,"version_id":301}]
	lineup.card(player,4,lineup.SLOTS[4])
	if not check(has_label(lineup,"+9"),"新后卫的同版佩戴等级未显示"):return
	await touch("返回图鉴",ui.layer)
	profile.skill_rule.erase("effects")
	await touch("查看版本 #301",ui.layer)
	if not check(has_label(ui.layer,"缺少技能规则，请更新服务端。"),"缺专属效果参数不能显示通用判定"):return
	if not check(not ui.layer.find_children("*","Button",true,false).any(func(b):return b.text=="红黑之魂演练" and b.is_visible_in_tree()),"缺专属效果不能暴露演练入口"):return
	profile.skill_rule=player.skill_rule
	lineup.picked=player
	lineup.skill_popup()
	if not check(has_label(ui.layer,"已激活") and confirm_contains_text("仅直接断球"),"已佩戴专属规则在阵容中显示错误"):return
	print("PASS: 红黑之魂专属演练入口、空请求及失败后保留详情")

func check_red_black_detail() -> bool:
	var detail=ui.layer.find_child("AlbumDetail",true,false)
	if not check(detail!=null and detail.is_visible_in_tree(),"未显示版本 #301 图鉴详情"):return false
	if not check(detail.find_children("*","Button",true,false).any(func(b):return b.text=="红黑之魂演练" and b.is_visible_in_tree() and not b.disabled),"版本 #301 详情缺少可用按钮：红黑之魂演练"):return false
	var labels:Array=detail.find_children("*","Label",true,false).filter(func(l):return l.is_visible_in_tree())
	for value in ["马尔蒂尼","版本 #301","未持有","评分 104","等级未知","意大利","红黑之魂","防守时 35% 概率直接断球","防守、身体 +6%","进攻机会 -8%","冷却 15 分钟","+9","试用规则","仅直接断球","改为传球或突破"]:
		if not check(labels.any(func(l):return l.text.contains(value)),"图鉴详情 #301 缺少："+value):return false
	for value in ["75","139","95","111","32"]:
		if not check(has_label(detail,value),"基础五维缺少："+value):return false
	return check(not labels.any(func(l):return l.text.contains("拦截判定 +0")),"红黑之魂不能显示通用拦截加成")

func open_red_black_drill():
	await album_search("马尔蒂尼")
	if not check_album_page([301,1000869]):return
	if not check(has_label(ui.layer,"筛选收集  0 / 2"),"版本 #301 不应计入持有进度"):return
	await capture("album-maldini")
	await touch("查看版本 #301",ui.layer)
	if failed or not check_red_black_detail():return
	await capture("red-black-detail")
	await touch("红黑之魂演练",ui.layer.find_child("AlbumDetail",true,false))

func check_red_black_drill():
	await open_red_black_drill()
	if failed:return
	if not check_music():return
	var view=ui.page.find_child("Practice",true,false)
	if not check(view!=null and view.drill and view.is_visible_in_tree(),"红黑之魂演练未进入回放"):return
	view.set_process(false)
	var report:Dictionary=view.report.duplicate(true)
	var extra_effect:=report.duplicate(true)
	extra_effect.players[1].skill_rule.effects.append({"percent":6,"seconds":10,"exclude_keeper":false})
	if not check(not ui.Practice.has_red_black_intercept(extra_effect),"演练不应接受缺少范围的额外效果"):return
	for kind in ["shot_chance","stat"]:
		var incomplete:=report.duplicate(true)
		incomplete.statuses=report.statuses.filter(func(s):return s.kind!=kind)
		if not check(not ui.Practice.has_red_black_intercept(incomplete),"演练战报缺少状态仍可播放："+kind):return
	if not check(report.get("seed")==2338 and report.players[1].get("skill")=="红黑之魂","专属演练应使用种子 2338 和红队 2 号的红黑之魂"):return
	if not check(report.events.any(func(e):return e.get("ms")==4391335 and e.actor==1 and e.kind=="intercept" and e.skill=="红黑之魂"),"缺少红队 2 号红黑之魂拦截"):return
	var statuses:Array=report.get("statuses",[]).filter(func(s):return s.source==1 and s.start==4391)
	var out:Array=report.incidents.filter(func(e):return e.kind!="yellow" and e.second<=4391).map(func(e):return int(e.player))
	if not check(out==[13,6] and statuses.size()==18 and statuses.all(func(s):return int(s.target) not in out),"两黄离场后不应获得增减益"):return
	for i in 7:
		for stat_id in [1,3]:
			if not check(statuses.any(func(s):return s.target==i and s.kind=="stat" and s.stat==stat_id and s.percent==6 and s.end==5291)==(i not in out),"红队 %d 号属性 %d 的 +6%% 增益错误"%[i+1,stat_id]):return
		if not check(statuses.any(func(s):return s.target==i+7 and s.kind=="shot_chance" and s.percent==-8 and s.end==4691)==(i+7 not in out),"蓝队 %d 号进攻机会 -8%% 错误"%(i+1)):return
	view.index=0
	view.elapsed=4391.335
	view.update_frame()
	var cursor:=display_cursor(view)
	var intercept:Dictionary=view.pitch.frame.duplicate(true)
	if not check(intercept.fx.get("effect")=="red_black_soul" and intercept.fx.get("actor")==1,"没有显示红队 2 号专属拦截特效"):return
	await capture("red-black-drill")
	await touch("关闭音乐")
	if not check(soundtrack.stream_paused and not view.paused,"关闭音乐不能暂停比赛"):return
	await touch("开启音乐")
	if not check_music():return
	await touch("暂停")
	view.advance(1.0)
	if not check(view.paused and view.elapsed==4391.335 and view.pitch.frame==intercept,"暂停没有冻结红黑之魂拦截"):return
	await touch("倍速")
	await touch("继续")
	view.advance(1.0)
	if not check(view.speed==2 and is_equal_approx(display_cursor(view),cursor+90) and statuses.all(func(s):return view.pitch.frame.statuses.has(s)),"二倍速下未保留双方红黑之魂状态"):return
	await capture("red-black-status")
	await touch("跳过")
	if not check(view.elapsed==5400 and view.pitch.frame.statuses.is_empty() and has_label(ui.page,"全场结束"),"跳过演练后未终场或残留状态"):return
	await touch("重播")
	if not check(view.report==report and view.elapsed==0 and view.index==1 and report.events[1].kind=="pass_start" and view.speed==1 and not view.paused and view.pitch.frame.statuses.is_empty(),"红黑之魂重播未复位或更改了战报"):return
	view.elapsed=4391.335
	view.update_frame()
	if not check(view.pitch.frame==intercept,"重播未复现技能拦截和双方状态"):return
	await touch("返回图鉴",view)
	if not check_music():return
	if failed or not check_red_black_detail():return
	await touch("返回图鉴",ui.layer)
	if not check_album_page([301,1000869]):return
	var search=ui.layer.find_child("AlbumSearch",true,false)
	if not check(search is LineEdit and search.text=="马尔蒂尼" and has_label(ui.layer,"筛选收集  0 / 2"),"退出专属演练后丢失马尔蒂尼搜索或持有进度"):return
	print("PASS: 红黑之魂拦截、双方状态、暂停倍速、跳过重播与图鉴详情恢复")

func check_album(preview:bool):
	var icon=ui.page.find_child("AlbumIcon",true,false)
	if not check(icon is TextureRect and icon.is_visible_in_tree() and icon.texture.resource_path=="res://assets/album.svg","礼包右边应显示图鉴图标"):return
	var icons=ui.page.find_children("*","Button",true,false).filter(func(b):return b.text=="球员图鉴")
	if not check(icons.size()==1 and icons[0].get_global_rect().has_point(icon.get_global_rect().get_center()) and icons[0].get_theme_stylebox("normal") is StyleBoxEmpty,"图鉴应只有一个透明入口"):return
	var saved:Dictionary=ui.team.duplicate(true)
	var lineup:=[ui.tab,ui.player_id,ui.bench_position,ui.offset]
	var progress:="当前收集  %d / %d"%[13 if preview else 9,RUNTIME_VERSIONS]
	var supreme:Array=saved.versions.filter(func(v):return v.quality==8).map(func(v):return int(v.id))
	supreme.sort()
	var first:=supreme.slice(0,12)
	var second:=supreme.slice(12,24)
	var messi:=[1000460,101,102,104,105,1000459,1000461,1000462,1000463,103]
	await touch("球员图鉴",ui.page)
	if failed:return
	if not check(has_label(ui.layer,progress),"图鉴收集进度应为："+progress):return
	await touch("传奇",ui.layer)
	await touch("后卫",ui.layer)
	await check_red_black_drill()
	if failed:return
	if not check(ui.team==saved and [ui.tab,ui.player_id,ui.bench_position,ui.offset]==lineup,"红黑之魂演练改变了球队资产或阵容选择"):return
	await touch("全部位置",ui.layer)
	if not check_album_page([301,1000869]):return
	await touch("全部品质",ui.layer)
	await album_search("希勒")
	await check_album_detail(201,["已持有" if preview else "未持有","前锋    元老  ·  版本 #201","纽卡之子","123"],"album-detail" if preview else "")
	await album_search("埃尔顿")
	await check_album_detail(1,["门将    绿色  ·  版本 #1","无技能","66"],"")
	await album_search("")
	if not check_album_page(first,1,78):return
	await capture("album-a" if preview else "album")
	await touch("下页",ui.layer)
	if not check_album_page(second,2,78):return
	if not preview:await capture("album-page2")
	await check_album_detail(second[0],["未持有",ui.R.find(saved.versions,"id",second[0]).name],"")
	if not check_album_page(second,2,78):return
	await touch("上页",ui.layer)
	if not check_album_page(first,1,78):return
	await touch("下页",ui.layer)
	if not check_album_page(second,2,78):return
	await album_search("梅西")
	if not check_album_page(messi):return
	if not check(has_label(ui.layer,progress) and has_label(ui.layer,"筛选收集  2 / 10"),"梅西同名异版收集进度错误"):return
	if preview:await capture("album-filter")
	await check_album_detail(104,["未持有","前锋    时刻  ·  版本 #104","天衣无缝","153"],"album-missing" if preview else "")
	if not check_album_page(messi):return
	var search=ui.layer.find_child("AlbumSearch",true,false)
	if not check(search is LineEdit and search.text=="梅西" and has_label(ui.layer,"筛选收集  2 / 10"),"返回图鉴丢失搜索条件或进度"):return
	await touch("传奇",ui.layer)
	if not check_album_page([101]):return
	await touch("后卫",ui.layer)
	if not check_album_page([]):return
	await touch("前锋",ui.layer)
	if not check_album_page([101]):return
	await touch("全部位置",ui.layer)
	if not check_album_page([101]):return
	await touch("优秀",ui.layer)
	if not check_album_page([]):return
	await touch("全部品质",ui.layer)
	if not check_album_page(messi):return
	await album_search("不存在的球员")
	if not check_album_page([]):return
	await touch("关闭图鉴",ui.layer)
	if failed:return
	search=ui.layer.find_child("AlbumSearch",true,false)
	if not check((search==null or not search.is_visible_in_tree()) and not has_label(ui.layer,progress) and actionable("球员图鉴"),"图鉴未关闭或未返回原页面"):return
	if not check([ui.tab,ui.player_id,ui.bench_position,ui.offset]==lineup,"图鉴改变了阵容选择、替补筛选或页码"):return
	if not check(ui.team==saved,"图鉴改变了球队快照"):return
	ui.team.erase("version_profiles")
	await touch("球员图鉴",ui.page)
	await album_search("梅西(时刻)")
	await check_album_detail(104,["缺少版本资料，请更新服务端。"],"")
	await touch("关闭图鉴",ui.layer)
	ui.team.version_profiles=saved.version_profiles
	if failed:return
	print("PASS: 球员图鉴收集进度、版本排序、分页、交叉筛选、详情及阵容隔离")

# 倍速作用于播放时间轴，亚秒动作的显示时长不同于比赛时间。
func display_cursor(view) -> float:
	var i:int=view.index
	var events:Array=view.report.events
	var part:=inverse_lerp(events[i].get("ms",0),events[i+1].ms,view.elapsed*1000.0)
	return lerpf(view.display_times[i],view.display_times[i+1],part)

func check_drill():
	var saved:Dictionary=ui.team.duplicate(true)
	await touch("技能演练")
	if failed:return
	if not check(confirm_contains_text("固定训练队") and confirm_contains_text("困惑"),"演练应明确说明使用测试规则"):return
	await capture("drill-guide")
	await touch("开始演练")
	var view=ui.page.find_child("Practice",true,false)
	if not check(view!=null and view.drill and view.report.has("statuses"),"缺少演练战报"):return
	view.set_process(false)
	var checked:={}
	for s in view.report.statuses:
		var key:String=s.kind
		if key=="stat":key="buff" if s.percent>0 else "debuff"
		if checked.has(key):continue
		view.index=0
		view.elapsed=s.start+minf(25,(s.end-s.start)*0.5)
		view.update_frame()
		if not check(view.pitch.frame.statuses.has(s),"缺少生效状态："+s.kind):return
		checked[key]=true
		await capture("drill-"+key)
	if not check(checked.size()==5,"演练未覆盖全部状态"):return
	var time:float=view.elapsed
	var cursor:=display_cursor(view)
	view.advance(0.2)
	var snapshot:Dictionary=view.pitch.frame.duplicate(true)
	await touch("倍速")
	view.elapsed=time
	view.update_frame()
	view.advance(0.1)
	if not check(is_equal_approx(display_cursor(view),cursor+9.0) and view.pitch.frame==snapshot,"二倍速回到同一时刻状态不一致"):return
	await touch("暂停")
	var frozen:Dictionary=view.pitch.frame.duplicate(true)
	view.advance(20)
	if not check(view.pitch.frame==frozen,"演练暂停未冻结"):return
	await touch("跳过")
	if not check(view.pitch.frame.statuses.is_empty(),"终场残留状态"):return
	await touch("重播")
	var initial:Array=view.report.statuses.filter(func(s):return s.start==0 and s.end>0)
	if not check(view.elapsed==0 and view.pitch.frame.statuses==initial,"演练重播状态异常"):return
	await touch("返回阵容")
	if not check(ui.tab==1 and saved==ui.team and actionable("比赛"),"退出演练改变资产或未返回阵容"):return
	print("PASS: 技能演练、增减益、困惑、眩晕、倒地、暂停重播与资产隔离")

func practice_stats(player:Dictionary,editor:Dictionary) -> Array:
	var expected:Array=player.stats.duplicate()
	if not ui.team.has("lineup"):return expected
	var line:Dictionary=ui.team.lineup
	var slot:=int(line.slots.find(player.id))+1
	var spot:Dictionary=ui.R.find(line.formation.slots,"slot_id",slot)
	if spot.is_empty():return []
	var profile:Dictionary=ui.R.find(editor.players,"id",player.id)
	var fit:int=ui.Tactics.fit(profile.positions,spot)
	# 练习队没有克制规则，先折算位置，再按各槽位的阵型加成向下取整。
	var fields:=["attack","defense","organization","physical","keeping"]
	for i in fields.size():
		var percent:=100
		for bonus in line.formation.bonuses:
			if bonus.scope in ["all",spot.zone] and bonus.stat==fields[i]:percent+=int(bonus.percent)
		var total:=0
		for key in ui.R.GROUPS[i]:
			total+=floori(roundi(player.attributes[key]*fit/100.0)*percent/100.0)
		expected[i]=float(roundi(total/3.0))
	return expected

func check_practice(preview:bool):
	var saved=ui.team.duplicate(true)
	var editor:Dictionary=await ui.net.send("lineup")
	if not check(editor.has("players"),"缺少球员擅长位置"):return
	await ui.start_practice()
	var view=ui.page.find_child("Practice",true,false)
	if not check(view!=null,"未进入练习赛"):return
	# process_frame 在 _process 前发出，等实际走表后再暂停。
	for i in 10:
		if view.elapsed>0:break
		await process_frame
	if not check(view.elapsed>0,"练习赛十帧内未自动播放"):return
	var report:Dictionary=view.report.duplicate(true)
	if not check(report.players.size()==14 and report.clubs[0]==ui.team.club and report.events.size()>40,"练习赛阵容或事件不完整"):return
	var broken:Dictionary=report.duplicate(true)
	broken.events[1].positions[4]=[100]
	if not check(not ui.Practice.playable(broken),"不应播放缺少纵坐标的战报"):return
	broken.events[1]=report.events[1].duplicate(true)
	broken.events[1].erase("skill")
	if not check(not ui.Practice.playable(broken),"不应播放缺少技能字段的战报"):return
	broken.events[1]=report.events[1].duplicate(true)
	broken.players[0].erase("name")
	if not check(not ui.Practice.playable(broken),"不应播放缺少球员姓名的战报"):return
	for player in ui.team.players:
		if not player.starter:continue
		var current=ui.R.find(report.players.slice(0,7),"id",player.id)
		var expected:=practice_stats(player,editor)
		if not check(not current.is_empty() and current.stats==expected,"首发或属性未同步：%s 预期 %s 实际 %s"%[player.id,expected,current.get("stats",[])]):return
	await touch("暂停")
	var frozen:float=view.elapsed
	var frozen_motion:Dictionary=view.pitch.frame.duplicate(true)
	await process_frame
	if not check(frozen>0 and view.elapsed==frozen and view.pitch.frame==frozen_motion,"暂停或自动播放异常"):return
	if not check(view.speed==0.5 and has_label(view.controls,"×0.5"),"比赛未默认半速"):return
	await touch("倍速")
	if not check(view.speed==1 and has_label(view.controls,"×1"),"未切换到原速"):return
	await touch("倍速")
	if not check(view.speed==2,"未切换到二倍速"):return
	await touch("继续")
	var before:=display_cursor(view)
	view.advance(8.0)
	if not check(is_equal_approx(display_cursor(view),before+720) and display_cursor(view)<800,"倍速计时不符"):return
	await capture("practice-a" if preview else "practice")
	await touch("跳过")
	var score:="%d : %d"%report.score
	if not check(has_label(ui.page,score) and has_label(ui.page,"全场结束"),"跳过未得到服务端比分"):return
	await capture("practice-result")
	view.set_process(false)
	await touch("重播")
	var opening_index:int=report.events.find_custom(func(e):return e.get("ms",0)>0)-1
	if not check(view.elapsed==0 and view.index==opening_index and view.speed==0.5 and not view.paused and view.report==report and has_label(ui.page,"0 : 0"),"重播未重置播放状态或改变了战报"):return
	view.index=0
	view.elapsed=frozen
	view.update_frame()
	if not check(view.pitch.frame==frozen_motion,"同一时刻重播动作不一致"):return
	var captured:={}
	for i in range(1,report.events.size()):
		var a:Dictionary=report.events[i-1]
		var b:Dictionary=report.events[i]
		var key:=""
		var progress:=0.5
		if a.kind=="save":
			key="spill" if a.detail=="spill" else ("save" if not captured.has("save") else ("save-left" if a.actor==0 else "save-right"))
			progress=0.17
		elif a.kind=="shot":
			key="shot"
			progress=0.4
		elif a.kind=="pass_start" and b.kind=="pass" and b.actor<7:
			var next:Dictionary=report.events[i+1]
			var receiver:=int(b.target)
			var motion=preload("res://match_motion.gd")
			var distance:float=motion.project(b.positions[receiver]).distance_to(motion.project(next.positions[receiver]))
			key="pass-run" if distance>4 else "pass"
		elif a.kind=="dribble":key="run"
		if key.is_empty() or captured.has(key):continue
		captured[key]=true
		view.elapsed=lerpf(a.get("ms",0),b.ms,progress)/1000.0
		view.update_frame()
		var state:Dictionary=view.pitch.frame
		if key.begins_with("pass"):
			if not check(view.action.text.contains("出球") and state.receiver==a.target and state.carrier==-1,"飞行时传球解说与接应人不符"):return
		if key.begins_with("save") and not check(view.action.text.contains(state.save_style+"抱稳") and state.carrier==a.actor and state.poses[int(a.actor)].hold>0,"门将尚未起身就已出球：%s"%[[report.seed,a.second,b.kind,b.second,view.elapsed,view.index,state.carrier,a.actor,view.action.text]]):return
		if key=="spill" and not check(view.action.text.contains(state.save_style+"脱手") and state.carrier==-1 and state.poses[int(a.actor)].hold==0,"脱手不能表现为抱稳"):return
		await capture("practice-"+key+("-a" if preview else ""))
		if key.begins_with("pass"):
			view.elapsed=b.ms/1000.0
			view.update_frame()
			var sprite:int=view.pitch.frame.poses[int(b.target)].sprite
			if not check(view.action.text.contains("传球") and view.pitch.frame.carrier==b.target,"接球人与解说错误"):return
			if key=="pass":
				if not check(sprite==view.pitch.Runner.TRAP,"静止接到传球时没有使用收臂停球"):return
				await capture("practice-trap"+("-a" if preview else ""))
			elif not check(sprite in view.pitch.Runner.RUN_COLUMNS,"移动接球缺少跑动帧"):return
	if not check(captured.has("pass") and captured.has("pass-run"),"未覆盖停球和移动接应"):return
	print("本场抽查动作：",captured.keys())
	view.index=0
	view.elapsed=0.0
	view.update_frame()
	for i in 241:
		view.advance(1.0)
		if view.index==report.events.size()-1 and not check(view.elapsed==5400,"已到终场事件但时钟未结束：seed=%d elapsed=%.15f"%[report.seed,view.elapsed]):return
	if not check(view.elapsed==5400 and has_label(ui.page,score) and actionable("重播"),"完整播放与跳过赛果不同"):return
	await touch("返回主城")
	if not check_home() or not check(saved==ui.team,"练习赛改变了球队"):return
	var unavailable:Dictionary=await ui.net.send("missing-test-route")
	if not check(unavailable.get("status")==404,"旧服务的纯文本 404 未保留"):return
	print("PASS: 7 对 7 真实首发、自动播放、暂停、倍速、跳过、全场重播与比分一致")

func check_login(user:String) -> bool:
	if not check_music():return false
	var username=ui.page.find_child("Username",true,false)
	var password=ui.page.find_child("Password",true,false)
	return check(ui.team.is_empty() and ui.net.token.is_empty() and username is LineEdit and username.text==user and password is LineEdit and password.secret and password.text.is_empty() and actionable("进入俱乐部") and not actionable("创建并进入"),"返回登录时未保留账号、清空密码或清理状态")

func query_bag(search:LineEdit,value:String):
	search.text=value
	search.text_changed.emit(value)

func bag_count() -> int:
	return ui.page.find_children("BagCard*","Button",true,false).size()

func actionable(title:String) -> bool:
	return ui.page.find_children("*","Button",true,false).any(func(b):return b.text==title and b.is_visible_in_tree() and not b.disabled)

func confirm_contains_text(value:String) -> bool:
	return ui.layer.find_children("*","Label",true,false).any(func(l):return l.text.contains(value))

func confirm_contains(id:int) -> bool:
	return confirm_contains_text("#%d"%id)

func check_bag_pages():
	# 用客户端副本构造演示账户没有的边界，绝不提交这些实例。
	var saved:Array=ui.team.cards
	ui.team.cards=saved.duplicate(true)
	while ui.team.cards.size()<21:
		var card:Dictionary=saved[0].duplicate()
		card.id=100000+ui.team.cards.size()
		card.locked=ui.team.cards.size()==18
		if ui.team.cards.size()==19:card.level=9
		ui.team.cards.append(card)
	ui.selected=0
	ui.show_tab(2)
	await process_frame
	if not check(bag_count()==18,"背包应每页显示18张卡"):return
	await touch("下一页")
	if not check(bag_count()==3 and ui.selected==100018 and not actionable("分解") and not actionable("前往强化"),"第二页未选中锁定卡或限制操作"):return
	await touch("选择卡片 #100019")
	if not check(actionable("前往强化") and not actionable("使用球员卡") and not actionable("分解"),"+9 卡应可进入研究所培养"):return
	await touch("前往强化")
	if not check(ui.selected==100019 and not can_enhance() and has_label(ui.page,"已达强化上限 +9"),"+9 卡不得继续强化"):return
	await touch("卡片背包")
	await touch("选择卡片 #100020")
	await touch("前往强化")
	if not check(ui.tab==3 and has_label(ui.page,"主卡  #100020"),"跨页主卡未带入研究所"):return
	await touch("卡片背包")
	if not check(ui.tab==2 and bag_count()==3 and ui.selected==100020 and has_label(ui.page,"2 / 2"),"从研究所返回未定位第二页实例"):return
	await touch("上一页")
	if not check(ui.selected==saved[0].id,"翻页仍选中不可见卡"):return
	await touch("已锁定")
	if not check(bag_count()==1 and ui.selected==100018,"锁定筛选漏掉后续页"):return
	ui.team.cards=[]
	ui.show_tab(2)
	if not check(ui.selected==0 and bag_count()==0 and has_label(ui.page,"背包里还没有球员卡") and not actionable("分解"),"空背包仍有可操作卡片"):return
	ui.team.cards=saved
	ui.show_tab(0)
	# 返回主城会异步加载经理人，退出前等请求节点释放。
	if not check(await requests_finished(),"返回主城后仍有未完成请求"):return
	print("PASS: 背包搜索、筛选、确认、跨页定位、锁定、满级与空列表")

func lab_count() -> int:
	return ui.page.find_children("LabCard*","Button",true,false).size()

func can_enhance() -> bool:
	return ui.page.find_children("*","Button",true,false).any(func(b):return b.text=="开始强化" and not b.disabled and b.is_visible_in_tree())

func has_label(parent:Node,value:String) -> bool:
	for label in parent.find_children("*","Label",true,false):
		if label.is_visible_in_tree() and label.text==value:return true
	return false

func check_home() -> bool:
	if not check_music():return false
	if not check(ui.tab==0 and not ui.team.is_empty(),"没有进入主城"):return false
	if not check(ui.stamina.energy>=0,"未同步服务端体能"):return false
	if not check(not has_label(ui.page,"首发 7 人    替补 %d 人"%(ui.team.players.size()-7)),"主城残留首发替补人数"):return false
	var expected:={
		"HomeManager":ui.team.manager, "HomeClub":ui.team.club,
		"HomeCoins":str(int(ui.team.wallet.coins)), "HomeVouchers":str(int(ui.team.wallet.get("vouchers",0))),
		"HomeStamina":"%d/20"%ui.stamina.energy,
		"HomeFriends":"经理人"
	}
	for key in ["HomeFilms","HomePlayers","HomeCards"]:
		if not check(not ui.page.find_child(key,true,false),"主城残留资源："+key):return false
	for key in expected:
		var label=ui.page.find_child(key,true,false)
		if not check(label is Label and label.is_visible_in_tree() and label.text==expected[key],"主城字段缺失或不符："+key):return false
	return true

func stat(index:int) -> int:
	var label=ui.page.find_child("Stat%d"%index,true,false)
	return int(label.text) if label else -1

func fill(field: String,value: String):
	var edit = ui.find_child(field,true,false)
	if check(edit != null,"找不到 "+field): edit.text=value

func touch(label: String,scope:Node=null):
	await click(label,true,scope)

func click(label: String, pointer:=false,scope:Node=null):
	if scope==null:scope=ui
	for b in scope.find_children("*","Button",true,false):
		if b.text == label and not b.disabled and b.is_visible_in_tree():
			if pointer:
				var point=b.get_global_rect().get_center()
				for down in [true,false]:
					var event:=InputEventMouseButton.new()
					event.position=point
					event.button_index=MOUSE_BUTTON_LEFT
					event.pressed=down
					root.push_input(event,true)
			else:b.pressed.emit()
			if ui.busy and label in ["进入俱乐部","创建并进入"]:
				for edit in ui.page.find_children("*","LineEdit",true,false):
					if not check(not edit.editable,"正在提交时输入框仍可编辑："+str(edit.name)):return
			await process_frame
			var deadline = Time.get_ticks_msec()+15000
			while ui.busy and Time.get_ticks_msec()<deadline: await process_frame
			check(not ui.busy,"超时："+label)
			await process_frame
			return
	check(false,"找不到可用按钮："+label)

func capture(key: String):
	if is_instance_valid(soundtrack) and not soundtrack.stream_paused and not check_music():return
	if DisplayServer.get_name()=="headless" or OS.get_environment("CLUB_SHOTS").is_empty(): return
	await process_frame
	await RenderingServer.frame_post_draw
	var image:=root.get_texture().get_image()
	if not check(image!=null and not image.is_empty(),"截图 viewport 为空："+key):return
	var err:=image.save_png(OS.get_environment("CLUB_SHOTS").path_join("club-"+key+".png"))
	check(err==OK,"截图写入失败："+key)
