extends "res://art_board.gd"

# 背包和研究所共用同一套素材坐标。页面先确定可见实例，再传给列表绘制。
const PARTS = preload("res://assets/lab_parts.png")
const YELLOW = Color("ffe369")
const SILVER = Color("bbbbbb")
const SLOT = Rect2(0,40,86,86)
const TILE = Rect2(96,40,76,76)
const PADLOCK = Rect2(184,40,20,22)
const COLUMNS = 6
const PAGE_SIZE = COLUMNS*3
const FILTERS = ["全部","可用","已锁定"]
const WebCard = preload("res://web_player_card.gd")

var work:Control
var search:LineEdit
var scroll:ScrollContainer
var grid:Control
var prefix:String

func open_window(host,frame:Texture2D,key:String,on_search:Callable):
	prefix=key
	mount(host,1150,910,Color("00000075"))
	image(board,frame,0,0,1150,910)
	hit(Rect2(997,42,60,59),"俱乐部",app.show_tab.bind(0)).tooltip_text="关闭，返回俱乐部"
	work=Control.new()
	place(board,work,0,0,1150,910)
	search=LineEdit.new()
	search.name=prefix+"Search"
	search.placeholder_text="输入球员名称或品质，例如 梅西 / 传奇"
	search.clear_button_enabled=true
	search.max_length=64
	search.add_theme_font_size_override("font_size",18)
	for state in ["normal","focus"]:
		search.add_theme_stylebox_override(state,StyleBoxEmpty.new())
	place(board,search,274,417,451,33)
	search.mouse_filter=Control.MOUSE_FILTER_STOP
	search.text_changed.connect(on_search)
	scroll=ScrollContainer.new()
	place(board,scroll,150,454,851,336)
	scroll.mouse_filter=Control.MOUSE_FILTER_STOP
	scroll.horizontal_scroll_mode=ScrollContainer.SCROLL_MODE_DISABLED
	grid=Control.new()
	grid.mouse_filter=Control.MOUSE_FILTER_IGNORE
	scroll.add_child(grid)

func window_link(title:String,rect:Rect2,callback:Callable,px:int,inset:=Vector2.ZERO):
	var b:=framed_button(board,title,rect,callback,false,true,px,ButtonShape.PILL,inset)
	b.remove_theme_font_override("font")
	b.tooltip_text=title

# Keep the original hit rectangles larger than the painted 38px capsules.
func card_action(title:String,rect:Rect2,callback:Callable,primary:bool,enabled:bool,px:=18,inset:=Vector2(3,4)):
	var b:=framed_button(work,title,rect,callback if enabled else Callable(),primary,enabled,px,ButtonShape.PILL,inset)
	if enabled:b.tooltip_text=title
	return b

func tile(parent:Control,v:Dictionary,_level:int,x:int,y:int):
	var card:=WebCard.new()
	place(parent,card,x,y,75,67)
	var profiles=app.team.get("version_profiles",{}) if app else {}
	card.render(v,R.profile_for(profiles,v.id),true)

func item_icon(parent:Control,item:int,x:int,y:int,side:int):
	var icon:=preload("res://enhance_icon.gd").new()
	icon.item=item
	place(parent,icon,x,y,side,side)

func pill(parent:Control,title:String,x:int,y:int,w:int,action:Callable,active:=false):
	var p:=box(parent,x,y,w,32,Color("3a3b3b") if active else Color("171717"),Color.WHITE if active else Color("777777"),16)
	if active:p.get_theme_stylebox("panel").set_border_width_all(3)
	center(parent,title,x,y,w,32,17,Color.WHITE)
	hit(Rect2(x,y-3,w,38),title,action,parent)

func available_cards() -> Array:
	return app.team.get("cards",[]).filter(func(card):return card.get("player_id")==null and not card.get("frozen",false))

func asset_page(cards:Array,key:String,unit:String,turn_page:Callable) -> Array:
	var selected:=R.find(cards,key,app.selected)
	var last_page:=maxi(0,cards.size()-1)/PAGE_SIZE
	var current:=clampi(app.offset/PAGE_SIZE,0,last_page)
	if not selected.is_empty():current=cards.find(selected)/PAGE_SIZE
	app.offset=current*PAGE_SIZE
	var visible_cards:=cards.slice(app.offset,app.offset+PAGE_SIZE)
	if selected.is_empty() and not visible_cards.is_empty():selected=visible_cards[0]
	app.selected=int(selected.get(key,0))
	center(work,"共 %d %s"%[cards.size(),unit],746,415,97,36,17,YELLOW)
	center(work,"%d / %d"%[current+1,last_page+1],874,415,81,36,17)
	for delta in [-1,1]:
		var x:=839 if delta<0 else 954
		var enabled:bool=current+delta>=0 and current+delta<=last_page
		center(work,"‹" if delta<0 else "›",x,413,40,37,27,Color.WHITE if enabled else Color("696969"),true)
		if enabled:hit(Rect2(x,414,40,39),"上一页" if delta<0 else "下一页",turn_page.bind(delta),work)
	return visible_cards

func matching(cards:Array) -> Array:
	var query:=search.text.strip_edges()
	if query.is_empty():return cards
	var result:=[]
	for card in cards:
		var v:Dictionary=app.version(card)
		var caption:String=v.name+" "+R.title(v)
		if caption.findn(query)>=0 or v.get("source_id","").findn(query)>=0 or query=="#%d"%card.id:result.append(card)
	return result

func draw_cards(cards:Array,marks:Dictionary,on_pick:Callable,reset_scroll:=true):
	app.player_hover.dismiss()
	clear(grid)
	if reset_scroll:scroll.scroll_vertical=0
	for i in cards.size():
		var card:Dictionary=cards[i]
		var v:Dictionary=app.version(card)
		var caption:String=v.name+" "+R.title(v)
		var x:=6+(i%COLUMNS)*138
		var y:=(i/COLUMNS)*112
		var id:=int(card.id)
		if marks.has(id):box(grid,x+27,y+1,84,81,Color("765322"),YELLOW,9)
		tile(grid,v,int(card.level),x+31,y+4)
		var mark:String=R.POSITION[v.position]
		if card.get("frozen",false):
			mark="已上架"
		elif card.locked:
			image(grid,region_texture(PARTS,PADLOCK),x+75,y+43,20,22)
			mark="已锁定"
		elif card.player_id!=null:mark="佩戴中"
		elif card.level>=9:mark="已满级"
		elif marks.get(id,"")!="":mark=marks[id]
		center(grid,caption,x,y+76,138,19,12 if v.name.length()>=8 else 16)
		var state:Label=center(grid,"+%d"%card.level,x+10,y+94,35,18,15,YELLOW)
		state.name=prefix+"State%d"%id
		center(grid,mark,x+45,y+94,83,18,15,YELLOW)
		var b:=hit(Rect2(x,y,138,112),"选择卡片 #%d"%id,on_pick.bind(card),grid)
		b.name=prefix+"Card%d"%id
		app.attach_player_hover(b,v,card)
	grid.custom_minimum_size=Vector2(834,maxi(336,ceili(float(cards.size())/COLUMNS)*112))
	if cards.is_empty():
		center(grid,"背包里还没有球员卡" if app.team.cards.is_empty() else "没有匹配的球员卡",0,125,834,60,20,SILVER)
