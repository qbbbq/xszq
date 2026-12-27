extends SceneTree

class Mock extends "res://network.gd":
	var team:Dictionary
	var writes:=[]
	var failure:=0
	var query:={}
	var delayed:=""
	var read_error:=""
	var team_reads:=0
	var stamina_reads:=0
	var product:={"id":42,"name":"至尊强化卡","kind":"item","item":102,"quote_version":3,"stock_version":11,"stock":12,"unit_price":800,"remaining":7,"seller_id":6,"expires_at":90000000}
	func send(path:String,data:Dictionary={},key:="") -> Dictionary:
		await get_tree().process_frame
		if path==delayed:
			for i in 24:await get_tree().process_frame
		if path=="team":team_reads+=1
		if path==read_error:return {"error":"读取失败","status":0 if path=="team" else 500}
		if key!="":
			writes.append([path,data.duplicate(),key])
			if failure!=0:return {"status":maxi(0,failure),"error":"测试错误"}
			if path=="actions":
				var asset:Dictionary=team.equipment[0] if data.has("gear_id") else team.cards[0]
				match data.kind:
					"enhance":
						if data.has("material_id"):
							var material:=preload("res://roster.gd").find(team.cards,"id",data.material_id)
							team.cards.erase(material)
							asset.level+=1
							return {"kind":"enhance","card_id":asset.id,"level":asset.level,"success":true,"material_consumed":true,"film_consumed":false}
					"use_exp":return {"kind":data.kind,"player_id":data.player_id,"level":30 if data.item==104 else 5}
					"enhance_gear":return {"kind":data.kind,"success":false,"level":0,"material_consumed":true}
					"open_all","open_pack","redeem_random","redeem_choice":return {"kind":data.kind,"success":true,"rewards":{"301":1}}
					"equip","wear_gear":asset.player_id=data.player_id
					"unequip","remove_gear":asset.player_id=null
					"lock","unlock":
						if data.has("item"):asset=preload("res://roster.gd").find(team.items,"item",data.item)
						asset.locked=data.kind=="lock"
			return {"id":42,"kind":data.get("kind","item"),"level":2,"success":true,"film_consumed":false}
		var result:={"server_time":1000000,"total":9,"page":data.get("page",1)}
		match path:
			"stamina":
				stamina_reads+=1
				return {"energy":20,"drinks":5,"remaining_seconds":0}
			"team":return team.duplicate(true)
			"exchange/rules":return {"min_price":1,"max_price":9999999,"hours":72,"fee_bps":500,"max_listings":10}
			"exchange/mine":result.listings=[product.merged({"seller_id":8},true)]
			"exchange/listings","exchange/shop":
				query=data
				var rows:=[product,product.merged({"id":43,"kind":"card","quality":5,"version_id":101,"position":"FW","level":3,"growth_level":5,"experience":4200,"name":"测试前锋"},true),product.merged({"id":44,"kind":"gear","gear_kind":"boots","name":"疾风球鞋","stats":[8,0,3,4,0]},true)]
				for i in 5:rows.append(product.merged({"id":45+i,"item":101,"name":"普通强化卡","seller_id":8},true))
				if path=="exchange/shop" and data.get("status")=="permanent":
					rows[6]=product.merged({"id":48,"name":"卡牌保护膜","item":106,"unit_price":50,"stock":0,"unlimited":true},true)
					rows[7]={"id":49,"name":"体力水","kind":"drink","stock":0,"unlimited":true,"unit_price":10,"quote_version":3}
				result["products" if path.ends_with("shop") else "listings"]=rows
				result.batch={"expires_at":9000000}
			"exchange/history":
				var sale:=product.merged({"direction":"sell","quantity":3,"total":2400,"fee":120,"delta":2280,"created_at":1797936000000})
				result.trades=[sale,sale.merged({"id":43,"direction":"buy","delta":-2400},true),sale.merged({"id":44,"direction":"system","delta":-2400,"fee":0},true)]
		return result.duplicate(true)

var app
var net:=Mock.new()
var failures:=0

func _initialize():run.call_deferred()

func check(ok:bool,msg:String):
	if not ok:
		failures+=1
		printerr("FAIL: ",msg)

