extends Node

# 根据已经播放的事件发声；跳帧时只保留最高优先级，不能预报下一个结果。
const PRIORITY={"kickoff":1,"intercept":2,"corner":3,"shot":4,"penalty":5,"miss":6,"save":7,"halftime":8,"goal":9,"rewind":10}
const LINES={"goal":["goal","score","net"],"save":["save","keeper"],"shot":["shot","strike"],"intercept":["intercept","steal"]}
const DIR:="res://assets/stadium/"
var stands:=AudioStreamPlayer.new()
var cheer:=AudioStreamPlayer.new()
var voice:=AudioStreamPlayer.new()
var crowd_enabled:=true
var voice_enabled:=true
var cursor:=-1
var next_call:=0
var priority:=0
var variants:={}
var live:=false
var song:AudioStreamPlayer
var normal_volume:float

func setup(host):
	crowd_enabled=host.match_crowd
	voice_enabled=host.match_voice
	song=host.music.player
	normal_volume=song.volume_db
	for p in [stands,cheer,voice]:
		p.add_to_group(&"match_sound")
		add_child(p)
	stands.stream=preload("res://assets/stadium/stands.ogg")
	stands.stream.loop=true
	stands.volume_db=-21
	cheer.stream=preload("res://assets/stadium/cheer.ogg")
	cheer.volume_db=-10
	voice.volume_db=-3

func reset(at:int,opening:bool):
	stop()
	cursor=-1 if opening else at
	next_call=0
	priority=0
	variants.clear()

func set_paused(value:bool):
	for p in [stands,cheer,voice]:p.stream_paused=value
	if live and is_instance_valid(song):song.volume_db=normal_volume if value else normal_volume-9

func update(events:Array,at:int):
	if not (voice_enabled or crowd_enabled):return
	if not live:
		live=true
		if is_instance_valid(song):song.volume_db=normal_volume-9
		if crowd_enabled:stands.play()
	if at==cursor:return
	if at<cursor:
		cursor=at
		voice.stop()
		cheer.stop()
		next_call=0
		return
	var best:=""
	for i in range(cursor+1,at+1):
		var event:Dictionary=events[i]
		var key:String=event.kind
		if key=="kickoff" and event.get("second",0)>0:continue
		if PRIORITY.get(key,0)>PRIORITY.get(best,0):best=key
	cursor=at
	if best.is_empty():return
	if best=="goal" and crowd_enabled:cheer.play()
	if best=="rewind":cheer.stop()
	if not voice_enabled:return
	var rank:int=PRIORITY[best]
	var now:=Time.get_ticks_msec()
	if rank<8:
		if voice.playing and (rank<6 or priority>=rank):return
		if now<next_call and rank<5:return
	priority=rank
	next_call=now+(8500 if rank<4 else 5100)
	var pool:Array=LINES.get(best,[best])
	var n:int=variants.get(best,0)
	variants[best]=n+1
	_say(pool[n%pool.size()])

func _say(key:String):
	var path:=DIR+key+".ogg"
	if not ResourceLoader.exists(path):return
	voice.stream=load(path)
	voice.play()

func stop(natural:=false):
	for p in [stands,cheer,voice]:
		p.stop()
		p.stream_paused=false
	if live and is_instance_valid(song):song.volume_db=normal_volume
	if live and natural and voice_enabled:_say("end")
	live=false

func _exit_tree():
	stop()