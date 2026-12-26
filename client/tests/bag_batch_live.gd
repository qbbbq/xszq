extends "res://tests/flow.gd"

var port:=0
var password:=""
var fixture:Dictionary={}

func fx_int(key:String) -> int:
	return int(fixture.get(key,0))

func fx_ids(key:String) -> Array:
	var ids:Array=[]
	for value in fixture.get(key,[]):
		ids.append(int(value))
	return ids

func find_control(node_name:String,scope:Node=null) -> Control:
	if scope==null:scope=ui.page
	return scope.find_child(node_name,true,false) as Control

func find_button(title:String,scope:Node=null) -> Button:
	if scope==null:scope=ui.page
	for button in scope.find_children("*","Button",true,false):
		if button.is_visible_in_tree() and button.text==title:return button
	return null

func label_text(node_name:String,scope:Node=null) -> String:
	var target=find_control(node_name,scope)
	return target.text if target is Label else "<missing>"

func text_exists(scope:Node,value:String) -> bool:
	if not is_instance_valid(scope):return false
	for label in scope.find_children("*","Label",true,false):
		if label.is_visible_in_tree() and label.text.contains(value):return true
	return false

func hover_control(control:Control) -> bool:
	if not check(control!=null and control.is_visible_in_tree(),"悬停控件不可见"):return false
	var point:=control.get_global_rect().get_center()
	var motion:=InputEventMouseMotion.new()
	motion.position=point
	root.push_input(motion,true)
	for i in 8:
		await process_frame
		if root.gui_get_hovered_control()==control:return true
	var hovered=root.gui_get_hovered_control()
	return check(false,"热区不匹配：%s，实际 %s，父节点 %s，文本 %s"%[str(control.name),hovered,str(hovered.get_parent().name) if hovered and hovered.get_parent() else "无",str(hovered.text) if hovered is Button else ""])

func click_control(control:Control,require_hover:=true,require_enabled:=true):
	if not check(control!=null,"缺少可点击控件"):return
	if not check(control.is_visible_in_tree(),"控件不可见："+str(control.name)):return
	if require_enabled and control is Button:
		if not check(not control.disabled,"控件不可用："+str(control.name)):return
	if require_hover:
		if not await hover_control(control):return
	var point:=control.get_global_rect().get_center()
	for down in [true,false]:
		var event:=InputEventMouseButton.new()
		event.position=point
		event.button_index=MOUSE_BUTTON_LEFT
		event.pressed=down
		root.push_input(event,true)
	await process_frame
	await process_frame

func click_title(title:String,scope:Node=null,require_hover:=true):
	var target=find_button(title,scope)
	if not check(target!=null,"找不到按钮："+title):return
	await click_control(target,require_hover,true)

func click_named(node_name:String,scope:Node=null,require_hover:=true):
	var target=find_control(node_name,scope)
	if not check(target!=null,"找不到控件："+node_name):return
	await click_control(target,require_hover,true)

func wait_for_result(timeout_ms:=12000) -> bool:
	var deadline:=Time.get_ticks_msec()+timeout_ms
	while Time.get_ticks_msec()<deadline:
		await process_frame
		if not ui.busy and not bool(ui.get("bag_batch_busy")) and ui.layer.find_child("BagBatchResult",true,false)!=null:
			await process_frame
			return true
	return check(false,"等待批量结果弹窗超时")

func wallet_ready(max_frames:=600) -> bool:
	var window=null
	for i in 20:
		await process_frame
		window=ui.layer.find_child("WalletWindow",true,false)
		if window!=null:break
	if window==null:
		return check(false,"钱包窗口未打开")
	for i in max_frames:
		await process_frame
		if not is_instance_valid(window):break
		if not bool(window.get("loading")):
			await process_frame
			await process_frame
			return true
	return check(false,"钱包真实请求超时")

func inbox_ready(expected:int) -> bool:
	for i in 600:
		await process_frame
		var inbox=ui.layer.get_node_or_null("Inbox")
		if inbox and not inbox.loading:
			return check(inbox.rows.size()==expected,"当前页应有 %d 封消息"%expected)
	return check(false,"收件箱等待超时")

