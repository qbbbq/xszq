extends "res://art_board.gd"

const SkillFx = preload("res://skill_fx.gd")
const SkillPreview = preload("res://skill_preview.gd")
const WebCard = preload("res://web_player_card.gd")
const Collection = preload("res://album_collection.gd")
const TABS = ["普通图鉴","橙卡收藏","元老收藏","球星羁绊","收藏成就"]
const ICON = preload("res://assets/album.svg")
const PAGE_SIZE = 12
const POSITIONS = ["","FW","MF","DF","GK"]
const STATS = R.STAT_NAMES
const EDITIONS = {"base":"基础版","lineup-a":"A 版阵容","classic":"经典版","peak":"巅峰版"}
const SILVER = Color("d6d5d2")
const EDGE = Color("606062")
const DARK = Color("19191b")
const CHAMPAGNE = Color("ffda8c")
const COLUMNS = [0,245,516,761]

var catalog:Array
var held:Dictionary
var quality:=0
var position_filter:=""
var search:LineEdit
var filters:Control
var results:Control
var tabs:Array[Button]=[]
var ordinary:Array=[]
var summary:Control
var collection:Collection
var current_page:=0
var changed:=false

# 两块画板分别提供礼包后的空位，入口不改变当前页面或选中球员。
static func navigation_icon(page,rect:Rect2):
	var icon:TextureRect=page.image(page.board,ICON,rect.position.x,rect.position.y,rect.size.x,rect.size.y)
	icon.name="AlbumIcon"
	icon.texture_filter=CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
	page.hit(rect,"球员图鉴",func():new().render(page.app))

func render(host):
	app=host
	app.player_hover.dismiss()
	bold_font=app.bold_font
	clear(app.layer)
	clear(app.notice)
	place(app.layer,self,0,0,1280,720)
	var shade:=screen_layer(self,Color("0203089e"))
	board=box(shade,112,36,1056,652,Color("202022"),Color("bcbcbf"),12)
	header(board,"球员图鉴",1056)
	close_button()
	for i in TABS.size():
		var tab:Button=app.dialog_button(board,TABS[i],183+i*102,10,97,32,switch_tab.bind(i))
		tab.add_theme_font_size_override("font_size",16)
		tabs.append(tab)
	style_filter(tabs[0],true)
	var start:=board.get_child_count()
	summary=Control.new()
	place(board,summary,704,6,326,42)
	read_catalog()
	filters=Control.new()
	place(board,filters,81,63,955,74)
	text(board,"品 质",23,63,54,32,16,SILVER,true)
	text(board,"位 置",23,104,54,32,16,SILVER,true)
	search=LineEdit.new()
	search.name="AlbumSearch"
	search.placeholder_text="搜索球员姓名或源ID"
	search.clear_button_enabled=true
	search.add_theme_font_size_override("font_size",15)
	search.add_theme_color_override("font_placeholder_color",Color("b3b3b6"))
	for state in ["normal","focus"]:
		var style:=skin(Color("131315"),Color("77777a") if state=="normal" else GOLD,16)
		style.content_margin_left=40
		style.content_margin_right=10
		search.add_theme_stylebox_override(state,style)
	place(board,search,725,104,311,32)
	search.draw.connect(func():
		search.draw_arc(Vector2(19,14),5.5,0,TAU,24,SILVER,1.8,true)
		search.draw_line(Vector2(23,18),Vector2(29,24),SILVER,1.8,true))
	search.mouse_filter=Control.MOUSE_FILTER_STOP
	search.text_changed.connect(func(_value):show_page(0))
	book()
	results=Control.new()
	place(board,results,29,160,998,481)
	select_filters(0,"")
	ordinary=board.get_children().slice(start)

func read_catalog():
	held=R.collected_versions(app.team.players,app.team.cards)
	catalog=app.team.versions.duplicate()
	catalog.sort_custom(func(a,b):return R.QUALITY_ORDER.find(int(a.quality))<R.QUALITY_ORDER.find(int(b.quality)) if a.quality!=b.quality else a.id<b.id)
	var count:=owned_count(catalog)
	clear(summary)
	metric(summary,"当前收集  ","%d / %d"%[count,catalog.size()],Rect2(0,0,326,42),209,17)
	box(summary,69,15,130,12,Color("09090a"),EDGE,6)
	meter(summary,"AlbumProgress",Rect2(71,17,126,8),float(count)/maxi(1,catalog.size()))

