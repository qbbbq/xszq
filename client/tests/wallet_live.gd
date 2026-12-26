extends "res://tests/flow.gd"

# 真实临时服务钱包联调：玩家 UI + 真实管理员 HTTP 接口，不读取玩家存档或连接 8080。
var port:=0
var admin_password:=""
var admin_token:=""
var owner_id:=0
var base_coins:=0
var base_vouchers:=0

func _run():
	for unsafe in ["", "8080", "18080", "0", "65536", "bad", "123456"]:
		if not check(test_port(unsafe)==0,"wallet rejects unsafe ports"):return
	port=test_port(OS.get_environment("CLUB_TEST_PORT"))
	var password:=OS.get_environment("CLUB_TEST_PASSWORD")
	admin_password=OS.get_environment("CLUB_ADMIN_PASSWORD")
	if not check("--live" in OS.get_cmdline_user_args() and port!=0 and not password.is_empty() and not admin_password.is_empty(),"wallet requires isolated server and admin credentials"):return
	var original_size:=root.size
	root.size=Vector2i(1280,720)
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
	if not check(not ui.friendly_unsettled and ui.layer.get_child_count()==0,"钱包临时账号登录后不应有待领取奖励或弹窗"):return
	var initial:Dictionary=ui.team.duplicate(true)
	if not await admin_login():return
	if not await admin_find_owner():return
	var initial_coins:=base_coins
	var initial_vouchers:=base_vouchers
	if not check(initial.wallet.coins==initial_coins and int(initial.wallet.get("vouchers",0))==initial_vouchers and initial.wallet.films==10,"真实管理员列表余额与玩家快照不一致"):return

	# 后台发放两种货币，主城实际同步后应更新；保护膜保持原值。
	if not await adjust("coins","grant",1250,"联调发放金币","live-grant-coins"):return
	if not await adjust("vouchers","grant",320,"联调发放点券","live-grant-vouchers"):return
	await touch("同步")
	if not check_home():return
	var granted_coins:=initial_coins+1250
	var granted_vouchers:=initial_vouchers+320
	if not check_home_balances(granted_coins,granted_vouchers):return
	await capture("wallet-home")

	# 真实鼠标点击点券入口打开钱包；关闭后主城节点和页面选择保持不变。
	var home:Node=ui.page.get_child(0)
	var selection:=[ui.tab,ui.player_id,ui.bench_position,ui.offset,ui.selected,ui.bag_filter,ui.bag_query]
	await open_wallet("HomeWalletVouchers")
	if failed:return
	if not check_wallet_balances(granted_coins,granted_vouchers):return
	if not check(has_label(ui.layer,"+320") and has_label(ui.layer,"联调发放点券") and has_label(ui.layer,"管理员发放"),"首次打开未显示点券发放流水"):return
	if not check(not all_text(ui.layer).contains("wallet-admin"),"玩家钱包不应显示管理员操作人"):return
	await touch("关闭钱包")
	if not check(ui.layer.get_child_count()==0 and ui.page.get_child(0)==home and [ui.tab,ui.player_id,ui.bench_position,ui.offset,ui.selected,ui.bag_filter,ui.bag_query]==selection,"关闭钱包未保留主城节点与页面状态"):return

	# 后台扣减两种货币；随后尝试超额扣减，必须 409 且不写流水。
	if not await adjust("coins","deduct",200,"联调扣减金币","live-deduct-coins"):return
	if not await adjust("vouchers","deduct",40,"联调扣减点券","live-deduct-vouchers"):return
	var denied:Dictionary=await admin_call(HTTPClient.METHOD_POST,"/wallets/%d/adjust"%owner_id,
		{"currency":"vouchers","direction":"deduct","amount":999999,"reason":"超额扣减应被拒绝"},"live-overdraw-vouchers",admin_token)
	if not check(denied.status==409 and str(denied.data.get("error","")).contains("余额不足"),"超额扣减必须返回 409 余额不足：%s"%[denied]):return
	var ledger:Dictionary=await admin_call(HTTPClient.METHOD_GET,"/wallets/%d/ledger?currency=vouchers&type=all&page=1&page_size=10"%owner_id,"","",admin_token)
	if not check(ledger.status==200 and int(ledger.data.get("total",-1))==2 and int(ledger.data.balances.vouchers)==granted_vouchers-40,"超额拒绝后点券流水或余额发生变化"):return
	for item in ledger.data.items:
		if not check(item.reason!="超额扣减应被拒绝" and item.operator=="wallet-admin","拒绝的调账污染了管理端流水"):return
	var final_coins:=initial_coins+1050
	var final_vouchers:=initial_vouchers+280

	await touch("同步")
	if not check_home() or not check_home_balances(final_coins,final_vouchers):return
	home=ui.page.get_child(0)
	selection=[ui.tab,ui.player_id,ui.bench_position,ui.offset,ui.selected,ui.bag_filter,ui.bag_query]
	await open_wallet("HomeWalletVouchers")
	if failed:return
	if not check_wallet_balances(final_coins,final_vouchers):return
	if not check(has_label(ui.layer,"+320") and has_label(ui.layer,"-40") and has_label(ui.layer,"联调扣减点券"),"扣减后点券流水未更新"):return
	await capture("wallet-vouchers")

	# 真实筛选/切币种请求：支出、收入、全部、金币。
	if not await filter_wallet("支出","联调扣减点券","联调发放点券"):return
	if not await filter_wallet("收入","联调发放点券","联调扣减点券"):return
	if not await filter_wallet("全部","联调发放点券",""):return
	if not check(has_label(ui.layer,"联调扣减点券"),"全部筛选缺少扣减记录"):return
	if not await filter_wallet("金币","联调发放金币","联调发放点券"):return
	if not check(has_label(ui.layer,"-200") and has_label(ui.layer,"联调扣减金币"),"金币扣减流水未显示"):return
	await capture("wallet-coins")
	await touch("关闭钱包")
	if not check(ui.layer.get_child_count()==0 and ui.page.get_child(0)==home and [ui.tab,ui.player_id,ui.bench_position,ui.offset,ui.selected,ui.bag_filter,ui.bag_query]==selection,"关闭钱包未保留主城状态"):return
	if not await unchanged_wallet("钱包联调后",final_coins,final_vouchers):return

	# 重登后余额与流水仍来自真实服务。
	await touch("退出登录")
	if not check_login("whysss"):return
	fill("Password",password)
	await touch("进入俱乐部")
	if not check_home() or not check_home_balances(final_coins,final_vouchers):return
	if not check(not ui.friendly_unsettled and ui.layer.get_child_count()==0,"钱包重登后不应出现待领取奖励或弹窗"):return
	await open_wallet("HomeWalletVouchers")
	if failed:return
	if not check_wallet_balances(final_coins,final_vouchers) or not check(has_label(ui.layer,"+320") and has_label(ui.layer,"-40"),"重登后钱包流水丢失"):return
	await touch("关闭钱包")
	root.size=original_size
	await process_frame
	print("PASS: 真实钱包发放、扣减、超额拒绝与主城同步")
	await finish_flow()

