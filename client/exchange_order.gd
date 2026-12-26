extends "res://art_board.gd"

const Lineup = preload("res://lineup.gd")
const ACTION = {"list":"上架","buy":"购买","shop/buy":"购买","cancel":"撤单"}
const MAX_DIGITS = 10
var path:String
var goods:Dictionary
var rules:Dictionary
var refresh:Callable
var quantity:LineEdit
var price:LineEdit
var total:Label
var fee:Label
var confirm:Button
var back:Button
var limit:int
var unlimited:=false
var payload:Dictionary
var key:=""

static func positive(value:String) -> bool:
	return value.length()<=MAX_DIGITS and value.is_valid_int() and value.to_int()>0 and str(value.to_int())==value

static func sellable(kind:String,asset:Dictionary) -> bool:
	if asset.get("locked",false):return false
	if kind=="item":return asset.get("tradable",false) and R.usable(asset)>0
	return kind in ["card","gear"] and not asset.get("player_id") and not asset.get("frozen",false)

static func snapshot(host,kind:String,asset:Dictionary) -> Dictionary:
	var row:=asset.duplicate()
	row.kind=kind
	if kind=="item":
		row.remaining=asset.available
	elif kind=="gear":
		row.gear_kind=asset.kind
		row.stats=asset.bonus
	else:
		row.merge(host.version(asset))
		var profile:=R.profile_for(host.team.get("version_profiles"),asset.version_id)
		row.stats=profile.get("base_stats",[])
		row.attributes=profile.get("base_attributes")
		row.position_codes=profile.get("position_codes",row.get("position_codes",row.position))
	return row

static func gear_icon(host,parent,kind:String,x:int,y:int,side:int):
	if kind=="medal":
		host.center(parent,"勋章",x,y,side,side,16,MUTED)
		return
	var region:=Rect2(Lineup.ICONS[kind],Vector2(54,55))
	host.image(parent,host.region_texture(LINEUP_ART,region),x,y,side,side)

static func card_progress(card:Dictionary) -> String:
	var experience:=int(card.get("experience",0))
	return "培养 %d 级 · 经验 %d"%[card.get("growth_level",1+floori(experience/1000.0)),experience]

static func stats(values:Array) -> String:
	var parts:=PackedStringArray()
	for i in values.size():
		if values[i]!=0:parts.append("%s %+d"%[Lineup.STAT_NAMES[i],values[i]])
	return "  ".join(parts)

static func goods_text(row:Dictionary) -> String:
	if row.kind not in ["card","gear"]:return ""
	var panel:Dictionary=row.get("growth_panel",row)
	var summary:Array=panel.get("stats",[])
	return R.attribute_text(summary,R.attributes(panel.get("attributes"),summary))

func open(host,parent:Control,action:String,row:Dictionary,terms:Dictionary,on_change:Callable):
	app=host
	bold_font=host.bold_font
	path=action
	goods=row
	rules=terms
	refresh=on_change
	app.player_hover.dismiss()
	clear(app.notice)
	name="Order"
	place(parent,self,0,0,1280,720)
	var shade:=screen_layer(self,Color("000000aa"))
	board=box(shade,354,162,572,396,Color("28282b"),Color("bcbcc0"),10)
	board.get_theme_stylebox("panel").set_border_width_all(2)
	box(board,5,5,562,48,Color("151517"),Color("48484a"),7)
	var title:String=row.name
	if row.kind=="card":title+="  +%d  ·  %s"%[row.level,R.QUALITY[int(row.quality)]]
	if row.kind=="gear":title+="  +%d"%row.get("level",0)
	center(board,ACTION[path]+"  ·  "+title,14,5,544,48,21,GOLD,true)
	limit=int(row.stock if path=="shop/buy" else row.get("remaining",1))
	unlimited=path=="shop/buy" and row.get("unlimited",false)
	if path=="shop/buy" and row.kind not in ["item","drink"]:limit=mini(100,limit)
	var selling:=path=="list"
	var cancelling:=path=="cancel"
	quantity=field("Quantity","撤回数量" if cancelling else "数量",74,str(limit) if cancelling else "1",not cancelling and (unlimited or limit>1))
	price=field("UnitPrice","点券单价",128,"" if selling else str(int(row.unit_price)),selling)
	if row.kind=="card" and path!="shop/buy":
		center(board,card_progress(row)+"\n交易后随卡保留",340,72,225,44,15,GOLD)
	else:text(board,"不限量" if unlimited else "最多 %d"%limit,347,74,215,40,16,MUTED)
	var hint:="%d ~ %d"%[rules.min_price,rules.max_price] if selling else "余额 %d"%app.team.wallet.vouchers
	text(board,hint,347,128,215,40,16,MUTED)
	box(board,24,188,524,128,Color("151517"),Color("545457"),6)
	total=center(board,"",28,192,516,44,21,GOLD,true)
	total.name="Total"
	fee=center(board,"",27,234,518,38,17)
	fee.name="Fee"
	var note:="按成交额累计计费  ·  有效期 %d 小时"%rules.hours if selling else ("仅退还尚未成交的部分" if cancelling else "购买后物品存入我的背包")
	if row.kind=="drink":note="存入体能饮料，使用时体能 +5，可超过 20"
	center(board,note,28,271,516,37,16,MUTED)
	var y:=336
	if row.kind in ["card","gear"]:
		var panel:Dictionary=row.get("growth_panel",row)
		var summary:Array=panel.get("stats",[])
		var attrs:=R.attributes(panel.get("attributes"),summary)
		if attrs or summary.size()==5:
			var extra:=164 if attrs else 68
			board.position.y-=extra/2
			board.size.y+=extra
			var caption:="成长属性（含强化）" if row.has("growth_panel") else "版本基础属性"
			center(board,caption if row.kind=="card" else "当前装备加成",20,317,532,30,15,MUTED)
			if attrs:attribute_grid(board,Rect2(18,349,540,132),summary,attrs)
			else:center(board,R.attribute_text(summary,{}).replace("\n","   "),18,347,536,32,16,GOLD)
			y+=extra
	back=button(board,"取消",72,y,190,41,cancel)
	confirm=button(board,"确认"+ACTION[path],310,y,190,41,submit,true)
	update_total()
	if selling:price.grab_focus()

