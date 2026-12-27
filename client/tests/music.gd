extends SceneTree

const TRACKS = [
	"res://assets/music/01.mp3", "res://assets/music/02.mp3",
	"res://assets/music/03.mp3", "res://assets/music/04.mp3",
	"res://assets/music/05.mp3",
]
const MISSING = "res://assets/music/test-missing.mp3"

var ui
var music
var player: AudioStreamPlayer
var toggle: Button
var finishes := 0

func _initialize():
	_run.call_deferred()

func check(ok: bool, detail: String) -> bool:
	if not ok: printerr("FAIL: ", detail)
	return ok

func _run():
	var base := "user://test-music-" + Crypto.new().generate_random_bytes(16).hex_encode()
	var settings := base + ".cfg"
	var unwritable := base.path_join("settings.cfg")
	if not check(not FileAccess.file_exists(settings) and not DirAccess.dir_exists_absolute(base),
			"Test settings path already in use"):
		quit(1)
		return
	var ok := await exercise(settings, unwritable)
	if is_instance_valid(ui): ui.free()
	# 给音频线程留出最后一次混音时间，释放刚停止的 MP3 播放实例。
	await create_timer(0.15).timeout
	for path in [settings, unwritable]:
		if FileAccess.file_exists(path):
			if not check(DirAccess.remove_absolute(path) == OK, "Cannot remove " + path): ok = false
	if DirAccess.dir_exists_absolute(base):
		if not check(DirAccess.remove_absolute(base) == OK, "Cannot remove " + base): ok = false
	if ok: print("PASS: 五首循环、音乐开关、重启记忆、缺曲跳过及窄屏布局")
	quit(0 if ok else 1)

func start_ui(path: String) -> bool:
	if is_instance_valid(ui): ui.free()
	ui = load("res://main.tscn").instantiate()
	# Never run _ready with the player's own settings, even on the first red run.
	if not check("music_settings_path" in ui and ui.music_settings_path is String,
			"Missing background music player: main.tscn needs music_settings_path before mounting"):
		# main.gd creates this node before _ready takes ownership of it.
		if "net" in ui and ui.net is Node and not ui.net.get_parent(): ui.net.free()
		return false
	ui.music_settings_path = path
	if not check(ui.music_settings_path == path, "Test settings path was not accepted"): return false
	root.add_child(ui)
	await process_frame
	if not check("music" in ui and ui.music is Control, "Missing ui.music Control"): return false
	music = ui.music
	if not check(music.get("player") is AudioStreamPlayer and music.get("toggle") is Button
			and music.get("enabled") is bool and music.has_method("play_from"),
			"Expected music.player, toggle, enabled and play_from(index)"): return false
	if not check(music.get("tracks") is Array and music.tracks == TRACKS, "Wrong playlist or order"): return false
	player = music.player
	toggle = music.toggle
	player.finished.connect(func(): finishes += 1)
	return controls_ready()

func controls_ready(has_tracks := true) -> bool:
	if not check(is_instance_valid(music) and ui.music == music and is_instance_valid(player)
			and music.player == player and root.find_children("*", "AudioStreamPlayer", true, false) == [player],
			"Expected one persistent music player"): return false
	return check(is_instance_valid(toggle) and music.toggle == toggle and toggle.is_visible_in_tree()
			and toggle.size.x > 0 and toggle.size.y > 0 and (not has_tracks or not toggle.disabled),
			"Music button is missing, hidden or disabled with playable tracks")

func click_toggle() -> bool:
	if not controls_ready(): return false
	var motion := InputEventMouseMotion.new()
	motion.position = toggle.get_global_rect().get_center()
	root.push_input(motion, true)
	if not check(root.gui_get_hovered_control() == toggle, "Music button is obstructed"): return false
	for down in [true, false]:
		var click := InputEventMouseButton.new()
		click.position = motion.position
		click.button_index = MOUSE_BUTTON_LEFT
		click.pressed = down
		root.push_input(click, true)
	await process_frame
	return controls_ready()

func advancing(index: int) -> bool:
	if not controls_ready(): return false
	var stream := player.stream
	if not check(music.enabled and player.playing and not player.stream_paused and stream != null
			and stream.resource_path == TRACKS[index] and stream.get_length() > 60.0,
			"Expected playback of %s (>60s), got %s" % [TRACKS[index], stream.resource_path if stream else "null"]):
		return false
	var before := player.get_playback_position()
	# 音频在独立线程推进；启动帧的 delta 可能包含此前加载时间，
	# SceneTree timer 会提前到期。按墙钟等待真实推进，不重播或跳过断言。
	var deadline := Time.get_ticks_msec() + 1000
	while player.stream == stream and player.get_playback_position() <= before and Time.get_ticks_msec() < deadline:
		await process_frame
	return check(player.stream == stream and player.get_playback_position() > before,
			"Playback did not advance: " + TRACKS[index])