func all_text(scope:Node) -> String:
	var parts:=PackedStringArray()
	for label in scope.find_children("*","Label",true,false):
		if label.is_visible_in_tree():parts.append(label.text)
	return "\n".join(parts)

func label_value(node_name:String,scope:Node=null) -> String:
	if scope==null:scope=ui.layer
	var label=scope.find_child(node_name,true,false) as Label
	return label.text if label!=null and label.is_visible_in_tree() else "<missing>"

func check_home_balances(coins:int,vouchers:int) -> bool:
	var coin_label:=ui.page.find_child("HomeCoins",true,false) as Label
	var voucher_label:=ui.page.find_child("HomeVouchers",true,false) as Label
	if not check(not ui.page.find_child("HomeFilms",true,false) and ui.team.wallet.films==10,"保护膜应隐藏且数量不变"):return false
	if not check(coin_label!=null and coin_label.text==str(coins) and voucher_label!=null and voucher_label.text==str(vouchers),"主城余额未反映后台调账：%s / %s"%[label_value("HomeCoins",ui.page),label_value("HomeVouchers",ui.page)]):return false
	for label in [coin_label,voucher_label]:
		var px:int=label.get_theme_font_size("font_size")
		var width:float=label.get_theme_font("font").get_string_size(label.text,HORIZONTAL_ALIGNMENT_LEFT,-1,px).x
		if not check(width<=label.size.x+0.01 and label.tooltip_text==label.text,"主城余额被截断或缺少完整提示：%s"%label.text):return false
	return true

func check_wallet_balances(coins:int,vouchers:int) -> bool:
	return check(label_value("WalletCoinsBalance")==str(coins) and label_value("WalletVouchersBalance")==str(vouchers),"钱包余额错误：%s / %s"%[label_value("WalletCoinsBalance"),label_value("WalletVouchersBalance")])

func click_control(control:Control):
	if control==null:
		check(false,"缺少可点击控件")
		return
	var point:=control.get_global_rect().get_center()
	var motion:=InputEventMouseMotion.new()
	motion.position=point
	root.push_input(motion,true)
	await process_frame
	for down in [true,false]:
		var event:=InputEventMouseButton.new()
		event.position=point
		event.button_index=MOUSE_BUTTON_LEFT
		event.pressed=down
		root.push_input(event,true)
		await process_frame
	await process_frame

