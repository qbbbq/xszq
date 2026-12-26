extends SceneTree

class Gate:
	extends RefCounted
	signal finished

class OfflineNetwork:
	extends "res://network.gd"
	var requests:Array=[]
	var team_data:Dictionary={}
	var team_gate:Gate
	var replies:Array=[]
	func send(path:String,data:Dictionary={},key:="") -> Dictionary:
		requests.append({"path":path,"data":data.duplicate(true),"key":key})
		if path=="team":
			var snapshot:=team_data.duplicate(true)
			if team_gate!=null:await team_gate.finished
			await get_tree().process_frame
			return snapshot
		if path=="stamina":
			await get_tree().process_frame
			return {"energy":20,"drinks":3,"remaining_seconds":0}
		if path=="friendly/reward":
			await get_tree().process_frame
			return {"state":"idle","vouchers":0}
		var entry:Dictionary={}
		if not replies.is_empty():entry=replies.pop_front()
		if entry.has("gate"):await entry.gate.finished
		await get_tree().process_frame
		return entry.get("reply",{}).duplicate(true)

const POST:="cards/dismantle-batch"
const RECEIPT:=POST+"/receipt"
var ui
var net:OfflineNetwork
var failed:=false

func _initialize():
	run.call_deferred()

func check(ok:bool,message:String):
	if not ok:
		failed=true
		printerr("FAIL: ",message)

func settle(frames:=8):
	for i in frames:await process_frame

func wait_idle():
	await settle(3)
	for i in 300:
		if not ui.busy and not ui.bag_batch_busy:
			await settle(3)
			return
		await process_frame
	check(false,"批量操作未结束")

func profile(version:int) -> Dictionary:
	return {"rating":90,"level":null,"country":"测试","club":"测试俱乐部","skill_status":"none","skill":"","skill_level":null,
		"base_stats":[80,80,80,80,80],"portrait_file":"","birthday":"","birthday_note":"","bio":"","source_id":"test-%d"%version,"preview_key":""}

func team_fixture(cards:Array,coins:=100) -> Dictionary:
	var versions:Array=[]
	var profiles:Dictionary={}
	for quality in [1,7,2,5]:
		var id:=100+int(quality)
		versions.append({"id":id,"player_id":10,"name":"梅西","source_id":"messi","position":"FW","quality":quality,"code":"test-%d"%id})
		profiles[str(id)]=profile(id)
	return {"manager":"批量测试","club":"测试俱乐部","wallet":{"coins":coins,"films":0,"vouchers":0},"dismantle_per_level":100,
		"players":[{"id":7,"version_id":101,"starter":true}],"cards":cards,"versions":versions,"version_profiles":profiles}

func card(id:int,level:=1,quality:=1,locked:=false,player_id=null,frozen:=false) -> Dictionary:
	return {"id":id,"version_id":100+quality,"level":level,"locked":locked,"player_id":player_id,"frozen":frozen}

func base_cards() -> Array:
	var cards:=[card(1),card(3,1,1,true),card(4,1,1,false,7),card(5,1,1,false,null,true),card(6,3,7),card(7,4,2),card(8,1,7,true)]
	cards[0].experience=3210
	cards[0].growth_level=4
	for id in range(9,26):cards.append(card(id,1,5))
	cards.append(card(2,2))
	return cards

func label(node_name:String) -> String:
	var target=ui.layer.find_child(node_name,true,false)
	return target.text if target is Label and target.is_visible_in_tree() else "<missing>"

func button(node_name:String,scope:Node=null) -> Button:
	if scope==null:scope=ui.page
	return scope.find_child(node_name,true,false) as Button

func find_button_title(scope:Node,title:String) -> Button:
	for target in scope.find_children("*","Button",true,false):
		if target.text==title and target.is_visible_in_tree():return target
	return null

func press(target:Button,description:String):
	if target==null or not target.is_visible_in_tree() or target.disabled:
		check(false,"缺少或不可用的按钮："+description)
		return
	await preload("res://tests/screen_tap.gd").tap(target)

func press_name(node_name:String,scope:Node=null):
	await press(button(node_name,scope),node_name)