func find(key:String,scope:Node=null) -> Control:
	if not scope:scope=app
	for b in scope.find_children("*","Control",true,false):
		if b.is_visible_in_tree() and (b.name==key or (b is Button and b.text==key)):return b
	return null

func click(key:String,scope:Node=null):
	var b:=find(key,scope)
	check(b!=null,key)
	if not b:return
	var pos:=b.get_global_rect().get_center()
	var motion:=InputEventMouseMotion.new()
	motion.position=pos
	root.push_input(motion,true)
	check(root.gui_get_hovered_control()==b,key+" 热区被遮挡："+str(root.gui_get_hovered_control()))
	for down in [true,false]:
		var e:=InputEventMouseButton.new()
		e.position=pos
		e.button_index=MOUSE_BUTTON_LEFT
		e.pressed=down
		root.push_input(e,true)
	for i in 9:await process_frame

func shot(key:String):
	if DisplayServer.get_name()=="headless":
		await process_frame
		return
	await RenderingServer.frame_post_draw
	check(root.get_texture().get_image().save_png(OS.get_environment("TEMP").path_join("opencode/football-"+key+".png"))==OK,"截图")

func edit(key:String,value:String):
	var input:=find(key) as LineEdit
	input.text=value
	input.text_changed.emit(value)

func check_order_limits():
	var before:=net.writes.size()
	var order:=preload("res://exchange_order.gd").new()
	order.open(app,app.layer,"list",net.product.merged({"remaining":1000000000},true),
		{"min_price":1,"max_price":9999999999,"hours":72,"fee_bps":500},app.refresh)
	for field in ["Quantity","UnitPrice"]:
		edit("Quantity","1")
		edit("UnitPrice","1")
		var input:=find(field) as LineEdit
		await click(field)
		edit(field,"1000000000")
		check(not order.confirm.disabled,field+" 合法十位数")
		input.caret_column=input.text.length()
		var digit:=InputEventKey.new()
		digit.keycode=KEY_1
		digit.unicode=49
		digit.pressed=true
		root.push_input(digit,true)
		await process_frame
		check(input.text=="10000000001" and order.confirm.disabled,field+" 键入第十一位不能保留合法前缀提交")
		for value in ["10000000001","9223372036854775808","9".repeat(80)]:
			edit(field,"1")
			input.clear()
			input.insert_text_at_caret(value)
			await process_frame
			check(input.text==value and order.confirm.disabled and order.fee.text.is_empty(),field+" 整段插入必须完整拒绝："+str(value.length())+" 位")
			if order.confirm.disabled:await click("确认上架")
	edit("Quantity","1000000000")
	edit("UnitPrice","9223372037")
	check(order.confirm.disabled and order.total.text=="总额过大","总额溢出")
	await click("确认上架")
	check(net.writes.size()==before,"非法订单不发请求")
	edit("UnitPrice","9223372036")
	check(not order.confirm.disabled and "9223372036000000000" in order.total.text,"更正为未溢出金额后恢复确认")
	# 不发送 text_changed，验证提交时也会检查完整输入。
	order.price.text="10000000001"
	await click("确认上架")
	check(net.writes.size()==before and find("确认上架")!=null and order.confirm.disabled,"提交时重新校验超长单价")
	await click("取消")