func switch_tab(index:int,focus_version:=0):
	if collection and collection.busy:return
	app.player_hover.dismiss()
	for i in tabs.size():style_filter(tabs[i],i==index)
	for node in ordinary:node.visible=index==0
	if index==0:
		if collection:collection.hide()
		return
	if not collection:
		collection=Collection.new()
		place(board,collection,0,0,1056,652)
		collection.setup_album(self)
	collection.show()
	collection.open(index,focus_version)

func team_changed():
	changed=true
	read_catalog()
	show_page(current_page)
	app.sync_wallet_labels()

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
	gradient(parent,Rect2(174,12,356 if parent==board else 415,19),
		[Color("b3b3b300"),Color("b3b3b3df"),Color("ddddddda"),Color("89898cd5"),Color("89898c00")],[0.02,0.14,0.46,0.70,0.94],Vector2(1,0.025))
	var icon:TextureRect=image(parent,ICON,8,-7,56,56)
	icon.texture_filter=CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
	var caption:=text(parent,title,63,2,116,50,23,Color.WHITE,true)
	caption.add_theme_color_override("font_shadow_color",Color.BLACK)
	caption.add_theme_constant_override("shadow_offset_y",2)

func close_button():
	var close:=hit(Rect2(1031,-12,35,35),"关闭图鉴",func():
		if collection and collection.busy:return
		app.player_hover.dismiss()
		clear(app.layer)
		if changed and app.page.get_child_count()>0:
			if app.tab!=1:app.show_tab(app.tab,0,true)
			elif not app.tactics.dirty():app.refresh())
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

func metric(parent:Control,caption:String,value:String,rect:Rect2,offset:int,px:int):
	# 保留完整可读文本，数值段单独排版，给标题中间的进度条留空。
	var label:=text(parent,caption+value,rect.position.x,rect.position.y,rect.size.x,rect.size.y,15,SILVER)
	label.visible_characters=caption.length()
	text(label,value,offset,0,rect.size.x-offset,rect.size.y,px,CHAMPAGNE,true)

func meter(parent:Control,key:String,rect:Rect2,fraction:float):
	var bar:=ProgressBar.new()
	bar.name=key
	bar.show_percentage=false
	bar.max_value=1.0
	bar.step=0.0
	bar.value=fraction
	bar.add_theme_stylebox_override("background",skin(Color("09090a"),Color.TRANSPARENT,4))
	var fill:=skin(Color("dfa74f"),Color.TRANSPARENT,4)
	fill.border_width_top=2
	fill.border_color=Color("ffe6aa")
	bar.add_theme_stylebox_override("fill",fill)
	place(parent,bar,rect.position.x,rect.position.y,rect.size.x,rect.size.y)

func book():
	var cover:=box(board,16,148,1024,434,Color("101012"),EDGE,8)
	gradient(cover,Rect2(4,4,1016,426),[Color("1e1e20"),Color("151517"),Color("070709"),Color("151517"),Color("1e1e20")],
		[0,0.47,0.5,0.53,1],Vector2.RIGHT)
	var spine:=box(cover,507,5,10,424,Color("09090b"),Color("333335"),0)
	spine.name="AlbumSpine"
	for i in 6:
		var ring:=box(spine,-8,39+i*67,26,8,Color("09090a"),Color.BLACK,4)
		ring.name="AlbumRing%d"%i
		gradient(ring,Rect2(2,1,22,6),[Color("bfbfbf"),Color.WHITE,Color("8e8d89"),Color("4d4b49"),Color("999999")],[0,0.27,0.55,0.75,1])