func press_title(title:String,scope:Node):
	await press(find_button_title(scope,title),title)

func text_exists(scope:Node,value:String) -> bool:
	if not is_instance_valid(scope):return false
	for target in scope.find_children("*","Label",true,false):
		if target.is_visible_in_tree() and target.text.contains(value):return true
	return false

func open_dismantle():
	await press_title("球员强化",ui.page.find_child("Bag",true,false))
	await press_title("球员分解",ui.page)
	check(ui.tab==3 and ui.page.find_child("Dismantle",true,false)!=null,"未进入研究所分解页")

func load_bag(cards:Array,in_lab:=true):
	ui.team=team_fixture(cards)
	net.team_data=ui.team.duplicate(true)
	ui.net.token="offline"
	ui.bag_filter=0
	ui.bag_query=""
	ui.selected=0
	ui.offset=0
	ui.show_tab(2)
	await settle()
	if in_lab:await open_dismantle()
	net.requests.clear()
	net.replies.clear()

func requests(path:=POST) -> Array:
	return net.requests.filter(func(item):return item.path==path)

func run():
	create_timer(45).timeout.connect(func():printerr("bag batch test timeout");quit(1))
	ui=load("res://main.tscn").instantiate()
	ui.net.free()
	net=OfflineNetwork.new()
	ui.net=net
	ui.music_settings_path=""
	root.add_child(ui)
	await settle()
	await check_bag()
	if not failed:
		await check_confirm_cancel()
		await check_cap()
		await check_network()
		await check_sort()
	if not failed:print("PASS: bag batch quality")
	ui.queue_free()
	await create_timer(0.15).timeout
	quit(1 if failed else 0)

func check_sort():
	var cards:Array=[]
	for id in range(1,20):cards.append(card(id,9))
	cards.append_array([card(20,1,7),card(21,2,2),card(22,3,2,true),card(23,1,5)])
	var higher:=card(24,2,2)
	higher.version_id=202
	cards.append(higher)
	await load_bag(cards,false)
	ui.team.versions.append(ui.team.versions[2].merged({"id":202},true))
	ui.team.version_profiles["202"]=profile(202).merged({"rating":99},true)
	await press_title("下一页",ui.page)
	await press_title("整理",ui.page)
	var order:Array=ui.page.find_children("BagCard*","Button",true,false).map(func(b):return str(b.name))
	check(ui.offset==0 and ui.selected==23 and order.slice(0,6)==["BagCard23","BagCard22","BagCard24","BagCard21","BagCard20","BagCard1"],"整理应先排品质、再排强化和能力值，并回到首页")
	await press_title("下一页",ui.page)
	check(button("BagCard19")!=null and button("BagCard23")==null,"翻页应保留全包排序")
	check(ui.team.cards[0].id==1 and net.requests.is_empty(),"整理不得修改库存或发送请求")

func check_row(quality:int,title:String,count:int,coins:int,locked:int):
	var target:=button("BagBatchQuality%d"%quality,ui.layer)
	check(target!=null and target.is_visible_in_tree() and target.text.contains(title) and target.disabled==(count==0),title+"按钮或禁用状态异常")
	var actual:=label("BagBatchSummary%d"%quality)
	check(actual=="可分解 %d 张　预计 %d 金币　锁定 %d 张"%[count,coins,locked],title+"统计异常："+actual)

func check_rows():
	await press_name("BagBatchDismantle")
	check_row(1,"绿卡",2,300,1)
	check_row(7,"蓝卡",1,300,1)
	check_row(2,"紫卡",1,400,0)
	check(button("BagBatchQuality5",ui.layer)==null,"其他品质不应参与批量分解")
	await press_name("BagBatchQualityCancel",ui.layer)
	check(button("BagBatchQuality1",ui.layer)==null and net.requests.is_empty(),"取消品质选择未关闭或发送了请求")
	check(ui.team.cards==base_cards() and ui.team.wallet.coins==100,"取消品质选择改动资产")