func run():
	app=preload("res://main.tscn").instantiate()
	app.net.free()
	app.net=net
	app.music_settings_path=""
	root.add_child(app)
	net.token="offline"
	var card:={"version_id":101,"id":77,"player_id":null,"level":2,"locked":false,"growth_level":3,"experience":2300}
	net.team={"manager":"测试经理","club":"测试队","wallet":{"vouchers":6000,"coins":200,"films":1},"versions":[{"id":101,"name":"测试前锋","quality":5,"position":"FW","code":"test"}],"players":[],"cards":[card,card.merged({"id":78,"frozen":true,"level":1},true)],"items":[],"equipment":[{"id":23,"kind":"boots","name":"疾风球鞋","level":0,"player_id":null,"locked":false,"bonus":[8,0,3,4,0]}],"enhancement_chances":[10000,8500],"supreme_enhancement_chances":[10000,10000],"gear_enhancement_chances":[10000,9000,8000,7000,6000,5000,4000,3000,2000]}
	var names:=["普通强化卡","至尊强化卡","经验卡（中）","满级卡","强化石","卡牌保护膜","不错卡包","传奇卡包","至尊碎片"]
	var usages:=["强化任意品质球员卡","强化任意品质球员卡，成功率增加20个百分点","球员经验 +1000","球员直升 LV30","强化球鞋、手套或勋章","球员卡强化失败时消耗并保留材料","随机获得一张不错球员卡","随机获得一张传奇球员卡","100 个随机兑换，200 个自选至尊球员卡"]
	for i in 9:
		net.team.items.append({"item":101+i,"name":names[i],"usage":usages[i],"available":[10,3,5,3,10,1,2,1,200][i],"frozen":2 if i in [0,6] else 0,"locked":i==7,"tradable":i!=2})
	net.team.version_profiles={"101":{"rating":92,"portrait_file":"114.png","position_codes":"CF/LW","level":1,"country":"中国","club":"测试队","skill_status":"none","base_stats":[92,40,81,76,12]}}
	app.team=net.team.duplicate(true)
	app.show_tab(0)
	await process_frame
	await check_order_limits()
	await click("游戏交易所")
	if not find("Exchange"):
		check(false,"主城未打开交易所")
		quit(1)
		return
	var first_reads:=net.team_reads
	net.delayed="exchange/rules"
	await click("我要出售")
	check(find("Sellcard77")!=null and find("Sellcard77").disabled,"慢网先展示背包，规则未返回前不允许上架")
	var window=find("Exchange")
	window.deadline=1
	await process_frame
	await process_frame
	check(find("重新加载")!=null,"请求未回调能主动超时恢复")
	net.delayed=""
	await click("重新加载")
	check(find("Sellcard77")!=null and not find("Sellcard77").disabled,"重试成功后可上架")
	await click("筛选")
	check(net.team_reads==first_reads+1,"仅主动重试回读一次资产，切页和筛选不重复同步")
	await click("交易大厅")
	check(find("Buy45").disabled,"禁止自购")
	check(has_text(find("Goods43").get_parent(),"经验 4200"),"交易大厅未显示挂单经验")
	check(find("Filterkind").get_item_text(3)=="道具","分类覆盖所有道具")
	await shot("market")
	var motion:=InputEventMouseMotion.new()
	motion.position=find("Goods43").get_global_rect().get_center()
	root.push_input(motion,true)
	await create_timer(0.4).timeout
	check(app.player_hover.card.visible,"球员悬浮")
	await shot("hover")
	await click("下一页")
	check(net.query.page==2 and net.query.page_size==8,"分页")
	edit("Filtername","测试")
	await click("筛选")
	check(net.query.name=="测试" and net.query.page==1 and not net.query.has("quality"),"筛选")
	net.delayed="exchange/listings"
	await click("刷新")
	await click("交易记录")
	for i in 25:await process_frame
	check(find("Trade42")!=null and not find("Buy42"),"旧分页请求不能覆盖新页")
	await click("交易大厅")
	await click("关闭交易所")
	for i in 25:await process_frame
	check(app.layer.get_child_count()==0 and not app.busy,"异步关闭")
	net.delayed=""
	await click("交易")
	await click("Buy42")
	edit("Quantity","8")
	check(find("确认购买").disabled,"不允许超量购买")
	edit("Quantity","3")
	check("2400" in find("Total").text,"总价")
	net.failure=-1
	await click("确认购买")
	net.failure=0
	net.team.wallet.vouchers=3600
	net.read_error="exchange/listings"
	await click("重试原操作")
	check(find("HomeVouchers").text=="3600" and find("重新加载")!=null,"写后列表失败仍应同步余额")
	net.read_error=""
	await click("重新加载")
	check(net.writes.size()==2 and net.writes[0]==net.writes[1] and net.writes[0][1]=={"listing_id":42,"quantity":3,"unit_price":800},"超时原键")
	await click("系统商城")
	await click("每日精选")
	check(net.query.status=="daily" and find("DailyClock")!=null,"精选")
	var first_clock:String=find("DailyClock").text
	await create_timer(1.1).timeout
	check(first_clock!=find("DailyClock").text,"精选实时倒计时")
	await click("Buy42")
	if not find("确认购买"):
		await shot("daily-error")
		check(false,"精选购买未打开")
		quit(1)
		return
	net.failure=409
	await click("确认购买")
	check(net.writes.size()==3 and net.writes.back()[1]=={"product_id":42,"quantity":1,"unit_price":800,"quote_version":3} and not find("确认购买"),"拒绝旧报价")
	net.failure=0
	net.product.stock=200
	net.product.unit_price=10
	await click("常驻商品")
	await click("Buy43")
	edit("Quantity","101")
	check(find("确认购买").disabled,"商城实例单次最多100件")
	edit("Quantity","100")
	var confirm:=find("确认购买") as Button
	confirm.pressed.emit()
	confirm.pressed.emit()
	for i in 9:await process_frame
	check(net.writes.size()==4 and net.writes.back()[0]=="exchange/shop/buy" and net.writes.back()[1]=={"product_id":43,"quantity":100,"unit_price":10,"quote_version":3},"重复确认只提交一次")
	check(net.query.status=="permanent" and find("Buy48")!=null and find("Buy49")!=null,"常驻补给")
	if find("Buy48").disabled or find("Buy49").disabled or not has_text(app.layer,"不限量"):
		check(false,"补给旧库存为零也应不限量")
		quit(1)
		return
	await click("Buy48")
	check(find("UnitPrice").text=="50","保护膜单价")
	await click("确认购买")
	check(net.writes.back()[1]=={"product_id":48,"quantity":1,"unit_price":50,"quote_version":3},"保护膜订单")
	var supply_reads:=net.stamina_reads
	await click("Buy49")
	if not find("确认购买"):
		check(false,"体力水确认框未打开")
		quit(1)
		return
	check(has_text(app.layer,"存入体能饮料，使用时体能 +5，可超过 20"),"说明使用时才恢复")
	edit("Quantity","101")
	check(not find("确认购买").disabled,"饮料不是实例商品")
	edit("Quantity","2")
	net.failure=408
	await click("确认购买")
	check(find("重试原操作")!=null and net.stamina_reads==supply_reads,"408 保留订单等待重试")
	net.failure=0
	await click("重试原操作")
	check(net.writes[-1]==net.writes[-2] and not net.writes[-1][2].is_empty(),"408 复用原请求和幂等键")
	check(net.writes.back()[0]=="exchange/shop/buy" and net.writes.back()[1]=={"product_id":49,"quantity":2,"unit_price":10,"quote_version":3},"体力水订单")
	check(net.stamina_reads==supply_reads+1 and app.stamina.drinks==5 and app.stamina.energy==20,"购买只回读饮料")
	net.product.stock=12
	net.product.unit_price=800
	await click("我要出售")
	if not find("Sellcard77"):
		await shot("inventory-error")
		check(false,"出售列表未打开")
		quit(1)
		return
	check(find("Sellcard77")!=null and not find("Sellcard78"),"过滤冻结实例")
	find("Filterposition").select(5)
	await click("筛选")
	check(find("Sellcard77")!=null and not find("Sellgear23"),"位置筛选")
	await click("重置")
	await click("Sellgear23")
	edit("UnitPrice","100")
	await click("确认上架")
	check(net.writes.back()[1]=={"kind":"gear","instance_id":23,"quantity":1,"unit_price":100},"装备实例")
	check(not find("Sellitem103"),"禁止交易道具不进入出售页")
	await click("Sellitem102")
	edit("UnitPrice","10000000")
	check(find("确认上架").disabled,"上架单价上限")
	edit("UnitPrice","19")
	check("预计到账 19" in find("Fee").text,"手续费向下取整")
	edit("UnitPrice","800")
	edit("Quantity","3")
	check("120" in find("Fee").text and "2280" in find("Fee").text,"费用")
	await shot("sell")
	await click("确认上架")
	check(net.writes.back()[1]=={"kind":"item","item":102,"quantity":3,"unit_price":800},"上架")
	await click("我的摊位")
	await shot("mine")
	await click("撤单")
	await click("确认撤单")
	check(net.writes.back()[1]=={"listing_id":42},"撤单")
	await click("交易记录")
	for pair in [[42,"卖出","+2280"],[43,"买入","-2400"],[44,"系统购买","-2400"]]:
		var labels:=find("Trade%d"%pair[0]).find_children("*","Label",true,false).map(func(l):return l.text)
		check(pair[1] in labels and pair[2] in labels,"记录方向和实际收支："+pair[1])
	await shot("history")
	root.size=Vector2i(900,850)
	await click("系统商城")
	await shot("narrow")
	await click("关闭交易所")
	check(app.tab==0 and not find("Exchange"),"返回主城")
	await app.open_exchange_sale("card",card)
	check(find("UnitPrice")!=null and not find("Quantity").editable,"背包直售入口")
	await click("取消")
	await check_bag_sale_notice()
	if "--with-bag" in OS.get_cmdline_user_args():
		await bag_and_lab()
		await check_trade_sync(false)
		await check_trade_sync(true)
		net.token="offline"
		app.team=net.team.duplicate(true)
		app.show_tab(0)
		await process_frame
	await click("交易")
	await click("Buy42")
	net.failure=401
	await click("确认购买")
	check(app.team.is_empty() and not app.busy,"401")
	app.queue_free()
	await create_timer(0.15).timeout
	print("exchange failures: ",failures)
	quit(int(failures>0))

