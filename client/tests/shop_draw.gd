extends "res://tests/exchange.gd"

class DrawMock extends Mock:
	var pools:=[{"pool":"orange","revision":1,"enabled":true,"name":"橙卡包","single_price":100,"ten_price":1000},
		{"pool":"veteran","revision":2,"enabled":true,"name":"元老卡包","single_price":200,"ten_price":2000}]
	var pending:Dictionary
	var result:Dictionary
	var serial:=0
	var account:=7
	var receipts:={}
	var lookups:=[]
	var hold_payment:=false
	var lost:=""
	var reads:=0
	func card(i:int,orange:bool):
		var star:=orange and i in [1,4,9]
		var cr:=star and i==4
		return {"slot":i,"card_id":serial*10+i,"version_id":(2601001 if cr else 103) if star else 101+i*10,
			"name":"C罗" if cr else ("梅西" if star or i==0 else "测试前锋"),"rating":92 if star else 99,
			"portrait_file":"h171_067.png" if cr else ("114.png" if star or i==0 else "h171_089.png"),
			"position":"FW","quality":3 if orange else 4,"level":1,"experience":0,"growth_level":1,"star":star}
	func send(path:String,data:Dictionary={},key:="") -> Dictionary:
		if not path.begins_with("draw"):return await super.send(path,data,key)
		await get_tree().process_frame
		if path=="draw":
			reads+=1
			lookups.append([account,key])
			var state:={"owner_id":account,"last_round_id":serial,"receipt_round_id":receipts.get(key,0),"pools":pools,"vouchers":team.wallet.vouchers,"pending":pending,"result":result}.duplicate(true)
			if delayed==path:
				for i in 25:await get_tree().process_frame
			return JSON.parse_string(JSON.stringify(state))
		writes.append([path,data.duplicate(),key])
		while path=="draw/ten" and hold_payment:await get_tree().process_frame
		if failure:return {"status":maxi(failure,0),"error":"请求失败"}
		var orange:bool=data.pool=="orange"
		var quote:Dictionary=pools[0 if orange else 1]
		if path=="draw/shown":
			result={}
			return {"ok":true}
		if path!="draw/choose":
			if data.get("last_round_id")!=serial:return {"status":409,"error":"上轮变化"}
			serial+=1
			receipts[key]=serial
			team.wallet.vouchers-=quote.single_price if path=="draw/single" else quote.ten_price
			if path=="draw/single":
				pending=data.merged({"round_id":serial,"backs":5})
				return {"round_id":serial,"backs":5}
		pending={}
		var cards:=[]
		for i in ([data.slot] if path=="draw/choose" else range(10)):cards.append(card(i,orange))
		team.cards.append_array(cards)
		result={"pool":data.pool,"revision":data.revision,"round_id":serial,"cards":cards}
		if lost==path:
			lost=""
			return {"error":"断线","status":0}
		return {"round_id":serial,"cards":cards}

