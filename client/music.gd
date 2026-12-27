extends Control

# 独立于页面和弹窗，切换账号也不重新加载当前曲目。
var tracks:=[
	"res://assets/music/01.mp3", "res://assets/music/02.mp3",
	"res://assets/music/03.mp3", "res://assets/music/04.mp3",
	"res://assets/music/05.mp3"
]
var player:=AudioStreamPlayer.new()
var toggle:=Button.new()
var enabled:=true
var settings_path:String
var current:=0
var login_panel:Control
var awaiting_gesture:=OS.has_feature("web")

func _ready():
	mouse_filter=Control.MOUSE_FILTER_IGNORE
	var config:=ConfigFile.new()
	if not settings_path.is_empty() and config.load(settings_path)==OK:
		enabled=config.get_value("music","enabled",true)!=false
	if OS.has_feature("web") or OS.has_feature("android"):
		tracks=["res://assets/stadium/overture.ogg"]
	player.volume_db=-12.0
	add_child(player)
	player.finished.connect(_advance)
	_create_button()
	if enabled:play_from(0)
	else:_refresh()
	if OS.has_feature("web"):
		var context=JavaScriptBridge.get_interface("clubAudio")
		if context!=null and context.state=="running":
			awaiting_gesture=false
			_refresh()

func _advance():
	# 恰好在曲尾关闭时，保留下一个起点而不是重新开始上一首。
	current+=1
	if enabled:play_from(current)
	else:player.stream=null

func _exit_tree():
	player.stop()
	player.stream=null

func play_from(index:int):
	player.stop()
	player.stream=null
	for offset in tracks.size():
		current=posmod(index+offset,tracks.size())
		var path:String=tracks[current]
		if not ResourceLoader.exists(path):continue
		var stream:=load(path) as AudioStream
		if stream==null or stream.get_length()<=0:continue
		if stream is AudioStreamMP3 or stream is AudioStreamOggVorbis:stream.loop=false
		player.stream=stream
		if enabled:player.play()
		break
	_refresh()

func _switch():
	enabled=not enabled
	if enabled and not player.has_stream_playback():
		play_from(current)
	else:
		player.stream_paused=not enabled
		_refresh()
	if not settings_path.is_empty():
		var config:=ConfigFile.new()
		config.set_value("music","enabled",enabled)
		if config.save(settings_path)!=OK:toggle.tooltip_text+="（设置仅本次生效）"

func _create_button():
	toggle.name="MusicToggle"
	toggle.size=Vector2(50,44)
	toggle.focus_mode=Control.FOCUS_NONE
	toggle.mouse_default_cursor_shape=Control.CURSOR_POINTING_HAND
	toggle.clip_text=true
	toggle.add_theme_font_size_override("font_size",1)
	for state in ["normal","hover","pressed","disabled"]:
		var skin:=StyleBoxFlat.new()
		skin.bg_color=Color("3f4042") if state=="hover" else Color("191a1cef")
		skin.border_color=Color("b4b4b4")
		skin.set_border_width_all(1)
		skin.border_width_top=2
		skin.set_corner_radius_all(9)
		toggle.add_theme_stylebox_override(state,skin)
		var key:String="font_color" if state=="normal" else "font_"+state+"_color"
		toggle.add_theme_color_override(key,Color.TRANSPARENT)
	add_child(toggle)
	toggle.draw.connect(_draw_speaker)
	toggle.pressed.connect(_switch)
	get_viewport().size_changed.connect(_fit)
	_fit()

func anchor_login(panel:Control):
	login_panel=panel
	panel.tree_exiting.connect(func():
		if login_panel==panel:
			login_panel=null
			_fit(),CONNECT_ONE_SHOT)
	_fit()

func _input(event:InputEvent):
	if not awaiting_gesture:return
	if event is InputEventMouseButton or event is InputEventScreenTouch or event is InputEventKey:
		if not event.is_pressed():return
		awaiting_gesture=false
		# 首次点击喇叭时先解锁 Web Audio，不要同时又把它关掉。
		if enabled and not event is InputEventKey and toggle.get_global_rect().has_point(event.position):
			get_viewport().set_input_as_handled()
		if enabled and not player.has_stream_playback():play_from(current)
		_refresh()

func _fit():
	if not is_inside_tree():return
	var extent:=get_viewport_rect().size
	var x:=640+extent.x/2-toggle.size.x-12
	var y:=360-extent.y/2+9
	# 窄窗口两侧没有留白，把按钮移至信封右侧。
	var scale_factor:=minf(extent.x/1150,extent.y/910)
	if is_instance_valid(login_panel):
		toggle.scale=Vector2.ONE*scale_factor
		toggle.position=Vector2(640,360)+(login_panel.position+Vector2(558,4)-Vector2(575,455))*scale_factor
		return
	toggle.scale=Vector2.ONE
	if x<640+570*scale_factor:
		# 卡片窗口关闭热区从画板 y=42 开始，按钮限定在顶端 40 单位。
		toggle.scale=Vector2.ONE*scale_factor*0.84
		x=640+530*scale_factor-toggle.size.x*toggle.scale.x/2
		y=360-452*scale_factor
	toggle.position=Vector2(x,y)

func _refresh():
	toggle.disabled=enabled and player.stream==null
	toggle.text="关闭音乐" if enabled else "开启音乐"
	if awaiting_gesture and enabled:toggle.text="点击播放音乐"
	if toggle.disabled:toggle.text="没有可播放的音乐"
	toggle.tooltip_text=toggle.text
	toggle.queue_redraw()

func _draw_speaker():
	var on:=enabled and not toggle.disabled
	if on and awaiting_gesture:
		toggle.draw_colored_polygon(PackedVector2Array([Vector2(18,10),Vector2(37,22),Vector2(18,34)]),Color("ffda7b"))
		return
	var tint:=Color("ffda7b") if on else Color("c5c5c5")
	toggle.draw_colored_polygon(PackedVector2Array([
		Vector2(10,17),Vector2(16,17),Vector2(24,10),Vector2(24,34),Vector2(16,27),Vector2(10,27)]),tint)
	if on:
		for r in [9,15]:toggle.draw_arc(Vector2(24,22),r,-0.78,0.78,20,tint,2.5,true)
	else:
		for sign_y in [-1,1]:toggle.draw_line(Vector2(30,22-5*sign_y),Vector2(40,22+5*sign_y),Color("ff7066"),3,true)
