extends "res://reward_cards.gd"

const ROW_STEP=234
var shop
var app
var session:String
var account:=""
var intents:Dictionary
var last_round_id:=0
var pool:String
var quote:Dictionary
var round_data:Dictionary
var panel:Panel
var footer:Control
var status:Label
var balance:Label
var grid:Control
var serial:=0
var busy:=false
var flip:Tween
var spot:Panel
var skip:Button
var faces:={}
var backs:={}
var stars:=[]

func open(host,kind:String):
	shop=host
	app=shop.app
	bold_font=app.bold_font
	session=app.net.token
	pool=kind
	name="ShopDraw"
	place(shop,self,0,0,1280,720)
	screen_layer(self,Color("060910bf"))
	panel=box(self,147,110,986,500,Color("111214"),Color("b6bac0"),10)
	layout(false)
	refresh()

func close():
	serial+=1
	if flip:flip.kill()
	shop.remove_child(self)
	queue_free()
	if session==app.net.token:shop.reload()

func request(path:String,data:Dictionary,key:String,callback:Callable):
	if session!=app.net.token or not is_inside_tree():return
	serial+=1
	busy=true
	app.net.quest_request(path,data,key,receive.bind(serial,callback))

func receive(reply:Dictionary,id:int,callback:Callable):
	if id!=serial or session!=app.net.token:return
	busy=false
	if reply.get("status")==401:
		app.session_expired(reply.error)
		return
	callback.call(reply)

func refresh(message:="",after_shown:=false):
	if busy:return
	var key:String=intents.get("payment",{}).get("key","")
	request("draw",{},key,loaded.bind(message,after_shown,key))

func loaded(state:Dictionary,message:String,after_shown:bool,key:String):
	var owner:="%s#%d"%[app.net.address,int(state.get("owner_id",0))]
	if state.has("error") or state.get("owner_id",0)<=0 or not state.has("last_round_id") or not state.has("receipt_round_id") or (account!="" and account!=owner):
		if not is_instance_valid(footer):layout(false)
		clear(footer)
		status.text="抽卡状态同步失败，请重新查询"
		button(footer,"重新查询",373,5,240,42,refresh)
		return
	account=owner
	intents=app.net.draw_intents.get_or_add(account,{})
	var payment:Dictionary=intents.get("payment",{})
	if key!=payment.get("key",""):
		refresh(message,after_shown)
		return
	last_round_id=int(state.last_round_id)
	# 同一账号锁下查不到回执且已发生新付款，原前置轮号永久失效。
	if not payment.is_empty():
		pool=payment.data.pool
		if state.receipt_round_id>0:
			intents.erase("payment")
			message="上次付款已确认，轮次 #%d"%state.receipt_round_id
		elif last_round_id>payment.data.last_round_id:
			intents.erase("payment")
			message="其他端已抽卡，上次付款未生效"
	var pending:Dictionary=state.pending if state.get("pending") else {}
	var result:Dictionary=state.result if state.get("result") else {}
	var active:=pending if not pending.is_empty() else result
	if intents.has("choose") and pending.get("round_id")!=intents.choose.data.round_id:intents.erase("choose")
	if not active.is_empty():pool=active.pool
	quote=R.find(state.pools,"pool",pool)
	app.team.wallet.vouchers=int(state.vouchers)
	app.sync_wallet_labels()
	if after_shown and active.is_empty() and not intents.has("payment") and pool==round_data.pool:
		balance.text="点券  %d"%state.vouchers
		offer(true)
		return
	round_data=active
	if pending.is_empty() and not result.is_empty():
		reveal()
		return
	layout(false)
	var action:="payment" if pending.is_empty() else "choose"
	if intents.has(action):
		var intent:Dictionary=intents[action]
		status.text="上次选格尚未确认" if action=="choose" else "上次%s（%d 点券）尚未确认，重试可能完成扣款"%["十连" if intent.op=="ten" else "单抽",intent.price]
		button(footer,"重新查询",248,5,230,42,refresh)
		button(footer,"重试原操作",508,5,230,42,retry.bind(action),true)
	elif not pending.is_empty():
		status.text="已扣款，请选择一张球员卡"
		for back in backs.values():back.disabled=false
	else:
		offer(false)
		if not message.is_empty():status.text=message

func offer(again:bool):
	clear(footer)
	if not quote.get("enabled",false):
		status.text="球员卡已放入背包，本卡包暂未开放" if again else "本卡包暂未开放"
		return
	status.text="球员卡已放入背包" if again else "单抽五选一   ·   十连获得全部十张球员卡"
	for i in 2:
		var title:String=(["再抽一次","再抽十次"] if again else ["抽一次","抽十次"])[i]
		var price:int=quote.single_price if i==0 else quote.ten_price
		var x:=240+i*266
		button(footer,title,x,0,240,44,pay.bind("single" if i==0 else "ten",price),true)
		center(footer,"%d 点券"%price,x,45,240,31,18,GOLD,true)