func select_filters(q:int,pos:String):
	quality=q
	position_filter=pos
	clear(filters)
	var order:=[0]+R.QUALITY_ORDER
	for i in order.size():
		var key:int=order[i]
		var title:String="全部品质" if key==0 else R.QUALITY[key]
		var b:Button=app.dialog_button(filters,title,i*106,0,101,32,select_filters.bind(key,pos))
		b.add_theme_font_size_override("font_size",16)
		if key==q:style_filter(b,true)
	for i in POSITIONS.size():
		var key:String=POSITIONS[i]
		var b:Button=app.dialog_button(filters,R.POSITION.get(key,"全部位置"),i*107,41,100,32,select_filters.bind(q,key))
		b.add_theme_font_size_override("font_size",16)
		if key==pos:style_filter(b,true)
	show_page(0)

func owned_count(items:Array) -> int:
	var count:=0
	for v in items:
		if held.has(int(v.id)):count+=1
	return count

func show_page(index:int):
	app.player_hover.dismiss()
	clear(results)
	var query:=search.text.strip_edges()
	var matches:Array=[]
	for v in catalog:
		if quality!=0 and v.quality!=quality:continue
		if position_filter!="" and v.position!=position_filter:continue
		if query.is_empty() or v.name.findn(query)>=0 or v.get("source_id","").findn(query)>=0:matches.append(v)
	var pages:=maxi(1,ceili(float(matches.size())/PAGE_SIZE))
	index=clampi(index,0,pages-1)
	current_page=index
	var start:=index*PAGE_SIZE
	for i in mini(PAGE_SIZE,matches.size()-start):
		entry(matches[start+i],COLUMNS[i%4],i/4*140)
	if matches.is_empty():
		box(results,-8,-7,1014,424,DARK,Color.TRANSPARENT,5)
		center(results,"没有匹配的球员",0,150,998,45,22,SILVER)
		app.dialog_button(results,"清空筛选",424,211,150,38,func():
			search.text=""
			select_filters(0,""),true)
	metric(results,"筛选收集  ","%d / %d"%[owned_count(matches),matches.size()],Rect2(-5,435,270,36),72,17)
	center(results,"%d / %d"%[index+1,pages],449,435,100,36,18,Color.WHITE,true)
	for delta in [-1,1]:
		var b:Button=app.dialog_button(results,"上页" if delta<0 else "下页",448+delta*96,437,102,34,show_page.bind(index+delta))
		b.disabled=index+delta<0 or index+delta>=pages
		b.add_theme_font_size_override("font_size",16)
		center(b,"‹" if delta<0 else "›",42+delta*29,0,18,34,17,Color("858589") if b.disabled else Color.WHITE)
	text(results,"点击球员查看资料",760,435,242,36,15,SILVER,false,HORIZONTAL_ALIGNMENT_RIGHT)

func portrait(parent:Control,v:Dictionary,owned:bool,tint:Color):
	var shadow:=box(parent,12,20,75,67,Color.BLACK,Color.TRANSPARENT,6)
	shadow.get_theme_stylebox("panel").shadow_size=5
	var photo:=WebCard.new()
	place(parent,photo,12,17,75,67)
	photo.render(v,R.profile_for(app.team.get("version_profiles"),v.id),true)
	center(parent,"已持有" if owned else "未持有",12 if owned else 7,92,84,25,14,tint)
	if owned:text(parent,"✓",20,92,16,25,14,CHAMPAGNE)

