extends Control

const R = preload("res://roster.gd")
const PortraitCatalog = preload("res://portrait_catalog.gd")
const LINEUP_ART = preload("res://assets/lineup_parts.png")
const BUTTON_ART = preload("res://assets/button_styles.png")
enum ButtonShape { STANDARD, DIALOG, PILL, RECOMMEND, SWAP }
const GOLD = Color("ffd071")
const LIGHT = Color("f4f7fc")
const MUTED = Color("a5bbd3")
const INK = Color("091729")
const LINE = Color("36506c")
var page: Control
var bold_font: Font
const WEB_FONT_PATH:="res://assets/club_font/club_sc.ttf"

func setup():
	theme=Theme.new()
	if OS.has_feature("web"):
		# Browsers cannot expose the device's installed Chinese system fonts to Godot.
		var regular:Font=load(WEB_FONT_PATH)
		var strong:=FontVariation.new()
		strong.base_font=regular
		strong.variation_embolden=0.5
		bold_font=strong
		theme.default_font=regular
	else:
		var base := SystemFont.new()
		base.font_names = PackedStringArray(["Microsoft YaHei UI", "Microsoft YaHei", "Noto Sans CJK SC", "Droid Sans Fallback", "Arial"])
		var strong:=base.duplicate() as SystemFont
		strong.font_weight=700
		bold_font=strong
		theme.default_font=base
	theme.default_font_size = 20
	page = Control.new()
	place(self,page,0,0,1280,720)

func place(parent: Node,n: Control,x,y,w,h):
	parent.add_child(n)
	n.position = Vector2(x,y)
	n.size = Vector2(w,h)
	n.mouse_filter = Control.MOUSE_FILTER_IGNORE

func clear(parent: Node):
	for node in parent.get_children():
		parent.remove_child(node)
		node.queue_free()

func skin(bg: Color,edge:=Color.TRANSPARENT,radius:=10) -> StyleBoxFlat:
	var s := StyleBoxFlat.new()
	s.bg_color = bg
	s.border_color = edge
	s.set_border_width_all(1 if edge.a > 0 else 0)
	s.set_corner_radius_all(radius)
	return s

func box(parent,x,y,w,h,bg:Color,edge:=Color.TRANSPARENT,radius:=10) -> Panel:
	var panel := Panel.new()
	panel.add_theme_stylebox_override("panel",skin(bg,edge,radius))
	place(parent,panel,x,y,w,h)
	return panel

# 只扩展背景和输入遮罩，内部按钮与对话框仍按居中的设计坐标布局。
func screen_layer(parent:Control,tint:Color,block:=true) -> Control:
	var layer_root:=Control.new()
	place(parent,layer_root,0,0,1280,720)
	var surface:=box(layer_root,0,0,1280,720,tint,Color.TRANSPARENT,0)
	if block:surface.mouse_filter=Control.MOUSE_FILTER_STOP
	cover_window(surface)
	return layer_root

func cover_window(node:Control):
	var fit:=func():
		var extent:=node.get_viewport_rect().size
		node.size=extent
		node.position=(Vector2(1280,720)-extent)/2
	var viewport:=node.get_viewport()
	viewport.size_changed.connect(fit)
	node.tree_exiting.connect(func():viewport.size_changed.disconnect(fit),CONNECT_ONE_SHOT)
	fit.call()

func image(parent,tex,x,y,w,h):
	var pic := TextureRect.new()
	pic.texture = tex
	pic.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	place(parent,pic,x,y,w,h)
	return pic

func text(parent,value:String,x,y,w,h,px:=20,color:=LIGHT,bold:=false,align:=HORIZONTAL_ALIGNMENT_LEFT) -> Label:
	var label := Label.new()
	label.begin_bulk_theme_override()
	label.clip_text = true
	label.text_overrun_behavior = TextServer.OVERRUN_TRIM_ELLIPSIS
	label.horizontal_alignment = align
	label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	label.add_theme_font_size_override("font_size",px)
	label.add_theme_color_override("font_color",color)
	if bold: label.add_theme_font_override("font",bold_font)
	label.end_bulk_theme_override()
	place(parent,label,x,y,w,h)
	label.text=value
	if value.length()>12: label.tooltip_text=value
	return label

func center(parent,value,x,y,w,h,px:=20,color:=LIGHT,bold:=false):
	return text(parent,value,x,y,w,h,px,color,bold,HORIZONTAL_ALIGNMENT_CENTER)

func attribute_grid(parent:Control,rect:Rect2,stats:Array,values:Dictionary,base:Dictionary={}):
	var w:=floorf(rect.size.x/5)
	var h:=rect.size.y/4
	for i in 5:
		var col:=box(parent,rect.position.x+i*w,rect.position.y,w-4,rect.size.y,Color("19191b"),Color("565658"),5)
		var title:String=R.STAT_NAMES[i]
		if stats.size()==5:title+="  %d"%stats[i]
		center(col,title,0,0,w-4,h,16,GOLD,true)
		if values.is_empty():continue
		for j in 3:
			var key:String=R.GROUPS[i][j]
			var n:=str(values[key])
			if not base.is_empty():n="%d → %s"%[base[key],n]
			center(col,"%s %s"%[R.ATTR_NAMES[key],n],1,(j+1)*h,w-6,h,14 if n.length()<7 else 12)

