extends "res://tests/wallet_live.gd"

const Roster = preload("res://roster.gd")
var seller_id:int
var buyer_id:int
var card:Dictionary
var gear:Dictionary
var special:Dictionary

func control(key:String) -> Control:
	for node in ui.find_children("*","Control",true,false):
		if node.is_visible_in_tree() and (node.name==key or (node is Button and node.text==key)):return node
	return null

func tap(key:String):
	if failed:return
	var b:=control(key) as Button
	if not check(b!=null and not b.disabled,"缺少可点击按钮："+key):return
	var point:=b.get_global_rect().get_center()
	var motion:=InputEventMouseMotion.new()
	motion.position=point
	root.push_input(motion,true)
	if not check(root.gui_get_hovered_control()==b,"热区被遮挡：%s，实际 %s"%[key,root.gui_get_hovered_control()]):return
	for down in [true,false]:
		var e:=InputEventMouseButton.new()
		e.position=point
		e.button_index=MOUSE_BUTTON_LEFT
		e.pressed=down
		root.push_input(e,true)
	# 交易所在 team 返回后继续异步加载列表。
	for i in 900:
		await process_frame
		var market=ui.layer.get_node_or_null("Exchange")
		if not ui.busy and (not market or not has_label(market.body,"正在同步…")):
			await process_frame
			return
	check(false,"等待同步超时："+key)

func edit(key:String,value:String):
	var field:=control(key) as LineEdit
	if not check(field!=null and field.editable,"不可编辑："+key):return
	field.text=value
	field.text_changed.emit(value)

func login(buyer:bool) -> bool:
	if not ui.team.is_empty():await tap("退出登录")
	fill("Username","river" if buyer else "coast")
	fill("Password",OS.get_environment("CLUB_BUYER_PASSWORD" if buyer else "CLUB_SELLER_PASSWORD"))
	await touch("进入俱乐部")
	return not failed and check(ui.tab==0 and ui.team.get("club")==("江城联队" if buyer else "海风竞技"),"账号切换失败")

func grant(owner:int,item:int,count:int) -> bool:
	var reply:=await admin_call(HTTPClient.METHOD_POST,"/exchange/grant",{"owner_id":owner,"item":item,"quantity":count},"grant-%d-%d"%[owner,item],admin_token)
	return check(reply.status==200 and reply.data.item==item and reply.data.available==count,"后台发放失败：%d"%item)

func stock(item:int,available:int,frozen:=0) -> bool:
	var row:=Roster.find(ui.team.items,"item",item)
	return check(row.get("available")==available and row.get("frozen")==frozen,"道具 %d 应为 %d 可用、%d 冻结，实际 %s"%[item,available,frozen,row])

func sell(price:int,count:=1):
	await tap("上架")
	edit("UnitPrice",str(price))
	if count>1:edit("Quantity",str(count))
	if not check(str(price*count) in label_value("Total"),"上架总额错误"):return
	var bag:=control("Bag")
	await tap("确认上架")
	if failed:return
	if not check(control("Bag")!=null and control("Bag")!=bag and not control("Order"),"上架后未重绘背包"):return
	if not check(has_label(ui.notice,"上架成功"),"背包重绘后缺少上架成功反馈"):return
	var mine:Dictionary=await ui.net.send("exchange/mine")
	if not check(mine.get("total",0)>0 and mine.listings[0].unit_price==price and mine.listings[0].remaining==count,"上架未生效"):return