func check_bag_sale_notice():
	await click("我的背包")
	await click("装备")
	await click("上架")
	edit("UnitPrice","100")
	var writes:=net.writes.size()
	net.team.equipment[0].frozen=true
	await click("确认上架")
	check(net.writes.size()==writes+1 and net.writes.back()[0]=="exchange/list","背包直售只提交一次")
	check(not app.busy and find("Bag") and app.bag_kind=="gear" and app.team.equipment[0].frozen and find("上架").disabled,"直售回读冻结状态并重绘装备页")
	await create_timer(0.6).timeout
	var notices:Array=app.notice.find_children("*","Label",true,false)
	check(notices.any(func(label):return label.text=="上架成功" and label.is_visible_in_tree() and root.get_visible_rect().encloses(label.get_global_rect())),"背包直售同步重绘后成功提示仍在可视区")
	await shot("bag-sale-success")
	await click("俱乐部")
	net.team.equipment[0].frozen=false

func bag_and_lab():
	net.team.enhancement_chances.append(7000)
	net.team.supreme_enhancement_chances.append(9000)
	net.team.players=[{"id":81,"version_id":101,"starter":false,"growth_level":4,"experience":3200,"level":null}]
	for i in 10:
		net.team.versions.append({"id":301+i,"name":"齐达内(至尊)" if i==2 else "至尊前锋","quality":8,"position":"FW","code":"vip-%d"%i})
		if i<9:net.team.version_profiles[str(301+i)]=net.team.version_profiles["101"].merged({"portrait_file":"114.png" if i==0 else "absent.png"},true)
	net.team.equipment.append(net.team.equipment[0].merged({"id":24,"frozen":true},true))
	for id in [25,26]:
		net.team.equipment.append(net.team.equipment[0].merged({"id":id,"kind":"medal","name":"荣誉勋章","player_id":81 if id==26 else null},true))
	app.team=net.team.duplicate(true)
	await click("我的背包")
	await shot("bag-card")
	await click("上架")
	check(find("UnitPrice")!=null,"背包直售")
	check(has_text(find("Order"),"经验 2300"),"上架确认未显示培养进度")
	var motion:=InputEventMouseMotion.new()
	motion.position=find("装备").get_global_rect().get_center()
	root.push_input(motion,true)
	check(app.layer.is_ancestor_of(root.gui_get_hovered_control()),"上架弹窗必须拦截背包点击")
	await click("取消")
	check(find("已上架")==null and find("BagCard78")==null and find("BagCard77")!=null,"冻结卡不在球员卡背包展示")
	await click("锁定")
	check(net.writes.back()[1]=={"kind":"lock","card_id":77} and find("上架").disabled,"锁定卡不可上架")
	await click("解锁")
	await click("佩戴强化卡")
	await click("确认佩戴")
	check(net.writes.back()[1]=={"kind":"equip","card_id":77,"player_id":81},"佩戴卡片")
	check(find("已佩戴")==null and find("BagCard77")==null,"佩戴卡应离开背包")
	await app.submit({"kind":"unequip","card_id":77,"player_id":81})
	check(find("BagCard77")!=null,"卸下后回包")
	check(net.writes.back()[1]=={"kind":"unequip","card_id":77,"player_id":81},"卸下卡片")
	await click("装备")
	await click("锁定")
	check(net.writes.back()[1]=={"kind":"lock","gear_id":23},"装备锁定")
	check(find("佩戴").disabled and find("上架").disabled,"锁定装备不可用")
	await click("解锁")
	await click("选择装备 #24")
	check(find("佩戴").disabled and find("锁定").disabled and find("上架").disabled,"冻结装备只读")
	for id in [25,26]:
		await click("选择装备 #%d"%id)
		check(not find("佩戴") and not find("强化装备") and has_text(app.page,"暂未开放"),"勋章不应开放佩戴或强化")
	check(find("卸下")!=null and not find("卸下").disabled,"已有勋章应可卸下")
	await click("选择装备 #23")
	await shot("bag-gear")
	await click("佩戴")
	await click("确认佩戴")
	check(net.writes.back()[1]=={"kind":"wear_gear","gear_id":23,"player_id":81} and find("上架").disabled,"装备佩戴")
	await click("卸下")
	check(net.writes.back()[1]=={"kind":"remove_gear","gear_id":23,"player_id":81},"装备卸下")
	await click("上架")
	check(not find("Quantity").editable,"装备单件上架")
	await click("取消")
	await click("道具")
	await shot("bag")
	check(find("锁定").disabled,"部分冻结不能整组锁定")
	await click("上架")
	edit("Quantity","11")
	edit("UnitPrice","100")
	check(find("确认上架").disabled,"不能出售冻结数量")
	edit("Quantity","10")
	check(not find("确认上架").disabled,"可用量不应再次扣除冻结量")
	await click("取消")
	await check_growth()
	await click("选择道具 #101")
	net.team.items[0].frozen=0
	await app.refresh()
	await click("锁定")
	check(net.writes.back()[1]=={"kind":"lock","item":101} and find("上架").disabled,"道具锁定")
	await click("球员强化")
	await click("选择卡片 #77")
	check(find("开始强化").disabled,"不得自动改用强化卡")
	await click("普通强化卡")
	check(find("开始强化").disabled,"锁定道具不可强化")
	await click("卡片背包")
	await click("道具")
	await click("选择道具 #101")
	await click("解锁")
	await click("球员强化")
	await click("选择卡片 #77")
	await click("普通强化卡")
	check(has_text(app.page,"85%"),"普通概率")
	await click("开始强化")
	check(net.writes.back()[1]=={"kind":"enhance","item":101,"expected_level":2,"card_id":77,"film":false},"普通强化")
	await click("至尊强化卡")
	check(has_text(app.page,"100%"),"至尊概率封顶")
	await click("使用保护膜")
	await shot("lab")
	await click("开始强化")
	check(net.writes.back()[1]=={"kind":"enhance","item":102,"expected_level":2,"card_id":77,"film":true},"至尊及保护膜")
	net.team.items[1].available=0
	net.team.items[5].available=0
	net.team.items[5].frozen=1
	net.team.cards.append(net.team.cards[1].merged({"id":79,"frozen":false,"growth_level":2,"experience":1234},true))
	await app.refresh()
	check(find("开始强化").disabled and not find("使用保护膜") and not app.use_film,"至尊耗尽不能改用副卡，膜冻结应取消勾选")
	await click("同版 +1")
	await shot("lab-card")
	net.team.cards.append(net.team.cards.back().merged({"id":80},true))
	await app.refresh()
	await click("选择同版材料")
	await click("LabCard80")
	check(app.selected_material==80,"手选第二张副卡")
	net.team.cards.back().locked=true
	var before:=net.writes.size()
	for i in 2:
		await app.refresh()
		check(find("开始强化").disabled and not find("LabMaterialCard"),"手选失效后第 %d 次同步不可自动替换"%(i+1))
	net.team.cards.back().locked=false
	await app.refresh()
	await click("至尊强化卡")
	await click("同版 +1")
	await click("LabCard77")
	check(find("开始强化").disabled and not find("LabMaterialCard"),"原卡恢复、切回同版和重选同一主卡后仍需明确选副卡")
	await click("开始强化")
	check(net.writes.size()==before,"失效副卡未重选不得发起强化")
	await click("选择同版材料")
	await click("LabCard79")
	check(has_text(app.page,"经验 2300") and has_text(app.page,"经验 1234"),"主副卡培养进度不正确")
	await click("开始强化")
	check(has_text(app.layer,"培养记录") and has_text(app.layer,"经验 1234"),"未提示副卡培养损失")
	await click("取消")
	check(net.writes.size()==before,"取消强化仍提交")
	await click("开始强化")
	await click("确认强化")
	check(net.writes.back()[1]=={"kind":"enhance","material_id":79,"expected_level":2,"card_id":77,"film":false},"只提交未冻结同版 +1")
	var remaining:=preload("res://roster.gd").materials(app.team.cards,app.team.cards[0])
	check(app.team.cards[0].level==3 and remaining.size()==1 and remaining[0].id==80,"强化成功消耗 #79，仍有可用副卡 #80")
	check(find("开始强化").disabled and not find("LabMaterialCard"),"消耗后不能自动选下一张副卡")
	before=net.writes.size()
	await app.refresh()
	check(find("开始强化").disabled and not find("LabMaterialCard"),"再次同步仍需重选副卡")
	if find("开始强化").disabled:await click("开始强化")
	check(net.writes.size()==before,"消耗后未重选不得提交")
	await click("选择同版材料")
	await click("LabCard80")
	check(app.selected_material==80 and not find("开始强化").disabled,"手动选择剩余副卡恢复强化")
	await click("俱乐部")