func run():
	net.free()
	var mock:=DrawMock.new()
	net=mock
	app=preload("res://main.tscn").instantiate()
	app.net.free()
	app.net=mock
	app.music_settings_path=""
	root.add_child(app)
	net.token="offline"
	net.team={"manager":"测试经理","club":"测试队","wallet":{"vouchers":20000,"coins":200},"versions":[],"players":[],"cards":[],"items":[],"equipment":[]}
	app.team=net.team.duplicate(true)
	app.show_tab(0)
	await process_frame
	await click("交易")
	await click("系统商城")
	await shot("draw-shop")
	check(find("橙卡包") and find("元老卡包") and find("Buy48") and find("Buy49"),"常驻入口与补给共存")
	if failures:
		quit(1)
		return
	await click("每日精选")
	check(not find("橙卡包") and find("DailyClock")!=null,"每日不覆盖")
	await click("常驻商品")
	edit("Filtername","测试")
	await click("筛选")
	await click("下一页")
	await click("橙卡包")
	check(net.writes.is_empty() and find("DrawBack4")!=null,"打开只读")
	check_backs(5)
	if failures:
		quit(1)
		return
	var pay:=find("抽一次")
	pay.pressed.emit()
	pay.pressed.emit()
	for i in 10:await process_frame
	check(net.writes.size()==1 and net.writes[0][0]=="draw/single" and find("HomeVouchers").text=="19900","单抽一次及余额")
	if failures:
		quit(1)
		return
	await click("返回商城")
	check(find("Exchange").number==2 and find("Filtername").text=="测试","保留页码筛选")
	mock.pools[0].revision=3
	mock.pools[0].enabled=false
	await click("元老卡包")
	check(not find("抽一次") and not find("抽十次"),"跨池恢复禁付费")
	await shot("draw-pick")
	await click("DrawBack2")
	check(net.writes[1][1]=={"pool":"orange","revision":1,"round_id":1,"slot":2} and net.writes[1][0]=="draw/choose","按原报价选格")
	await create_timer(0.65).timeout
	check(find("DrawFace2") and find("DrawBack1") and not find("DrawFace1") and app.team.cards.size()==1,"只翻所选格")
	check(find("DrawWinner2")!=null and find("DrawRare2")!=null,"单抽显示友谊赛对勾和橙卡光效")
	await shot("draw-single")
	await click("返回商城")
	mock.pools[0].enabled=true
	await click("橙卡包")
	net.failure=503
	var reads:=mock.reads
	await click("抽十次")
	check(mock.reads>reads,"超时先对账")
	net.failure=0
	var unpaid:Array=net.writes.back()
	await click("返回商城")
	net.token="other-account"
	mock.account=8
	await click("元老卡包")
	check(find("抽一次") and not find("重试原操作") and mock.lookups.back()==[8,""],"换号不带旧账号付款键")
	await click("返回商城")
	net.token="new-session"
	mock.account=7
	mock.result={"pool":"veteran","revision":2,"round_id":1,"cards":[mock.card(2,false)]}
	await click("元老卡包")
	check(mock.lookups.back()==[7,unpaid[2]] and net.writes.back()==unpaid,"重登只读查原键")
	await click("跳过")
	check(net.writes.back()[0]=="draw/shown" and net.writes.back()[1].round_id==1 and net.writes.back()[2]!=unpaid[2],"无关展示独立确认")
	check(find("重试原操作") and not find("再抽十次"),"无关结果不能清除未决付款")
	mock.lost="draw/ten"
	await click("重试原操作")
	check(net.writes[-1]==unpaid and net.writes[-1][2].length()==32 and mock.lookups.back()==[7,unpaid[2]],"原键重试及回执对账")
	if not find("跳过"):
		quit(1)
		return
	var draw:=find("ShopDraw")
	check(draw.star_slots(mock.result.cards)==[1,4,9],"指定格序")
	await click("返回商城")
	check(not mock.result.is_empty(),"未展示不确认")
	await click("元老卡包")
	check_backs(10)
	await wait_star(1)
	await create_timer(0.32).timeout
	await shot("draw-star")
	mock.pools[0].revision=4
	mock.pools[0].ten_price=1010
	var skip:=find("跳过")
	skip.pressed.emit()
	skip.pressed.emit()
	for i in 10:await process_frame
	check(not find("Spotlight") and net.writes[-1][0]=="draw/shown" and net.writes[-2][0]=="draw/ten","跳过清理且只确认一次")
	check(not find("DrawRare1"),"跳过后不残留爆光")
	for i in 10:
		var face:=find("DrawFace%d"%i)
		check(face and face.scale==Vector2.ONE and face.position==Vector2.ZERO and face.size.is_equal_approx(Vector2(119,162)),"翻牌复位 %d"%i)
		check(find("DrawFrame%d"%i).texture==preload("res://assets/friendly_pack-star.res") and find("DrawWinner%d"%i)!=null,"橙卡品质框与对勾 %d"%i)
		if i<5:check(find("DrawWinner%d"%i).get_global_rect().end.y<=find("DrawFace%d"%(i+5)).global_position.y,"两行对勾不遮挡下排")
		check((find("Shine%d"%i)!=null)==(i in [1,4,9]),"流光格 %d"%i)
	var portrait:Texture2D=find("PlayerPortrait2601001").texture
	if portrait is AtlasTexture:portrait=portrait.atlas
	check(portrait==load("res://assets/portraits/h171_067.png") and app.team.cards.size()==11,"真实头像和十连资产")
	await shot("draw-ten")
	var last:Array=net.writes[-2]
	await click("再抽十次")
	check(net.writes[-1][2]!=last[2] and net.writes[-1][1].revision==4,"再抽最新报价新键")
	for i in [1,4,9]:await wait_star(i)
	await click("跳过")
	await click("返回商城")
	await click("元老卡包")
	await shot("draw-veteran")
	check_backs(5)
	net.read_error="team"
	await click("抽十次")
	var paid:=net.writes.size()
	net.read_error=""
	await click("重新同步")
	check(net.writes.size()==paid,"同步失败不重新付款")
	net.failure=503
	await click("跳过")
	check(not find("Shine1") and find("DrawFace9")!=null,"无巨星立即跳过")
	check(find("DrawFrame9").texture==preload("res://assets/friendly_pack-veteran.res") and find("DrawWinner9")!=null,"跳过后元老卡保留原版品质框和对勾")
	net.failure=0
	await click("重新查询")
	await click("跳过")
	check(net.writes.size()==paid+2 and net.writes[-1][2]==net.writes[-2][2],"确认失败回看只重试原确认")
	await click("返回商城")
	net.delayed="draw"
	await click("橙卡包")
	net.token="other"
	app.team.wallet.vouchers=0
	for i in 28:await process_frame
	check(app.team.wallet.vouchers==0 and not find("抽一次"),"旧回包不污染新账号")
	await click("返回商城")
	net.delayed=""
	net.token="offline"
	net.team.wallet.vouchers=1
	await click("橙卡包")
	await click("抽一次")
	check(has_text(find("ShopDraw"),"点券不足") and net.writes.size()==paid+2,"不足不提交")
	await click("返回商城")
	net.team.wallet.vouchers=1000
	await click("橙卡包")
	net.failure=409
	reads=mock.reads
	var count:=net.writes.size()
	await click("抽一次")
	check(mock.reads>reads and net.writes.size()==count+1,"冲突不重扣")
	net.failure=0
	net.team.wallet.vouchers=5000
	await click("返回商城")
	await click("橙卡包")
	mock.hold_payment=true
	await click("抽十次")
	var flight:Array=net.writes.back()
	count=net.writes.size()
	await click("返回商城")
	net.token=""
	net.token="relogin"
	await click("元老卡包")
	check(find("重试原操作") and not find("抽十次") and mock.lookups.back()==[7,flight[2]] and net.writes.size()==count,"在途十连重登空状态只允许原键手动重试")
	mock.hold_payment=false
	for i in 3:await process_frame
	check(not mock.result.is_empty() and not find("跳过"),"旧令牌付款已提交但回包隔离")
	mock.result={}
	await click("重新查询")
	check(find("抽十次") and not find("重试原操作") and has_text(find("ShopDraw"),"上次付款已确认") and net.writes.size()==count,"异端已展示仍凭原键确认，不补扣")
	net.failure=503
	await click("抽十次")
	net.failure=0
	mock.serial+=1
	await click("重新查询")
	check(has_text(find("ShopDraw"),"上次付款未生效") and net.writes.size()==count+1,"其他端推进轮号且原键无回执，不冒认付款")
	net.failure=401
	await click("抽一次")
	check(app.team.is_empty(),"登录过期")
	app.queue_free()
	await create_timer(0.15).timeout
	print("shop draw failures: ",failures)
	quit(int(failures>0))

func check_backs(count:int):
	for i in count:
		var back:=find("DrawBack%d"%i)
		check(back!=null and back.size==Vector2(119,162),"原版卡背尺寸 %d"%i)
		if not back:continue
		var card:=back.get_parent()
		var images:=card.find_children("*","TextureRect",true,false)
		check(images.size()==2 and images[0].texture==preload("res://assets/friendly_slate.res") and images[1].texture==preload("res://assets/friendly_silhouette.res"),"灰色剪影卡背 %d"%i)
		check(has_text(card,"?") and has_text(card,"？ ？ ？"),"问号标记 %d"%i)

func wait_star(i:int):
	var limit:=Time.get_ticks_msec()+4000
	while Time.get_ticks_msec()<limit:
		if find("Spotlight") and find("Spotlight").get_meta("slot")==i:return
		await process_frame
	check(false,"缺少聚光 %d"%i)