func button(parent,title,x,y,w,h,callback:Callable,primary:=false,enabled:=true,px:=20) -> Button:
	return framed_button(parent,title,Rect2(x,y,w,h),callback,primary,enabled,px,ButtonShape.STANDARD)

# Button callbacks which rebuild a window must not detach the target while Godot
# is still routing a touch release. Drop stale taps if another tap closed it.
var defer_window_actions:=false

func bind_press(button_node:Button,action:Callable,defer_action:=false):
	if not action.is_valid():return
	if defer_window_actions or defer_action:
		button_node.pressed.connect(dispatch_press.bind(button_node,action),CONNECT_DEFERRED)
	else:button_node.pressed.connect(action)

func dispatch_press(button_node:Button,action:Callable):
	if is_instance_valid(button_node) and button_node.is_visible_in_tree() and not button_node.disabled and action.is_valid():
		action.call()

func framed_button(parent,title,rect:Rect2,callback:Callable,primary:bool,enabled:bool,px:int,shape:ButtonShape,inset:=Vector2.ZERO,defer_action:=false) -> Button:
	var b:=Button.new()
	b.begin_bulk_theme_override()
	b.clip_text=true
	b.disabled=not enabled
	b.focus_mode=Control.FOCUS_NONE
	b.mouse_default_cursor_shape=Control.CURSOR_POINTING_HAND if enabled else Control.CURSOR_ARROW
	b.add_theme_font_override("font",bold_font)
	b.add_theme_font_size_override("font_size",px)
	_style_button(b,primary,shape,inset)
	b.end_bulk_theme_override()
	place(parent,b,rect.position.x,rect.position.y,rect.size.x,rect.size.y)
	b.text=title
	b.mouse_filter=Control.MOUSE_FILTER_STOP
	bind_press(b,callback,defer_action)
	return b

func style_filter(b:Button,selected:bool):
	_style_button(b,false,ButtonShape.DIALOG,Vector2.ZERO,selected)

func _style_button(b:Button,primary:bool,shape:ButtonShape,inset:Vector2,selected:=false):
	var ink:=Color("ffe3a1") if selected else (Color("352109") if primary else Color.WHITE)
	for state in ["normal","hover","pressed","disabled"]:
		var down:bool=state=="pressed"
		var disabled:bool=state=="disabled"
		var key:String="font_color" if state=="normal" else "font_"+state+"_color"
		b.add_theme_color_override(key,Color("909090") if disabled else ink)
		if selected and not disabled:
			var fill:=Color("080808") if down else (Color("303030") if state=="hover" else Color("181818"))
			var filter_style:=skin(fill,Color("eac17a"),16)
			filter_style.set_content_margin_all(0)
			filter_style.content_margin_top=2
			b.add_theme_stylebox_override(state,filter_style)
			continue
		# Slice margins protect the caps, not the text. Each button owns its margins (e.g. match speed).
		var style:=StyleBoxTexture.new()
		var row:=2 if disabled else (0 if primary else 1)
		style.texture=BUTTON_ART
		style.region_rect=Rect2(shape*48,row*40,48,[40,40,34,24,31][shape])
		style.texture_margin_left=20
		style.texture_margin_right=20
		style.set_content_margin_all(0)
		if shape==ButtonShape.STANDARD:style.content_margin_bottom=2
		if shape==ButtonShape.DIALOG:style.content_margin_top=2
		style.expand_margin_left=-inset.x
		style.expand_margin_right=-inset.x
		style.expand_margin_top=-inset.y
		style.expand_margin_bottom=-inset.y
		# The original caption and capsule sit two pixels below their hit rectangle.
		if shape==ButtonShape.RECOMMEND:
			style.expand_margin_top=-2
			style.expand_margin_bottom=2
			style.content_margin_top=4
		if down:style.modulate_color=Color("cdcdcd")
		elif state=="hover":style.modulate_color=Color(1.14,1.14,1.14)
		b.add_theme_stylebox_override(state,style)
	b.add_theme_stylebox_override("hover_pressed",b.get_theme_stylebox("pressed"))
	b.add_theme_color_override("font_hover_pressed_color",ink)

func region_texture(source:Texture2D,region:Rect2) -> AtlasTexture:
	var atlas:=AtlasTexture.new()
	atlas.atlas=source
	atlas.region=region
	atlas.filter_clip=true
	return atlas

func face_texture(profile:Dictionary) -> Texture2D:
	return PortraitCatalog.texture_for(profile)