func has_text(scope:Node,value:String) -> bool:
	return scope.find_children("*","Label",true,false).any(func(l):return value in l.text)

func check_growth():
	var first:=find("选择道具 #101").position
	check(find("选择道具 #106").position.y==first.y and find("选择道具 #107").position.x==first.x and has_text(app.page,"×12"),"六列与持有量")
	await click("选择道具 #109")
	check(find("自选兑换")!=null,"碎片独立入口")
	if not find("自选兑换"):return
	for n in [99,100,199,200]:
		net.team.items[8].available=n
		await app.refresh()
		check(find("随机兑换").disabled==(n<100) and find("自选兑换").disabled==(n<200),"碎片边界 %d"%n)
	var before:=net.writes.size()
	await click("自选兑换")
	check(find("PlayerPortrait301",app.layer).texture==load("res://assets/portraits/114.png") and find("PlayerPortrait303",app.layer).texture==null,"自选列表仅显示目录指定且存在的头像")
	await shot("choice")
	await click("下一页",app.layer)
	check(find("Choice309")!=null and not find("Choice310"),"只显示有效至尊目录")
	edit("ChoiceSearch","vip-2")
	await click("Choice303")
	check(find("WebPlayerCard",app.layer)!=null,"确认显示所选版本完整卡面")
	check(find("PlayerPortrait303",app.layer).texture==null,"缺资源不借用其他版本头像")
	check(app.layer.find_children("*","Label",true,false).any(func(l):return l.text.contains("齐达内") and l.text.ends_with("+1") and l.text.count("至尊")==1),"确认标题只显示一次品质")
	await shot("choice-confirm")
	check(has_text(app.layer,"vip-2") and has_text(app.layer,"#303") and has_text(app.layer,"剩余 0"),"版本与消耗确认")
	await click("取消")
	check(net.writes.size()==before,"取消不扣料")
	await click("自选兑换")
	await click("Choice301")
	check(find("PlayerPortrait301",app.layer).texture==load("res://assets/portraits/114.png"),"确认页沿用原目录头像")
	net.failure=409
	await click("确认兑换")
	check(net.writes.back()[1]=={"kind":"redeem_choice","item":109,"version_id":301} and has_text(app.notice,"测试错误"),"失效不换版本")
	net.failure=-1
	await click("随机兑换")
	await click("确认兑换")
	net.failure=0
	net.read_error="team"
	await click("重试原操作")
	check(net.writes[-1]==net.writes[-2] and net.writes[-1][1]=={"kind":"redeem_random","item":109},"随机原键重试")
	net.read_error=""
	net.team.items[8].available=100
	await click("重新同步")
	check(net.writes.size()==before+3 and find("自选兑换").disabled and has_text(app.layer,"至尊前锋"),"只读重试和奖励")
	await click("确定")
	await click("一键全部打开")
	check(has_text(app.layer,"不错 ×2，传奇 ×0，橙卡 ×0，元老 ×0"),"全开确认排除冻结锁定")
	await click("确认打开")
	check(net.writes.back()[1]=={"kind":"open_all","nice_count":2,"legend_count":0},"全开显式零")
	await click("确定")
	await click("选择道具 #107")
	await click("打开一个")
	await click("确认打开")
	check(net.writes.back()[1]=={"kind":"open_pack","item":107},"单开")
	await click("确定")
	await click("选择道具 #103")
	check(find("上架").disabled and not find("使用").disabled,"禁售不禁用")
	await click("使用")
	await click("确认使用")
	check(net.writes.back()[1]=={"kind":"use_exp","item":103,"player_id":81,"expected_level":4},"实例成长等级")
	await click("选择道具 #104")
	net.team.players[0].growth_level=30
	await click("使用")
	await click("确认使用")
	check(net.writes.back()[1].item==104 and find("使用").disabled,"满级拦截")
	await click("选择道具 #105")
	await click("前往装备")
	await click("强化装备")
	check(has_text(app.layer,"100%"),"装备概率按 +0 索引")
	await click("确认强化")
	check(net.writes.back()[1]=={"kind":"enhance_gear","item":105,"gear_id":23,"expected_level":0} and has_text(app.notice,"强化失败"),"装备失败回执")
	await click("道具")

