extends "res://card_window.gd"

const FRAME = preload("res://assets/bag_panel.png")
const Order = preload("res://exchange_order.gd")
const KINDS = ["card","item","gear"]
const SkillPreview = preload("res://skill_preview.gd")

func render(host):
	name="Bag"
	open_window(host,FRAME,"Bag",on_search)
	text(board,"我的背包",190,69,198,40,22,Color.WHITE,true)
	search.text=app.bag_query
	window_link("球队阵容",Rect2(650,118,103,38),app.show_tab.bind(1),17,Vector2(0,3))
	window_link("球员强化",Rect2(760,118,103,38),app.show_tab.bind(3),17,Vector2(0,3))
	window_link("同步",Rect2(870,118,63,38),app.refresh,17,Vector2(0,3))
	window_link("退出登录",Rect2(940,118,86,38),app.login_screen,17,Vector2(0,3))
	redraw()

func change_kind(kind:String):
	if app.busy or kind==app.bag_kind:return
	app.bag_kind=kind
	app.selected=0
	search.text=""
	app.bag_query=""
	filter_by(0)

func on_search(query:String):
	app.bag_query=query
	app.offset=0
	redraw()

func filter_by(index:int):
	app.bag_filter=index
	app.offset=0
	redraw()

func included(card:Dictionary) -> bool:
	match app.bag_filter:
		1:return R.usable(card)>0 if app.bag_kind=="item" else Order.sellable(app.bag_kind,card)
		2:return bool(card.get("locked",false))
		3:return card.get("player_id")!=null
		4:return bool(card.get("frozen",false))
	return true

func pick(card:Dictionary):
	app.selected=int(card.item if app.bag_kind=="item" else card.id)
	redraw(true)

func change_page(delta:int):
	app.offset+=delta*PAGE_SIZE
	app.selected=0
	redraw()

func organize():
	if app.busy:return
	app.bag_sorted=true
	app.offset=0
	app.selected=0
	redraw()

func sort_cards(cards:Array):
	# 只排筛选后的副本，不改变库存顺序。提前索引版本，避免比较时反复扫描球员库。
	var ranks:={}
	var ratings:={}
	var profiles=app.team.get("version_profiles",{})
	for v in app.team.versions:
		var id:=int(v.id)
		ranks[id]=R.QUALITY_ORDER.find(int(v.quality))
		var score=R.profile_for(profiles,id).get("rating")
		ratings[id]=int(score) if score is int or score is float else 0
	cards.sort_custom(func(a,b):
		var x:=int(a.version_id)
		var y:=int(b.version_id)
		if ranks[x]!=ranks[y]:return ranks[x]<ranks[y]
		if a.level!=b.level:return a.level>b.level
		if ratings[x]!=ratings[y]:return ratings[x]>ratings[y]
		return a.id<b.id)

func redraw(keep_scroll:=false):
	app.player_hover.dismiss()
	clear(work)
	var kind:String=app.bag_kind
	for i in KINDS.size():
		pill(work,["球员","道具","装备"][i],405+i*116,73,108,change_kind.bind(KINDS[i]),kind==KINDS[i])
	var filters:=FILTERS if kind=="card" else FILTERS+["已佩戴","已上架"]
	if app.bag_filter>=filters.size():app.bag_filter=0
	for i in filters.size():
		if kind=="item" and i==3:continue
		var slot:=3 if kind=="item" and i==4 else i
		var step:=98
		pill(work,filters[i],135+slot*step,121,step-3,filter_by.bind(i),app.bag_filter==i)
	var cards:Array
	search.placeholder_text="输入姓名、品质或卡号，例如 梅西 / 传奇 / #12" if kind=="card" else "输入名称或编号，例如 #101"
	var key:="item" if kind=="item" else "id"
	if kind=="card":
		cards=matching(available_cards().filter(included))
		var action:Button=card_action("整理",Rect2(535,118,103,38),organize,true,not app.busy and not cards.is_empty(),17,Vector2(0,3))
		action.name="BagOrganize"
		action.tooltip_text="按品质、强化 + 值、能力值从高到低排列"
		if app.bag_sorted:sort_cards(cards)
	else:
		var query:=search.text.strip_edges()
		for asset in app.team.get("equipment" if kind=="gear" else "items",[]):
			if kind=="item" and asset.available+asset.frozen==0:continue
			if included(asset) and (query.is_empty() or asset.name.findn(query)>=0 or query=="#%d"%asset[key]):cards.append(asset)
	var visible_cards:=asset_page(cards,key,["张","种","件"][KINDS.find(kind)],change_page)
	var selected:=R.find(visible_cards,key,app.selected)
	if not selected.is_empty():asset_actions(kind,selected)
	if kind!="card":
		draw_assets(kind,visible_cards,selected,key)
		return
	var marks:={}
	marks[app.selected]=""
	draw_cards(visible_cards,marks,pick,not keep_scroll)
	if selected.is_empty():
		center(work,"暂无可选卡片",150,249,850,58,21,SILVER)
	else:details(selected)

