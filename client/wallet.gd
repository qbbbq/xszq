extends "res://art_board.gd"

const ICON = preload("res://assets/voucher.svg")
const PAGE_SIZE = 10
const SILVER = Color("d6d5d2")
const EDGE = Color("606062")
const DARK = Color("19191b")
const CHAMPAGNE = Color("ffda8c")
const EXPENSE = Color("bcbcc0")
const SOURCE_LABELS = {"opening":"期初余额","starter_kit":"新手礼包","dismantle":"分解球员卡","card_max":"球员卡一键升级","admin_grant":"管理员发放","admin_deduct":"管理员扣减","friendly_extra":"友谊赛额外抽取","shop_buy":"系统购买","shop_draw":"商城抽卡","exchange_buy":"交易买入","exchange_sell":"交易卖出","bench_expand":"替补席扩充","quest":"任务奖励","nation":"国家挑战赛"}

var currency:="coins"
var filter_type:="all"
var current_page:=1
var pages:=1
var total:=0
var balances:={"coins":0,"vouchers":0}
var items:Array=[]
var loading:=false
var error_text:=""
# closed 与 request_epoch 用于在关闭或切换筛选后忽略迟到响应，旧请求不得覆盖当前选择。
var request_epoch:=0
var closed:=false
var balance_layer:Control
var controls_layer:Control
var list_layer:Control
var pager_layer:Control

class Fetch:
	extends Node
	var target:WeakRef
	var epoch:=0
	func start(net,owner,epoch_value:int,params:Dictionary):
		target=weakref(owner)
		epoch=epoch_value
		var reply=await net.send("wallet",params)
		# 窗口已关闭或 epoch 已变化时丢弃迟到响应；Fetch 挂在 net 上直到请求结束再释放。
		var wallet=target.get_ref()
		if is_instance_valid(wallet) and not bool(wallet.closed) and int(wallet.request_epoch)==epoch and wallet.is_inside_tree():
			wallet.apply_reply(reply)
		queue_free()

func render(host, initial_currency:="coins"):
	app=host
	currency="vouchers" if initial_currency=="vouchers" else "coins"
	filter_type="all"
	current_page=1
	pages=1
	total=0
	items=[]
	loading=false
	error_text=""
	closed=false
	request_epoch=0
	balances={"coins":0,"vouchers":0}
	var wallet:Dictionary={}
	if app.get("team") is Dictionary and app.team.get("wallet") is Dictionary:wallet=app.team.wallet
	balances["coins"]=int(wallet.get("coins",0))
	balances["vouchers"]=int(wallet.get("vouchers",0))
	app.player_hover.dismiss()
	bold_font=app.bold_font
	clear(app.layer)
	clear(app.notice)
	name="WalletWindow"
	place(app.layer,self,0,0,1280,720)
	var shade:=screen_layer(self,Color("0203089e"))
	board=box(shade,180,56,920,608,Color("202022"),Color("bcbcbf"),12)
	board.name="WalletPanel"
	header(board,"我的钱包",920)
	close_button()
	balance_layer=Control.new()
	place(board,balance_layer,24,62,872,86)
	controls_layer=Control.new()
	place(board,controls_layer,24,158,872,34)
	list_layer=Control.new()
	place(board,list_layer,24,200,872,330)
	pager_layer=Control.new()
	place(board,pager_layer,24,544,872,34)
	build_balances()
	build_controls()
	request()

func _exit_tree():
	closed=true
	request_epoch+=1

func gradient(parent:Control,rect:Rect2,colors:Array,offsets:Array,direction:=Vector2.DOWN) -> TextureRect:
	var tex:=GradientTexture2D.new()
	tex.gradient=Gradient.new()
	tex.gradient.offsets=PackedFloat32Array(offsets)
	tex.gradient.colors=PackedColorArray(colors)
	tex.fill_to=direction
	return image(parent,tex,rect.position.x,rect.position.y,rect.size.x,rect.size.y)