func api_call(method:int,path:String,body,key:String) -> Dictionary:
	var req:=HTTPRequest.new()
	req.timeout=8
	req.max_redirects=0
	root.add_child(req)
	var headers:=PackedStringArray(["Content-Type: application/json"])
	if ui.net.token!="":headers.append("Authorization: Bearer "+ui.net.token)
	if key!="":headers.append("Idempotency-Key: "+key)
	var payload:=""
	if body!=null:payload=JSON.stringify(body)
	var err:=req.request("http://127.0.0.1:%d/v1/%s"%[port,path],headers,method,payload)
	if err!=OK:
		req.queue_free()
		return {"status":0,"data":{}}
	var reply:Array=await req.request_completed
	req.queue_free()
	var parsed=JSON.parse_string(reply[3].get_string_from_utf8())
	var data:Dictionary=parsed if parsed is Dictionary else {}
	return {"status":int(reply[1]) if reply[0]==HTTPRequest.RESULT_SUCCESS else 0,"data":data}

func check_bag_present(id:int) -> bool:
	return check(find_control(("DismantleCard%d" if ui.tab==3 else "BagCard%d")%id) is Button,"列表缺少卡片 #%d"%id)

func check_bag_hidden(id:int) -> bool:
	return check(find_control(("DismantleCard%d" if ui.tab==3 else "BagCard%d")%id)==null,"卡片 #%d 应被隐藏"%id)

func open_dismantle() -> bool:
	var bag:=find_control("Bag")
	if not check(bag and not find_button("分解",bag) and not find_button("批量分解",bag) and not text_exists(bag,"分解"),"背包仍有分解或报价"):return false
	await click_title("球员强化",bag)
	await click_title("球员分解")
	return check(ui.tab==3 and find_control("Dismantle")!=null,"未进入研究所分解页")

func open_qualities(settled:=false) -> bool:
	await click_named("BagBatchDismantle")
	if failed:return false
	var green_count:=1 if settled else fx_int("expected_selected")
	var green_coins:=200 if settled else fx_int("expected_estimate")
	var locked:=fx_int("remaining_locked" if settled else "initial_locked_count")
	for row in [[1,green_count,green_coins,locked],[7,2,200,0],[2,1,100,0]]:
		var option:=find_control("BagBatchQuality%d"%row[0],ui.layer) as Button
		var summary:=find_control("BagBatchSummary%d"%row[0],ui.layer) as Label
		var expected:="可分解 %d 张　预计 %d 金币　锁定 %d 张"%[row[1],row[2],row[3]]
		if not check(option!=null and option.is_visible_in_tree() and not option.disabled,"品质按钮不可用：%d"%row[0]):return false
		if not check(summary!=null and summary.is_visible_in_tree() and summary.text==expected,"品质 %d 全包统计应为：%s"%[row[0],expected]):return false
	return true

func check_confirmation(quality:String,count:int,coins:int) -> bool:
	var summary:=label_text("BagBatchConfirmSummary",ui.layer)
	return check(summary.contains("分解 %d 张%s"%[count,quality]) and summary.contains("预计获得 %d 金币"%coins) and
		text_exists(ui.layer,"不可撤销"),"品质确认异常："+summary)

func check_cancelled() -> bool:
	return check(ui.layer.get_child_count()==0 and not ui.bag_batch_busy and int(ui.team.wallet.coins)==0 and
		ui.team.cards.size()==fx_int("initial_cards") and int(ui.team.get("unread_messages",0))==0,"取消后弹窗、金币、卡片或消息异常")

func open_wallet_from_home() -> bool:
	var entry=find_control("HomeWalletCoins")
	if not check(entry!=null,"缺少主城金币钱包入口"):return false
	await click_control(entry)
	if failed:return false
	if not await wallet_ready():return false
	var wallet=ui.layer.find_child("WalletWindow",true,false)
	return check(wallet!=null and label_text("WalletCoinsBalance",wallet)==str(fx_int("expected_coins")) and
		label_text("WalletReason0",wallet)=="批量分解 4 张球员卡" and
		label_text("WalletDelta0",wallet)=="+%d"%fx_int("expected_coins") and
		label_text("WalletSource0",wallet)=="分解球员卡" and
		label_text("WalletBalanceAfter0",wallet)=="余额 %d"%fx_int("expected_coins"),"钱包未显示批量分解余额、来源或流水")