func asset_actions(kind:String,asset:Dictionary):
	var locked:bool=asset.get("locked",false)
	var data:={"kind":"unlock" if locked else "lock"}
	data["item" if kind=="item" else kind+"_id"]=asset.item if kind=="item" else asset.id
	var can_lock:bool=not asset.get("frozen",false) and (locked or not asset.get("player_id"))
	var lock_rect:=Rect2(151,326,86,38) if kind=="card" else Rect2(660,344,103,44)
	var sale_rect:=Rect2(237,326,86,38) if kind=="card" else Rect2(766,344,103,44)
	card_action("解锁" if locked else "锁定",lock_rect,app.submit.bind(data),false,can_lock)
	card_action("上架",sale_rect,func():app.open_exchange_sale(kind,asset),true,Order.sellable(kind,asset))

func asset_icon(parent:Control,asset:Dictionary,x:int,y:int,side:int):
	if asset.has("item"):item_icon(parent,int(asset.item),x,y,side)
	else:Order.gear_icon(self,parent,asset.kind,x,y,side)

func asset_state(asset:Dictionary) -> String:
	if asset.has("item"):return ("锁定 %d  冻结 %d" if asset.locked else "可用 %d  冻结 %d")%[asset.available,asset.frozen]
	if asset.get("locked",false):return "已锁定"
	if asset.get("frozen",false):return "已上架冻结"
	if asset.player_id!=null:return "佩戴中 #%d"%asset.player_id
	return "可用"

func draw_assets(kind:String,assets:Array,asset:Dictionary,key:String):
	cells.clear()
	clear(grid)
	scroll.scroll_vertical=0
	grid.custom_minimum_size=Vector2(834,336)
	for i in assets.size():
		var a:Dictionary=assets[i]
		var x:=6+(i%COLUMNS)*138
		var y:=(i/COLUMNS)*112
		if a==asset:box(grid,x+29,y+1,80,72,Color("473821"),YELLOW,8)
		asset_icon(grid,a,x+35,y+3,68)
		if kind=="item":
			var count:=int(a.available+a.frozen)
			if count<100000:
				var badge_x:=x+68 if a.item==109 else x+36
				var badge:=text(grid,str(count),badge_x,y+46,62,23,16,Color.WHITE,true,HORIZONTAL_ALIGNMENT_RIGHT)
				badge.add_theme_constant_override("outline_size",5)
				badge.add_theme_color_override("font_outline_color",Color.BLACK)
			if a.locked:image(grid,region_texture(PARTS,PADLOCK),x+32,y+2,20,22)
			center(grid,a.name,x,y+71,138,22,17)
			center(grid,"×%d"%count,x,y+92,138,20,16,SILVER)
		else:
			center(grid,"%s +%d"%[a.name,a.get("level",0)],x,y+73,138,20,16)
			center(grid,asset_state(a),x,y+93,138,19,14,YELLOW)
		hit(Rect2(x,y,138,112),"选择%s #%d"%["装备" if kind=="gear" else "道具",a[key]],pick.bind(a),grid).tooltip_text=a.name+"  "+asset_state(a)
	if asset.is_empty():
		center(work,"暂无匹配物品",150,249,850,58,21,SILVER)
		return
	asset_icon(work,asset,170,219,122)
	var title:String=asset.name if kind=="item" else "%s +%d"%[asset.name,asset.get("level",0)]
	text(work,"%s  #%d"%[title,asset[key]],319,209,316,44,23,YELLOW,true)
	var state:=asset_state(asset)
	text(work,state,319,254,316,38,15 if state.length()>22 else 18)
	box(work,639,192,1,189,Color("666666"))
	if kind=="item":
		item_actions(asset)
	else:
		var medal:bool=asset.kind=="medal"
		var attrs:=R.attributes(asset.get("attributes"),asset.bonus)
		if not attrs.is_empty():card_action("装备属性",Rect2(492,295,130,42),show_attributes.bind(title,asset.bonus,attrs,R.attributes(asset.get("base_attributes"))),false,true,16)
		text(work,"荣誉勋章暂未开放" if medal else Order.stats(asset.bonus),169,347,460,34,17,YELLOW)
		if asset.player_id!=null:
			var owner:=R.find(app.team.players,"id",asset.player_id)
			if not owner.is_empty():text(work,app.version(owner).name,319,299,168 if attrs else 310,34,18,SILVER)
			card_action("卸下",Rect2(660,255,210,46),app.submit.bind({"kind":"remove_gear","player_id":asset.player_id,"gear_id":asset.id}),true,not asset.get("frozen",false) and not asset.get("locked",false))
		elif not medal:
			var options:=gear_targets(asset.kind)
			text(work,"可佩戴球员：%d 名"%options.size(),670,203,320,36,18,SILVER)
			card_action("佩戴",Rect2(660,255,210,46),app.choose_target.bind(options,asset),true,Order.sellable(kind,asset) and not options.is_empty())
		if not medal:gear_action(asset)