func finish_track(index: int) -> bool:
	var before := finishes
	player.seek(player.stream.get_length() - 0.6)
	var deadline := Time.get_ticks_msec() + 4000
	while finishes == before and Time.get_ticks_msec() < deadline:
		await process_frame
	if not check(finishes == before + 1, "Expected one finished signal: " + TRACKS[index]): return false
	await process_frame
	return await advancing((index + 1) % TRACKS.size())

func pause_resume(index: int) -> bool:
	player.seek(12.0)
	await create_timer(0.2).timeout
	var before := player.get_playback_position()
	if not check(before >= 11.9, "Seek did not reach the pause test position"): return false
	if not await click_toggle(): return false
	var paused_at := player.get_playback_position()
	await create_timer(0.3).timeout
	if not check(not music.enabled and player.stream_paused and absf(paused_at - before) < 0.2
			and absf(player.get_playback_position() - paused_at) < 0.1, "Pause lost position or kept playing"): return false
	if not await click_toggle(): return false
	if not await advancing(index): return false
	return check(absf(player.get_playback_position() - paused_at) < 1.0, "Resume did not continue from pause")

func exercise(settings: String, unwritable: String) -> bool:
	if not await start_ui(settings): return false
	if not await advancing(0): return false
	player.stop()
	music.on_login()
	if not await advancing(0):return false
	var previous_size:=root.size
	root.size=Vector2i(1280,1000)
	await process_frame
	ui.team={"manager":"测试","club":"测试队","players":[],"cards":[],"versions":[],"wallet":{"coins":0,"films":0}}
	for tab in [0,2,3]:
		ui.show_tab(tab)
		await process_frame
		if not check(not toggle.is_visible_in_tree(),"进入游戏后不应显示悬浮音乐按钮"):return false
		if tab==0:
			ui.open_game_settings()
			var switcher=ui.layer.find_child("BackgroundMusic",true,false)
			if not check(switcher!=null,"设置中缺少背景音乐"):return false
			switcher.pressed.emit()
			if not check(not music.enabled and player.stream_paused,"设置关闭背景音乐"):return false
			switcher.pressed.emit()
			if not check(music.enabled and not player.stream_paused,"设置恢复背景音乐"):return false
			ui.clear(ui.layer)
	ui.login_screen()
	root.size=previous_size
	await process_frame
	for index in TRACKS.size():
		print("播放验证：%s  %.1f 秒"%[player.stream.resource_path,player.stream.get_length()])
		player.seek(30.0)
		var deadline:=Time.get_ticks_msec()+2000
		while AudioServer.get_bus_peak_volume_left_db(0,0)< -65 and Time.get_ticks_msec()<deadline:
			await process_frame
		if not check(AudioServer.get_bus_peak_volume_left_db(0,0)>= -65,"混音器未检测到信号："+TRACKS[index]):return false
		if index == 1:
			if not await pause_resume(index): return false
			for registering in [true, false]:
				var before := player.get_playback_position()
				ui.login_form.switch_form(registering, false)
				await process_frame
				if not check(ui.login_form.registering == registering, "Login form did not switch"): return false
				if not await advancing(index): return false
				if not check(player.get_playback_position() > before, "Form switch reset playback"): return false
		if not await finish_track(index): return false

	music.play_from(3)
	if not await advancing(3): return false
	if not await click_toggle(): return false
	if not check(not music.enabled and FileAccess.file_exists(settings), "Off preference was not saved"): return false
	if not await start_ui(settings): return false
	if not check(not music.enabled and (not player.playing or player.stream_paused), "Restart ignored off preference"): return false
	if not await click_toggle(): return false
	if not await advancing(0): return false
	if not await start_ui(settings): return false
	if not await advancing(0): return false

	if not await start_ui(unwritable): return false
	if not await advancing(0): return false
	if not await pause_resume(0): return false
	if not check(not FileAccess.file_exists(unwritable), "Missing directory did not prevent saving"): return false

	music.tracks.assign([TRACKS[1], MISSING, TRACKS[3], MISSING])
	music.play_from(1)
	if not await advancing(3): return false
	music.play_from(3)
	if not await advancing(1): return false
	for unavailable in [[MISSING], []]:
		music.tracks.assign(unavailable)
		music.play_from(0)
		await process_frame
		if not controls_ready(false): return false
		if not check(not player.playing, "Unavailable playlist must stop playback"): return false
		music.tracks.assign(TRACKS)
		music.play_from(0)
		if not await advancing(0): return false
	return true
