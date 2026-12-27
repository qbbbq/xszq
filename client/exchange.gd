extends "res://art_board.gd"

const Order = preload("res://exchange_order.gd")
const TABS = ["交易大厅","系统商城","我要出售","我的摊位","交易记录"]
const PATHS = ["listings","shop","rules","mine","history"]
const KINDS = ["","card","gear","item"]
const POSITIONS = ["","FW","MF","DF","GK","CF","LW","RW","SS","AM","CM","DM","LM","RM","CB","LB","RB","LWB","RWB"]
const SILVER = Color("cdced2")
const ICON = preload("res://assets/voucher.svg")
var section:=0
var daily:=false
var number:=1
var epoch:=0
var fields:={}
var params:={}
var tabs:Control
var body:Control
var balance:Label
var seller:=0
var rules:Dictionary
var timers:={}
var time_base:=0
var last_second:=-1
var expired:=false

func render(host):
	app=host
	bold_font=app.bold_font
	app.player_hover.dismiss()
	clear(app.layer)
	clear(app.notice)
	name="Exchange"
	place(app.layer,self,0,0,1280,720)
	var shade:=screen_layer(self,Color("050609ae"))
	board=box(shade,85,36,1110,648,Color("252528"),Color("c4c4c6"),12)
	var frame:StyleBoxFlat=board.get_theme_stylebox("panel")
	frame.set_border_width_all(2)
	frame.shadow_size=12
	frame.shadow_color=Color("000000a0")
	box(board,4,4,1102,49,Color("111113"),Color("555557"),8)
	box(board,5,5,1100,21,Color("ffffff16"),Color.TRANSPARENT,6)
	text(board,"游戏交易所",24,4,200,48,24,Color.WHITE,true)
	text(board,"点券余额",692,4,84,48,17,SILVER)
	image(board,ICON,775,11,34,34)
	balance=text(board,"",812,4,169,48,18,GOLD,true)
	button(board,"关闭",991,11,96,36,close,false,true,17).name="关闭交易所"
	tabs=Control.new()
	place(board,tabs,18,62,1074,90)
	body=Control.new()
	place(board,body,18,156,1074,479)
	select(0)

func close():
	if app.busy:return
	epoch+=1
	app.player_hover.dismiss()
	clear(app.notice)
	clear(app.layer)

func select(index:int,is_daily:=false):
	if app.busy:return
	clear(app.notice)
	section=index
	daily=is_daily
	params={}
	fields.clear()
	clear(tabs)
	for i in TABS.size():
		var b:=button(tabs,TABS[i],i*145,0,138,38,select.bind(i),false,true,18)
		style_filter(b,i==section)
	if section==1:
		for i in 2:
			var b:=button(tabs,["常驻商品","每日精选"][i],738+i*113,1,108,36,select.bind(1,i==1),false,true,16)
			style_filter(b,daily==(i==1))
	button(tabs,"刷新",974,1,98,36,reload,false,true,16)
	input("name","商品名称",0,173)
	choice("kind",["全部类别","球员卡","装备","道具"],KINDS,181,115)
	choice("quality",["全部品质"]+R.QUALITY.slice(1),range(9),304,115)
	choice("position",["全部位置"]+POSITIONS.slice(1),POSITIONS,427,115)
	choice("level",["强化等级","+1","+2","+3","+4","+5","+6","+7","+8","+9"],range(10),550,115)
	if section!=2:
		input("min_price","最低价",673,107)
		input("max_price","最高价",788,107)
	button(tabs,"筛选",903,49,82,35,apply_filters,true,true,17)
	button(tabs,"重置",992,49,80,35,select.bind(section,daily),false,true,17)
	load_page(1)

func input(key:String,hint:String,x:int,w:int):
	var edit:=LineEdit.new()
	edit.name="Filter"+key
	edit.placeholder_text=hint
	edit.expand_to_text_length=false
	edit.max_length=64 if key=="name" else 10
	edit.add_theme_font_size_override("font_size",16)
	edit.add_theme_constant_override("minimum_character_width",1)
	place(tabs,edit,x,49,w,35)
	edit.mouse_filter=MOUSE_FILTER_STOP
	edit.text_submitted.connect(func(_s):apply_filters())
	fields[key]=edit

func choice(key:String,labels:Array,values:Array,x:int,w:int):
	var menu:=OptionButton.new()
	menu.name="Filter"+key
	menu.fit_to_longest_item=false
	menu.add_theme_font_size_override("font_size",16)
	for label in labels:menu.add_item(label)
	menu.set_meta("values",values)
	place(tabs,menu,x,49,w,35)
	menu.mouse_filter=MOUSE_FILTER_STOP
	fields[key]=menu