func check_bag():
	await load_bag(base_cards(),false)
	check(button("BagSelectAll")==null,"不应有全选")
	check(ui.page.find_children("BagCheck*","",true,false).is_empty(),"不应有卡片勾选框")
	for old in ["BagClearSelection","BagBatchSelected","BagBatchCoins","BagBatchNote"]:
		check(ui.page.find_child(old,true,false)==null,"残留旧批量栏："+old)
	var bag:Node=ui.page.find_child("Bag",true,false)
	check(bag!=null and bag.get("FILTERS")==["全部","可用","已锁定"],"背包筛选异常")
	var tabs:=bag.find_children("*","Button",true,false).filter(func(b):return b.text in ["球员","道具","装备"])
	check(tabs.map(func(b):return b.text)==["球员","道具","装备"] and tabs[0].position.x<tabs[1].position.x and tabs[1].position.x<tabs[2].position.x,"背包页签名称或顺序错误")
	check(not text_exists(bag,"分解") and not find_button_title(bag,"分解") and not button("BagBatchDismantle"),"背包仍有分解入口或报价")
	check(ui.page.find_children("BagCard*","Button",true,false).size()==18 and text_exists(ui.page,"共 23 张"),"全部筛选分页或数量异常")
	check(button("BagCard4")==null and button("BagCard5")==null,"佩戴或冻结卡不应显示")
	await open_dismantle()
	if failed:return
	var single:=find_button_title(ui.page,"分解")
	var batch:=button("BagBatchDismantle")
	check(batch!=null and batch.text=="批量分解" and not batch.disabled,"缺少可用的批量入口")
	if failed:return
	check(single!=null and single.size.is_equal_approx(batch.size) and is_equal_approx(single.global_position.x,batch.global_position.x) and batch.global_position.y>=single.get_global_rect().end.y,"批量分解应与分解同尺寸且位于正下方")
	check(ui.page.find_children("DismantleCard*","Button",true,false).size()==18 and text_exists(ui.page,"共 23 张"),"研究所分解分页或数量异常")
	check(button("DismantleCard4")==null and button("DismantleCard5")==null,"佩戴或冻结卡不应进入分解列表")
	await check_rows()
	await press_title("下一页",ui.page)
	check(text_exists(ui.page,"2 / 2"),"翻页失败")
	await check_rows()
	await press_title("可用",ui.page)
	check(text_exists(ui.page,"共 21 张"),"可用筛选未排除锁定卡")
	var search:LineEdit=ui.page.find_child("DismantleSearch",true,false)
	if search==null:
		check(false,"缺少搜索框")
		return
	search.text="#6"
	search.text_changed.emit(search.text)
	await process_frame
	check(button("DismantleCard6")!=null and text_exists(ui.page,"共 1 张") and text_exists(ui.page,"300 金币"),"实例搜索或单卡报价异常")
	await check_rows()
	search.text=""
	search.text_changed.emit(search.text)
	await process_frame
	await press_title("已锁定",ui.page)
	check(text_exists(ui.page,"共 2 张"),"锁定筛选数量异常")
	await press_name("DismantleCard3")
	check(text_exists(ui.page,"已锁定") and text_exists(ui.page,"不可分解") and find_button_title(ui.page,"分解").disabled,"锁定卡详情异常")
	await check_rows()
	await load_bag([card(1),card(2,1,7,true)])
	await press_name("BagBatchDismantle")
	check_row(7,"蓝卡",0,0,1)
	check_row(2,"紫卡",0,0,0)
	await press_name("BagBatchQualityCancel",ui.layer)

func choose(quality:=1):
	await press_name("BagBatchDismantle")
	await press_name("BagBatchQuality%d"%quality,ui.layer)