func header(parent:Control,title:String,w:int):
	var frame:StyleBoxFlat=parent.get_theme_stylebox("panel")
	frame.set_border_width_all(2)
	frame.shadow_color=Color("000000b0")
	frame.shadow_size=12
	frame.shadow_offset=Vector2(0,5)
	var backdrop:=gradient(parent,Rect2(3,51,w-6,parent.size.y-60),[Color("303031"),Color("252526"),Color("202022")],[0,0.53,1])
	backdrop.set_anchor(SIDE_BOTTOM,1.0)
	gradient(parent,Rect2(4,4,w-8,47),[Color("353538"),Color("171719"),Color("111113")],[0,0.54,1])
	box(parent,3,51,w-6,1,Color("555557"),Color.TRANSPARENT,0)
	gradient(parent,Rect2(174,12,340,19),
		[Color("b3b3b300"),Color("b3b3b3df"),Color("ddddddda"),Color("89898cd5"),Color("89898c00")],[0.02,0.14,0.46,0.70,0.94],Vector2(1,0.025))
	var icon:TextureRect=image(parent,ICON,8,-7,56,56)
	icon.texture_filter=CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
	var caption:=text(parent,title,63,2,200,50,23,Color.WHITE,true)
	caption.add_theme_color_override("font_shadow_color",Color.BLACK)
	caption.add_theme_constant_override("shadow_offset_y",2)

func close_button():
	var close:=hit(Rect2(895,-12,35,35),"关闭钱包",close_window)
	close.name="关闭钱包"
	var disk:=box(close,0,0,35,35,Color("171719"),Color("111113"),18)
	disk.clip_children=CanvasItem.CLIP_CHILDREN_AND_DRAW
	gradient(disk,Rect2(1,1,33,33),[Color("ededed"),Color("89898a"),Color("454547"),Color("969698")],[0,0.48,0.54,1],Vector2.ONE)
	var rim:=box(disk,1,1,33,33,Color.TRANSPARENT,Color("bababa"),17)
	rim.draw.connect(func():
		for sign_x in [-1,1]:
			var d:=Vector2(sign_x*6,6)
			rim.draw_line(Vector2(16.5,18)-d,Vector2(16.5,18)+d,Color("000000aa"),3,true)
			rim.draw_line(Vector2(16.5,16.5)-d,Vector2(16.5,16.5)+d,Color.WHITE,2.7,true))
	close.mouse_entered.connect(func():disk.modulate=Color(1.2,1.2,1.2))
	close.mouse_exited.connect(func():disk.modulate=Color.WHITE)

func close_window():
	# 关闭时先作废在途请求并清空遮罩层，不改动当前页面、选中状态或球队数据。
	closed=true
	request_epoch+=1
	if is_instance_valid(app) and is_instance_valid(app.player_hover):app.player_hover.dismiss()
	clear(app.layer)

func coin_icon(parent:Control,x:float,y:float,d:float) -> Control:
	var coin:=Control.new()
	place(parent,coin,x,y,d,d)
	coin.draw.connect(func():
		var mid:=Vector2(d/2,d/2)
		coin.draw_circle(mid,d/2,Color("15100a"))
		coin.draw_circle(mid,d/2-1.5,Color("f0c356"))
		coin.draw_circle(mid,d/2-4.0,Color("ffe9a0"))
		coin.draw_circle(mid,d/2-8.0,Color("d9a33a"))
		coin.draw_arc(mid,d/2-4.0,deg_to_rad(205),deg_to_rad(285),18,Color("fff9db"),1.8,true))
	center(coin,"$",0,0,d,d,int(d*0.46),Color("6b4312"),true)
	return coin

func build_balances():
	clear(balance_layer)
	balance_card("coins","金币余额",int(balances.get("coins",0)),0)
	balance_card("vouchers","点券余额",int(balances.get("vouchers",0)),444)

func balance_card(key:String,title:String,amount:int,x:float):
	var active:=currency==key
	var card:=box(balance_layer,x,0,428,86,Color("19191b") if active else Color("151517"),CHAMPAGNE if active else EDGE,8)
	card.name="WalletCardCoins" if key=="coins" else "WalletCardVouchers"
	gradient(card,Rect2(2,2,424,82),[Color("2b2a27"),Color("19191b")] if active else [Color("252527"),Color("161618")],[0,1])
	if key=="coins":coin_icon(card,22,23,40)
	else:
		var icon:TextureRect=image(card,ICON,22,23,40,40)
		icon.texture_filter=CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
	text(card,title,80,8,260,30,17,CHAMPAGNE if active else SILVER,true)
	var amount_label:=text(card,str(amount),80,34,300,44,28,CHAMPAGNE if active else Color.WHITE,true)
	amount_label.name="WalletCoinsBalance" if key=="coins" else "WalletVouchersBalance"
	amount_label.tooltip_text=str(amount)