func gear_action(gear:Dictionary):
	var level:=int(gear.get("level",0))
	var chances:Array=app.team.get("gear_enhancement_chances",[])
	var stones:=R.stock(app.team,105)
	var valid:=level>=0 and level<9 and level<chances.size()
	var chance:="%d%%"%(chances[level]/100) if valid else "已满级" if level==9 else "暂无概率"
	var hint:="强化石 ×%d  ·  %s"%[stones,chance] if gear.player_id==null else "请先卸下装备再强化"
	text(work,hint,670,304,326,36,17,SILVER)
	var data:={"kind":"enhance_gear","item":105,"gear_id":gear.id,"expected_level":level}
	var desc:="%s #%d  +%d → +%d\n成功率 %s，消耗强化石 ×1，失败不降级。"%[gear.name,gear.id,level,level+1,chance]
	card_action("强化装备",Rect2(872,344,130,44),app.dialog.bind("强化装备",desc,"确认强化",app.submit.bind(data)),true,valid and stones>0 and Order.sellable("gear",gear))

func item_actions(asset:Dictionary):
	var item:=int(asset.item)
	var count:=R.usable(asset)
	var tradable:bool=asset.get("tradable",false)
	text(work,"允许交易" if tradable else "禁止交易",319,299,306,34,17,SILVER if tradable else Color("ffab93"))
	var usage:=text(work,asset.get("usage",""),666,190,330,62,17,SILVER)
	usage.autowrap_mode=TextServer.AUTOWRAP_WORD_SMART
	var rect:=Rect2(660,273,160,46)
	match item:
		101,102,106:
			card_action("前往强化",rect,open_lab.bind(item),true,count>0)
		103,104:
			var targets:Array=app.team.players.filter(func(p):return p.get("growth_level",30)<30)
			card_action("使用",rect,app.choose_target.bind(targets,asset),true,count>0 and not targets.is_empty())
			if targets.is_empty():text(work,"暂无未满级球员",825,273,175,46,16,SILVER)
		105:card_action("前往装备",rect,app.open_gear,true,count>0)
		107,108,110,111:
			var open:Callable=app.submit.bind({"kind":"open_pack","item":item})
			card_action("打开一个",rect,app.dialog.bind("打开卡包","消耗 %s ×1，随机获得一张对应品质 +1 球员卡。"%asset.name,"确认打开",open),true,count>0)
		109:
			card_action("随机兑换",rect,confirm_redeem.bind(count,{}),true,count>=100)
			card_action("自选兑换",Rect2(828,273,160,46),choose_version.bind(count),true,count>=200)
			center(work,"100 碎片",660,245,160,30,16,YELLOW)
			center(work,"200 碎片",828,245,160,30,16,YELLOW)
	var nice:=R.stock(app.team,107)
	var legend:=R.stock(app.team,108)
	var orange:=R.stock(app.team,110)
	var veteran:=R.stock(app.team,111)
	var total:=nice+legend+orange+veteran
	var data:={"kind":"open_all","nice_count":nice,"legend_count":legend}
	if orange+veteran>0:data.merge({"orange_count":orange,"veteran_count":veteran})
	var all:Callable=app.submit.bind(data)
	var desc:="不错 ×%d，传奇 ×%d，橙卡 ×%d，元老 ×%d\n不包含锁定、冻结的卡包和至尊碎片。"%[nice,legend,orange,veteran]
	card_action("一键全部打开",Rect2(166,344,224,46),app.dialog.bind("打开全部可用卡包",desc,"确认打开",all),true,total>0)
	text(work,"可开 %d 包"%total,402,344,218,46,17,SILVER)