func entry(v:Dictionary,x:int,y:int):
	var id:=int(v.id)
	var profile:=R.profile_for(app.team.get("version_profiles"),id)
	var owned:=held.has(id)
	var cell:=box(results,x,y,237,130,Color("282727") if owned else Color("222224"),Color("8c7752") if owned else Color("58585a"),7)
	var style:StyleBoxFlat=cell.get_theme_stylebox("panel")
	style.shadow_size=3
	style.shadow_offset=Vector2(0,2)
	style.shadow_color=Color("00000080")
	var colors:=[Color("443e31"),Color("302e2b"),Color("282727")] if owned else [Color("3a3a3d"),Color("29292b"),Color("222224")]
	var paper:=gradient(cell,Rect2(2,2,233,126),colors,[0,0.45,1],Vector2(0.83,0.45))
	paper.draw.connect(func():
		paper.draw_colored_polygon(PackedVector2Array([Vector2.ZERO,Vector2(59,0),Vector2(0,126)]),Color("ffffff08"))
		paper.draw_colored_polygon(PackedVector2Array([Vector2(10,126),Vector2(69,0),Vector2(90,0),Vector2(31,126)]),Color("ffffff05")))
	if owned:
		var corner:=Control.new()
		corner.name="AlbumCorner"
		place(cell,corner,223,4,10,10)
		corner.draw.connect(func():corner.draw_colored_polygon(PackedVector2Array([Vector2.ZERO,Vector2(10,0),Vector2(10,10)]),Color("e3ba71")))
	portrait(cell,v,owned,CHAMPAGNE if owned else Color("bbbbbb"))
	text(cell,v.name,102,10,129,29,14 if v.name.length()>=7 else 18,Color.WHITE,true)
	text(cell,R.title(v),102,39,127,23,15,Color(R.COLORS[int(v.quality)]))
	var score:="评分 %d"%profile.rating if profile.get("rating") is float or profile.get("rating") is int else ""
	text(cell,"%s    %s"%[R.POSITION.get(v.position,"未知"),score],102,61,127,22,14,Color("c0bfc1"))
	box(cell,102,89,123,1,Color("ffffff18"),Color.TRANSPARENT,0)
	center(cell,"◆",100,93,10,25,9,Color("cca45d"))
	text(cell,WebCard.known(profile,"skill") if profile.has("skill") else "资料缺失",114,93,116,25,15,Color("eed298"))
	# 书页格子变窄，原悬浮热区仍居中并保持尺寸。
	var b:=hit(Rect2(-4,1,245,128),"查看版本 #%d"%id,detail.bind(v),cell)
	b.name="AlbumCard%d"%id
	app.attach_player_hover(b,v)
	var hover:=skin(Color.TRANSPARENT,CHAMPAGNE,7)
	hover.expand_margin_left=-4
	hover.expand_margin_right=-4
	b.add_theme_stylebox_override("hover",hover)

func show_credits(panel:Control,key:String):
	var popup:=AcceptDialog.new()
	popup.title="照片署名"
	popup.exclusive=true
	panel.add_child(popup)
	var body:=TextEdit.new()
	body.editable=false
	body.wrap_mode=TextEdit.LINE_WRAPPING_BOUNDARY
	body.text="正在读取署名…"
	popup.add_child(body)
	popup.confirmed.connect(popup.queue_free)
	popup.canceled.connect(popup.queue_free)
	popup.popup_centered(Vector2i(540,240))
	var service:=get_tree().get_first_node_in_group(PortraitCatalog.GROUP)
	var info:Dictionary=await service.credits(key) if service else {}
	if not is_instance_valid(body):return
	if info.is_empty():
		body.text="暂时无法读取照片署名，请稍后重试。"
		return
	body.text="作者：%s\n许可：%s\n来源：%s\n头像由原图裁剪、缩放，沿用原图许可。"%[info.author,info.license,info.source]
	var parts:PackedStringArray=info.license.split(" ")
	if parts.size()==3 and parts[0]=="CC" and parts[1] in ["BY","BY-SA"] and parts[2].is_valid_float():
		body.text+="\nhttps://creativecommons.org/licenses/%s/%s/"%[parts[1].to_lower(),parts[2]]

