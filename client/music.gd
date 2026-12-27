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
var active_matches:={}

func resume_web_audio():
	if not enabled or not OS.has_feature("web"):return
	var context=JavaScriptBridge.get_interface("clubAudio")
	if context!=null:
		if context.state!="running":context.resume()
		else:awaiting_gesture=false

func on_login():
	resume_web_audio()
	_sync_playback()

func match_active(owner_id:int,active:bool):
	if active:active_matches[owner_id]=true
	elif not active_matches.erase(owner_id):return
	_sync_playback()

func _sync_playback():
	if not enabled or not active_matches.is_empty():
		player.stream_paused=true
		return
	player.stream_paused=false
	if player.has_stream_playback() or fetching:return
	if player.stream!=null:player.play()
	else:play_from(current)
var login_panel:Control
var awaiting_gesture:=OS.has_feature("web")

func _ready():
	mouse_filter=Control.MOUSE_FILTER_IGNORE
	var config:=ConfigFile.new()
	if not settings_path.is_empty() and config.load(settings_path)==OK:
		enabled=config.get_value("music","enabled",true)!=false
	online_songs=OS.has_feature("web") or OS.has_feature("android")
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

const SONG_HASHES=["6cda2d14e9107f11cac3af310289af97bf6b7b57173f6c0ffab3fbd0bff9815d","6e6e0e3c136106154fc4ed78c2a14185ddf5a61cd370633f8fa847a3a8c34459","c52f80a9cfaf414c92e2e0d2a2c75cd7c543f565568bacc0ecda71c61b55e6ed","f0df84f3923f4b8e5f81a1aee43d96a60ee2be1968d1d8a73c74146c060607a1","b50c8335ad262509c1e20023f1e9b02470a97364548b1fd5dc5ff9907ae8c5c5"]
var fetching:=false
var online_songs:=false
var failed_song:=false

func play_song(index:int):
	if fetching:return
	current=posmod(index,5)
	failed_song=false
	fetching=true
	var name_on_disk:="club-song-v1-%d.bin"%(current+1)
	var data:=PackedByteArray()
	player.stop()
	player.stream=null
	_refresh()
	if FileAccess.file_exists("res://"+name_on_disk):
		data=FileAccess.get_file_as_bytes("res://"+name_on_disk)
	else:
		var req:=HTTPRequest.new()
		add_child(req)
		req.accept_gzip=false
		req.body_size_limit=4000000
		req.timeout=45
		if req.request("https://football.whysss.cn/packages/"+name_on_disk)==OK:
			var reply:Array=await req.request_completed
			if reply[0]==HTTPRequest.RESULT_SUCCESS and reply[1]==200:data=reply[3]
		req.queue_free()
	fetching=false
	if not data.is_empty():
		var hash:=HashingContext.new()
		hash.start(HashingContext.HASH_SHA256)
		hash.update(data)
		if hash.finish().hex_encode()==SONG_HASHES[current]:
			var song:=AudioStreamMP3.new()
			song.data=data
			if song.get_length()>0:
				player.stream=song
				if enabled and active_matches.is_empty():player.play()
	failed_song=player.stream==null
	_refresh()

func play_from(index:int):
	if online_songs:
		play_song(index)
		return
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
		if enabled and active_matches.is_empty():player.play()
		break
	_refresh()

func _switch():
	if enabled and failed_song:
		play_song(current)
		return
	set_enabled(not enabled)

func set_enabled(value:bool):
	enabled=value
	_sync_playback()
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
		if enabled and toggle.is_visible_in_tree() and not event is InputEventKey and toggle.get_global_rect().has_point(event.position):
			get_viewport().set_input_as_handled()
		_sync_playback()
		_refresh()

func _fit():
	if not is_inside_tree():return
	toggle.visible=is_instance_valid(login_panel)
	if not toggle.visible:return
	var extent:=get_viewport_rect().size
	var scale_factor:=minf(extent.x/1150,extent.y/910)
	toggle.scale=Vector2.ONE*scale_factor
	toggle.position=Vector2(640,360)+(login_panel.position+Vector2(558,4)-Vector2(575,455))*scale_factor

func _refresh():
	toggle.disabled=enabled and player.stream==null and not online_songs
	toggle.text="关闭音乐" if enabled else "开启音乐"
	if awaiting_gesture and enabled:toggle.text="点击播放音乐"
	if enabled and failed_song:toggle.text="音乐未加载，点击重试"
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