func check_confirm_cancel():
	await load_bag(base_cards(),false)
	var bag=ui.page.find_child("Bag",true,false)
	ui.team.bench_capacity={"used":10,"capacity":10}
	bag.redraw()
	check(text_exists(bag,"培养 4 级") and text_exists(bag,"经验 3210"),"背包缺少实例培养进度")
	check(find_button_title(bag,"使用球员卡").disabled and text_exists(bag,"10/10") and text_exists(bag,"退回或扩充"),"满员未阻止新增替补")
	ui.team.bench_capacity.used=9
	bag.redraw()
	await press_title("使用球员卡",bag)
	check(text_exists(ui.layer,"经验 3210"),"招募未提示恢复培养进度")
	await press_title("取消",ui.layer)
	await open_dismantle()
	await press_title("分解",ui.page)
	check(text_exists(ui.layer,"培养记录") and text_exists(ui.layer,"经验 3210"),"单卡分解未提示培养损失")
	await press_title("取消",ui.layer)
	await choose()
	check(ui.layer.find_child("BagBatchConfirm",true,false)!=null,"缺少批量确认框")
	var summary:=ui.layer.find_child("BagBatchConfirmSummary",true,false) as Label
	check(summary!=null and not summary.clip_text and summary.autowrap_mode!=TextServer.AUTOWRAP_OFF,"确认摘要应完整换行展示")
	for part in ["分解 2 张绿卡","预计获得 300 金币","强化等级","实际以服务端结果为准","不可撤销","培养记录"]:
		check(label("BagBatchConfirmSummary").contains(part),"确认摘要缺少："+part)
	var details:=ui.layer.find_child("BagBatchConfirmDetails",true,false) as ScrollContainer
	check(details!=null and not details.is_visible_in_tree(),"明细默认应收起")
	await press_name("BagBatchConfirmToggle",ui.layer)
	var lines:=label("BagBatchConfirmList").split("\n")
	check(details!=null and details.is_visible_in_tree() and lines.size()==2,"展开明细异常")
	if lines.size()==2:
		check(lines[0].contains("经验 3210") and lines[1].contains("经验 0"),"批量明细未区分同版实例经验")
		for i in [1,2]:
			var line:=lines[i-1]
			check(line.contains("#%d  "%i) and line.contains("+%d"%i) and line.contains("%d 金币"%(100*i)),"实例、等级或金币异常："+line)
	await press_name("BagBatchConfirmToggle",ui.layer)
	check(details!=null and not details.is_visible_in_tree(),"明细未收起")
	await press_name("BagBatchConfirmCancel",ui.layer)
	check(ui.layer.find_child("BagBatchConfirm",true,false)==null and net.requests.is_empty(),"取消确认未关闭或发送了请求")
	check(ui.team.cards==base_cards() and ui.team.wallet.coins==100,"取消确认改动资产")
	await press_name("DismantleCard9")
	await press_title("分解",ui.page)
	net.replies=[{"reply":{"error":"超时","status":0}},{"reply":{"kind":"dismantle","coins_gained":100}}]
	net.team_data=team_fixture(base_cards().filter(func(c):return c.id!=9),200)
	await press_title("确认分解",ui.layer)
	await wait_idle()
	await press_title("重试原操作",ui.layer)
	await wait_idle()
	var calls:=requests("actions")
	check(calls.size()==2 and calls[0]==calls[1] and calls[0].key!="" and calls[0].data=={"kind":"dismantle","card_id":9,"expected_level":1},"单卡分解未复用原请求或错误限制品质")
	check(ui.team.wallet.coins==200 and not button("DismantleCard9") and button("BagBatchDismantle"),"单卡分解回读未停留在分解页")

func submit():
	await press_name("BagBatchConfirmSubmit",ui.layer)
	await wait_idle()

func check_cap():
	var cards:Array=[]
	var expected:Array=[]
	var processed:Array=[]
	for id in range(1001,0,-1):cards.append(card(id,2 if id==1001 else 1))
	for id in range(1,1001):
		expected.append({"card_id":id,"expected_level":1})
		processed.append({"card_id":id,"level":1,"coins_gained":100})
	await load_bag(cards)
	await press_name("BagBatchDismantle")
	check(text_exists(ui.layer,"本次 1000 张，剩余 1 张"),"超限未说明本次及剩余张数")
	await press_name("BagBatchQuality1",ui.layer)
	var summary:=label("BagBatchConfirmSummary")
	check(summary.contains("分解 1000 张绿卡") and summary.contains("预计获得 100000 金币"),"超限确认未按本次估算")
	await press_name("BagBatchConfirmToggle",ui.layer)
	var lines:=label("BagBatchConfirmList").split("\n")
	check(lines.size()==1000 and lines[0].contains("#1  ") and lines[999].contains("#1000  "),"超限明细未按编号取前1000张")
	check(net.requests.is_empty(),"查看明细不应发送请求")
	net.team_data=team_fixture([card(1001,2)],100100)
	net.replies=[{"reply":{"kind":"dismantle_batch","processed":processed,"skipped":[],"coins_gained":100000,"balance":100100}}]
	await submit()
	var posts:=requests()
	check(posts.size()==1 and posts[0].data.get("items")==expected,"超限提交快照异常")
	await press_name("BagBatchDismantle")
	check_row(1,"绿卡",1,200,0)
	await press_name("BagBatchQualityCancel",ui.layer)