func detail(v:Dictionary):
	app.player_hover.dismiss()
	board.hide()
	var id:=int(v.id)
	var data:=R.profile_for(app.team.get("version_profiles"),id)
	var p:=box(self,253,0,774,370,Color("202022"),Color("bcbcbf"),12)
	p.name="AlbumDetail"
	header(p,"球员资料",774)
	if PortraitCatalog.is_sync(data.get("portrait_file")):
		app.dialog_button(p,"照片署名",450,10,130,34,show_credits.bind(p,data.portrait_file)).name="PortraitCredits"
	var complete:=R.has_profile(data)
	if complete:
		p.size.y=676
		var skill:=skill_panel(p,id,data)
		full_info(p,skill.position.y+skill.size.y+10,v,data)
	p.position.y=floorf((720-p.size.y)/2)
	var back:Button=app.dialog_button(p,"返回图鉴",605,10,134,34,func():
		app.player_hover.dismiss()
		p.queue_free()
		board.show())
	back.add_theme_font_size_override("font_size",16)
	center(back,"‹",12,0,18,34,17)
	box(p,26,73,228,270,DARK,Color("79736a"),8)
	var glow:=gradient(p,Rect2(30,77,220,262),[Color("59534a"),DARK],[0,1])
	glow.texture.fill=GradientTexture2D.FILL_RADIAL
	glow.texture.fill_from=Vector2(0.5,0.35)
	glow.texture.fill_to=Vector2(1,0.35)
	var shadow:=box(p,48,99,185,224,Color.BLACK,Color.TRANSPARENT,6)
	shadow.get_theme_stylebox("panel").shadow_size=9
	var portrait_hover:=WebCard.new()
	place(p,portrait_hover,48,96,185,224)
	portrait_hover.render(v,data)
	portrait_hover.name="AlbumPortrait%d"%id
	portrait_hover.mouse_filter=Control.MOUSE_FILTER_PASS
	app.attach_player_hover(portrait_hover,v)
	var name_width:=minf(254,ceilf(bold_font.get_string_size(v.name,HORIZONTAL_ALIGNMENT_LEFT,-1,26).x)+3)
	text(p,v.name,277,90,name_width,44,26,Color.WHITE,true)
	var owned:=held.has(id)
	text(p,"已持有" if owned else "未持有",291+name_width,94,70,38,14,CHAMPAGNE if owned else SILVER)
	var edition:String=EDITIONS.get(v.code,R.title(v))
	text(p,"%s    %s  ·  版本 #%d"%[R.POSITION.get(v.position,"未知"),edition,id],277,135,473,26,16,SILVER)
	if not complete:
		text(p,"缺少版本资料，请更新服务端。",277,200,473,60,20,SILVER)
		return
	var rating:="%d"%data.rating
	var rating_width:=ceilf(bold_font.get_string_size(rating,HORIZONTAL_ALIGNMENT_LEFT,-1,28).x)+3
	metric(p,"评分 ",rating,Rect2(707-rating_width,90,43+rating_width,44),43,28)
	text(p,"%s    %s    %s"%[R.level_text(data),data.country,data.club],277,161,473,26,16,SILVER)
	box(p,277,201,473,1,Color("555557"),Color.TRANSPARENT,0)
	text(p,"基础属性",277,206,146,32,16,CHAMPAGNE,true)
	text(p,"不含装备与强化卡加成",480,206,270,32,14,SILVER,false,HORIZONTAL_ALIGNMENT_RIGHT)
	var attrs:=R.attributes(data.get("base_attributes"),data.base_stats)
	for i in STATS.size():
		var n:=int(data.base_stats[i])
		if not attrs.is_empty():
			var cell:=box(p,277+i*96,239,89,108,DARK,Color("565658"),5)
			gradient(cell,Rect2(2,2,85,104),[Color("343436"),DARK],[0,1])
			center(cell,STATS[i],3,2,35,28,14,SILVER)
			center(cell,str(n),37,2,50,28,17,Color.WHITE,true)
			meter(cell,"AlbumStat%d"%i,Rect2(9,31,71,4),clampf(n/200.0,0,1))
			for j in 3:
				var key:String=R.GROUPS[i][j]
				text(cell,R.ATTR_NAMES[key],6,38+j*22,41,22,13,SILVER)
				text(cell,str(attrs[key]),46,38+j*22,37,22,13,Color.WHITE,false,HORIZONTAL_ALIGNMENT_RIGHT)
			continue
		var col:=box(p,277+i*96,241,89,83,DARK,Color("565658"),5)
		gradient(col,Rect2(2,2,85,79),[Color("343436"),DARK],[0,1])
		center(col,STATS[i],0,5,89,24,15,SILVER)
		center(col,str(n),0,26,89,36,24,Color.WHITE,true)
		meter(col,"AlbumStat%d"%i,Rect2(11,68,67,5),clampf(n/200.0,0,1))