func pay(op:String,price:int):
	if busy:return
	if app.team.wallet.vouchers<price:
		status.text="点券不足，还需 %d 点券"%(price-app.team.wallet.vouchers)
		return
	start(op,{"pool":pool,"revision":int(quote.revision),"last_round_id":last_round_id},price)

func round_payload() -> Dictionary:
	return {"pool":pool,"revision":int(round_data.revision),"round_id":int(round_data.round_id)}

func choose(i:int):
	if busy or not round_data.has("backs") or backs[i].disabled:return
	start("choose",round_payload().merged({"slot":i}))

func start(op:String,data:Dictionary,price:=0):
	var action:="choose" if op=="choose" else "payment"
	if session!=app.net.token or intents.has(action) or not is_inside_tree():return
	intents[action]={"op":op,"data":data,"key":Crypto.new().generate_random_bytes(16).hex_encode(),"price":price}
	retry(action)

func retry(action:String):
	if busy or not intents.has(action):return
	var intent:Dictionary=intents[action]
	for back in backs.values():back.disabled=true
	for b in footer.get_children():
		if b is Button:b.disabled=true
	status.text="正在确认抽卡状态…"
	request("draw/"+intent.op,intent.data,intent.key,written.bind(intent,action))

func written(reply:Dictionary,intent:Dictionary,action:String):
	var code:=int(reply.get("status",0))
	if reply.has("error") and (code==0 or code>=500):
		refresh()
		return
	intents.erase(action)
	if reply.has("error"):
		refresh("报价或轮次已更新，请重新确认："+reply.error if code==409 else reply.error)
		return
	round_data=reply.merged({"pool":pool,"revision":intent.data.revision})
	if intent.op=="single":refresh()
	else:reveal()

func reveal():
	# 快照独立于当前背包。资产回读失败时只重试 GET。
	request("team",{},"",team_loaded)

func team_loaded(team:Dictionary):
	if team.has("error"):
		if not is_instance_valid(footer):layout(false)
		clear(footer)
		status.text="已发卡，背包同步失败"
		button(footer,"重新同步",373,5,240,42,reveal)
		return
	app.team=team
	app.sync_wallet_labels()
	var cards:Array=round_data.cards
	layout(cards.size()==10)
	status.text="正在揭晓球员卡"
	skip=button(footer,"跳过",408,4,170,42,finish.bind(true),true)
	skip.z_index=5
	stars=star_slots(cards)
	flip=create_tween()
	for card in cards:add_face(card)
	# 单抽只返回中奖的格子；未发放的四格不能伪造球员正面。
	var turning:=[]
	for i in faces:turning.append(backs[i].get_parent())
	turn_cards(flip,turning,0.0)
	flip.tween_callback(hide_backs)
	turn_cards(flip,faces.values(),1.0)
	flip.tween_callback(mark_awards.bind(true))
	for i in stars:
		flip.tween_callback(spotlight.bind(i))
		flip.tween_method(zoom.bind(faces[i]),0.0,1.0,0.25).set_trans(Tween.TRANS_SINE)
		flip.tween_interval(0.55)
		flip.tween_method(zoom.bind(faces[i]),1.0,0.0,0.22)
		flip.tween_callback(reset_spot)
	flip.tween_callback(finish)

func hide_backs():
	for i in backs:
		if faces.has(i):backs[i].get_parent().hide()
		else:backs[i].get_parent().modulate=DIM

func mark_awards(animate:bool):
	for card in round_data.cards:
		var i:=int(card.slot)
		var face:Control=faces[i]
		if not face.has_node("DrawWinner%d"%i):
			highlight(face,int(card.quality),animate,"DrawWinner%d"%i,"DrawRare%d"%i)

func finish(skipped:=false):
	if not flip:return
	flip.kill()
	flip=null
	skip.hide()
	reset_spot()
	hide_backs()
	mark_awards(false)
	for i in faces:
		if skipped:
			var burst:=faces[i].get_node_or_null("DrawRare%d"%i) as Control
			if burst:burst.hide()
		faces[i].scale=Vector2.ONE
		faces[i].position=Vector2.ZERO
		faces[i].size=CELL
	status.text="球员卡已放入背包"
	if session!=app.net.token:return
	var action:="shown:%d"%round_data.round_id
	var key:String=intents.get_or_add(action,Crypto.new().generate_random_bytes(16).hex_encode())
	request("draw/shown",round_payload(),key,shown.bind(action))