func offer_assets() -> bool:
	await tap("我的背包")
	card=ui.team.cards[0].duplicate(true)
	gear=ui.team.equipment[0].duplicate(true)
	await tap("选择卡片 #%d"%card.id)
	await sell(1000)
	if failed:return false
	# 球员卡页隐藏冻结卡；装备和道具页才提供“已上架”筛选。
	if not check(Roster.find(ui.team.cards,"id",card.id).get("frozen",false) and ui.selected!=card.id and not control("BagCard%d"%card.id) and control("BagCard%d"%ui.selected)!=null,"冻结球员仍可选择或背包未加载"):return false
	edit("BagSearch","#%d"%card.id)
	await process_frame
	if not check(ui.selected==0 and has_label(ui.page,"暂无可选卡片") and not control("上架") and not control("分解"),"按编号搜索仍可操作冻结球员"):return false
	var relist:Dictionary=await ui.net.send("exchange/list",{"kind":"card","instance_id":int(card.id),"quantity":1,"unit_price":1000},"frozen-relist")
	if not check(relist.get("status") in [400,409],"冻结球员可重复上架"):return false
	var dismantle:Dictionary=await ui.net.send("actions",{"kind":"dismantle","card_id":int(card.id),"expected_level":int(card.level)},"frozen-dismantle")
	if not check(dismantle.get("status") in [400,409],"冻结球员可分解"):return false
	await tap("装备")
	await tap("选择装备 #%d"%gear.id)
	await tap("强化装备")
	if not check(gear.level==0 and "成功率 100%" in all_text(ui.layer),"装备初始等级或概率错误"):return false
	await capture("growth-gear")
	await tap("确认强化")
	var upgraded:=Roster.find(ui.team.equipment,"id",gear.id)
	if not stock(105,0) or not check(upgraded.level==1,"装备未升至 +1"):return false
	for i in 5:
		if not check(upgraded.bonus[i]==floor((gear.bonus[i]*110+50)/100),"装备加成错误"):return false
	gear=upgraded.duplicate(true)
	await sell(200)
	if failed:return false
	await tap("已上架")
	if failed:return false
	await tap("选择装备 #%d"%gear.id)
	if not check(control("佩戴").disabled and control("上架").disabled,"冻结装备仍可操作"):return false
	await tap("道具")
	await tap("选择道具 #101")
	await sell(800,10)
	if not stock(101,0,10):return false
	for target in [{"card_id":int(card.id)},{"gear_id":int(gear.id)},{"item":101}]:
		var reply:Dictionary=await ui.net.send("actions",target.merged({"kind":"lock"}),"freeze-"+str(target.keys()[0]))
		if not check(reply.get("status") in [400,409],"冻结资产可锁定"):return false
	await tap("俱乐部")
	return not failed

func buy(row:Dictionary,count:=1):
	await tap("Buy%d"%row.id)
	if count>1:
		edit("Quantity",str(count))
		if not check("2400" in label_value("Total") and "17600" in label_value("Fee"),"拆买金额错误"):return
		await capture("growth-order")
	await tap("确认购买")
	check(has_label(ui.notice,"购买成功"),"购买失败："+all_text(ui.notice))

func buy_assets() -> bool:
	await tap("游戏交易所")
	var page:Dictionary=await ui.net.send("exchange/listings")
	if not check(page.get("total")==3,"大厅挂单数错误"):return false
	var stack:Dictionary=page.listings[0]
	if not check(stack.item==101 and stack.remaining==10 and stack.unit_price==800 and stack.fee_bps==500,"普通强化卡挂单错误"):return false
	if not check(page.listings[1].level==1 and page.listings[1].stats==gear.bonus,"装备挂单未保留强化属性"):return false
	await tap("Buy%d"%stack.id)
	if not check(control("确认购买").disabled and label_value("Fee")=="点券余额不足","余额不足未拦截"):return false
	var denied:Dictionary=await ui.net.send("exchange/buy",{"listing_id":int(stack.id),"quantity":3,"unit_price":800},"empty-wallet")
	if not check(denied.get("status")==409 and "余额不足" in denied.error,"服务端应拒绝透支"):return false
	await tap("取消")
	owner_id=buyer_id
	if not await adjust("vouchers","grant",20000,"交易测试点券","fund"):return false
	await tap("刷新")
	await capture("growth-hall")
	await buy(stack,3)
	if not stock(101,3) or not check(ui.team.wallet.vouchers==17600 and has_label(ui.layer,"余量 7"),"拆买余额或余量错误"):return false
	var history:Dictionary=await ui.net.send("exchange/history")
	var trade:Dictionary=history.trades[0]
	if not check(history.total==1 and trade.listing_id==stack.id and trade.quantity==3 and trade.total==2400 and trade.fee==120 and trade.net==2280 and trade.remaining==7 and trade.delta==-2400,"拆买结算错误"):return false
	await buy(page.listings[2])
	await buy(page.listings[1])
	return check(ui.team.wallet.vouchers==16400 and card in ui.team.cards and gear in ui.team.equipment,"球员或装备不是原实例，或扣款错误")