func _run():
	for unsafe in ["", "8080", "18080", "08080", "0", "65536", "bad"]:
		if not check(test_port(unsafe)==0,"背包联调不应接受端口："+unsafe):return
	port=test_port(OS.get_environment("CLUB_TEST_PORT"))
	password=OS.get_environment("CLUB_TEST_PASSWORD")
	var raw:=OS.get_environment("CLUB_BAG_FIXTURE")
	var parsed=JSON.parse_string(raw)
	if not check("--live" in OS.get_cmdline_user_args() and port!=0 and not password.is_empty() and parsed is Dictionary,"必须使用隔离服务、临时账号和背包夹具"):return
	fixture=parsed
	if not check(DisplayServer.get_name()!="headless","背包批量实机联调需要真实图形窗口"):return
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
	if not check(int(ui.team.wallet.coins)==0 and int(ui.team.get("unread_messages",0))==0,"临时账号初始金币或消息非空"):return
	await touch("卡片背包")
	if failed:return
	if not check(ui.tab==2 and ui.layer.get_child_count()==0,"未进入卡片背包"):return

	var initial_visible:=fx_int("initial_visible")
	if not check(bag_count()==mini(18,initial_visible),"背包首屏数量异常：%d"%bag_count()):return
	if not check(text_exists(ui.page,"共 %d 张"%initial_visible),"全部筛选数量未排除佩戴及冻结卡"):return
	for id in [fx_int("initial_equipped"),fx_int("initial_listed")]:
		if not await check_bag_hidden(id):return
	if not check(ui.page.find_child("BagCheck*",true,false)==null and find_control("BagSelectAll")==null and
		find_control("BagBatchSelected")==null and find_control("BagBatchCoins")==null and find_control("BagClearSelection")==null,"背包仍有旧多选控件"):return
	for key in ["initial_locked","valid_p1","valid_p1b","equip_target"]:
		if not check_bag_present(fx_int(key)):return
	if not await hover_control(find_control("BagCard%d"%fx_int("initial_locked"))):return
	if not await open_dismantle():return
	if not await hover_control(find_control("BagBatchDismantle")):return
	await capture("bag-quality")
	var search:=find_control("DismantleSearch") as LineEdit
	if not check(search!=null,"缺少分解搜索框"):return
	query_bag(search,"#%d"%fx_int("valid_p1"))
	await process_frame
	if not check(ui.page.find_children("DismantleCard*","Button",true,false).size()==1,"实例搜索未限定单张绿卡") or not await open_qualities():return
	await click_named("BagBatchQuality7",ui.layer)
	if failed or not check_confirmation("蓝卡",2,200):return
	await click_named("BagBatchConfirmCancel",ui.layer)
	if failed or not check_cancelled():return
	query_bag(search,"")
	await process_frame
	await click_title("可用")
	if not check(text_exists(ui.page,"共 %d 张"%fx_int("initial_available")) and check_bag_hidden(fx_int("initial_locked")),"可用筛选数量或锁定隐藏异常"):return
	await click_title("已锁定")
	if not check(text_exists(ui.page,"共 %d 张"%fx_int("initial_locked_count")),"已锁定筛选数量异常"):return
	if not check_bag_present(fx_int("initial_locked")) or not check_bag_present(fx_int("level_material")):return
	if not await open_qualities():return
	await click_named("BagBatchQuality2",ui.layer)
	if failed or not check_confirmation("紫卡",1,100):return
	await click_named("BagBatchConfirmCancel",ui.layer)
	if failed or not check_cancelled():return
	await click_title("全部")
	if not check(text_exists(ui.page,"共 %d 张"%initial_visible),"返回全部筛选数量异常"):return
	await click_title("下一页")
	if not check(text_exists(ui.page,"2 / 2") and ui.page.find_children("DismantleCard*","Button",true,false).size()==fx_int("page2_visible"),"分解第二页数量异常"):return
	for key in ["valid_p2a","valid_p2b","lock_target","level_target","use_target","list_target"]:
		if not check_bag_present(fx_int(key)):return
	await capture("bag-quality-page2")
	if not await open_qualities():return
	await capture("bag-quality-options")
	await click_named("BagBatchQualityCancel",ui.layer)
	if failed or not check_cancelled() or not await open_qualities():return
	await click_named("BagBatchQuality1",ui.layer)
	if failed or not check_confirmation("绿卡",fx_int("expected_selected"),fx_int("expected_estimate")):return
	await capture("bag-quality-confirm")
	await click_named("BagBatchConfirmToggle",ui.layer)
	if failed:return
	var detail_list:Node=ui.layer.find_child("BagBatchConfirmList",true,false)
	if not check(detail_list!=null and str(detail_list.text).contains("#") and str(detail_list.text).contains("金币"),"展开后缺少所选卡片明细"):return
	await capture("bag-quality-confirm-details")
	await click_named("BagBatchConfirmToggle",ui.layer)
	if failed:return
	await click_named("BagBatchConfirmCancel",ui.layer)
	if failed or not check_cancelled() or not await open_qualities():return
	await click_named("BagBatchQuality1",ui.layer)
	if failed or not check_confirmation("绿卡",fx_int("expected_selected"),fx_int("expected_estimate")):return

	var lock_reply:Dictionary=await api_call(HTTPClient.METHOD_POST,"actions",
		{"kind":"lock","card_id":fx_int("lock_target")},"bag-live-lock")
	if not check(lock_reply.status==200 and lock_reply.data.get("kind")=="lock" and bool(lock_reply.data.get("success",false)),"联调加锁失败：%s"%[lock_reply]):return
	var equip_reply:Dictionary=await api_call(HTTPClient.METHOD_POST,"actions",
		{"kind":"equip","card_id":fx_int("equip_target"),"player_id":fx_int("equip_player_id")},"bag-live-equip")
	if not check(equip_reply.status==200 and equip_reply.data.get("kind")=="equip" and bool(equip_reply.data.get("success",false)),"联调佩戴失败：%s"%[equip_reply]):return
	var list_reply:Dictionary=await api_call(HTTPClient.METHOD_POST,"exchange/list",
		{"kind":"card","instance_id":fx_int("list_target"),"quantity":1,"unit_price":10},"bag-live-list")
	if not check(list_reply.status==200 and list_reply.data.get("status")=="active" and int(list_reply.data.get("instance_id",0))==fx_int("list_target"),"联调上架失败：%s"%[list_reply]):return
	var unlock_reply:Dictionary=await api_call(HTTPClient.METHOD_POST,"actions",
		{"kind":"unlock","card_id":fx_int("level_material")},"bag-live-unlock-material")
	if not check(unlock_reply.status==200 and unlock_reply.data.get("kind")=="unlock" and bool(unlock_reply.data.get("success",false)),"联调解锁材料失败：%s"%[unlock_reply]):return
	var enhance_reply:Dictionary=await api_call(HTTPClient.METHOD_POST,"actions",
		{"kind":"enhance","card_id":fx_int("level_target"),"material_id":fx_int("level_material"),"expected_level":1},"bag-live-enhance")
	if not check(enhance_reply.status==200 and enhance_reply.data.get("kind")=="enhance" and bool(enhance_reply.data.get("success",false)) and int(enhance_reply.data.get("level",0))==2,"联调强化失败：%s"%[enhance_reply]):return
	var use_reply:Dictionary=await api_call(HTTPClient.METHOD_POST,"actions",
		{"kind":"use","card_id":fx_int("use_target")},"bag-live-use")
	if not check(use_reply.status==200 and use_reply.data.get("kind")=="use" and int(use_reply.data.get("player_id",0))>0,"联调用卡失败：%s"%[use_reply]):return

	await click_named("BagBatchConfirmSubmit",ui.layer)
	if failed or not await wait_for_result():return
	var panel:Node=ui.layer.find_child("BagBatchResult",true,false)
	if not check(panel!=null,"部分跳过未展示结果弹窗"):return
	if not check(text_exists(panel,"实际分解 %d 张"%fx_int("expected_processed")) and
		text_exists(panel,"金币 +%d"%fx_int("expected_coins")) and
		text_exists(panel,"跳过 %d 张"%fx_int("expected_skipped")),"结果摘要缺少实际张数、金币或跳过张数"):return
	var skip_checks:=[
		["equipped","已佩戴","卡片佩戴中",fx_int("equip_target")],
		["locked","已锁定","卡片已锁定",fx_int("lock_target")],
		["level_changed","强化等级已变化","卡片强化等级已变化",fx_int("level_target")],
		["missing","卡片不存在","卡片不存在",fx_int("use_target")],
		["listed","已上架或冻结","卡片已上架",fx_int("list_target")],
	]
	for entry in skip_checks:
		if not check(text_exists(panel,str(entry[0])) and text_exists(panel,str(entry[1])) and
			text_exists(panel,str(entry[2])) and text_exists(panel,"；#%d"%entry[3]),"结果弹窗缺少跳过原因或代表实例：%s"%[entry]):return
	var processed_ids:Array=fx_ids("processed_ids")
	var processed_parts:=PackedStringArray()
	for id in processed_ids:processed_parts.append("#%d"%id)
	if not check(text_exists(panel,"已分解实例："+"、".join(processed_parts)),"结果弹窗缺少已分解实例列表"):return
	if not check(int(ui.team.wallet.coins)==fx_int("expected_coins") and
		ui.team.cards.size()==fx_int("remaining_cards"),"结果返回后金币或卡片未同步"):return
	await capture("bag-quality-result")
	await click_named("BagBatchResultClose",ui.layer)
	if not check(ui.layer.get_child_count()==0 and ui.tab==3 and find_control("Dismantle")!=null,"关闭结果弹窗未返回分解页"):return
	if not await open_qualities(true):return
	await click_named("BagBatchQualityCancel",ui.layer)
	await click_title("卡片背包",find_control("Dismantle"))

	if not check(bag_count()==fx_int("remaining_visible") and
		text_exists(ui.page,"共 %d 张"%fx_int("remaining_visible")),"分解同步后背包数量异常：%d"%bag_count()):return
	for id in processed_ids+[fx_int("level_material"),fx_int("use_target")]:
		if await check_bag_hidden(id):continue
		return
	for id in [fx_int("equip_target"),fx_int("list_target"),fx_int("initial_equipped"),fx_int("initial_listed")]:
		if not await check_bag_hidden(id):return
	for id in fx_ids("blue_ids")+fx_ids("purple_ids")+[fx_int("level_target")]:
		if not check_bag_present(id):return
	if not check(label_text("BagState%d"%fx_int("level_target"))=="+2","失效强化卡跳过后的等级显示异常"):return
	await click_title("已锁定")
	if not check(text_exists(ui.page,"共 %d 张"%fx_int("remaining_locked")),"批量分解后锁定筛选数量异常"):return
	if not check_bag_present(fx_int("initial_locked")) or not check_bag_present(fx_int("lock_target")):return
	await click_title("全部")

	await touch("俱乐部")
	if failed or not check_home():return
	if not check(int(ui.team.wallet.coins)==fx_int("expected_coins") and int(ui.team.get("unread_messages",0))==1,"主城金币或未读消息异常"):return
	var dot=ui.page.find_child("HomeUnread",true,false)
	if not check(dot!=null and dot.is_visible_in_tree(),"主城未显示新的钱包消息红点"):return
	await click_control(find_control("HomeEnvelopeButton"))
	if failed or not await inbox_ready(1):return
	var inbox=ui.layer.get_node("Inbox")
	if not check(inbox.rows[0].title=="金币收入" and inbox.rows[0].category=="wallet","批量分解钱包消息标题或分类异常"):return
	await click_control(inbox.find_child("MessageRow0",true,false))
	var read_deadline:=Time.get_ticks_msec()+8000
	while not failed and Time.get_ticks_msec()<read_deadline:
		await process_frame
		if not inbox.loading and inbox.rows.size()>0 and inbox.rows[0].read:break
	var body=inbox.find_child("MessageBody",true,false)
	if not check(body!=null and body.text.contains("批量分解 4 张球员卡") and
		body.text.contains("金币+1300") and body.text.contains("余额 1300"),"批量分解钱包消息正文异常"):return
	await click_title("关闭收件箱",ui.layer)
	if not check(ui.layer.get_child_count()==0 and int(ui.team.get("unread_messages",0))==0 and not dot.visible,"关闭收件箱后未读状态异常"):return
	if not await open_wallet_from_home():return
	await click_named("关闭钱包",ui.layer.find_child("WalletWindow",true,false))
	if not check(ui.layer.get_child_count()==0 and check_home(),"关闭钱包后未返回主城"):return

	await touch("退出登录")
	if not check_login("whysss"):return
	fill("Password",password)
	await touch("进入俱乐部")
	if failed or not check_home():return
	if not check(int(ui.team.wallet.coins)==fx_int("expected_coins") and int(ui.team.get("unread_messages",0))==0,"重登后金币或消息状态丢失"):return
	if not await open_wallet_from_home():return
	await click_named("关闭钱包",ui.layer.find_child("WalletWindow",true,false))
	await touch("卡片背包")
	if failed:return
	if not check(ui.tab==2 and bag_count()==fx_int("remaining_visible") and
		text_exists(ui.page,"共 %d 张"%fx_int("remaining_visible")),"重登后背包结果丢失"):return
	for id in processed_ids+[fx_int("level_material"),fx_int("use_target")]:
		if await check_bag_hidden(id):continue
		return
	for id in [fx_int("equip_target"),fx_int("list_target"),fx_int("initial_equipped"),fx_int("initial_listed")]:
		if not await check_bag_hidden(id):return
	for id in fx_ids("blue_ids")+fx_ids("purple_ids")+[fx_int("level_target")]:
		if not check_bag_present(id):return
	if not check(label_text("BagState%d"%fx_int("level_target"))=="+2","重登后被跳过强化卡等级丢失"):return
	await click_title("已锁定")
	if not check(text_exists(ui.page,"共 %d 张"%fx_int("remaining_locked")),"重登后锁定筛选数量异常"):return
	if not check_bag_present(fx_int("initial_locked")) or not check_bag_present(fx_int("lock_target")):return

	await touch("退出登录")
	fill("Username",str(fixture.get("other_username","riverside")))
	fill("Password",password)
	await touch("进入俱乐部")
	if failed or not check_home():return
	if not check(int(ui.team.wallet.coins)==0 and int(ui.team.get("unread_messages",0))==0,"另一账号金币或消息被污染"):return
	var other_dot=ui.page.find_child("HomeUnread",true,false)
	if not check(other_dot!=null and not other_dot.is_visible_in_tree(),"另一账号出现未读红点污染"):return
	await touch("卡片背包")
	if failed:return
	var other_visible:=fx_int("other_visible")
	if not check(ui.tab==2 and ui.layer.get_child_count()==0 and bag_count()==other_visible and
		text_exists(ui.page,"共 %d 张"%other_visible),"另一账号背包被污染或未独立"):return
	var main_ids:Array=fx_ids("blue_ids")+fx_ids("purple_ids")
	for key in ["initial_locked","initial_listed","initial_equipped","valid_p1","valid_p1b","valid_p2a","valid_p2b",
		"equip_target","lock_target","level_target","level_material","use_target","list_target"]:
		main_ids.append(fx_int(key))
	for id in main_ids:
		if not await check_bag_hidden(id):return
	if not await open_dismantle():return
	await click_named("BagBatchDismantle")
	if failed:return
	for quality in [1,7,2]:
		var option:=find_control("BagBatchQuality%d"%quality,ui.layer) as Button
		if not check(option!=null and option.is_visible_in_tree() and option.disabled and
			label_text("BagBatchSummary%d"%quality,ui.layer)=="可分解 0 张　预计 0 金币　锁定 0 张","另一账号空品质未置灰或统计被污染：%d"%quality):return
	await click_named("BagBatchQualityCancel",ui.layer)
	if failed or not check(ui.layer.get_child_count()==0,"空品质窗口未关闭"):return
	await touch("俱乐部")
	if failed or not check_home():return
	await click_control(find_control("HomeWalletCoins"))
	if failed or not await wallet_ready():return
	var wallet2=ui.layer.find_child("WalletWindow",true,false)
	if not check(label_text("WalletCoinsBalance",wallet2)=="0" and wallet2.find_child("WalletEmpty",true,false)!=null,"另一账号钱包被主账号流水污染"):return
	await click_named("关闭钱包",wallet2)
	print("PASS: live bag batch")
	await finish_flow()