func success() -> Dictionary:
	return {"kind":"dismantle_batch","processed":[{"card_id":1,"level":1,"coins_gained":100}],"skipped":[],"coins_gained":100,"balance":200}

func check_network():
	await check_double_submit()
	await check_retry()
	for outcome in ["committed","missing","offline"]:await check_receipt(outcome)
	await check_stale(false)
	await check_stale(true)
	await check_stale(false,true)
	await check_skips()
	await check_errors()
	await check_lab_frozen()

func check_double_submit():
	await load_bag(base_cards())
	await press_name("BagBatchDismantle")
	ui.team.cards.append(card(26))
	ui.team.cards[0].level=4
	await press_name("BagBatchQuality1",ui.layer)
	check(label("BagBatchConfirmSummary").contains("分解 2 张绿卡") and label("BagBatchConfirmSummary").contains("预计获得 300 金币"),"确认未使用打开品质窗口时的快照")
	var gate:=Gate.new()
	var result:=success()
	result.processed.append({"card_id":2,"level":2,"coins_gained":200})
	result.coins_gained=300
	result.balance=400
	net.replies=[{"gate":gate,"reply":result}]
	var before:Array=ui.team.cards.duplicate(true)
	net.team_data=team_fixture(before.filter(func(item):return item.id not in [1,2]),400)
	var confirm:=button("BagBatchConfirmSubmit",ui.layer)
	check(confirm!=null and confirm.text=="确认分解" and not confirm.disabled,"缺少确认分解按钮")
	if confirm:
		var point:=confirm.get_global_rect().get_center()
		await press(confirm,"确认分解")
		for down in [true,false]:
			var event:=InputEventMouseButton.new()
			event.position=point
			event.button_index=MOUSE_BUTTON_LEFT
			event.pressed=down
			root.push_input(event,true)
	await settle(4)
	var posts:=requests()
	check(posts.size()==1,"双击确认应只提交一次")
	if posts.size()==1:
		check(posts[0].key!="" and posts[0].data=={"items":[{"card_id":1,"expected_level":1},{"card_id":2,"expected_level":2}]},"请求键或原品质快照异常")
	check(button("BagBatchDismantle")!=null and button("BagBatchDismantle").disabled,"提交期间批量入口未禁用")
	check(ui.team.cards==before and ui.team.wallet.coins==100,"提交中提前改动资产")
	gate.finished.emit()
	await wait_idle()
	check(not requests("team").is_empty() and ui.team.cards==net.team_data.cards and ui.team.wallet.coins==400,"成功后未同步背包和金币")
	check(button("BagBatchQuality1",ui.layer)==null and button("BagBatchConfirmSubmit",ui.layer)==null,"成功后未关闭弹窗")
	check(text_exists(ui.notice,"分解 2 张") or text_exists(ui.notice,"金币 +300"),"成功提示缺少实际张数或金币")
	await ui.refresh(result.duplicate(true))
	await wait_idle()
	check(not text_exists(ui.notice,"批量分解完成"),"重复展示成功消息")

func check_uncertain(cards:Array):
	check(find_button_title(ui.layer,"重试原批次")!=null and find_button_title(ui.layer,"重新同步")!=null,"结果不确定时缺少重试或重新同步")
	check(ui.team.cards==cards and ui.team.wallet.coins==100,"结果不确定时不应本地改动资产")
	check(requests().size()==1,"结果不确定时应只有一次 POST")