func full_info(parent:Panel,y:float,v:Dictionary,data:Dictionary):
	var scroll:=ScrollContainer.new()
	scroll.name="AlbumInfoScroll"
	place(parent,scroll,30,y,714,parent.size.y-y-16)
	scroll.mouse_filter=Control.MOUSE_FILTER_STOP
	scroll.horizontal_scroll_mode=ScrollContainer.SCROLL_MODE_DISABLED
	var body:=Label.new()
	body.size_flags_horizontal=Control.SIZE_EXPAND_FILL
	body.autowrap_mode=TextServer.AUTOWRAP_WORD_SMART
	body.add_theme_font_size_override("font_size",16)
	body.add_theme_color_override("font_color",SILVER)
	body.add_theme_constant_override("line_spacing",4)
	body.text="%s    源ID：%s\n国籍：%s    所属：%s\n生日：%s    %s\n简介：%s"%[v.name,data.get("source_id",""),data.country,data.club,WebCard.known(data,"birthday"),data.get("birthday_note",""),WebCard.known(data,"bio")]
	if data.skill_status!="none":body.text+="\n技能：%s\n图鉴原文：%s"%[data.skill,data.get("skill_description","")]
	scroll.add_child(body)

func skill_panel(p:Panel,id:int,data:Dictionary) -> Panel:
	var skill:=box(p,25,361,724,0,DARK,Color("59595a"),7)
	skill.name="WebSkillEffects"
	text(skill,WebCard.known(data,"skill"),20,10,366,34,19,CHAMPAGNE,true)
	if data.skill_status=="implemented" or data.has("live_description"):text(skill,"同版本 +%d 卡激活"%data.skill_level,390,10,314,34,14,SILVER,false,HORIZONTAL_ALIGNMENT_RIGHT)
	elif data.skill_status=="described":text(skill,"技能门槛 +%d"%data.skill_level,390,10,314,34,14,SILVER,false,HORIZONTAL_ALIGNMENT_RIGHT)
	var rule:=SkillFx.rule_for(data)
	var lines:=WebCard.effect_lines(data)
	var valid:=not rule.is_empty() and not lines.is_empty()
	if id==105:valid=valid and rule.get("id")==SkillFx.CROWN
	if id==301:valid=valid and rule.get("id")==SkillFx.RED_BLACK
	if data.has("live_description"):
		if id in [105,301] and valid:
			var training:=data.duplicate()
			training.erase("live_description")
			lines.append("\n固定教学："+"".join(WebCard.effect_lines(training)))
	elif data.skill_status=="none":lines=[]
	elif data.skill_status=="described":lines=["该技能暂未接入实战"]
	elif not valid:lines=["缺少技能规则，请更新服务端。"]
	# 专属规则合为连续段落，普通技能的判定与试用规则各占一行。
	if id in [105,301] and not lines.is_empty():lines=["".join(lines)]
	var bottom:=46
	for line in lines:
		var body:=text(skill,line,20,bottom,684,26,16,Color("e0ddda"))
		body.tooltip_text=""
		body.autowrap_mode=TextServer.AUTOWRAP_WORD_SMART
		body.add_theme_constant_override("line_spacing",4)
		body.size.y=body.get_line_count()*(body.get_line_height()+4)
		bottom+=int(body.size.y)
	bottom+=12
	if SkillPreview.supports(app.team,id):
		box(skill,20,bottom,684,1,Color("424244"),Color.TRANSPARENT,0)
		bottom+=13
		text(skill,"固定训练队演练，不消耗道具",20,bottom,420,36,15,SILVER)
		if id==105:
			app.dialog_button(skill,"蓝白加冕演练",552,bottom,152,36,app.start_card_preview.bind(105,self,"返回图鉴"),true).name="CrownDrillButton"
		else:app.dialog_button(skill,"红黑之魂演练",552,bottom,152,36,app.start_practice.bind(true,self),true)
		bottom+=36
	skill.size.y=bottom+16
	return skill