func build_controls():
	clear(controls_layer)
	var currencies:=[["金币","coins"],["点券","vouchers"]]
	for i in currencies.size():
		var b:Button=app.dialog_button(controls_layer,currencies[i][0],i*98,0,92,34,select_currency.bind(currencies[i][1]))
		b.name=currencies[i][0]
		b.add_theme_font_size_override("font_size",16)
		if currency==currencies[i][1]:style_filter(b,true)
	text(controls_layer,"筛选",530,0,56,34,15,SILVER,false,HORIZONTAL_ALIGNMENT_RIGHT)
	var filters:=[["全部","all"],["收入","income"],["支出","expense"]]
	for i in filters.size():
		var b:Button=app.dialog_button(controls_layer,filters[i][0],592+i*96,0,88,34,select_filter.bind(filters[i][1]))
		b.name=filters[i][0]
		b.add_theme_font_size_override("font_size",16)
		if filter_type==filters[i][1]:style_filter(b,true)

func select_currency(value:String):
	if closed or value==currency:return
	currency=value
	current_page=1
	build_controls()
	request()

func select_filter(value:String):
	if closed or value==filter_type:return
	filter_type=value
	current_page=1
	build_controls()
	request()

func request():
	if closed or not is_instance_valid(app):return
	# 每次请求递增 epoch，使在途旧请求失效；保留 current_page 供失败后原地重试。
	request_epoch+=1
	var epoch:=request_epoch
	loading=true
	error_text=""
	items=[]
	total=0
	pages=1
	# 加载与失败期间不展示上一次筛选的页数/总数，也不保留旧流水。
	build_list()
	build_pager()
	var fetch:=Fetch.new()
	fetch.name="WalletFetch"
	app.net.add_child(fetch)
	fetch.start(app.net,self,epoch,{"currency":currency,"type":filter_type,"page":current_page,"page_size":PAGE_SIZE})

func apply_reply(reply):
	if closed or not is_instance_valid(self):return
	loading=false
	if not (reply is Dictionary):
		fail("钱包数据异常，请重试。")
		return
	var data:Dictionary=reply
	if data.has("error"):
		var message:=str(data.get("error",""))
		fail(message if not message.is_empty() else "钱包加载失败，请重试。")
		return
	if not (data.get("items") is Array) or not (data.get("balances") is Dictionary):
		fail("钱包数据异常，请重试。")
		return
	var bals:Dictionary=data["balances"]
	balances["coins"]=int(bals.get("coins",balances.get("coins",0)))
	balances["vouchers"]=int(bals.get("vouchers",balances.get("vouchers",0)))
	apply_balances()
	items=data["items"]
	total=maxi(0,int(data.get("total",0)))
	var size:=clampi(int(data.get("page_size",PAGE_SIZE)),1,50)
	pages=maxi(1,ceili(float(total)/float(size)))
	current_page=clampi(maxi(1,int(data.get("page",current_page))),1,pages)
	build_balances()
	build_list()
	build_pager()

func fail(message:String):
	error_text=message
	items=[]
	total=0
	pages=1
	build_list()
	build_pager()

func apply_balances():
	if not is_instance_valid(app):return
	if not (app.get("team") is Dictionary) or app.team.is_empty():return
	if not (app.team.get("wallet") is Dictionary):app.team["wallet"]={}
	var wallet:Dictionary=app.team["wallet"]
	wallet["coins"]=int(balances.get("coins",0))
	wallet["vouchers"]=int(balances.get("vouchers",0))
	if app.has_method("sync_wallet_labels"):app.sync_wallet_labels()

func build_list():
	clear(list_layer)
	if loading:
		center(list_layer,"加载中…",0,0,872,330,20,SILVER).name="WalletLoading"
		return
	if not error_text.is_empty():
		box(list_layer,0,0,872,330,Color("151517"),Color("3d3d3f"),8)
		var error_label:Label=center(list_layer,error_text,40,96,792,72,19,Color("f3e6bd"))
		error_label.autowrap_mode=TextServer.AUTOWRAP_WORD_SMART
		error_label.name="WalletError"
		error_label.tooltip_text=error_text
		var retry:Button=app.dialog_button(list_layer,"重试",366,190,140,38,request,true)
		retry.name="重试"
		return
	if items.is_empty():
		box(list_layer,0,0,872,330,Color("151517"),Color("3d3d3f"),8)
		center(list_layer,empty_text(),0,0,872,330,20,SILVER).name="WalletEmpty"
		return
	var count:=mini(items.size(),PAGE_SIZE)
	for i in count:entry(items[i],i,float(i*33))