func wallet_ready(max_frames:=600) -> bool:
	var window=null
	for i in 20:
		await process_frame
		window=ui.layer.find_child("WalletWindow",true,false)
		if window!=null:break
	if window==null:
		check(false,"钱包窗口未打开")
		return false
	for i in max_frames:
		await process_frame
		if not is_instance_valid(window):break
		if not bool(window.get("loading")):
			await process_frame
			await process_frame
			return true
	check(false,"钱包真实请求超时")
	return false

func open_wallet(node_name:String):
	var control:=ui.page.find_child(node_name,true,false) as Button
	if not check(control!=null and control.is_visible_in_tree(),"缺少主城钱包入口："+node_name):return
	await click_control(control)
	if ui.layer.find_child("WalletWindow",true,false)==null:
		# 首次点击偶尔落在刚调整过尺寸、尚未获得焦点的窗口上；补发一次真实点击。
		await click_control(control)
	if not await wallet_ready():return

func window_button(title:String) -> Button:
	var window=ui.layer.find_child("WalletWindow",true,false)
	if window==null:return null
	for b in window.find_children("*","Button",true,false):
		if b.is_visible_in_tree() and not b.disabled and b.text==title:return b
	return null

func filter_wallet(title:String,expect_present:String,expect_absent:String) -> bool:
	await click_control(window_button(title))
	if not await wallet_ready():return false
	if not check(has_label(ui.layer,expect_present),"筛选 %s 缺少：%s"%[title,expect_present]):return false
	if not expect_absent.is_empty() and not check(not has_label(ui.layer,expect_absent),"筛选 %s 不应包含：%s"%[title,expect_absent]):return false
	return true

func admin_call(method:int,path:String,body,key:String="",token:String="") -> Dictionary:
	var req:=HTTPRequest.new()
	req.timeout=8
	req.max_redirects=0
	root.add_child(req)
	var headers:=PackedStringArray(["Content-Type: application/json"])
	if token!="":headers.append("Authorization: Bearer "+token)
	if key!="":headers.append("Idempotency-Key: "+key)
	var payload:=""
	if body!=null:payload=JSON.stringify(body)
	var err:=req.request("http://127.0.0.1:%d/admin/api%s"%[port,path],headers,method,payload)
	if err!=OK:
		req.queue_free()
		return {"status":0,"data":{}}
	var reply:Array=await req.request_completed
	req.queue_free()
	var parsed=JSON.parse_string(reply[3].get_string_from_utf8())
	var data:Dictionary=parsed if parsed is Dictionary else {}
	return {"status":int(reply[1]) if reply[0]==HTTPRequest.RESULT_SUCCESS else 0,"data":data}

func admin_login() -> bool:
	var reply:Dictionary=await admin_call(HTTPClient.METHOD_POST,"/login",{"username":"wallet-admin","password":admin_password})
	if not check(reply.status==200 and not str(reply.data.get("token","")).is_empty(),"真实管理员登录失败：%s"%[reply]):return false
	admin_token=str(reply.data.token)
	return true

func admin_find_owner() -> bool:
	var reply:Dictionary=await admin_call(HTTPClient.METHOD_GET,"/wallets?keyword=whysss&page=1&page_size=20","","",admin_token)
	if not check(reply.status==200 and int(reply.data.get("total",0))==1 and reply.data.items.size()==1,"真实钱包列表未找到临时玩家：%s"%[reply]):return false
	var item:Dictionary=reply.data.items[0]
	owner_id=int(item.id)
	base_coins=int(item.coins)
	base_vouchers=int(item.vouchers)
	return check(owner_id>0 and item.username=="whysss","真实钱包列表账号字段异常：%s"%[item])

func adjust(currency:String,direction:String,amount:int,reason:String,key:String) -> bool:
	var reply:Dictionary=await admin_call(HTTPClient.METHOD_POST,"/wallets/%d/adjust"%owner_id,
		{"currency":currency,"direction":direction,"amount":amount,"reason":reason},key,admin_token)
	if not check(reply.status==200 and reply.data.get("replayed")==false and reply.data.entry.operator=="wallet-admin" and reply.data.entry.reason==reason,"后台调账失败或字段错误：%s / %s"%[key,reply]):return false
	return true

func unchanged_wallet(stage:String,coins:int,vouchers:int) -> bool:
	var remote:Dictionary=await ui.net.send("team")
	return check(remote.wallet.coins==coins and int(remote.wallet.vouchers)==vouchers and remote.wallet.films==10 and ui.team.wallet.coins==coins and int(ui.team.wallet.vouchers)==vouchers,"%s远端或本地余额不符"%stage) and check_music()