func check_retry():
	await load_bag([card(1)])
	net.team_data=team_fixture([],200)
	net.replies=[{"reply":{"status":0,"error":"连接失败"}},{"reply":success()}]
	await choose()
	await submit()
	check_uncertain([card(1)])
	await press_title("重试原批次",ui.layer)
	await wait_idle()
	var posts:=requests()
	check(posts.size()==2 and posts[0].key!="" and posts[0]==posts[1],"重试未复用原请求键和 items")
	check(ui.team.wallet.coins==200 and ui.team.cards.is_empty(),"同键重试结算异常")

func check_receipt(outcome:String):
	await load_bag([card(1),card(2,2)])
	var reply:=success()
	reply.skipped=[{"card_id":2,"reason":"level_changed","message":"强化等级已变化"}]
	if outcome=="missing":reply={"status":404,"error":"未找到票据"}
	if outcome=="offline":reply={"status":0,"error":"连接失败"}
	net.replies=[{"reply":{"status":502,"error":"网关超时"}},{"reply":reply}]
	await choose()
	await submit()
	check_uncertain([card(1),card(2,2)])
	if outcome=="committed":net.team_data=team_fixture([card(2,3)],200)
	var before:=requests("team").size()
	await press_title("重新同步",ui.layer)
	await wait_idle()
	var posts:=requests()
	var receipts:=requests(RECEIPT)
	check(posts.size()==1 and receipts.size()==1 and posts[0].key!="" and receipts[0].key==posts[0].key and receipts[0].data=={},"回执核对重复 POST 或请求异常："+outcome)
	var panel:Node=ui.layer.find_child("BagBatchResult",true,false)
	if outcome=="offline":
		check_uncertain([card(1),card(2,2)])
		check(panel==null,"回执网络失败误报成功")
		return
	check(requests("team").size()>before and ui.team.cards==net.team_data.cards and ui.team.wallet.coins==net.team_data.wallet.coins,"回执核对后未同步资产："+outcome)
	if outcome=="missing":
		check(panel==null and ui.bag_batch_supported,"回执404不应展示成功或禁用批量入口")
	else:
		check(text_exists(panel,"金币 +100") and text_exists(panel,"跳过 1 张") and text_exists(panel,"强化等级已变化") and text_exists(panel,"#2"),"回执未展示原结算摘要")
		await press_title("确定",ui.layer)

func check_stale(receipt:bool,during_sync:=false):
	await load_bag([card(1)])
	var gate:=Gate.new()
	if receipt:net.replies.append({"reply":{"status":502,"error":"网关超时"}})
	if during_sync:
		net.team_gate=gate
		net.replies.append({"reply":success()})
	else:net.replies.append({"gate":gate,"reply":success()})
	await choose()
	await press_name("BagBatchConfirmSubmit",ui.layer)
	if receipt:
		await wait_idle()
		await press_title("重新同步",ui.layer)
	await settle(2)
	check(requests().size()==1 and requests(RECEIPT).size()==int(receipt) and (ui.busy and requests("team").size()==1 if during_sync else ui.bag_batch_busy),"迟到响应准备失败")
	net.team_gate=null
	ui.login_screen()
	ui.net.token="other"
	net.team_data=team_fixture([card(99)],777)
	ui.team=net.team_data.duplicate(true)
	ui.show_tab(2)
	await settle()
	await open_dismantle()
	await choose()
	var before:=requests("team").size()
	gate.finished.emit()
	await settle(15)
	check(requests("team").size()==before,"旧账号迟到响应触发同步")
	check(ui.team.wallet.coins==777 and ui.team.cards==[card(99)],"旧账号迟到响应污染新账号资产")
	check(label("BagBatchConfirmSummary").contains("分解 1 张绿卡") and not text_exists(ui.notice,"批量分解完成") and ui.layer.find_child("BagBatchResult",true,false)==null,"迟到响应污染新账号确认界面")
	await press_name("BagBatchConfirmCancel",ui.layer)

