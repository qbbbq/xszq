extends "res://art_board.gd"

const CITY = preload("res://assets/login_wide.png")
const FRAME = preload("res://assets/bag_panel.png")
const LOGO = preload("res://assets/football_logo.png")
const CAPTIONS = {"Username":"账号", "Password":"密码", "Manager":"经理人昵称", "Club":"俱乐部名称"}

var fields:Dictionary={}
var message:Label
var picker:OptionButton
var registering:=false
var preview:=false

func render(host,register:bool,lineup_a:bool):
	mount(host,1150,910)
	registering=register
	var online:bool=not app.net.address.begins_with("http://127.0.0.1:")
	preview=register and lineup_a and not online
	scenery(CITY,Color("babdc7"))
	image(board,LOGO,344,24,102,102)
	var title:Label=center(board,"热血球球",445,22,244,106,56,Color("ffdf81"),true)
	var edition:Label=center(board,"怀旧版",689,48,108,80,30,Color("ffdf81"),true)
	for label in [title,edition]:
		label.add_theme_color_override("font_outline_color",Color("1a110b"))
		label.add_theme_constant_override("outline_size",10 if label==title else 6)
		label.add_theme_color_override("font_shadow_color",Color("a5430d"))
		label.add_theme_constant_override("shadow_offset_y",4)
		label.add_theme_constant_override("shadow_offset_x",0)
	var y:=306 if register else 444
	var h:=542 if register else 404
	box(board,262,y+7,626,h+3,Color("00000088"),Color.TRANSPARENT,14)
	var panel:=box(board,265,y,620,h,Color("292a2a"),Color("cccccc"),12)
	panel.get_theme_stylebox("panel").set_border_width_all(3)
	box(panel,3,3,614,49,Color("1b1b1b"),Color.TRANSPARENT,9)
	image(panel,region_texture(FRAME,Rect2(382,72,590,25)),279,13,268,25)
	var heading:="注册 A 版体验账号" if preview else ("创建你的俱乐部" if register else "经理登录")
	text(panel,heading,26,4,246,47,23,Color.WHITE,true)
	box(panel,16,65,588,h-81,Color("303131"),Color("606060"),8)
	var servers:Dictionary=app.net.server_list()
	picker=OptionButton.new()
	picker.name="ServerPicker"
	picker.add_theme_font_size_override("font_size",20)
	for label in servers:
		picker.add_item(label)
		if servers[label]==app.net.address:picker.select(picker.item_count-1)
	place(panel,picker,279,5,268,42)
	app.music.anchor_login(panel)
	picker.mouse_filter=Control.MOUSE_FILTER_STOP
	picker.item_selected.connect(func(index:int):
		if app.busy:return
		app.net.address=servers.values()[index]
		fields.Password.clear()
		switch_form.call_deferred(register,false))
	var row:=91
	if register:
		center(panel,"初始阵容：7 名首发，4 名替补" if preview else "初始阵容：7 名首发",24,73,572,37,20,Color("ffe369"))
		row=119
	for key in CAPTIONS:
		if not register and key in ["Manager","Club"]:continue
		add_field(panel,key,row)
		row+=67
	fields.Username.text=app.login_name
	message=center(panel,"",23,row-8,574,42,18,Color("ffb9a4"))
	if register:
		secondary(panel,"返回登录",73,432,215,switch_form.bind(false,false))
		primary(panel,"创建并进入",313,430,235)
	else:
		primary(panel,"进入俱乐部",179,261,262)
		secondary(panel,"注册俱乐部",200 if online else 73,327,220,switch_form.bind(true,false))
		if not online:secondary(panel,"体验 A 版阵容",326,327,221,switch_form.bind(true,true))
	if register and not online:center(panel,"本机体验请使用测试密码",25,488,570,32,17,Color("bebebe"))
	set_busy(app.busy)

func set_busy(value:bool):
	if picker:picker.disabled=value
	for edit in fields.values():edit.editable=not value

func add_field(panel:Control,key:String,y:int):
	text(panel,CAPTIONS[key],33,y,136,50,21,Color("f0f0f0"),false,HORIZONTAL_ALIGNMENT_RIGHT)
	var edit:=LineEdit.new()
	edit.name=key
	edit.secret=key=="Password"
	if edit.secret:edit.virtual_keyboard_type=LineEdit.KEYBOARD_TYPE_PASSWORD
	edit.placeholder_text="请输入"+CAPTIONS[key]
	edit.caret_blink=true
	edit.add_theme_font_size_override("font_size",21)
	for state in ["normal","focus"]:
		var style:=skin(Color("141414"),Color("ffdc79") if state=="focus" else Color("797979"),7)
		style.content_margin_left=13
		style.content_margin_right=13
		edit.add_theme_stylebox_override(state,style)
	place(panel,edit,190,y,360,50)
	edit.mouse_filter=Control.MOUSE_FILTER_STOP
	edit.text_submitted.connect(advance.bind(key))
	edit.text_changed.connect(func(_value):message.text="")
	fields[key]=edit

func primary(panel:Control,caption:String,x:int,y:int,w:int):
	framed_button(panel,caption,Rect2(x,y,w,52),submit_form,true,true,23,ButtonShape.PILL)

func secondary(panel:Control,caption:String,x:int,y:int,w:int,callback:Callable):
	# Switch only after the browser has finished dispatching touch release.
	framed_button(panel,caption,Rect2(x,y,w,45),callback,false,true,18,ButtonShape.DIALOG,Vector2.ZERO,true)

func switch_form(register:bool,lineup_a:bool):
	if app.busy:return
	app.login_name=fields.Username.text.strip_edges()
	app.login_screen(register,lineup_a)

func advance(_value:String,key:String):
	if app.busy:return
	var keys:=fields.keys()
	var next:=keys.find(key)+1
	if next<keys.size():fields[keys[next]].grab_focus()
	else:submit_form()

func show_error(value:String):
	message.text=value

func submit_form():
	if app.busy:return
	for key in fields:
		if fields[key].text.strip_edges().is_empty():
			show_error("请输入"+CAPTIONS[key])
			fields[key].grab_focus()
			return
	# 与注册接口一致：名称按字符计，密码按 UTF-8 字节计，不截断密码。
	if registering:
		for key in ["Username","Manager","Club"]:
			if fields[key].text.strip_edges().length()>64:
				show_error(CAPTIONS[key]+"不能超过 64 个字符")
				fields[key].grab_focus()
				return
		if fields.Password.text.to_utf8_buffer().size()>72:
			show_error("密码不能超过 72 字节，请缩短后重试")
			fields.Password.grab_focus()
			return
	message.text=""
	app.login_name=fields.Username.text.strip_edges()
	var data:={"username":app.login_name,"password":fields.Password.text}
	if registering:
		data.manager=fields.Manager.text.strip_edges()
		data.club=fields.Club.text.strip_edges()
		if preview:data.lineup_a=true
	app.sign_in(data)