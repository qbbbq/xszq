extends "res://ui.gd"

var app
var board: Control

# 素材和点击区都用原图坐标，只在画板上缩放一次。
func mount(host,w:int,h:int,backdrop:=Color.TRANSPARENT):
	app=host
	bold_font=app.bold_font
	place(app.page,self,0,0,1280,720)
	screen_layer(self,backdrop)
	board=Control.new()
	place(self,board,0,0,w,h)
	var viewport:=get_viewport()
	viewport.size_changed.connect(fit_board)
	tree_exiting.connect(func():viewport.size_changed.disconnect(fit_board),CONNECT_ONE_SHOT)
	fit_board()

func fit_board():
	var extent:=get_viewport_rect().size
	var ratio:=minf(extent.y/board.size.y,extent.x/board.size.x)
	board.position=(Vector2(1280,720)-board.size*ratio)/2
	board.scale=Vector2.ONE*ratio

func scenery(texture:Texture2D,tint:Color) -> TextureRect:
	var bg:TextureRect=image(self,texture,0,0,1280,720)
	bg.stretch_mode=TextureRect.STRETCH_KEEP_ASPECT_COVERED
	bg.modulate=tint
	cover_window(bg)
	move_child(bg,0)
	return bg

# 按钮保留可访问的文字；可见文字由素材或标签提供，不重复绘制。
func hit(rect:Rect2,title:String,action:Callable,parent:Control=null) -> Button:
	var b:=Button.new()
	b.begin_bulk_theme_override()
	b.tooltip_text=title
	b.clip_text=true
	b.focus_mode=Control.FOCUS_NONE
	b.add_theme_font_size_override("font_size",1)
	for state in ["normal","hover","pressed","hover_pressed","disabled","focus"]:
		var key:String="font_color" if state=="normal" else "font_"+state+"_color"
		b.add_theme_color_override(key,Color.TRANSPARENT)
		b.add_theme_stylebox_override(state,StyleBoxEmpty.new())
	b.end_bulk_theme_override()
	place(parent if parent else board,b,rect.position.x,rect.position.y,rect.size.x,rect.size.y)
	b.text=title
	b.mouse_filter=Control.MOUSE_FILTER_STOP
	b.mouse_default_cursor_shape=Control.CURSOR_POINTING_HAND
	bind_press(b,action)
	return b