func apply_filters():
	var next:={}
	for key in fields:
		var field=fields[key]
		if field is OptionButton:
			if field.selected>0:next[key]=field.get_meta("values")[field.selected]
		elif not field.text.strip_edges().is_empty():
			if key=="name":next[key]=field.text.strip_edges()
			elif not Order.positive(field.text):return app.toast("价格请输入正整数",false)
			else:next[key]=int(field.text)
	if next.get("min_price",1)>next.get("max_price",9999999999):return app.toast("最低价不能超过最高价",false)
	params=next
	load_page(1)

# 缓存只在当前交易窗口有效；写入后绝不使用旧余额，也不重发写操作。
var team_until:=0
var rules_until:=0
var pending:Dictionary={}
var deadline:=0
var sale_rows:Array=[]

func reload():
	team_until=0
	rules_until=0
	load_page(number)

func problem(message:String):
	deadline=0
	pending.clear()
	clear(body)
	center(body,message,20,160,1034,50,19,GOLD)
	button(body,"重新加载",454,235,166,40,reload)

func load_page(target:int,after_write:=false):
	if app.busy and not after_write:return
	app.player_hover.dismiss()
	epoch+=1
	number=target
	timers.clear()
	expired=false
	pending={}
	deadline=0
	balance.text=str(int(app.team.wallet.get("vouchers",0)))
	if after_write:
		team_until=0
		rules_until=0
		sale_rows.clear()
		app.wait_for_server(true)
		app.net.message_request("team",{},written_team.bind(epoch))
		return
	var now:=Time.get_ticks_msec()
	var query:=params.merged({"page":number,"page_size":8})
	if section==1:query.status="daily" if daily else "permanent"
	var reads:={}
	if now>=team_until:reads["team"]={}
	if section!=2 or now>=rules_until:reads["exchange/"+PATHS[section]]={} if section==2 else query
	if section==0:reads["exchange/mine"]={"page_size":1}
	if reads.is_empty():
		draw_page(rules)
		return
	deadline=now+10000
	if section==2:
		# 先展示现有背包，校验完成前不可提交订单。
		draw_page({},true)
	else:
		clear(body)
		center(body,"正在读取%s…"%TABS[section],0,160,1074,70,19,SILVER)
	for path in reads:pending[path]=null
	var serial:=epoch
	for path in reads:
		if serial!=epoch or pending.is_empty():break
		app.net.message_request(path,reads[path],received.bind(serial,path))

func apply_team(team:Dictionary):
	app.team=team
	app.sync_wallet_labels()
	team_until=Time.get_ticks_msec()+10000
	sale_rows.clear()
	var dot=app.page.find_child("HomeUnread",true,false)
	if dot:dot.visible=team.get("unread_messages",0)>0
	balance.text=str(int(team.wallet.get("vouchers",0)))

func written_team(team:Dictionary,serial:int):
	if serial!=epoch:return
	if team.get("status")==401:return app.session_expired(team.error)
	if team.has("error") or not team.get("wallet") is Dictionary:
		app.dialog("资产同步未完成","暂时无法获取最新资产，请重新同步后核对交易记录。",
			"重新同步",load_page.bind(number,true),"退出登录",logout,app.overlay)
		return
	apply_team(team)
	app.wait_for_server(false)
	load_page(number)

func logout():
	app.wait_for_server(false)
	app.login_screen()

func received(reply:Dictionary,serial:int,path:String):
	if serial!=epoch or not pending.has(path):return
	if reply.get("status")==401:return app.session_expired(reply.error)
	if reply.has("error"):return problem(reply.error)
	pending[path]=reply
	if pending.values().has(null):return
	var results:=pending
	pending={}
	deadline=0
	if results.has("team"):
		if not results.team.get("wallet") is Dictionary:return problem("球队资料不完整，请重试")
		apply_team(results.team)
	if section==0:
		var own=results["exchange/mine"].get("listings")
		if not own is Array:return problem("摊位资料不完整，请重试")
		seller=0 if own.is_empty() else int(own[0].seller_id)
	var page:Dictionary=results.get("exchange/"+PATHS[section],rules)
	if section==2:
		for key in ["hours","max_listings","fee_bps","min_price","max_price"]:
			if not (page.get(key) is int or page.get(key) is float):return problem("交易规则不完整，请重试")
		if results.has("exchange/rules"):rules_until=Time.get_ticks_msec()+30000
		rules=page
	time_base=int(page.get("server_time",0))-Time.get_ticks_msec()
	draw_page(page)

