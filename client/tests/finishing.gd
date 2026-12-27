extends "res://tests/defense_motion.gd"

# Final attributes for two LV30 +1 / +9 samples. The event owns contact time;
# attributes only change preparation and recovery inside the available window.
func finishing_windows() -> bool:
	var windows:=[]
	for high in [false,true]:
		var data:=sample_report()
		data.players[4].attributes={"shooting":309,"strength":228,"control":208} if high else {"shooting":277,"strength":205,"control":187}
		data.players[7].attributes={"reaction":369,"positioning":276,"handling":276} if high else {"reaction":331,"positioning":248,"handling":248}
		data.events[11].speed=123 if high else 117
		var a:=Practice.MatchActions.new()
		a.build(data,Practice.DefenseTrack.parse(data.motion,data.events))
		var shot:Dictionary=a.cues[4][4200]
		var save:Dictionary=a.cues[7][4600]
		windows.append([shot.start,save.start,save.end])
		if not require(shot.at==4200 and save.at==4600 and save.start>=shot.at,"保留射门和扑救时刻"):return false
		data.events[12].ms=4320
		var b:=Practice.MatchActions.new()
		b.build(data,Practice.DefenseTrack.parse(data.motion,data.events))
		if not require(b.active_cue(7,4199).is_empty() and b.cues[7][4320].start==4200,"短距离射门不能提前鱼跃"):return false
		var contact:=Practice.Motion.sample_timed(data,12,4.32,b)
		if not require(contact.poses[7].cell==4 and contact.poses[7].contact.distance_to(contact.ball_center)<1,"压缩扑救仍在触球帧接住"):return false
	return require(windows[1][0]>windows[0][0] and windows[1][1]<windows[0][1] and windows[1][2]<windows[0][2],"射门缩短摆腿、反应提前准备、手控缩短收势")

func run():
	view.free()
	if not finishing_windows():return
	for kind in ["drive","place",""]:
		var data:=sample_report()
		data.events[11].speed=130 if kind!="place" else 76
		if kind!="":
			data.players[4].attributes={"strength":200,"shooting":210,"control":200}
			data.players[7].attributes={"reaction":230,"positioning":165}
		var copy:=data.duplicate(true)
		var a:=Practice.MatchActions.new()
		a.build(data,Practice.DefenseTrack.parse(data.motion,data.events))
		var kick:=Practice.Motion.sample_timed(data,11,4.2,a)
		var save:=Practice.Motion.sample_timed(data,12,4.6,a)
		if not require(kick.poses[4].get("style","")==kind and kick.poses[4].cell==4,"射门姿势与旧版"):return
		if not require(save.poses[7].get("style","")==("" if kind=="" else "fly") and save.poses[7].contact.distance_to(save.ball_center)<1,"手套与球"):return
		if not require(not a.cues[4][300].has("finish_style") and data==copy and kick==Practice.Motion.sample_timed(data,11,4.2,a),"传球、倒带、战报不变"):return
		data.events[11].positions[7]=[950,300]
		var b:=Practice.MatchActions.new()
		b.build(data,Practice.DefenseTrack.parse(data.motion,data.events))
		if not require(not b.cues[7][4600].has("finish_style"),"近身不鱼跃"):return
	var styles:={"speed":"slide_goal","strength":"punch_goal","passing":"huddle_goal","ball_control":"arms_goal"}
	for key in styles:
		var data:=sample_report()
		var attrs:={"strength":100,"passing":100,"speed":100,"ball_control":100}
		attrs[key]=250
		data.players[4].attributes=attrs
		data.events[12].kind="goal"
		data.events[12].actor=4
		data.events[12].target=7
		var a:=Practice.MatchActions.new()
		a.build(data,Practice.DefenseTrack.parse(data.motion,data.events))
		if not require(a.goals.values()[0].style==styles[key],"庆祝风格"+key):return
	print("PASS: finishing contact, legacy, replay and four celebrations")
	quit()