func check_trade_sync(logout:bool):
	await click("交易")
	await click("我要出售")
	await click("Sellcard77")
	edit("UnitPrice","100")
	var before:=net.writes.size()
	var reads:=net.team_reads
	net.team.cards[0].frozen=true
	net.read_error="team"
	await click("确认上架")
	check(net.writes.size()==before+1 and net.team_reads==reads+1,"订单只提交一次，随后回读资产")
	var exchange:=find("Exchange")
	var close_button:=find("关闭交易所")
	var motion:=InputEventMouseMotion.new()
	motion.position=close_button.get_global_rect().get_center()
	root.push_input(motion,true)
	check(root.gui_get_hovered_control()!=close_button,"回读超时必须拦截关闭热区")
	exchange.close()
	check(find("Exchange")!=null and find("重新同步",app.overlay)!=null and find("退出登录",app.overlay)!=null,"不能关闭露出旧资产，必须可重试或退出")
	if not find("重新同步",app.overlay):
		net.read_error=""
		net.team.cards[0].frozen=false
		return
	app.show_tab(2)
	check(app.tab==0 and app.busy,"旧快照不能用于打开背包")
	await click("重新同步",app.overlay)
	check(net.team_reads==reads+2 and find("重新同步",app.overlay)!=null and find("退出登录",app.overlay)!=null,"连续超时仍有恢复路径")
	net.read_error=""
	if logout:
		await click("退出登录",app.overlay)
		check(app.team.is_empty() and net.token=="" and not app.busy and not find("Exchange"),"退出清除旧资产和遮罩")
	else:
		net.delayed="team"
		await click("重新同步",app.overlay)
		exchange.close()
		check(app.busy and find("Exchange")!=null,"重试中不能关窗")
		for i in 24:await process_frame
		net.delayed=""
		check(net.team_reads==reads+3 and not app.busy and not find("Sellcard77"),"成功同步后恢复列表并移除冻结卡")
		await click("关闭交易所")
		await click("我的背包")
		check(not find("BagCard77"),"回到背包不可操作已上架卡")
		await click("俱乐部")
	check(net.writes.size()==before+1,"回读重试和退出不得重发订单")
	net.team.cards[0].frozen=false