func empty_text() -> String:
	if filter_type=="income":return "暂无收入记录"
	if filter_type=="expense":return "暂无支出记录"
	return "暂无金币明细" if currency=="coins" else "暂无点券明细"

func entry(item,index:int,y:float):
	if not (item is Dictionary):return
	var row:Dictionary=item
	var panel:=box(list_layer,0,y,872,32,Color("1c1c1f") if index%2==0 else Color("18181a"),Color("2d2d30"),4)
	var delta:=int(row.get("delta",0))
	var direction:=str(row.get("direction",""))
	var income:bool=direction=="income" if direction in ["income","expense"] else delta>=0
	var amount_text:=("+%d"%delta) if delta>=0 else str(delta)
	var created:=int(row.get("created_at",0))
	var source_key:=str(row.get("source",""))
	var source_text:String=SOURCE_LABELS.get(source_key,source_key)
	var reason_text:=str(row.get("reason",""))
	if reason_text.is_empty():reason_text=source_text
	box(panel,0,7,3,18,CHAMPAGNE if income else EXPENSE,Color.TRANSPARENT,1)
	var time_label:=text(panel,format_time(created),14,0,124,32,13,Color("a7a7ab"))
	time_label.name="WalletTime%d"%index
	var source_label:=text(panel,source_text,140,0,100,32,13,SILVER)
	source_label.name="WalletSource%d"%index
	source_label.tooltip_text=source_text
	var reason_label:=text(panel,reason_text,246,0,326,32,15,Color("e6e4df"))
	reason_label.name="WalletReason%d"%index
	reason_label.tooltip_text=reason_text
	var amount_px:=17 if amount_text.length()<=10 else 15
	var amount:=text(panel,amount_text,578,0,144,32,amount_px,CHAMPAGNE if income else EXPENSE,true,HORIZONTAL_ALIGNMENT_RIGHT)
	amount.name="WalletDelta%d"%index
	amount.tooltip_text=amount_text
	var after:=text(panel,"余额 %d"%int(row.get("balance_after",0)),726,0,132,32,14,Color("cfcfd2"),false,HORIZONTAL_ALIGNMENT_RIGHT)
	after.name="WalletBalanceAfter%d"%index

static func format_time(ms:int) -> String:
	var seconds:=floori(float(ms)/1000.0)
	var bias:=0
	var zone:=Time.get_time_zone_from_system()
	if zone is Dictionary:bias=int(zone.get("bias",0))
	return Time.get_datetime_string_from_unix_time(seconds+bias*60,true).substr(0,16)

func build_pager():
	clear(pager_layer)
	# loading/error 时不展示旧筛选的页数/总数，按钮禁用；成功响应后再显示真实统计。
	var blocked:=loading or not error_text.is_empty()
	var show_stats:=not blocked
	var prev:Button=app.dialog_button(pager_layer,"上一页",268,0,116,34,go_page.bind(current_page-1))
	prev.name="上一页"
	prev.add_theme_font_size_override("font_size",15)
	prev.disabled=blocked or current_page<=1
	var next:Button=app.dialog_button(pager_layer,"下一页",520,0,116,34,go_page.bind(current_page+1))
	next.name="下一页"
	next.add_theme_font_size_override("font_size",15)
	next.disabled=blocked or current_page>=pages
	var page_text:="%d / %d"%[current_page,pages] if show_stats else "- / -"
	var total_text:="共 %d 条"%total if show_stats else "共 0 条"
	var page_label:Label=center(pager_layer,page_text,392,0,120,34,17,Color.WHITE,true)
	page_label.name="WalletPage"
	var total_label:=text(pager_layer,total_text,720,0,152,34,14,SILVER,false,HORIZONTAL_ALIGNMENT_RIGHT)
	total_label.name="WalletTotal"

func go_page(target:int):
	if closed:return
	if target<1 or target>pages or target==current_page:return
	current_page=target
	request()
