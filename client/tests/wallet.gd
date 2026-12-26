extends SceneTree

const LONG_REASON="管理员发放节日活动补偿奖励用于验证超长原因省略和悬停提示"
var failed:=false
var failures:=0
var ui
var net

class Gate:
	extends RefCounted
	signal finished

class OfflineNetwork:
	extends "res://network.gd"
	var requests:Array=[]
	var queue:Array=[]
	var default_reply:Dictionary={}
	func send(path:String,data:Dictionary={},_key:="") -> Dictionary:
		requests.append([path,data.duplicate(true)])
		var entry:Dictionary={"reply":default_reply}
		if not queue.is_empty():entry=queue.pop_front()
		if entry.has("gate"):
			await entry.gate.finished
		for i in maxi(1,int(entry.get("frames",1))):await get_tree().process_frame
		return entry.get("reply",{}).duplicate(true)

class Offline extends "res://main.gd":
	func _ready():
		setup()
		net.free()
		layer=Control.new()
		notice=Control.new()
		overlay=Control.new()
		for surface in [layer,notice,overlay]:place(self,surface,0,0,1280,720)
		player_hover=PlayerHover.new()
		player_hover.app=self
		add_child(player_hover)

func _initialize():
	run.call_deferred()

func check(ok:bool,message:String):
	if not ok:
		failures+=1
		failed=true
		printerr("FAIL: ",message)

func team_with(wallet:Dictionary) -> Dictionary:
	return {"manager":"钱包测试","club":"黑银测试队","wallet":wallet.duplicate(true),
		"players":[{"id":1,"version_id":101,"starter":true}],
		"cards":[{"id":1,"version_id":101,"level":1}]}

func wallet_item(id:int,currency:String,direction:String,delta:int,balance_after:int,source:String,reason:String,created_at:int) -> Dictionary:
	return {"id":id,"currency":currency,"direction":direction,"delta":delta,"balance_after":balance_after,
		"source":source,"reason":reason,"created_at":created_at}

func coins_items() -> Array:
	var reasons=["期初余额","管理员发放补偿","分解球员卡 #42",LONG_REASON,"管理员扣减",
		"分解球员卡 #43","管理员发放奖励","分解球员卡 #44","管理员扣减原因","期初余额"]
	var rows:Array=[]
	for i in 10:
		var income:=i%2==0
		var source:="admin_grant" if income else "admin_deduct"
		if i in [0,9]:source="opening"
		elif i in [2,5,7]:source="dismantle"
		elif i==4:source="quest"
		rows.append(wallet_item(i+1,"coins","income" if income else "expense",100 if income else -50,
			(i+1)*100,source,reasons[i],1790000000000+i*60000))
	return rows

func page_items(currency:String,page:int) -> Array:
	var rows:Array=[]
	var prefix:="金币" if currency=="coins" else "点券"
	for i in 10:
		var id:=(page-1)*10+i+1
		rows.append(wallet_item(id,currency,"income" if i%2==0 else "expense",10+i if i%2==0 else -(10+i),
			id*10,"admin_grant" if i%2==0 else "admin_deduct","%s第%d页第%d条"%[prefix,page,i],1790000000000+id*60000))
	return rows

func voucher_page_items(page:int) -> Array:
	var rows:Array=[]
	for i in 10:
		var id:=(page-1)*10+i+1
		rows.append(wallet_item(id,"vouchers","income" if i%2==0 else "expense",20+i if i%2==0 else -(20+i),
			id*20,"admin_grant" if i%2==0 else "admin_deduct","点券第%d页第%d条"%[page,i],1790000000000+id*60000))
	return rows

func reply_for(currency:String,filter_type:String,page:int,total:int,items:Array,coins:=123,vouchers:=45) -> Dictionary:
	return {"balances":{"coins":coins,"vouchers":vouchers},"currency":currency,"type":filter_type,
		"items":items,"page":page,"page_size":10,"total":total}

func label_text(node_name:String,scope:Node=null) -> String:
	if scope==null:scope=ui.page
	var label=scope.find_child(node_name,true,false)
	if label is Label and label.is_visible_in_tree():return label.text
	return "<missing>"

func has_label(scope:Node,value:String) -> bool:
	if not is_instance_valid(scope):return false
	return scope.find_children("*","Label",true,false).any(func(l):return l.is_visible_in_tree() and l.text==value)

func find_button(scope:Node,title:String) -> Button:
	if not is_instance_valid(scope):return null
	for b in scope.find_children("*","Button",true,false):
		if b.is_visible_in_tree() and b.text==title:return b
	return null

func press(scope:Node,title:String) -> bool:
	var b:=find_button(scope,title)
	check(b!=null,"缺少按钮："+title)
	if b==null:return false
	b.pressed.emit()
	await process_frame
	return true

func wallet_window() -> Node:
	return ui.layer.find_child("WalletWindow",true,false)

func wait_wallet(max_frames:=40):
	var window:=wallet_window()
	if window==null:
		check(false,"钱包窗口未打开")
		return
	for i in max_frames:
		await process_frame
		if not bool(window.get("loading")) and is_instance_valid(window):
			await process_frame
			return
	check(false,"钱包请求超时")