func shown(reply:Dictionary,action:String):
	var code:=int(reply.get("status",0))
	if not reply.has("error") or (code>=400 and code<500):intents.erase(action)
	if reply.has("error"):
		status.text="展示确认失败，重新查询可回看"
		button(footer,"重新查询",373,5,240,42,refresh)
	else:refresh("",true)

func layout(ten:bool):
	clear(panel)
	faces.clear()
	backs.clear()
	panel.size.y=700 if ten else 500
	panel.position.y=(720-panel.size.y)/2
	balance=draw_header(panel,quote.get("name","球员卡包"),app.team.wallet.vouchers)
	button(panel,"返回商城",16,10,125,40,close,false,true,17).z_index=5
	status=center(panel,"",20,62,946,46,21,LIGHT,true)
	status.z_index=1
	var top:=110 if ten else 132
	draw_table(panel,top)
	if ten:draw_table(panel,top+ROW_STEP)
	grid=Control.new()
	grid.z_index=1
	place(panel,grid,LEFT,top,STEP*4+CELL.x,CELL.y+(ROW_STEP if ten else 0))
	for i in (10 if ten else 5):
		var cell:=make_card(grid,(i%5)*STEP,ROW_STEP if i>=5 else 0)
		var back:=draw_back(make_card(cell),choose.bind(i))
		back.name="DrawBack%d"%i
		back.disabled=true
		backs[i]=back
	footer=Control.new()
	place(panel,footer,0,panel.size.y-86,986,86)

static func star_slots(cards:Array) -> Array:
	var slots:=[]
	for card in cards:
		if card.get("star",false) and int(card.version_id) in [103,2601001] and int(card.quality)==3:slots.append(int(card.slot))
	slots.sort()
	return slots

func add_face(card:Dictionary):
	var i:=int(card.slot)
	var face:=make_card(grid.get_child(i))
	face.scale.x=0
	face.name="DrawFace%d"%i
	faces[i]=face
	draw_face(face,card,"DrawFrame%d"%i)
	if i in stars:
		var shine:=box(face,0,0,CELL.x,CELL.y,Color.TRANSPARENT,GOLD,9)
		shine.name="Shine%d"%i
		var style:StyleBoxFlat=shine.get_theme_stylebox("panel")
		style.draw_center=false
		style.set_border_width_all(2)
		style.shadow_size=9
		style.shadow_color=Color("ffac32a0")
		var glint:=box(shine,-2,-2,9,9,Color.WHITE,GOLD,5)
		var light:StyleBoxFlat=glint.get_theme_stylebox("panel")
		light.shadow_size=7
		light.shadow_color=GOLD
		var flow:=shine.create_tween().set_loops()
		for corner in [Vector2(112,-2),Vector2(112,155),Vector2(-2,155),Vector2(-2,-2)]:
			flow.tween_property(glint,"position",corner,0.58)

func spotlight(i:int):
	spot=box(panel,4,4,panel.size.x-8,panel.size.y-8,Color("040408e6"),Color.TRANSPARENT,11)
	spot.z_index=2
	spot.name="Spotlight"
	spot.set_meta("slot",i)
	faces[i].z_index=3
	var glow:=GradientTexture2D.new()
	glow.gradient=Gradient.new()
	glow.gradient.colors=PackedColorArray([Color("fff298"),Color("ff900000")])
	glow.fill=GradientTexture2D.FILL_RADIAL
	glow.fill_from=Vector2(0.5,0.5)
	glow.fill_to=Vector2(1,0.5)
	image(spot,glow,0,0,spot.size.x,spot.size.y)
	center(spot,"巨 星 降 临",0,16,spot.size.x,54,32,GOLD,true)
	var sparks:=CPUParticles2D.new()
	sparks.position=spot.size/2
	sparks.amount=100
	sparks.spread=180
	sparks.gravity=Vector2(0,60)
	sparks.initial_velocity_min=180
	sparks.initial_velocity_max=370
	sparks.scale_amount_min=2
	sparks.scale_amount_max=6
	sparks.color=GOLD
	sparks.preprocess=0.8
	spot.add_child(sparks)

func zoom(t:float,face:Control):
	face.position=((panel.size-CELL)/2-grid.position-face.get_parent().position-Vector2(0,24))*t
	face.scale=Vector2.ONE*(1.0+0.65*t)

func reset_spot():
	if not spot:return
	faces[spot.get_meta("slot")].z_index=0
	panel.remove_child(spot)
	spot.queue_free()
	spot=null
