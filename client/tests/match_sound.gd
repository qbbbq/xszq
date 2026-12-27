extends SceneTree

const Sound = preload("res://match_sound.gd")
var failed:=false

func _initialize():run.call_deferred()

func check(ok:bool,desc:String):
	if not ok:
		failed=true
		push_error(desc)

func run():
	var song:=AudioStreamPlayer.new()
	root.add_child(song)
	song.volume_db=-12
	var events:=[{"kind":"kickoff"},{"kind":"shot"},{"kind":"goal"},{"kind":"kickoff","second":34},{"kind":"rewind"}]
	for crowd in [true,false]:
		for commentary in [true,false]:
			var mix:=Sound.new()
			root.add_child(mix)
			mix.setup({"match_crowd":crowd,"match_voice":commentary,"music":{"player":song}})
			mix.reset(0,true)
			mix.update(events,0)
			check(mix.stands.playing==crowd and mix.voice.playing==commentary and not mix.cheer.playing,"开场不能预报进球")
			mix.update(events,3)
			check(mix.cheer.playing==crowd and (not commentary or mix.voice.stream.resource_path.ends_with("goal.ogg")),"进球应优先于射门和重新开球")
			mix.set_paused(true)
			check(song.volume_db==-12 and (not crowd or mix.stands.stream_paused),"暂停时恢复音乐")
			mix.set_paused(false)
			mix.update(events,4)
			check(not mix.cheer.playing,"进球取消应停止欢呼")
			mix.stop()
			check(not mix.stands.playing and not mix.voice.playing and song.volume_db==-12,"跳过不播终场")
			mix.reset(0,true)
			mix.update(events,0)
			mix.stop(true)
			check(mix.voice.playing==commentary and (not commentary or mix.voice.stream.resource_path.ends_with("end.ogg")),"重播后自然结束")
			mix.reset(0,true)
			mix.update(events,0)
			mix.queue_free()
			await process_frame
			check(song.volume_db==-12,"离场恢复音乐")
	for clip in ["kickoff","intercept","steal","corner","shot","strike","penalty","miss","save","keeper","halftime","goal","score","net","rewind","end"]:
		check(ResourceLoader.exists(Sound.DIR+clip+".ogg"),clip)
	song.queue_free()
	await create_timer(.2).timeout
	if not failed:print("PASS: 16 clips, priority, crowd, pause, skip, replay, exit")
	quit(int(failed))