func shop() -> bool:
	await tap("系统商城")
	await tap("每日精选")
	var daily:Dictionary=await ui.net.send("exchange/shop",{"status":"daily","page_size":50})
	var counts:={}
	for product in daily.products:
		var q:=int(product.get("quality",0))
		counts[q]=counts.get(q,0)+1
		if not check(product.batch_id==daily.batch.id and product.stock==1 and (product.kind=="gear" if q==0 else product.kind=="card" and product.level==1),"精选批次或等级错误"):return false
	if not check(counts=={8:1,5:3,6:3,4:4,3:4,2:5,0:4} and control("DailyClock")!=null,"每日品质分布错误："+str(counts)):return false
	await capture("growth-daily")
	var offer:Dictionary=daily.products.filter(func(p):return p.get("quality")==2)[0]
	if not check(offer.unit_price==100 and control("Buy%d"%offer.id)!=null,"精选首页缺少优秀球员"):return false
	var before:Array=ui.team.cards.duplicate(true)
	await buy(offer)
	var added:Array=ui.team.cards.filter(func(c):return c not in before)
	if not check(added.size()==1 and added[0].version_id==offer.version_id and added[0].level==1 and ui.team.wallet.vouchers==16300,"精选发货错误"):return false
	special=added[0].duplicate(true)
	await tap("常驻商品")
	var permanent:Dictionary=await ui.net.send("exchange/shop",{"status":"permanent","page_size":50})
	var supplies:Array=permanent.products.filter(func(p):return p.has("item"))
	var normal:=Roster.find(supplies,"item",101)
	var item:=Roster.find(supplies,"item",102)
	if not check(permanent.total==4 and normal.unit_price==100 and item.unit_price==1000 and normal.stock==10000 and item.stock==10000,"常驻商品错误"):return false
	var film:=Roster.find(supplies,"item",106)
	var water:=Roster.find(permanent.products,"kind","drink")
	if not check(film.get("unit_price")==50 and water.get("unit_price")==10 and water.get("name")=="体力水","补给报价错误"):return false
	await capture("growth-shop")
	await tap("Buy%d"%item.id)
	# 同价下架再恢复，确认框内的旧版本不能成交。
	var form:={"id":int(item.id),"kind":"item","item":102,"unit_price":1000,"stock":int(item.stock)}
	var current:=item
	for enabled in [false,true]:
		form.enabled=enabled
		form.quote_version=int(current.quote_version)
		form.stock_version=int(current.stock_version)
		var reply:=await admin_call(HTTPClient.METHOD_POST,"/exchange/product",form,"toggle-"+str(enabled),admin_token)
		if not check(reply.status==200 and reply.data.quote_version>current.quote_version,"后台切换报价失败"):return false
		current=reply.data
	await tap("确认购买")
	if not check("交易状态已变化" in all_text(ui.notice) and not control("确认购买") and ui.team.wallet.vouchers==16300,"旧报价应拒绝并刷新"):return false
	if not stock(102,0):return false
	await buy(current)
	if not stock(102,1) or not check(ui.team.wallet.vouchers==15300,"至尊扣款错误"):return false
	await buy(normal)
	if not stock(101,4) or not check(ui.team.wallet.vouchers==15200,"普通扣款错误"):return false
	var sold:Dictionary=await ui.net.send("exchange/shop",{"status":"permanent"})
	for product in [normal,current]:
		if not check(Roster.find(sold.products,"id",product.id).stock==9999,"常驻库存错误"):return false
	await tap("关闭交易所")
	await tap("我的背包")
	edit("BagSearch","#%d"%special.id)
	await process_frame
	if not check(ui.selected==special.id,"未选中精选原卡"):return false
	await sell(400)
	await tap("道具")
	await tap("选择道具 #102")
	await sell(600)
	await tap("俱乐部")
	return stock(102,0,1)

func settle() -> bool:
	if not stock(101,0,7) or not check(ui.team.wallet.vouchers==3420 and not Roster.find(ui.team.cards,"id",card.id) and not Roster.find(ui.team.equipment,"id",gear.id),"卖方重登资产异常"):return false
	await tap("交易")
	await tap("我的摊位")
	if not check(has_label(ui.layer,"余量 7"),"摊位余量错误"):return false
	await tap("撤单")
	if not check(control("Quantity").text=="7" and not control("Quantity").editable,"撤单数量错误"):return false
	await tap("确认撤单")
	if not stock(101,7) or not check(ui.team.wallet.vouchers==3420 and has_label(ui.layer,"共 0 条"),"撤单未释放余量或收费"):return false
	await tap("交易记录")
	if not check(has_label(ui.layer,"+2280") and has_label(ui.layer,"卖出"),"卖出历史缺少净额"):return false
	await tap("交易大厅")
	var page:Dictionary=await ui.net.send("exchange/listings")
	if not check(page.total==2 and page.listings[1].instance_id==special.id and page.listings[0].item==102,"转售挂单错误"):return false
	await buy(page.listings[1])
	await buy(page.listings[0])
	await tap("关闭交易所")
	return stock(102,1) and check(special in ui.team.cards and ui.team.wallet.vouchers==2420,"转售未到账")

