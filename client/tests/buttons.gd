extends SceneTree

# Exercise the real controls without starting music, loading preferences or signing in.
class Offline extends "res://main.gd":
	var destinations:=[]

	func show_tab(index:int,_lab_card_id:=0,_fresh_team:=false):
		destinations.append(index)

	func _ready():
		setup()
		add_child(net)
		player_hover=PlayerHover.new()
		player_hover.app=self
		add_child(player_hover)
		layer=Control.new()
		notice=Control.new()
		add_child(layer)
		add_child(notice)

var app:=Offline.new()
var failures:=0

func _initialize():
	run.call_deferred()

func check(ok:bool,message:String):
	if not ok:
		failures+=1
		printerr("FAIL: ",message)

func find_button(parent:Node,title:String) -> Button:
	for b in parent.find_children("*","Button",true,false):
		if b.text==title:return b
	return null

func control(parent:Node,title:String,rect:Rect2,primary:bool,enabled:=true,inset:=Vector2.ZERO):
	var b:=find_button(parent,title)
	check(b!=null,title+" missing")
	if not b:return
	check(b.get_rect()==rect,title+" bounds: "+str(b.get_rect()))
	check(b.get_combined_minimum_size().x<=rect.size.x and b.get_combined_minimum_size().y<=rect.size.y,title+" default minimum size")
	check(b.disabled!=enabled,title+" enabled")
	check(not enabled or not b.pressed.get_connections().is_empty(),title+" callback")
	var ink:=b.get_theme_color("font_color")
	check(ink.a==1 and (ink.get_luminance()<0.15 and ink.r>ink.b if primary else ink.get_luminance()>0.9),title+" ink")
	var fills:=[]
	for state in ["normal","hover","pressed","disabled"]:
		var style:=b.get_theme_stylebox(state) as StyleBoxTexture
		check(style!=null,title+" gradient: "+state)
		if not style:return
		var offset:=Vector2(0,2) if title=="推荐阵容" else Vector2.ZERO
		check(Vector2(style.expand_margin_left,style.expand_margin_top)==-inset-offset and Vector2(style.expand_margin_right,style.expand_margin_bottom)==-inset+offset,title+" painted bounds")
		var image:=style.texture.get_image()
		var r:=style.region_rect
		var top:=image.get_pixelv(Vector2i(r.position+r.size*Vector2(0.5,0.2)))*style.modulate_color
		var bottom:=image.get_pixelv(Vector2i(r.position+r.size*Vector2(0.5,0.8)))*style.modulate_color
		check(top!=bottom and top not in fills,title+" distinct gradient: "+state)
		fills.append(top)
		if state=="normal":
			check(top.r>0.9 and top.g>0.8 and bottom.g>bottom.b if primary else top.get_luminance()<0.5 and absf(top.r-top.b)<0.06,title+" palette")
	check(b.get_theme_color("font_disabled_color")!=ink,title+" disabled ink")

func common():
	var p:=app.page
	app.button(p,"确认",1,2,72,28,noop,true,false,16)
	control(p,"确认",Rect2(1,2,72,28),true,false)
	var practice:=app.Practice.new()
	practice.app=app
	practice.bold_font=app.bold_font
	practice.controls=Control.new()
	practice.add_child(practice.controls)
	p.add_child(practice)
	practice.set_process(false)
	practice.refresh_buttons()
	control(p,"跳过",Rect2(977,662,115,44),true)
	var rate:=find_button(p,"倍速")
	check(rate.alignment==HORIZONTAL_ALIGNMENT_LEFT and rate.get_theme_stylebox("normal").content_margin_left==20,"speed margin")
	var b:=find_button(p,"暂停")
	control(p,"暂停",Rect2(698,662,110,44),false)
	check(b.get_theme_stylebox("normal").content_margin_left!=20,"shared speed margin")
	check(rate.get_theme_stylebox("hover_pressed").content_margin_left==20,"held speed margin")
	check(app.has_method("style_filter"),"missing style_filter")
	if app.has_method("style_filter"):
		app.call("style_filter",b,true)
		var ink:=b.get_theme_color("font_color")
		check(ink.r>ink.b and ink.g>0.75,"selected filter ink")
		var edge:=b.get_theme_stylebox("normal") as StyleBoxFlat
		check(edge!=null and edge.border_width_left==1 and edge.border_color.r>edge.border_color.b and edge.bg_color.get_luminance()<0.2,"selected filter rim")
		var text_offset:=edge.get_offset()
		app.call("style_filter",b,false)
		check(b.get_theme_stylebox("normal").get_offset()==text_offset,"filter text shifted")
		control(p,"暂停",Rect2(698,662,110,44),false)
	app.login_screen()
	control(p,"进入俱乐部",Rect2(179,261,262,52),true)
	control(p,"注册俱乐部",Rect2(73,327,220,45),false)
	find_button(p,"注册俱乐部").pressed.emit()
	await process_frame
	control(p,"创建并进入",Rect2(313,430,235,52),true)

func noop():pass