func click_point(point:Vector2) -> Control:
	var motion:=InputEventMouseMotion.new()
	motion.position=point
	root.push_input(motion,true)
	await process_frame
	var hovered:=root.gui_get_hovered_control()
	for down in [true,false]:
		var event:=InputEventMouseButton.new()
		event.position=point
		event.button_index=MOUSE_BUTTON_LEFT
		event.pressed=down
		root.push_input(event,true)
		await process_frame
	return hovered

func is_selected(b:Button) -> bool:
	check(b!=null,"选中按钮不存在")
	if b==null:return false
	var ink:=b.get_theme_color("font_color")
	var style:=b.get_theme_stylebox("normal") as StyleBoxFlat
	return ink==Color("ffe3a1") and style!=null and style.border_color==Color("eac17a") and style.bg_color.get_luminance()<0.2

func fits_label(label:Label) -> bool:
	if label==null or not is_instance_valid(label) or not label.is_visible_in_tree():return false
	var font:Font=label.get_theme_font("font")
	var px:int=label.get_theme_font_size("font_size")
	var width:float=font.get_string_size(label.text,HORIZONTAL_ALIGNMENT_LEFT,-1,px).x
	return width<=label.size.x+0.01

func check_home_hotspots():
	check(ui.page.find_children("ResourceSlot*","Panel",true,false).size()==3,"首页应有三个独立资源槽")
	for key in ["HomeFilms","HomePlayers","HomeCards"]:check(not ui.page.find_child(key,true,false),"残留资源："+key)
	for title in ["补充保护膜","获取球员卡"]:check(not find_button(ui.page,title),"残留热区："+title)
	check(not ui.page.find_children("*","Label",true,false).any(func(l):return l.text.contains("首发") or l.text.contains("替补") or l.text.contains("练习赛")),"首页残留人数或练习赛提示")
	var coins_btn=ui.page.find_child("HomeWalletCoins",true,false) as Button
	var vouchers_btn=ui.page.find_child("HomeWalletVouchers",true,false) as Button
	check(coins_btn!=null and vouchers_btn!=null,"缺少金币或点券钱包热区")
	if coins_btn==null or vouchers_btn==null:return
	check(coins_btn.tooltip_text=="打开钱包 · 金币 "+label_text("HomeCoins") and vouchers_btn.tooltip_text=="打开钱包 · 点券 "+label_text("HomeVouchers"),"金币和点券热区完整余额提示")
	check(not coins_btn.get_global_rect().intersects(vouchers_btn.get_global_rect()),"金币与点券热区互相重叠")
	var coin_label=ui.page.find_child("HomeCoins",true,false) as Label
	var voucher_label=ui.page.find_child("HomeVouchers",true,false) as Label
	var voucher_icon=ui.page.find_child("HomeVoucherIcon",true,false) as TextureRect
	if coin_label:check(coins_btn.get_global_rect().has_point(coin_label.get_global_rect().get_center()),"金币热区未覆盖金币标签")
	if voucher_label:check(vouchers_btn.get_global_rect().has_point(voucher_label.get_global_rect().get_center()),"点券热区未覆盖点券标签")
	if voucher_icon:check(vouchers_btn.get_global_rect().has_point(voucher_icon.get_global_rect().get_center()),"点券热区未覆盖点券图标")
	for title in ["经理人信息","体能饮料","邮件","同步","退出登录","体育场","中心球场","游戏交易所","合成研究所","荣誉殿堂","俱乐部会所","礼包","球员图鉴","下一页经理人"]:
		var old=find_button(ui.page,title)
		check(old!=null,"缺少旧热区："+title)
		if old==null:continue
		check(not coins_btn.get_global_rect().intersects(old.get_global_rect()),"金币热区遮挡旧热区："+title)
		check(not vouchers_btn.get_global_rect().intersects(old.get_global_rect()),"点券热区遮挡旧热区："+title)

func check_home_balance(coins:int,vouchers:int,context:String):
	ui.team=team_with({"coins":coins,"films":10,"vouchers":vouchers})
	ui.show_tab(0)
	await process_frame
	var coin_label=ui.page.find_child("HomeCoins",true,false) as Label
	var voucher_label=ui.page.find_child("HomeVouchers",true,false) as Label
	if coin_label==null or voucher_label==null:
		check(false,context+" 缺少主城余额标签")
		return
	check(coin_label.text==str(coins),"金币完整数值 %s: %s"%[context,coin_label.text])
	check(voucher_label.text==str(vouchers),"点券完整数值 %s: %s"%[context,voucher_label.text])
	check(fits_label(coin_label),"金币不省略 %s：%.1f/%.1f px"%[context,coin_label.get_theme_font("font").get_string_size(coin_label.text,HORIZONTAL_ALIGNMENT_LEFT,-1,coin_label.get_theme_font_size("font_size")).x,coin_label.size.x])
	check(fits_label(voucher_label),"点券不省略 %s：%.1f/%.1f px"%[context,voucher_label.get_theme_font("font").get_string_size(voucher_label.text,HORIZONTAL_ALIGNMENT_LEFT,-1,voucher_label.get_theme_font_size("font_size")).x,voucher_label.size.x])
	check(coin_label.size.x>=88 and voucher_label.size.x>=88,"金币与点券标签宽度至少88px：%s/%s"%[coin_label.size.x,voucher_label.size.x])
	check(coin_label.get_theme_color("font_color")==Color.WHITE,"HomeCoins 保持白色")
	check(voucher_label.get_theme_color("font_color")==Color("ffe3a1"),"HomeVouchers 保持浅金")
	check(coin_label.tooltip_text==str(coins),"HomeCoins tooltip 完整余额")
	check(voucher_label.tooltip_text==str(vouchers),"HomeVouchers tooltip 完整余额")
	check_home_hotspots()