func check_skips():
	await load_bag([card(1),card(2,2),card(9),card(10)])
	var result:=success()
	result.skipped=[{"card_id":2,"reason":"level_changed","message":"强化等级已变化"},{"card_id":9,"reason":"locked","message":"卡片已锁定"},{"card_id":10,"reason":"level_changed","message":"强化等级已变化"}]
	net.team_data=team_fixture([card(2,3),card(9,1,1,true),card(10,2)],200)
	net.replies=[{"reply":result}]
	await choose()
	await submit()
	var panel:Node=ui.layer.find_child("BagBatchResult",true,false)
	for part in ["实际分解 1 张","金币 +100","跳过 3 张","强化等级已变化","level_changed","#2","#10","卡片已锁定","#9"]:
		check(text_exists(panel,part),"部分跳过摘要缺少："+part)
	check(ui.team.wallet.coins==200 and ui.team.cards==net.team_data.cards,"部分跳过同步异常")
	await press_title("确定",ui.layer)
	check(ui.layer.find_child("BagBatchResult",true,false)==null,"结果弹窗关闭异常")
	await ui.refresh(result.duplicate(true))
	await wait_idle()
	check(ui.layer.find_child("BagBatchResult",true,false)==null,"重同步重复弹出结果")
	await load_bag([card(1)])
	net.team_data=team_fixture([card(1,1,1,false,7)])
	net.replies=[{"reply":{"kind":"dismantle_batch","processed":[],"skipped":[{"card_id":1,"reason":"equipped","message":"卡片已佩戴"}],"coins_gained":0,"balance":100}}]
	await choose()
	await submit()
	panel=ui.layer.find_child("BagBatchResult",true,false)
	for part in ["实际分解 0 张","金币 +0","跳过 1 张","未分解任何卡片","已佩戴","#1"]:
		check(text_exists(panel,part),"全部跳过摘要缺少："+part)
	check(ui.team.wallet.coins==100 and ui.team.cards==net.team_data.cards and button("DismantleCard1")==null,"全部跳过同步异常")
	check(not text_exists(ui.notice,"已分解"),"全部跳过不应提示已分解")
	await press_title("确定",ui.layer)

func check_errors():
	await load_bag(base_cards())
	net.replies=[{"reply":{"status":409,"error":"钱包余额超过上限"}}]
	await choose(7)
	await submit()
	var posts:=requests()
	check(posts.size()==1 and posts[0].data.items==[{"card_id":6,"expected_level":3}],"蓝卡候选异常")
	check(text_exists(ui.notice,"金币已达上限，无法继续分解"),"钱包满未提示")
	check(ui.team.wallet.coins==100 and ui.team.cards==base_cards(),"钱包满不应改动资产")
	check(ui.layer.find_child("BagBatchResult",true,false)==null,"钱包满不应展示结果弹窗")
	await load_bag(base_cards())
	net.replies=[{"reply":{"status":404,"error":"接口不存在"}}]
	await choose(2)
	await submit()
	posts=requests()
	check(posts.size()==1 and posts[0].data.items==[{"card_id":7,"expected_level":4}],"紫卡候选异常")
	check(not ui.bag_batch_supported and button("BagBatchDismantle")==null,"旧服404未隐藏批量入口")
	check(text_exists(ui.notice,"不支持批量分解") and text_exists(ui.notice,"更新"),"旧服务端404未提示更新")
	var single:=find_button_title(ui.page,"分解")
	check(single!=null and not single.disabled,"旧服务端应保留单卡分解")

func check_lab_frozen():
	await load_bag(base_cards(),false)
	ui.selected=0
	ui.show_tab(3)
	await settle()
	check(ui.page.find_child("LabCard5",true,false)!=null,"研究所应继续显示冻结在售卡")
	check(text_exists(ui.page,"已上架"),"研究所冻结卡应标注已上架")
	await press_name("LabCard5")
	check(text_exists(ui.notice,"已上架，请先撤单"),"研究所冻结卡未提示已上架请先撤单")
	check(not text_exists(ui.notice,"已锁定") and not text_exists(ui.notice,"这张卡已锁定"),"研究所冻结卡不应误报已锁定")
	check(ui.page.find_child("LabMainCard",true,false)==null,"冻结在售卡不应进入强化主卡槽")