func rewards(before:Array,qualities:Array,chosen:=0) -> bool:
	var added:Array=ui.team.cards.filter(func(c):return not Roster.find(before,"id",c.id))
	if not check(ui.team.cards.size()==before.size()+qualities.size() and added.size()==qualities.size(),"发卡数量错误"):return false
	for c in added:
		var q:=int(ui.version(c).quality)
		if not check(q in qualities and c.level==1 and Roster.available(c) and (chosen==0 or c.version_id==chosen),"奖励品质、状态或版本错误"):return false
		qualities.erase(q)
	await tap("确定")
	return not failed

func growth() -> bool:
	var player:Dictionary=ui.team.players[0]
	for item in [103,104]:
		await tap("选择道具 #%d"%item)
		await tap("使用")
		var targets:Array=ui.layer.find_children("*","Button",true,false).filter(func(b):return "#%d  "%player.id in b.text)
		if not check(targets.size()==1,"找不到成长球员"):return false
		await tap(targets[0].text)
		if item==104:await capture("growth-player")
		await tap("确认使用")
		player=Roster.find(ui.team.players,"id",player.id)
		var level:=2 if item==103 else 30
		if not stock(item,0) or not check(player.growth_level==level and player.experience==(level-1)*1000,"球员等级或累计经验错误"):return false
		for i in 5:
			var bonus:=floori((player.base_stats[i]*(level-1)*player.growth_factor+5000)/10000.0)
			var total:=0
			for key in Roster.GROUPS[i]:
				var growth_value:=floori((player.base_attributes[key]*(level-1)*player.growth_factor+5000)/10000.0)
				var final_value:int=player.base_attributes[key]+growth_value+player.card_attributes[key]+player.gear_attributes[key]
				if not check(player.growth_attributes[key]==growth_value and player.attributes[key]==final_value,"球员成长错误："+key):return false
				total+=final_value
			var expected:=roundi(total/3.0)
			var delta:int=expected-player.base_stats[i]-bonus-player.card_bonus[i]-player.gear_bonus[i]
			if not check(player.growth_bonus[i]==bonus and player.rounding_delta[i]==delta and player.stats[i]==expected,"球员属性错误：%d 级第 %d 组"%[level,i]):return false
	var before:Array=ui.team.cards
	await tap("选择道具 #107")
	await tap("打开一个")
	await tap("确认打开")
	if not await rewards(before,[7]) or not stock(107,1):return false
	before=ui.team.cards
	await tap("一键全部打开")
	if not check("不错卡包 ×1，传奇卡包 ×2" in all_text(ui.layer),"全开确认数量错误"):return false
	await capture("growth-packs")
	await tap("确认打开")
	if not await rewards(before,[7,5,5]) or not stock(107,0) or not stock(108,0) or not stock(109,300):return false
	before=ui.team.cards
	await tap("选择道具 #109")
	await tap("随机兑换")
	if not check("消耗 100 碎片，剩余 200" in all_text(ui.layer),"随机兑换余额错误"):return false
	await tap("确认兑换")
	if not await rewards(before,[8]) or not stock(109,200):return false
	before=ui.team.cards
	var choices:Array=ui.team.versions.filter(func(v):return v.quality==8 and not Roster.profile_for(ui.team.version_profiles,v.id).is_empty())
	if not check(not choices.is_empty(),"临时服无至尊版本"):return false
	var v:Dictionary=choices.back()
	for confirm in [false,true]:
		await tap("自选兑换")
		if not confirm:await capture("growth-choice")
		edit("ChoiceSearch","#%d"%v.id)
		await process_frame
		await tap("Choice%d"%v.id)
		var desc:=all_text(ui.layer)
		if not check("%s  #%d"%[v.code,v.id] in desc and "消耗 200 碎片，剩余 0" in desc,"自选确认版本或余额错误"):return false
		if not confirm:
			await tap("取消")
			var snapshot:Dictionary=await ui.net.send("team")
			if not check(snapshot.cards==before and Roster.stock(snapshot,109)==200,"取消自选仍扣料或发卡"):return false
	await capture("growth-confirm")
	await tap("确认兑换")
	return await rewards(before,[8],int(v.id)) and stock(109,0)