func check_home_click(node_name:String,currency:String,balance:int,context:String):
	var label=ui.page.find_child(node_name,true,false) as Label
	check(label!=null,context+" 缺少标签")
	if label==null:return
	net.requests.clear()
	net.queue=[{"frames":1,"reply":reply_for(currency,"all",1,1,[wallet_item(300,currency,"income",1,balance,"opening",context+"记录",1790000000000)],balance,balance)}]
	var hit_control:Control=await click_point(label.get_global_rect().get_center())
	check(hit_control is Button and hit_control.text=="打开钱包",context+" 热区实际命中："+str(hit_control))
	await process_frame
	await wait_wallet()
	check(net.requests.size()==1 and net.requests[0][1]=={"currency":currency,"type":"all","page":1,"page_size":10},context+" 打开正确币种钱包")
	check(find_button(ui.layer,"关闭钱包")!=null,context+" 钱包窗口打开")
	check(await press(ui.layer,"关闭钱包"),context+" 关闭钱包")
	await process_frame

func check_stamina():
	if not ui.has_method("refresh_stamina"):
		check(false,"缺少体能同步")
		return
	net.requests.clear()
	var full:={"energy":20,"drinks":3,"remaining_seconds":0}
	net.queue=[{"reply":{"energy":19.0,"drinks":3.0,"remaining_seconds":65.0}}]
	await ui.refresh_stamina()
	check(label_text("HomeStamina")=="19/20" and label_text("HomeRecovery")=="01:05","服务端剩余秒数")
	var gate:=Gate.new()
	net.queue=[{"gate":gate,"reply":full}]
	ui.stamina.deadline_ms=Time.get_ticks_msec()-1
	for i in 4:await process_frame
	check(net.requests==[["stamina",{}],["stamina",{}]] and label_text("HomeStamina")=="19/20","到期只查询一次，不本地加点")
	gate.finished.emit()
	for i in 3:await process_frame
	check(label_text("HomeStamina")=="20/20" and ui.stamina.deadline_ms==0,"满体能停表")
	await click_point(ui.page.find_child("HomeStamina",true,false).get_global_rect().get_center())
	check(has_label(ui.layer,"剩余 3 瓶饮料。使用 1 瓶增加 5 点体能，可超过 20 点。"),"确认显示库存及超额规则")
	await press(ui.layer,"取消")
	check(net.requests.size()==2,"取消不扣饮料")
	net.queue=[{"reply":{"status":0,"error":"断线"}},{"reply":{"energy":25,"drinks":2,"remaining_seconds":0}}]
	await press(ui.page,"体能饮料")
	var confirm:=find_button(ui.layer,"使用饮料")
	check(confirm!=null,"需要确认")
	if not confirm:return
	confirm.pressed.emit()
	confirm.pressed.emit()
	for i in 3:await process_frame
	check(net.requests.size()==3 and label_text("HomeStamina")=="20/20","连点只提交一次，断线不发放")
	await press(ui.layer,"重试原操作")
	for i in 3:await process_frame
	check(net.requests.size()==4 and net.requests[2][0]=="stamina/drink" and not net.requests[2][1].get("request_id","").is_empty() and net.requests[2]==net.requests[3],"重试复用请求号")
	check(label_text("HomeStamina")=="25/20" and ui.stamina.deadline_ms==0,"超额保留")
	var source:=Control.new()
	ui.layer.add_child(source)
	net.queue=[{"reply":{"energy":0,"drinks":0,"remaining_seconds":900}}]
	await ui.prompt_stamina_drink()
	check(has_label(ui.layer,"体能不足") and not find_button(ui.layer,"使用饮料") and label_text("HomeRecovery")=="15:00","不足且零库存不允许提交")
	await press(ui.layer,"知道了")
	check(is_instance_valid(source) and source.is_inside_tree() and net.requests.size()==5,"保留来源，不自动开赛")
	var slow:=Gate.new()
	net.queue=[{"gate":slow,"reply":full},{"reply":{"energy":0,"drinks":2,"remaining_seconds":53}},{"reply":{"energy":5,"drinks":1,"remaining_seconds":52}}]
	ui.refresh_stamina()
	await ui.prompt_stamina_drink()
	await press(ui.layer,"使用饮料")
	slow.finished.emit()
	for i in 3:await process_frame
	check(net.requests.size()==8 and net.requests[7][0]=="stamina/drink" and net.requests[7][1]!=net.requests[2][1],"新确认换号且不自动开赛")
	check(is_instance_valid(source) and source.is_inside_tree() and label_text("HomeStamina")=="5/20" and label_text("HomeRecovery")=="00:52","使用后保留来源，迟到读不覆盖新时钟")
	ui.clear(ui.layer)
	net.queue=[{"reply":{"status":0,"error":"断线"}},{"reply":full}]
	await ui.refresh_stamina()
	check(ui.stamina.retry_ms>Time.get_ticks_msec(),"断线延迟重试")
	ui.stamina.retry_ms=Time.get_ticks_msec()-1
	for i in 4:await process_frame
	check(label_text("HomeStamina")=="20/20" and ui.stamina.retry_ms==0,"重连以服务端为准")
	net.requests.clear()
	net.queue=[{"reply":{"status":0,"error":"响应丢失"}},
		{"reply":{"energy":25,"drinks":2,"remaining_seconds":0}},
		{"reply":{"energy":30,"drinks":1,"remaining_seconds":0}}]
	await press(ui.page,"体能饮料")
	await press(ui.layer,"使用饮料")
	await process_frame
	await press(ui.layer,"稍后再试")
	for i in 4:await process_frame
	check(net.requests.size()==2 and net.requests[0][0]=="stamina/drink" and net.requests[1]==["stamina",{}],"满体能丢响应后应自动只读核对一次，不重发饮料")
	check(label_text("HomeStamina")=="25/20" and ui.stamina.drinks==2,"稍后再试应回读已扣瓶的超额体能")
	await press(ui.page,"体能饮料")
	check(not find_button(ui.layer,"重试原操作"),"已扣瓶后不应再提示重试旧操作")
	if not await press(ui.layer,"使用饮料"):return
	for i in 3:await process_frame
	check(net.requests.size()==3 and net.requests[2][0]=="stamina/drink" and net.requests[2][1]!=net.requests[0][1] and label_text("HomeStamina")=="30/20","下一瓶一次确认即用新请求号")
	net.queue=[{"reply":{"status":404,"error":"旧服"}}]
	await ui.refresh_stamina()
	check(label_text("HomeStamina")=="--/20" and ui.stamina.deadline_ms==0,"旧服不伪造体能")
	if not failed:print("PASS: 体能到期与重连、超额、确认防重与重试、零库存、旧服和乱序响应")

