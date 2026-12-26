extends SceneTree

func _initialize():
	run.call_deferred()

func run():
	var report=JSON.parse_string(FileAccess.get_file_as_string(OS.get_cmdline_user_args()[0]))
	var host=preload("res://tests/defense_host.gd").new()
	root.add_child(host)
	var view=preload("res://practice.gd").new()
	view.render(host,report)
	if not view.actions or view.speed!=1 or not view.pitch.frame.has("camera"):
		quit(1)
		return
	view.advance(1.0)
	var frame:Dictionary=view.pitch.frame.duplicate(true)
	view.toggle_pause()
	view.advance(1.0)
	if view.speed!=1 or view.elapsed<=0 or view.pitch.frame!=frame or frame.poses.size()!=14 or frame.camera!=preload("res://match_camera.gd").FULL:
		quit(1)
		return
	view.toggle_pause()
	if not verify_plays(view,report):
		quit(1)
		return
	view.advance(718.0)
	if view.elapsed>=5400:
		quit(1)
		return
	view.advance(1.01)
	if view.elapsed!=5400:
		quit(1)
		return
	print("PASS: 正式战报，职责段数 ",report.motion.segments.size())
	host.free()
	quit()

func verify_plays(view,report:Dictionary) -> bool:
	var saved:float=view.elapsed
	for index in view.actions.intervals:
		var last:=0.0
		for step in range(1,11):
			var progress:float=view.actions.progress(index,step/10.0,true)
			if progress<=last or absf(view.actions.progress(index,progress,false)-step/10.0)>0.000001:return false
			last=progress
	var passes:=0
	var goals:=0
	for j in report.events.size()-1:
		var e:Dictionary=report.events[j]
		var next:Dictionary=report.events[j+1]
		if e.kind=="pass_start" and next.kind=="pass" and passes<3:
			view.elapsed=e.get("ms",0)/1000.0
			view.update_frame()
			var foot:Dictionary=view.pitch.frame.poses[int(e.actor)]
			if foot.action!="pass_kick" or foot.cell!=4:return false
			view.elapsed=next.ms/1000.0
			view.update_frame()
			var trap:Dictionary=view.pitch.frame.poses[int(next.target)]
			if trap.action!="pass_trap" or trap.cell!=4:return false
			passes+=1
		if e.kind!="goal" or next.kind!="kickoff":continue
		var span:float=next.ms-e.ms
		var mid:float=(e.ms+span*0.25)/1000.0
		view.elapsed=mid
		view.update_frame()
		var first:Dictionary=view.pitch.frame.duplicate(true)
		if not first.poses[int(e.actor)].action.ends_with("_goal") or first.ball_wire!=Vector2(e.ball[0],e.ball[1]):return false
		view.elapsed=(next.ms-500)/1000.0
		view.update_frame()
		if view.pitch.frame.ball_wire!=Vector2(500,300) or not view.pitch.frame.get("ready",false):return false
		view.elapsed=next.ms/1000.0
		view.update_frame()
		if view.pitch.frame.ball_wire!=Vector2(500,300) or int(e.actor)/7==int(next.actor)/7:return false
		view.elapsed=mid
		view.update_frame()
		if view.pitch.frame!=first:return false
		goals+=1
	view.elapsed=saved
	view.update_frame()
	print("传接动作 ",passes,"，进球庆祝和中圈重开 ",goals)
	return passes>0