func open_lab(item:int):
	app.show_tab(3)
	if item==106:app.use_film=true
	else:app.lab_source=item-100

func confirm_redeem(count:int,v:Dictionary):
	if v.is_empty():
		var desc:="随机至尊 +1 球员卡\n消耗 100 碎片，剩余 %d 可用"%(count-100)
		app.dialog("兑换至尊球员卡",desc,"确认兑换",app.submit.bind({"kind":"redeem_random","item":109}))
		return
	app.player_hover.dismiss()
	clear(app.layer)
	var shade:=screen_layer(app.layer,Color("000000aa"))
	var panel:=box(shade,315,220,650,280,Color("282828"),Color("c9c9c9"),9)
	var card:=WebCard.new()
	place(panel,card,24,28,185,224)
	card.render(v,R.profile_for(app.team.version_profiles,v.id))
	var title:=str(v.name).trim_suffix("(至尊)").trim_suffix("（至尊）").strip_edges()
	center(panel,"%s  ·  至尊 +1"%title,220,24,407,44,22,YELLOW,true)
	center(panel,"%s  #%d"%[v.code,v.id],220,74,407,40,18)
	center(panel,"消耗 200 碎片，剩余 %d 可用"%(count-200),220,129,407,42,19,GOLD)
	app.dialog_button(panel,"取消",244,202,160,44,app.clear.bind(app.layer))
	var data:={"kind":"redeem_choice","item":109,"version_id":v.id}
	app.dialog_button(panel,"确认兑换",437,202,171,44,app.submit.bind(data),true)

func choose_version(count:int):
	app.player_hover.dismiss()
	clear(app.layer)
	clear(app.notice)
	var shade:Control=app.screen_layer(app.layer,Color("000000aa"))
	var panel:=box(shade,170,90,940,540,Color("282828"),Color("c9c9c9"),9)
	center(panel,"自选至尊 +1  ·  消耗 200 碎片，剩余 %d 可用"%(count-200),10,8,920,45,21,YELLOW,true)
	var query:=LineEdit.new()
	query.name="ChoiceSearch"
	query.placeholder_text="搜索姓名、版本代码或编号"
	query.clear_button_enabled=true
	place(panel,query,24,60,892,44)
	query.mouse_filter=Control.MOUSE_FILTER_STOP
	var results:=Control.new()
	place(panel,results,20,115,900,410)
	app.dialog_button(panel,"取消",755,476,156,42,app.clear.bind(app.layer))
	query.text_changed.connect(func(value):version_page(value,results,count,0))
	version_page("",results,count,0)

func version_page(query:String,results:Control,count:int,index:int):
	app.player_hover.dismiss()
	clear(results)
	var versions:=[]
	for v in app.team.versions:
		if v.quality!=8 or R.profile_for(app.team.get("version_profiles"),v.id).is_empty():continue
		if query.strip_edges().is_empty() or ("%s %s #%d"%[v.name,v.code,v.id]).findn(query.strip_edges())>=0:versions.append(v)
	for i in mini(8,versions.size()-index*8):
		var v:Dictionary=versions[index*8+i]
		var cell:=box(results,4+i%4*225,i/4*174,217,168,Color("181818"),Color("787878"),7)
		tile(cell,v,1,71,7)
		center(cell,v.name,6,76,205,30,18,YELLOW,true)
		center(cell,v.code,6,106,205,28,16)
		center(cell,"#%d"%v.id,6,133,205,28,16,SILVER)
		var pick_version:=hit(Rect2(0,0,217,168),"Choice%d"%v.id,confirm_redeem.bind(count,v),cell)
		app.attach_player_hover(pick_version,v,{"level":1})
	if versions.is_empty():center(results,"暂无匹配的至尊版本",0,130,900,60,20,SILVER)
	var pages:=maxi(1,ceili(versions.size()/8.0))
	center(results,"%d / %d"%[index+1,pages],370,361,160,42,18)
	for delta in [-1,1]:
		var next:int=index+delta
		var enabled:=next>=0 and next<pages
		button(results,"上一页" if delta<0 else "下一页",210 if delta<0 else 530,361,160,42,version_page.bind(query,results,count,next) if enabled else Callable(),false,enabled,18)