func draw_page(reply:Dictionary,checking:=false):
	var rows:Array=reply.get("products",reply.get("listings",reply.get("trades",[])))
	var total:=int(reply.get("total",0))
	if section==2:
		rows=inventory()
		total=rows.size()
		rows=rows.slice((number-1)*8,number*8)
	var pages:=maxi(1,ceili(total/8.0))
	if number>pages and not checking:
		load_page(pages)
		return
	clear(body)
	if rows.is_empty():center(body,"暂无符合条件的商品或记录",0,160,1074,70,19,SILVER)
	for i in rows.size():
		if section==4:history(rows[i],i)
		else:goods(rows[i],i,checking)
	if daily:
		var clock:=text(body,"",8,438,350,40,18,GOLD)
		clock.name="DailyClock"
		timers[clock]=int(reply.batch.expires_at)
	elif section==1:
		button(body,"橙卡包",8,440,162,37,open_draw.bind("orange"),true,true,17)
		button(body,"元老卡包",180,440,162,37,open_draw.bind("veteran"),true,true,17)
	elif checking:text(body,"正在核对交易规则和库存…",8,438,350,40,16,SILVER)
	elif section==2:text(body,"有效期 %d 小时  ·  最多 %d 笔"%[rules.hours,rules.max_listings],8,438,350,40,16,SILVER)
	button(body,"上一页",366,440,111,37,load_page.bind(number-1),false,number>1,17)
	center(body,"%d / %d"%[number,pages],478,438,118,40,18)
	button(body,"下一页",597,440,111,37,load_page.bind(number+1),false,number<pages,17)
	center(body,"共 %d 条"%total,887,438,182,40,17,SILVER)
	last_second=-1

func open_draw(pool:String):
	if has_node("ShopDraw"):return
	app.player_hover.dismiss()
	preload("res://shop_draw.gd").new().open(self,pool)

func inventory() -> Array:
	if sale_rows.is_empty():
		for kind in ["card","gear","item"]:
			var assets=app.team.get({"card":"cards","gear":"equipment","item":"items"}[kind])
			if not assets is Array:continue
			for asset in assets:
				if not asset is Dictionary or not Order.sellable(kind,asset):continue
				if kind=="card" and (not asset.has("version_id") or not app.team.get("versions") is Array or app.version(asset).is_empty()):continue
				sale_rows.append([kind,asset])
	var rows:=[]
	var start:=(number-1)*8
	for entry in sale_rows:
		var kind:String=entry[0]
		if params.get("kind",kind)!=kind:continue
		var asset:Dictionary=entry[1]
		var info:Dictionary=app.version(asset) if kind=="card" else asset
		if params.has("name") and str(info.get("name","")).findn(params.name)<0:continue
		if params.has("position"):
			if kind!="card":continue
			var profile:=R.profile_for(app.team.get("version_profiles"),asset.version_id)
			if params.position!=info.get("position") and not params.position in str(profile.get("position_codes",info.get("position_codes",""))).split("/"):continue
		if params.has("quality") and params.quality!=info.get("quality"):continue
		if params.has("level") and params.level!=asset.get("level"):continue
		# 仅为可见的八格生成完整卡片快照。
		rows.append(Order.snapshot(app,kind,asset) if rows.size()>=start and rows.size()<start+8 else null)
	return rows

