extends SceneTree

const Preview=preload("res://tests/wreath_preview.gd")
var preview:=Preview.new()

func _initialize():start.call_deferred()

func start():
	root.title="绿茵传奇  ·  罗花圈  |  独立技能演示"
	root.content_scale_aspect=Window.CONTENT_SCALE_ASPECT_KEEP
	root.add_child(preview)
	preview.size=Vector2(1280,720)
	var args:=OS.get_cmdline_user_args()
	preview.export_movie=args.has("movie")
	if not args.has("check"):return
	preview.set_process(false)
	var begin:=Preview.START
	var end:=begin+Preview.Ceremony.LENGTH
	if preview.overlay.duration>2.0:
		push_error("技能过场含渐入渐退不能超过两秒")
		quit(1)
		return
	var bow:=begin+1.1
	for t in [0.0,begin,begin+0.08,begin+0.48,begin+0.72,bow,begin+1.7,end-0.08,end,end+Preview.CONTACT,end+2.7]:
		preview.seek(t)
		await process_frame
		if not verify(t,begin,end):
			quit(1)
			return
	for k in 3:
		preview.outcome=k
		if k==1:
			var duration:=preview.duration()
			preview.roll_seconds+=4
			if not is_equal_approx(preview.duration(),duration+4):
				quit(1)
				return
			preview.roll_seconds-=4
		for hit in [-0.001,0.0,0.18,0.53,1.42,2.43,2.86,3.39,3.65,4.15,5.25,5.71]:
			preview.seek(end+Preview.CONTACT+hit)
			await process_frame
			if preview.holder()!=(Preview.TARGET if hit<0 else Preview.CASTER):
				quit(1)
				return
		preview.seek(bow)
		var frame:=preview.overlay.modulate
		preview.paused=true
		preview._process(1.0)
		if preview.elapsed!=bow or frame!=preview.overlay.modulate or not verify(bow,begin,end):
			quit(1)
			return
		preview.seek(0)
		preview.paused=false
		preview._process(bow)
		if frame!=preview.overlay.modulate or not verify(bow,begin,end):
			quit(1)
			return
	print("PASS: 罗花圈，过场 %.2f 秒，七人鞠躬、时钟隔离、回场断球及三种结果"%preview.overlay.duration)
	quit()

func verify(t:float,begin:float,end:float) -> bool:
	var clip=preview.overlay.scene
	if clip.roster.size()!=7 or clip.roster.has(Preview.TARGET):return false
	if t>begin and t<end:
		if not preview.overlay.visible or preview.field_time!=begin:return false
		for j in 7:
			if is_equal_approx(t,begin+1.1) and clip.bow_frame(j)!=Preview.Ceremony.DEEPEST:return false
			if (is_equal_approx(t,begin+0.48) or is_equal_approx(t,begin+1.7)) and clip.bow_frame(j)!=0:return false
	elif preview.overlay.visible:return false
	if is_equal_approx(t,end+Preview.CONTACT):
		var stance:=preview.pose(Preview.CASTER,preview.field_time)
		if stance.action!="pick" or stance.cell!=4:return false
	return true