func lab() -> bool:
	if not check(ui.team.wallet.vouchers==16150 and gear in ui.team.equipment and card in ui.team.cards and not Roster.find(ui.team.cards,"id",special.id),"转售后重登错误"):return false
	var grants:={102:40,103:1,104:1,105:3,107:2,108:2,109:300}
	for item in grants:
		if not await grant(buyer_id,item,grants[item]):return false
	await tap("同步")
	await tap("我的背包")
	await tap("道具")
	await tap("选择道具 #109")
	for item in range(101,110):
		if not stock(item,grants.get(item,4 if item==101 else 10)) or not check(control("选择道具 #%d"%item)!=null,"道具未显示 %d"%item):return false
	await capture("growth-bag")
	var stale:Dictionary=await ui.net.send("actions",{"kind":"enhance","card_id":int(card.id),"item":101,"expected_level":2},"stale-enhance")
	if not check(stale.get("status")==409,"过期强化等级未拒绝"):return false
	await tap("球员强化")
	await tap("选择卡片 #%d"%card.id)
	await tap("普通强化卡")
	await tap("开始强化")
	if not stock(101,3) or not check(Roster.find(ui.team.cards,"id",card.id).level==2 and ui.team.wallet.films==10,"普通强化错误"):return false
	var second:int=ui.team.cards.filter(func(c):return c.id!=card.id and c.level==1 and Roster.available(c))[0].id
	await tap("选择卡片 #%d"%second)
	await tap("至尊强化卡")
	await tap("使用保护膜")
	await create_timer(2.7).timeout
	await capture("growth-lab")
	await tap("开始强化")
	if not stock(102,39) or not check(Roster.find(ui.team.cards,"id",second).level==2 and ui.team.wallet.films==10,"至尊强化成功应耗材不耗膜"):return false
	# 真实随机强化：逐次核对成功耗材、失败耗膜，满级则换下一张。
	var left:=39
	var protected:=false
	for target in ui.team.cards.slice(0,5):
		if ui.tab==2:await tap("球员强化")
		if target.id!=ui.selected:
			await tap("选择卡片 #%d"%target.id)
			await tap("至尊强化卡")
		if not ui.use_film:await tap("使用保护膜")
		var level:=int(target.level)
		while level<9 and left>0:
			if not check(ui.use_film and ui.selected==target.id,"保护膜或主卡选择丢失"):return false
			await tap("开始强化")
			var after:=Roster.find(ui.team.cards,"id",target.id)
			if after.level==level:
				if not check(level>2 and ui.team.wallet.films==9 and "已消耗保护膜" in all_text(ui.notice),"失败未消耗保护膜"):return false
				protected=true
			else:
				level+=1
				left-=1
				if not check(after.level==level and ui.team.wallet.films==10,"至尊强化成功扣膜或等级错误"):return false
			if not stock(102,left) or not stock(106,ui.team.wallet.films):return false
			if protected:break
		if protected:break
	if not check(protected,"未覆盖保护膜失败分支"):return false
	await tap("卡片背包")
	await tap("道具")
	if not await growth():return false
	var saved:Dictionary=ui.team.duplicate(true)
	await tap("俱乐部")
	if not await login(true):return false
	for field in ["wallet","cards","equipment","items","players","unread_messages"]:
		if not check(ui.team[field]==saved[field],"重登数据丢失："+field):return false
	return true

func _run():
	port=test_port(OS.get_environment("CLUB_TEST_PORT"))
	seller_id=int(OS.get_environment("CLUB_SELLER_ID"))
	buyer_id=int(OS.get_environment("CLUB_BUYER_ID"))
	admin_password=OS.get_environment("CLUB_ADMIN_PASSWORD")
	if not check("--live" in OS.get_cmdline_user_args() and port>0 and str(port)==OS.get_environment("CLUB_PORT") and seller_id>0 and buyer_id>0 and seller_id!=buyer_id and DisplayServer.get_name()!="headless","需要独立临时服和图形窗口"):return
	for key in ["CLUB_ADMIN_PASSWORD","CLUB_BUYER_PASSWORD","CLUB_SELLER_PASSWORD"]:
		if not check(not OS.get_environment(key).is_empty(),"缺少临时密码"):return
	if not await admin_login() or not await grant(seller_id,101,10) or not await grant(seller_id,105,1):return
	ui=load("res://main.tscn").instantiate()
	ui.music_settings_path=""
	ui.net.address="http://127.0.0.1:%d/v1/"%port
	root.add_child(ui)
	await process_frame
	if not await login(false) or not await offer_assets():return
	if not await login(true) or not await buy_assets() or not await shop():return
	if not await login(false) or not await settle():return
	if not await login(true) or not await lab() or failed:return
	print("PASS: live exchange")
	await finish_flow()