func goods(row:Dictionary,i:int,checking:=false):
	var p:=box(body,(i%4)*271,(i/4)*218,261,208,Color("161619"),Color("636366"),8)
	box(p,3,3,255,37,Color("313135"),Color.TRANSPARENT,5)
	var q:=int(row.get("quality",0))
	var title:=str(row.name)
	if row.kind in ["card","gear"]:title+="  +%d"%row.get("level",0)
	center(p,title,7,3,247,37,18,Color(R.COLORS[q]),true)
	var anchor:=Control.new()
	anchor.name="Goods%d"%row.get("id",row.get("item",0))
	place(p,anchor,11,55,99,90)
	anchor.mouse_filter=MOUSE_FILTER_STOP
	anchor.tooltip_text=title
	var desc:="堆叠道具"
	if row.kind=="card":
		var v:=row.duplicate()
		v.id=row.version_id
		v.erase("source")
		var card:=preload("res://web_player_card.gd").new()
		place(anchor,card,0,0,75,67)
		card.render(v,R.profile_for(app.team.get("version_profiles"),v.id),true)
		card.scale=Vector2.ONE*1.31
		app.attach_player_hover(anchor,v,row)
		desc=R.QUALITY[q]+" · "+str(row.get("position_codes",row.get("position","")))
	elif row.kind=="gear":
		Order.gear_icon(app,anchor,row.gear_kind,9,4,80)
		if row.gear_kind=="medal":
			desc="勋章暂未开放"
		else:
			desc="装备 · "+app.Lineup.GEAR_NAMES[row.gear_kind]
		anchor.tooltip_text+="\n"+Order.goods_text(row)
	elif row.kind=="drink":
		desc="体能饮料"
		var bottle:=region_texture(preload("res://assets/city_header.png"),Rect2(1485,43,52,52))
		image(anchor,bottle,14,10,70,70).mouse_filter=MOUSE_FILTER_IGNORE
		anchor.tooltip_text+="\n使用时体能 +5，可超过 20"
	else:
		var icon:=preload("res://enhance_icon.gd").new()
		icon.item=int(row.item)
		place(anchor,icon,4,0,90,90)
		anchor.tooltip_text+="\n"+str(row.get("usage",""))
	var count:=int(row.get("stock",0) if section==1 else row.get("remaining",1))
	var unlimited:bool=section==1 and row.get("unlimited",false)
	center(p,desc,112,48,143,27,16,SILVER)
	if row.kind=="card" and section!=1:
		center(p,Order.card_progress(row),110,78,149,27,14,GOLD)
	elif unlimited:center(p,"不限量",112,78,143,27,16)
	else:center(p,"余量 %d"%count if section!=2 else "可售 %d"%count,112,78,143,27,16)
	if section==2:center(p,"#%d"%row.id if row.kind!="item" else "堆叠道具",112,110,143,30,16,SILVER)
	else:
		image(p,ICON,114,111,30,30)
		text(p,str(int(row.unit_price)),145,108,111,35,17 if row.unit_price>=10000000 else 20,GOLD,true)
	if section==3:
		var clock:Label=center(p,"",4,158,157,39,16,GOLD)
		timers[clock]=int(row.expires_at)
		button(p,"撤单",162,158,88,38,order.bind(row),false,true,17)
	elif section==2:
		button(p,"上架",41,158,179,38,order.bind(row),true,not checking,17).name="Sell%s%d"%[row.kind,row.get("id",row.get("item",0))]
	else:
		var own:=section==0 and int(row.seller_id)==seller
		var enabled:=not own and (unlimited or count>0)
		button(p,"本人挂单" if own else ("购买" if enabled else "售罄"),41,158,179,38,order.bind(row),true,enabled,17).name="Buy%d"%row.id
		if section==0:timers[p]=int(row.expires_at)

func history(row:Dictionary,i:int):
	var p:=box(body,0,i*54,1074,51,Color("19191b") if i%2==0 else Color("303033"),Color.TRANSPARENT,5)
	p.name="Trade%d"%row.id
	var title:String=row.name
	if row.kind=="card":title+=" +%d · %s #%d"%[row.level,R.QUALITY[int(row.quality)],row.version_id]
	if row.kind=="gear":title+=" +%d"%row.get("level",0)
	p.mouse_filter=MOUSE_FILTER_STOP
	p.tooltip_text=title+"\n"+Order.goods_text(row)
	center(p,{"buy":"买入","sell":"卖出","system":"系统购买"}[row.direction],0,0,91,50,16,GOLD)
	if row.kind=="card" and row.has("experience"):
		text(p,title,96,0,228,25,16)
		text(p,Order.card_progress(row),96,25,228,25,14,SILVER)
	else:text(p,title,96,0,228,50,16)
	text(p,"%d × %d"%[row.quantity,row.unit_price],330,0,204,50,15,SILVER)
	text(p,"总额 %d"%row.total,536,0,200,25,15)
	text(p,"手续费 %d"%row.fee,536,25,200,25,15,SILVER)
	text(p,"%+d"%row.delta,740,0,165,50,16,GOLD,true)
	text(p,app.Wallet.format_time(int(row.created_at)),908,0,164,50,15,SILVER)

func order(row:Dictionary):
	if expired:return reload()
	if app.busy or has_node("Order"):return
	Order.new().open(app,self,["buy","shop/buy","list","cancel"][section],row,rules,after_order)

func after_order(result:Dictionary={}):
	load_page(number,true)
	if not result.is_empty():app.toast(result.message,result.ok)

func _process(_delta:float):
	if deadline>0 and Time.get_ticks_msec()>=deadline:problem("网络响应超时，请重新加载")
	if timers.is_empty():return
	var now:=Time.get_ticks_msec()+time_base
	if last_second!=now/1000:
		last_second=now/1000
		for node in timers:
			var left:=maxi(0,(int(timers[node])-now+999)/1000)
			if left==0:expired=true
			if node is Label:node.text=("精选刷新 " if daily else "剩余 ")+"%02d:%02d:%02d"%[left/3600,left/60%60,left%60]
	if expired and not app.busy and not has_node("Order"):reload()