func windows():
	app.clear(app.page)
	var bag:=app.Bag.new()
	bag.render(app)
	control(bag,"球队阵容",Rect2(650,118,103,38),false,true,Vector2(0,3))
	control(bag,"使用球员卡",Rect2(660,213,160,46),true,true,Vector2(3,4))
	control(bag,"佩戴强化卡",Rect2(834,213,160,46),true,false,Vector2(3,4))
	check(not find_button(bag,"分解") and not find_button(bag,"批量分解"),"背包不再提供分解")
	control(bag,"前往强化",Rect2(660,282,160,46),false,true,Vector2(3,4))
	app.clear(app.page)
	var lab:=app.Lab.new()
	lab.render(app)
	var titles:=lab.find_children("*","Button",true,false).map(func(b):return b.text)
	check(not titles.has("金卡熔炼") and not titles.has("一键合成/分解"),"obsolete lab actions")
	check(not titles.has("装备升级") and not titles.has("装备洗练"),"obsolete equipment tabs")
	for title in ["球员强化","球员合成","球员分解"]:
		var tab:=find_button(lab,title)
		check(tab!=null and not tab.disabled,title)
	control(lab,"卡片背包",Rect2(871,120,125,34),false)
	control(lab,"开始强化",Rect2(740,351,176,46),true,true,Vector2(5,4))
	lab.set_mode(true)
	control(lab,"开始强化",Rect2(740,351,176,46),true,false,Vector2(5,4))
	for frame in [bag.FRAME,lab.FRAME]:
		var img:Image=frame.get_image()
		var close:=img.get_pixel(1018,68)
		check(close.a==1 and close.s<0.05,"silver close")
		check(img.get_pixel(711,134)==img.get_pixel(1000,134) and img.get_pixel(962,134)==img.get_pixel(1000,134),"obsolete artwork")

func click_board(board:Control,point:Vector2,expected:Button,destinations:Array):
	app.destinations.clear()
	var motion:=InputEventMouseMotion.new()
	motion.position=board.get_global_transform_with_canvas()*point
	root.push_input(motion,true)
	check(root.gui_get_hovered_control()==expected,"hit %s at %s"%[expected.text,point])
	for down in [true,false]:
		var event:=InputEventMouseButton.new()
		event.position=motion.position
		event.button_index=MOUSE_BUTTON_LEFT
		event.pressed=down
		root.push_input(event,true)
	check(app.destinations==destinations,"navigation at %s: %s"%[point,app.destinations])

func lineup():
	app.clear(app.page)
	var view:=app.Lineup.new()
	view.render(app)
	await process_frame
	control(view,"推荐阵容",Rect2(441,365,90,23),true)
	check(find_button(view,"推荐阵容").get_theme_stylebox("normal").get_margin(SIDE_TOP)==4,"recommendation text center")
	check(view.FIELD.get_image().get_pixel(904,754).r<0.6,"red recommendation baked into field")
	check(find_button(view,"返回").get_theme_stylebox("normal") is StyleBoxEmpty,"return hotspot")
	click_board(view.board,Vector2(480,392),find_button(view,"球员强化"),[3])
	click_board(view.board,Vector2(519,392),find_button(view,"卡片背包"),[2])
	click_board(view.board,Vector2(79,537),find_button(view,"扩充位置"),[])
	app.clear(app.page)
	app.player_id=2
	view=app.Lineup.new()
	view.render(app)
	await process_frame
	control(view,"选择换下的首发",Rect2(410,363,121,31),true)
	var swap:=find_button(view,"选择换下的首发")
	for disabled in [false,true]:
		swap.disabled=disabled
		for point in [Vector2(480,392),Vector2(519,392)]:
			click_board(view.board,point,swap,[])
			check((find_button(app.layer,"确认换人")!=null)==not disabled,"swap at %s disabled=%s"%[point,disabled])
			app.clear(app.layer)
		click_board(view.board,Vector2(481.5,408.5),find_button(view,"球员强化"),[3])
		click_board(view.board,Vector2(523,408.5),find_button(view,"卡片背包"),[2])
	view.popup("详情",300)
	control(app.layer,"关闭",Rect2(490,9,80,37),false)

func run():
	app.music_settings_path=""
	root.add_child(app)
	await common()
	var card:={"id":1,"version_id":201,"level":1,"locked":false,"player_id":null}
	var material:=card.duplicate()
	material.id=2
	app.team={"cards":[card,material],"players":[],"equipment":[],"dismantle_per_level":100,
		"versions":[{"id":201,"name":"测试","position":"FW","code":"test","quality":1}],
		"wallet":{"films":0},"enhancement_chances":[10000]}
	windows()
	app.team.version_profiles={"201":{"level":null,"country":"英国","club":"测试队","rating":88,"base_stats":[1,2,3,4,5],"skill_status":"none","skill":"","skill_level":null}}
	for id in [1,2]:
		app.team.players.append({"id":id,"version_id":201,"starter":id==1,"level":1,"country":"","club":"",
			"stats":[1,2,3,4,5],"base_stats":[1,2,3,4,5],"skill":"","skill_active":true})
	await lineup()
	app.queue_free()
	await process_frame
	if failures==0:print("PASS: buttons")
	quit(1 if failures else 0)