func field(id:String,caption:String,y:int,value:String,editable:bool) -> LineEdit:
	text(board,caption,48,y,100,40,18)
	var edit:=LineEdit.new()
	edit.name=id
	# 保留整段输入，避免 max_length 把超长粘贴截成合法订单。
	edit.text=value
	edit.editable=editable
	edit.add_theme_constant_override("minimum_character_width",1)
	place(board,edit,150,y,178,40)
	edit.mouse_filter=MOUSE_FILTER_STOP
	edit.text_changed.connect(update_total)
	return edit

func update_total(_value:=""):
	confirm.disabled=true
	total.text="请输入有效的数量和单价"
	fee.text=""
	if quantity.text.length()>MAX_DIGITS or price.text.length()>MAX_DIGITS:
		total.text="数量和单价均不能超过 %d 位"%MAX_DIGITS
		return
	if not positive(quantity.text) or not positive(price.text):return
	var count:=int(quantity.text)
	var unit:=int(price.text)
	if not unlimited and count>limit:
		total.text="数量超过可用上限"
		return
	if path=="list" and (unit<rules.min_price or unit>rules.max_price):
		total.text="单价不在允许范围内"
		return
	if unit>9223372036854775807/count:
		total.text="总额过大"
		return
	var amount:=unit*count
	total.text="总额  %d 点券"%amount
	if path=="list":
		var bps:=int(rules.fee_bps)
		# 先拆整万和余数，避免大额订单乘费率溢出。
		var charge:=amount/10000*bps+amount%10000*bps/10000
		fee.text="手续费 %.2f%%：%d    预计到账 %d"%[bps/100.0,charge,amount-charge]
	elif path=="cancel":fee.text="撤单免费"
	elif amount>app.team.wallet.vouchers:
		fee.text="点券余额不足"
		return
	else:fee.text="购买后余额 %d"%[int(app.team.wallet.vouchers)-amount]
	confirm.disabled=false

func cancel():
	if app.busy:return
	queue_free()
	if key!="":
		if goods.kind=="drink":app.stamina.refresh()
		refresh.call()

func submit():
	if app.busy or confirm.disabled:return
	if key.is_empty():
		update_total()
		if confirm.disabled:return
		payload={"quantity":int(quantity.text),"unit_price":int(price.text)}
		match path:
			"list":
				payload.kind=goods.kind
				if goods.kind=="item":payload.item=int(goods.item)
				else:payload.instance_id=int(goods.id)
			"buy":payload.listing_id=int(goods.id)
			"shop/buy":
				payload.product_id=int(goods.id)
				payload.quote_version=int(goods.quote_version)
			"cancel":payload={"listing_id":int(goods.id)}
		key=Crypto.new().generate_random_bytes(16).hex_encode()
	quantity.editable=false
	price.editable=false
	var session:String=app.net.token
	app.wait_for_server(true)
	var reply:Dictionary=await app.net.send("exchange/"+path,payload,key)
	if not is_inside_tree() or app.net.token!=session:return
	app.wait_for_server(false)
	if reply.has("error"):
		var status:=int(reply.get("status",0))
		if status==401:return app.session_expired(reply.error)
		if status in [0,408] or status>=500:
			fee.text="结果未确认，请重试原操作或同步后核对记录"
			confirm.text="重试原操作"
			back.text="重新同步"
			return
	queue_free()
	if goods.kind=="drink":app.stamina.refresh()
	refresh.call({"kind":"exchange_order","message":reply.get("error",ACTION[path]+"成功"),"ok":not reply.has("error")})
