extends SceneTree

const Sound = preload("res://match_sound.gd")
var failed:=false

func _initialize():run.call_deferred()

func check(ok:bool,desc:String):
	if not ok:
		failed=true
		push_error(desc)

func run():
	var music=preload("res://music.gd").new()
	music.tracks.assign([Sound.DIR+"stands.ogg"])
	root.add_child(music)
	var song=music.player
	await create_timer(.2).timeout
	var events:=[{"kind":"kickoff"},{"kind":"shot"},{"kind":"goal"},{"kind":"kickoff","second":34},{"kind":"rewind"}]
	for crowd in [true,false]:
		for commentary in [true,false]:
			var mix:=Sound.new()
			root.add_child(mix)
			mix.setup({"match_crowd":crowd,"match_voice":commentary,"music":music})
			mix.reset(0,true)
			var pos:float=song.get_playback_position()
			await create_timer(.2).timeout
			check(song.stream_paused and absf(song.get_playback_position()-pos)<.1,"开赛暂停且不走时")
			mix.update(events,0)
			check(mix.stands.playing==crowd and mix.voice.playing==commentary and not mix.cheer.playing,"开场不能预报进球")
			mix.update(events,3)
			check(mix.cheer.playing==crowd and (not commentary or mix.voice.stream.resource_path.ends_with("goal.ogg")),"进球应优先于射门和重新开球")
			mix.set_paused(true)
			check(song.stream_paused and (not crowd or mix.stands.stream_paused),"暂停比赛时音乐保持暂停")
			mix.set_paused(false)
			mix.update(events,4)
			check(not mix.cheer.playing,"进球取消应停止欢呼")
			mix.stop()
			check(not mix.stands.playing and not mix.voice.playing and not song.stream_paused,"跳过不播终场")
			mix.reset(0,true)
			mix.update(events,0)
			mix.stop(true)
			check(not song.stream_paused and absf(song.get_playback_position()-pos)<.2,"原位续播")
			check(mix.voice.playing==commentary and (not commentary or mix.voice.stream.resource_path.ends_with("end.ogg")),"重播后自然结束")
			mix.reset(0,true)
			mix.update(events,0)
			mix.queue_free()
			await process_frame
			check(not song.stream_paused,"离场恢复音乐")
	for clip in ["kickoff","intercept","steal","corner","shot","strike","penalty","miss","save","keeper","halftime","goal","score","net","rewind","end"]:
		check(ResourceLoader.exists(Sound.DIR+clip+".ogg"),clip)
	music.set_enabled(false)
	music.match_active(1,true)
	music.match_active(1,false)
	check(song.stream_paused,"结束不能覆盖静音偏好")
	music.queue_free()
	await create_timer(.2).timeout
	if not failed:print("PASS: 16 clips, priority, crowd, pause, skip, replay, exit")
	quit(int(failed))