func gear_targets(kind:String) -> Array:
	var occupied:={}
	for gear in app.team.equipment:
		if gear.player_id!=null and gear.kind!="medal":occupied[int(gear.player_id)]=true
	var options:=[]
	for player in app.team.players:
		if occupied.has(int(player.id)):continue
		if (kind=="gloves")== (app.version(player).position=="GK"):options.append(player)
	return options

func show_attributes(title:String,stats:Array,attrs:Dictionary,base:Dictionary={},caption:String="基础属性"):
	app.player_hover.dismiss()
	clear(app.layer)
	var shade:=screen_layer(app.layer,Color("000000aa"))
	var p:=box(shade,212,228,856,264,Color("28282b"),Color("bcbcc0"),10)
	box(p,5,5,846,48,Color("151517"),Color("48484a"),7)
	text(p,title,24,5,650,48,21,GOLD,true)
	app.dialog_button(p,"关闭",738,10,94,38,clear.bind(app.layer))
	center(p,"基础 → 强化后加成" if not base.is_empty() else caption,18,56,820,38,17,SILVER)
	attribute_grid(p,Rect2(20,98,820,146),stats,attrs,base)

func details(card:Dictionary):
	var v:Dictionary=app.version(card)
	var options:Array=app.players_for(card)
	var active:=R.available(card)
	var icon:=Control.new()
	place(work,icon,179,204,76,76)
	icon.scale=Vector2.ONE*1.55
	tile(icon,v,int(card.level),0,0)
	icon.name="BagPortraitHover"
	icon.mouse_filter=Control.MOUSE_FILTER_PASS
	app.attach_player_hover(icon,v,card)
	var profile:=R.profile_for(app.team.get("version_profiles"),v.id)
	var panel:=R.card_panel(app.team,card)
	var stats:Array=panel.get("stats",profile.get("base_stats",[]))
	var attrs:=R.attributes(panel.get("attributes",profile.get("base_attributes")),stats)
	var caption:="基础属性" if panel.is_empty() else ("实际属性" if card.player_id else "成长属性")
	if not attrs.is_empty():card_action(caption,Rect2(505,239,120,35),show_attributes.bind(v.name,stats,attrs,{},caption),false,true,15)
	center(work,"卡号  #%d"%card.id,149,307,176,22,16,SILVER)
	text(work,"%s  +%d"%[v.name,card.level],324,196,304,42,20 if v.name.length()>8 else 24,YELLOW,true)
	text(work,"%s    %s"%[R.title(v),R.POSITION[v.position]],325,241,295,31,18)
	var state:="可用"
	var progress:=Order.card_progress(card)
	var bench:Dictionary=app.team.get("bench_capacity",{})
	var full:bool=not bench.is_empty() and bench.used>=bench.capacity
	var hint:="使用 +1 卡可招募一名替补球员。" if card.level==1 else "只能佩戴给同版本球员。"
	if card.locked:
		state="已锁定"
		hint="解锁后可使用这张球员卡。"
	elif card.level==1 and full:hint="替补席已满（%d/%d），请到体育场退回或扩充席位。"%[bench.used,bench.capacity]
	elif card.level!=1 and not options.is_empty():hint="有 %d 名同版本球员可佩戴。"%options.size()
	text(work,"状态："+state,325,271,306,29,17,SILVER)
	text(work,progress,325,308,305,29,17,YELLOW)
	box(work,639,192,1,189,Color("666666"))
	text(work,hint,180,362,450,30,17,SILVER)
	var use_card:Callable=app.submit.bind({"kind":"use","card_id":card.id})
	card_action("使用球员卡",Rect2(660,213,160,46),use_card,true,active and card.level==1 and not full)
	card_action("佩戴强化卡",Rect2(834,213,160,46),app.choose_target.bind(options,card),true,active and not options.is_empty())
	card_action("前往强化",Rect2(660,282,160,46),app.show_tab.bind(3,int(card.id)),false,active)
	if SkillPreview.supports(app.team,int(v.id)):
		card_action("技能预览",Rect2(834,282,160,46),func():
			if not app.busy:SkillPreview.new().render(app,int(v.id),self,"返回背包",card),false,true).name="SkillPreviewButton"
