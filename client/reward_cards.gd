extends "res://ui.gd"

const CELL=Vector2(119,162)
const STEP=134
const LEFT=165
const DIM=Color(0.46,0.46,0.46)
const FRAMES={
	1:preload("res://assets/friendly_pack-green.res"),
	7:preload("res://assets/friendly_pack-blue.res"),
	2:preload("res://assets/friendly_pack-purple.res"),
	3:preload("res://assets/friendly_pack-star.res"),
	4:preload("res://assets/friendly_pack-veteran.res")
}
const Rare=preload("res://friendly_rare.gd")

func draw_header(parent:Control,title:String,vouchers:int) -> Label:
	box(parent,5,5,976,50,Color("27292d"),Color("404248"),6)
	center(parent,title,250,5,486,50,23,LIGHT,true)
	return text(parent,"点券  %d"%vouchers,752,5,205,50,17,GOLD,true,HORIZONTAL_ALIGNMENT_RIGHT)

func draw_table(parent:Control,card_y:int):
	for i in 2:
		var table:=Polygon2D.new()
		parent.add_child(table)
		table.position.y=card_y-132
		table.color=Color("bfc5cc") if i==0 else Color("303536")
		table.polygon=PackedVector2Array([Vector2(60+i*2,225+i*3),Vector2(926-i*2,225+i*3),Vector2(980-i*4,392-i*3),Vector2(6+i*4,392-i*3)])

func make_card(parent:Control,x:=0,y:=0) -> Control:
	var card:=Control.new()
	place(parent,card,x,y,CELL.x,CELL.y)
	card.pivot_offset=CELL/2
	return card

func caption(card:Control,value:String,y:int,h:int,px:int):
	var label:Label=center(card,value,3,y,113,h,px,Color.WHITE,true)
	label.add_theme_constant_override("outline_size",4)
	label.add_theme_color_override("font_outline_color",Color.BLACK)

func draw_back(card:Control,action:Callable) -> Button:
	image(card,preload("res://assets/friendly_slate.res"),0,0,119,162)
	image(card,preload("res://assets/friendly_silhouette.res"),12,35,96,96)
	caption(card,"?",34,94,53)
	caption(card,"？ ？ ？",131,27,17)
	var hit:=Button.new()
	place(card,hit,0,0,CELL.x,CELL.y)
	hit.flat=true
	hit.focus_mode=FOCUS_NONE
	hit.mouse_filter=MOUSE_FILTER_STOP
	hit.mouse_default_cursor_shape=CURSOR_POINTING_HAND
	hit.pressed.connect(action)
	return hit

func draw_face(card:Control,c:Dictionary,frame_name:String):
	var quality:=int(c.quality)
	image(card,FRAMES[quality],0,0,119,162).name=frame_name
	var portrait:=face_texture(c)
	var photo:TextureRect
	if quality in [3,4] and portrait:
		var w:=portrait.get_height()*103.0/125
		if w<portrait.get_width():portrait=region_texture(portrait,Rect2((portrait.get_width()-w)/2,0,w,portrait.get_height()))
		photo=image(card,portrait,8,6,103,125)
	else:photo=image(card,portrait,12,35,96,96)
	if c.has("version_id"):photo.name="PlayerPortrait%d"%c.version_id
	caption(card,c.name,131,27,clampi(floori(98.0/maxi(1,c.name.length())),10,18))

func turn_cards(tween:Tween,items:Array,target:float):
	for i in items.size():
		if i>0:tween.parallel()
		tween.tween_property(items[i],"scale:x",target,0.3).from(1.0-target).set_trans(Tween.TRANS_SINE).set_ease(Tween.EASE_IN if target==0 else Tween.EASE_OUT)

func highlight(card:Control,quality:int,fresh:bool,marker:String,effect:String):
	var frame:=box(card,2,2,115,158,Color.TRANSPARENT,Color("fff0ac"),10)
	var style:StyleBoxFlat=frame.get_theme_stylebox("panel")
	style.draw_center=false
	style.set_border_width_all(2)
	style.shadow_size=12
	style.shadow_color=Color("ffcf6666")
	image(card,preload("res://assets/friendly_check.res"),24,166,71,58).name=marker
	if not fresh or quality not in [3,4]:return
	var silver:=quality==4
	style.border_color=Color.WHITE if silver else Color("fff6c2")
	style.shadow_color=Color("aad6ffbb") if silver else Color("ff9f23bb")
	if silver:box(card,-1,-1,121,164,Color.TRANSPARENT,Color("e5c477"),12)
	var rare:=Rare.new()
	rare.silver=silver
	rare.name=effect
	# 光晕在整排卡面下方，避免多张同时揭晓时遮住相邻头像。
	rare.z_index=-1
	place(card,rare,0,0,CELL.x,CELL.y)
	card.move_child(rare,0)