func run():
	root.size=Vector2i(1280,720)
	ui=Offline.new()
	ui.music_settings_path=""
	root.add_child(ui)
	net=OfflineNetwork.new()
	ui.net=net
	ui.add_child(net)
	await process_frame
	ui.net.token="offline"
	ui.team=team_with({"films":0})
	ui.show_tab(0)
	await process_frame
	var home_coins=ui.page.find_child("HomeCoins",true,false)
	var home_vouchers=ui.page.find_child("HomeVouchers",true,false)
	var home_films=ui.page.find_child("HomeFilms",true,false)
	check(home_coins is Label and home_coins.text=="0","旧存档缺金币按0："+str(home_coins))
	check(home_vouchers is Label and home_vouchers.text=="0","旧存档缺点券按0："+str(home_vouchers))
	check(home_films==null and ui.team.wallet.films==0,"隐藏保护膜而不更改资产")
	await check_home_balance(10000,99999,"5位余额")
	await check_home_click("HomeCoins","coins",10000,"5位金币")
	await check_home_click("HomeVouchers","vouchers",99999,"5位点券")
	await check_home_balance(9999999999,9999999999,"10位余额")
	await check_home_click("HomeCoins","coins",9999999999,"10位金币")
	await check_home_click("HomeVouchers","vouchers",9999999999,"10位点券")
	ui.team=team_with({"coins":7,"films":10,"vouchers":3})
	ui.show_tab(0)
	await process_frame
	home_coins=ui.page.find_child("HomeCoins",true,false)
	home_vouchers=ui.page.find_child("HomeVouchers",true,false)
	check(home_coins is Label and home_coins.is_visible_in_tree() and home_coins.text=="7","主城金币余额")
	check(home_vouchers is Label and home_vouchers.is_visible_in_tree() and home_vouchers.text=="3","主城点券余额")
	check(ui.team.wallet.films==10 and ui.team.players.size()==1 and ui.team.cards.size()==1,"主城保留旧资产")
	if home_coins==null or home_vouchers==null:
		await finish()
		return
	var voucher_icon=ui.page.find_child("HomeVoucherIcon",true,false) as TextureRect
	check(voucher_icon!=null and voucher_icon.is_visible_in_tree() and voucher_icon.texture!=null and voucher_icon.texture.resource_path.ends_with("voucher.svg"),"主城点券图标")
	var coin_center:Vector2=home_coins.get_global_rect().get_center()
	var voucher_center:Vector2=home_vouchers.get_global_rect().get_center()
	var first_reply:=reply_for("coins","all",1,25,coins_items())
	net.requests.clear()
	net.queue=[{"frames":1,"reply":first_reply}]
	var hit_control:Control=await click_point(coin_center)
	check(hit_control is Button and hit_control.text=="打开钱包","金币区域实际命中打开钱包："+str(hit_control))
	await process_frame
	if wallet_window()==null:
		check(false,"点击金币未打开钱包")
		await finish()
		return
	await wait_wallet()
	check(wallet_window()!=null and ui.layer.find_child("WalletPanel",true,false)!=null,"点击金币打开 WalletWindow")
	check(net.requests.size()==1 and net.requests[0][0]=="wallet","钱包请求路径")
	check(net.requests.size()==1 and net.requests[0][1]=={"currency":"coins","type":"all","page":1,"page_size":10},"默认请求参数："+str(net.requests[0][1]))
	check(label_text("WalletCoinsBalance",ui.layer)=="123","金币余额卡")
	check(label_text("WalletVouchersBalance",ui.layer)=="45","点券余额卡")
	check(int(ui.team.wallet.coins)==123 and int(ui.team.wallet.vouchers)==45 and int(ui.team.wallet.films)==10,"balances 更新 team.wallet")
	check(label_text("HomeCoins")=="123" and label_text("HomeVouchers")=="45","余额刷新主城顶部")
	var reason_labels:Array=ui.layer.find_children("WalletReason*","Label",true,false)
	check(reason_labels.size()==10,"流水每页渲染10条："+str(reason_labels.size()))
	check(label_text("WalletSource4",ui.layer)=="任务奖励","任务流水来源")
	for row in coins_items():check(has_label(ui.layer,row["reason"]),"流水原因显示："+row["reason"])
	var time_label=ui.layer.find_child("WalletTime0",true,false)
	var time_pattern:=RegEx.new()
	time_pattern.compile("^\\d{4}-\\d{2}-\\d{2} \\d{2}:\\d{2}$")
	check(time_label is Label and time_pattern.search(time_label.text)!=null,"本地时间格式："+str(time_label.text if time_label else ""))
	var balance_label=ui.layer.find_child("WalletBalanceAfter0",true,false)
	check(balance_label is Label and balance_label.text=="余额 100","变动后余额显示："+str(balance_label))
	var long_label=ui.layer.find_child("WalletReason3",true,false)
	check(long_label is Label and long_label.text==LONG_REASON and long_label.tooltip_text==LONG_REASON and long_label.clip_text,"超长原因省略且悬停保留全文")
	var plus_labels:Array=ui.layer.find_children("*","Label",true,false).filter(func(l):return l.is_visible_in_tree() and l.text=="+100")
	var minus_labels:Array=ui.layer.find_children("*","Label",true,false).filter(func(l):return l.is_visible_in_tree() and l.text=="-50")
	check(not plus_labels.is_empty() and not minus_labels.is_empty(),"收入支出带正负号")
	if not plus_labels.is_empty():
		var gold:Color=plus_labels[0].get_theme_color("font_color")
		check(gold.r>0.85 and gold.g>0.7 and gold.r>gold.b,"收入使用浅金")
	if not minus_labels.is_empty():
		var gray:Color=minus_labels[0].get_theme_color("font_color")
		check(gray.r>0.5 and absf(gray.r-gray.g)<0.12 and absf(gray.g-gray.b)<0.12,"支出使用银灰")
	check(is_selected(find_button(ui.layer,"金币")) and not is_selected(find_button(ui.layer,"点券")),"默认选中金币")
	check(is_selected(find_button(ui.layer,"全部")) and not is_selected(find_button(ui.layer,"收入")) and not is_selected(find_button(ui.layer,"支出")),"默认筛选全部")
	check(has_label(ui.layer,"1 / 3"),"首屏页码 1 / 3")
	check(find_button(ui.layer,"上一页").disabled and not find_button(ui.layer,"下一页").disabled,"首页翻页边界")

	net.requests.clear()
	var big_page:=page_items("coins",2)
	big_page[0]=wallet_item(11,"coins","income",1000000000,9999999999,"admin_grant","金币第2页第1条",1790000000000)
	big_page[1]=wallet_item(12,"coins","expense",-1000000000,9999999999,"admin_deduct","金币第2页第2条",1790000000000)
	net.queue=[{"frames":1,"reply":reply_for("coins","all",2,25,big_page)}]
	check(await press(ui.layer,"下一页"),"点击下一页")
	await wait_wallet()
	check(net.requests.size()==1 and net.requests[0][1]=={"currency":"coins","type":"all","page":2,"page_size":10},"下一页请求第二页")
	check(has_label(ui.layer,"2 / 3") and has_label(ui.layer,"金币第2页第1条"),"第二页内容与页码")
	check(not find_button(ui.layer,"上一页").disabled and not find_button(ui.layer,"下一页").disabled,"中间页按钮可用")
	var big_delta=ui.layer.find_child("WalletDelta0",true,false) as Label
	var big_after=ui.layer.find_child("WalletBalanceAfter0",true,false) as Label
	var neg_delta=ui.layer.find_child("WalletDelta1",true,false) as Label
	check(big_delta!=null and big_delta.text=="+1000000000" and fits_label(big_delta),"最大单笔收入完整显示且不省略")
	check(big_delta!=null and big_delta.tooltip_text=="+1000000000","最大单笔收入保留 tooltip")
	check(neg_delta!=null and neg_delta.text=="-1000000000" and fits_label(neg_delta),"最大单笔支出完整显示且不省略")
	check(big_after!=null and big_after.text=="余额 9999999999" and fits_label(big_after),"最大变动后余额完整显示且不省略")

	net.requests.clear()
	net.queue=[{"frames":1,"reply":reply_for("vouchers","all",1,1,[wallet_item(1,"vouchers","income",30,30,"admin_grant","管理员发放点券",1790000000000)],210,66)}]
	check(await press(ui.layer,"点券"),"点击点券")
	await wait_wallet()
	check(net.requests.size()==1 and net.requests[0][1]=={"currency":"vouchers","type":"all","page":1,"page_size":10},"切换点券重置第一页")
	check(label_text("WalletCoinsBalance",ui.layer)=="210" and label_text("WalletVouchersBalance",ui.layer)=="66","切换后余额卡更新")
	check(has_label(ui.layer,"管理员发放点券") and has_label(ui.layer,"+30"),"切换点券后流水更新")
	check(is_selected(find_button(ui.layer,"点券")) and not is_selected(find_button(ui.layer,"金币")),"选中点券高亮")
	check(is_selected(find_button(ui.layer,"全部")),"切换货币保留全部筛选")

	net.requests.clear()
	net.queue=[{"frames":1,"reply":reply_for("vouchers","income",1,1,[wallet_item(2,"vouchers","income",40,106,"admin_grant","点券收入测试",1790000060000)],210,66)}]
	check(await press(ui.layer,"收入"),"点击收入")
	await wait_wallet()
	check(net.requests.size()==1 and net.requests[0][1]=={"currency":"vouchers","type":"income","page":1,"page_size":10},"筛选收入请求")
	check(has_label(ui.layer,"点券收入测试") and is_selected(find_button(ui.layer,"收入")) and not is_selected(find_button(ui.layer,"全部")),"收入筛选选中与内容")

	net.requests.clear()
	net.queue=[{"frames":1,"reply":reply_for("vouchers","expense",1,0,[],210,66)}]
	check(await press(ui.layer,"支出"),"点击支出")
	await wait_wallet()
	check(net.requests.size()==1 and net.requests[0][1]=={"currency":"vouchers","type":"expense","page":1,"page_size":10},"筛选支出请求")
	check(has_label(ui.layer,"暂无支出记录"),"空支出记录提示")
	check(has_label(ui.layer,"1 / 1") and find_button(ui.layer,"上一页").disabled and find_button(ui.layer,"下一页").disabled,"空记录分页边界")

	net.requests.clear()
	net.queue=[{"frames":1,"reply":reply_for("coins","expense",1,0,[],210,66)}]
	check(await press(ui.layer,"金币"),"空支出下切换金币")
	await wait_wallet()
	check(net.requests.size()==1 and net.requests[0][1]=={"currency":"coins","type":"expense","page":1,"page_size":10},"切换货币保留当前筛选")
	check(has_label(ui.layer,"暂无支出记录"),"金币空支出提示")

	net.requests.clear()
	net.queue=[{"frames":1,"reply":reply_for("coins","all",1,0,[],210,66)}]
	check(await press(ui.layer,"全部"),"切回全部")
	await wait_wallet()
	check(net.requests.size()==1 and net.requests[0][1]=={"currency":"coins","type":"all","page":1,"page_size":10},"筛选全部请求")
	check(has_label(ui.layer,"暂无金币明细"),"空金币记录提示")
	check(has_label(ui.layer,"1 / 1") and find_button(ui.layer,"上一页").disabled and find_button(ui.layer,"下一页").disabled,"空金币分页边界")

	net.requests.clear()
	net.queue=[{"frames":1,"reply":reply_for("vouchers","all",1,25,voucher_page_items(1),210,66)}]
	check(await press(ui.layer,"点券"),"进入点券分页")
	await wait_wallet()
	check(has_label(ui.layer,"1 / 3") and find_button(ui.layer,"上一页").disabled and not find_button(ui.layer,"下一页").disabled,"点券首页边界")
	net.requests.clear()
	net.queue=[{"frames":1,"reply":reply_for("vouchers","all",2,25,voucher_page_items(2),210,66)}]
	check(await press(ui.layer,"下一页"),"点券第二页")
	await wait_wallet()
	check(net.requests.size()==1 and net.requests[0][1]["page"]==2,"第二页请求")
	check(has_label(ui.layer,"2 / 3") and has_label(ui.layer,"点券第2页第1条"),"点券第二页内容")
	net.requests.clear()
	net.queue=[{"frames":1,"reply":reply_for("vouchers","all",3,25,voucher_page_items(3),210,66)}]
	check(await press(ui.layer,"下一页"),"点券第三页")
	await wait_wallet()
	check(net.requests.size()==1 and net.requests[0][1]["page"]==3,"第三页请求")
	check(has_label(ui.layer,"3 / 3") and not find_button(ui.layer,"上一页").disabled and find_button(ui.layer,"下一页").disabled,"末页下一页禁用")
	net.requests.clear()
	net.queue=[{"frames":1,"reply":reply_for("vouchers","all",2,25,voucher_page_items(2),210,66)}]
	check(await press(ui.layer,"上一页"),"上一页")
	await wait_wallet()
	check(net.requests.size()==1 and net.requests[0][1]["page"]==2 and has_label(ui.layer,"2 / 3"),"上一页请求第二页")

	net.requests.clear()
	net.queue=[{"frames":3,"reply":{"error":"钱包服务暂时不可用","status":500}}]
	check(await press(ui.layer,"下一页"),"请求失败页")
	check(has_label(ui.layer,"- / -") and has_label(ui.layer,"共 0 条") and not has_label(ui.layer,"2 / 3") and not has_label(ui.layer,"共 25 条"),"加载中不显示旧分页统计")
	check(find_button(ui.layer,"上一页").disabled and find_button(ui.layer,"下一页").disabled,"加载中禁用翻页")
	await wait_wallet()
	check(net.requests.size()==1 and net.requests[0][1]=={"currency":"vouchers","type":"all","page":3,"page_size":10},"失败前发出第三页请求")
	check(has_label(ui.layer,"钱包服务暂时不可用"),"失败显示中文错误")
	check(find_button(ui.layer,"重试")!=null,"失败显示重试按钮")
	check(ui.layer.find_children("WalletReason*","Label",true,false).is_empty(),"失败不显示旧流水或假数据")
	check(has_label(ui.layer,"- / -") and has_label(ui.layer,"共 0 条") and not has_label(ui.layer,"2 / 3") and not has_label(ui.layer,"共 25 条"),"失败时不残留旧分页统计")
	check(find_button(ui.layer,"上一页").disabled and find_button(ui.layer,"下一页").disabled,"失败时禁用翻页")
	net.requests.clear()
	net.queue=[{"frames":1,"reply":reply_for("vouchers","all",3,25,voucher_page_items(3),210,66)}]
	check(await press(ui.layer,"重试"),"点击重试")
	await wait_wallet()
	check(net.requests.size()==1 and net.requests[0][1]=={"currency":"vouchers","type":"all","page":3,"page_size":10},"重试沿用原参数")
	check(find_button(ui.layer,"重试")==null and has_label(ui.layer,"点券第3页第1条"),"重试成功恢复流水")
	check(has_label(ui.layer,"3 / 3") and has_label(ui.layer,"共 25 条"),"重试成功恢复分页统计")

	net.requests.clear()
	net.queue=[{"frames":3,"reply":{"error":"筛选加载失败","status":500}}]
	check(await press(ui.layer,"收入"),"第3页切换筛选失败")
	check(has_label(ui.layer,"- / -") and has_label(ui.layer,"共 0 条") and not has_label(ui.layer,"3 / 3") and not has_label(ui.layer,"共 25 条"),"切换筛选加载中不残留旧统计")
	await wait_wallet()
	check(has_label(ui.layer,"筛选加载失败"),"切换筛选失败提示")
	check(has_label(ui.layer,"- / -") and has_label(ui.layer,"共 0 条") and not has_label(ui.layer,"3 / 3") and not has_label(ui.layer,"共 25 条"),"第3页切换筛选失败后不显示旧总数页数")
	check(find_button(ui.layer,"上一页").disabled and find_button(ui.layer,"下一页").disabled,"筛选失败后分页禁用")
	net.requests.clear()
	net.queue=[{"frames":1,"reply":reply_for("vouchers","income",1,25,voucher_page_items(1),210,66)}]
	check(await press(ui.layer,"重试"),"切换筛选失败后重试")
	await wait_wallet()
	check(net.requests.size()==1 and net.requests[0][1]=={"currency":"vouchers","type":"income","page":1,"page_size":10},"重试切换筛选后的第一页")
	check(has_label(ui.layer,"1 / 3") and has_label(ui.layer,"共 25 条") and not has_label(ui.layer,"- / -"),"切换筛选重试成功恢复统计")
	net.requests.clear()
	net.queue=[{"frames":1,"reply":reply_for("vouchers","all",1,25,voucher_page_items(1),210,66)}]
	check(await press(ui.layer,"全部"),"恢复全部筛选")
	await wait_wallet()

	net.requests.clear()
	net.queue=[{"frames":1,"reply":reply_for("coins","all",1,1,[wallet_item(9,"coins","income",10,500,"opening","切换后金币记录",1790000000000)],500,70)}]
	check(await press(ui.layer,"金币"),"回到金币筛选")
	await wait_wallet()
	check(has_label(ui.layer,"切换后金币记录") and has_label(ui.layer,"1 / 1"),"金币重新请求回到第一页")
	var stale_reply:=reply_for("coins","income",1,1,[wallet_item(10,"coins","income",1,111,"admin_grant","过期响应",1790000000000)],111,22)
	var fresh_reply:=reply_for("coins","expense",1,1,[wallet_item(11,"coins","expense",-5,555,"admin_deduct","最新响应",1790000000000)],555,88)
	net.requests.clear()
	net.queue=[{"frames":9,"reply":stale_reply},{"frames":1,"reply":fresh_reply}]
	check(await press(ui.layer,"收入"),"乱序慢请求")
	check(net.requests.size()==1,"慢请求已发出")
	check(await press(ui.layer,"支出"),"乱序期间切换支出")
	await wait_wallet()
	check(net.requests.size()==2,"乱序两个请求均已发出")
	check(net.requests[0][1]["type"]=="income" and net.requests[1][1]["type"]=="expense" and net.requests[1][1]["page"]==1,"乱序请求参数")
	check(has_label(ui.layer,"最新响应") and not has_label(ui.layer,"过期响应"),"快响应先显示")
	check(label_text("WalletCoinsBalance",ui.layer)=="555" and label_text("WalletVouchersBalance",ui.layer)=="88","快响应更新余额")
	for i in 12:await process_frame
	check(not has_label(ui.layer,"过期响应"),"过期慢响应被忽略")
	check(label_text("WalletCoinsBalance",ui.layer)=="555" and label_text("WalletVouchersBalance",ui.layer)=="88","过期响应不覆盖余额")
	check(int(ui.team.wallet.coins)==555 and int(ui.team.wallet.vouchers)==88,"过期响应不覆盖 team.wallet")
	check(is_selected(find_button(ui.layer,"支出")) and is_selected(find_button(ui.layer,"金币")),"过期响应不改变当前选中")

	ui.tab=0
	ui.player_id=77
	ui.bag_filter=2
	ui.bag_query="abc"
	ui.selected=5
	ui.bench_position="FW"
	ui.offset=12
	var team_snapshot:Dictionary=ui.team.duplicate(true)
	check(await press(ui.layer,"关闭钱包"),"关闭钱包按钮")
	await process_frame
	check(wallet_window()==null and ui.layer.get_child_count()==0,"关闭清空 layer")
	check(ui.tab==0 and ui.player_id==77 and ui.bag_filter==2 and ui.bag_query=="abc" and ui.selected==5 and ui.bench_position=="FW" and ui.offset==12,"关闭保留页面选择状态")
	check(ui.team.duplicate(true)==team_snapshot,"关闭不改变球队资产")
	check(is_instance_valid(home_coins) and home_coins.is_visible_in_tree() and home_coins.text=="555","关闭不重建主城")
	check(is_instance_valid(home_vouchers) and home_vouchers.text=="88","关闭后点券标签仍在")

	var vlabel=ui.page.find_child("HomeVouchers",true,false) as Label
	net.requests.clear()
	net.queue=[{"frames":1,"reply":reply_for("vouchers","all",1,1,[wallet_item(12,"vouchers","income",20,88,"admin_grant","后台调账后最新记录",1790000000000)],999,88)}]
	hit_control=await click_point(vlabel.get_global_rect().get_center())
	check(hit_control is Button and hit_control.text=="打开钱包","点券区域实际命中打开钱包："+str(hit_control))
	await process_frame
	await wait_wallet()
	check(net.requests.size()==1 and net.requests[0][1]=={"currency":"vouchers","type":"all","page":1,"page_size":10},"点券入口默认请求")
	check(label_text("WalletCoinsBalance",ui.layer)=="999" and label_text("WalletVouchersBalance",ui.layer)=="88","再次打开读取最新余额")
	check(has_label(ui.layer,"后台调账后最新记录"),"再次打开显示最新流水")
	check(label_text("HomeCoins")=="999" and label_text("HomeVouchers")=="88","再次打开刷新主城")
	check(await press(ui.layer,"关闭钱包"),"再次关闭")
	await process_frame

	var changed:=team_with({"coins":321,"films":12,"vouchers":65})
	net.requests.clear()
	net.queue=[{"frames":1,"reply":changed},{"reply":{"energy":20,"drinks":3,"remaining_seconds":0}}]
	ui.refresh()
	await process_frame
	for i in 30:
		if not ui.busy:break
		await process_frame
	await process_frame
	check(net.requests==[["team",{}],["stamina",{}]],"同步请求 team 和 stamina")
	check(label_text("HomeCoins")=="321" and label_text("HomeVouchers")=="65" and ui.team.wallet.films==12 and label_text("HomeStamina")=="20/20","同步刷新主城新余额")

	var large:=team_with({"coins":9999999999,"films":12,"vouchers":8888888888})
	net.requests.clear()
	net.queue=[{"frames":1,"reply":large}]
	ui.refresh()
	await process_frame
	for i in 30:
		if not ui.busy:break
		await process_frame
	await process_frame
	check(label_text("HomeCoins")=="9999999999" and label_text("HomeVouchers")=="8888888888","同步可显示十位余额")
	check(fits_label(ui.page.find_child("HomeCoins",true,false) as Label) and fits_label(ui.page.find_child("HomeVouchers",true,false) as Label),"同步刷新后十位余额仍不省略")
	check((ui.page.find_child("HomeCoins",true,false) as Label).tooltip_text=="9999999999" and (ui.page.find_child("HomeVouchers",true,false) as Label).tooltip_text=="8888888888","同步刷新后余额 tooltip 为完整数值")
	check_home_hotspots()

	net.requests.clear()
	net.queue=[{"frames":5,"reply":reply_for("coins","all",1,1,[wallet_item(13,"coins","income",500,333,"admin_grant","迟到响应",1790000000000)],333,33)}]
	ui.open_wallet("coins")
	await process_frame
	check(wallet_window()!=null,"关闭中测试的钱包已打开")
	check(await press(ui.layer,"关闭钱包"),"加载中关闭钱包")
	await process_frame
	check(wallet_window()==null and ui.layer.get_child_count()==0,"加载中关闭清空 layer")
	for i in 10:await process_frame
	check(label_text("HomeCoins")=="9999999999" and label_text("HomeVouchers")=="8888888888" and int(ui.team.wallet.coins)==9999999999,"关闭后迟到响应被忽略")
	await check_stamina()
	await finish()

func finish():
	if is_instance_valid(ui):ui.queue_free()
	await process_frame
	await process_frame
	if failures==0:print("PASS: 钱包顶部余额、入口、筛选分页、空状态、失败重试、乱序与关闭隔离")
	quit(1 if failed else 0)
