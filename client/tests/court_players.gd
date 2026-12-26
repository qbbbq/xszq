extends SceneTree

const Pitch = preload("res://pitch.gd")
const Runner = preload("res://runner.gd")
const Motion = preload("res://match_motion.gd")

func _initialize():
	if Runner.SHEET.get_size()!=Vector2(4048,3584):
		printerr("FAIL: 未加载新版完整球员图集")
		quit(1)
		return
	var image:=Runner.SHEET.get_image()
	for row in 28:
		for col in 44:
			var tile:=image.get_region(Rect2i(col*92,row*128,92,128))
			var empty:=row not in [0,1,14,15] and col in [34,35]
			if tile.is_invisible()!=empty:
				printerr("FAIL: 球员图集异常 ",row,"/",col)
				quit(1)
				return
	var pos:=[[50,300],[215,175],[215,425],[365,95],[345,300],[365,505],[475,365]]
	for i in 7:pos.append([1000-pos[i][0],pos[i][1]])
	pos[13][1]=235
	var a:={"kind":"dribble","actor":6,"target":6,"second":0,"positions":pos,"ball":pos[6]}
	var b:Dictionary=a.duplicate(true)
	b.second=30
	for i in 14:
		if i%7!=0:b.positions[i][0]+=55 if i<7 else -55
	b.ball=b.positions[6]
	var cycle:={}
	for n in 96:
		var second:=0.1+n*TAU/(0.32*96)
		var poses:Array=Motion.sample(a,b,second).poses
		cycle[poses[2].sprite]=true
		if poses[2].facing!=1 or poses[9].facing!=-1:
			quit(1)
			return
	if cycle.size()!=24:
		printerr("FAIL: 跑动循环帧数 ",cycle.size())
		quit(1)
		return
	var folder:=OS.get_environment("CLUB_SHOTS")
	if not folder.is_empty() and DisplayServer.get_name()!="headless":
		var pitch:=Pitch.new()
		root.add_child(pitch)
		pitch.size=Vector2(1280,720)
		var state:=Motion.sample(a,b,12.5)
		state.fx={}
		var roster:=[]
		for i in 14:roster.append({"name":"球员%d"%(i+1)})
		pitch.present(state,roster)
		await process_frame
		await RenderingServer.frame_post_draw
		if root.get_texture().get_image().save_png(folder.path_join("court-players.png"))!=OK:
			quit(1)
			return
	print("PASS: 双向球员、24 帧跑姿及门将专用列")
	quit(0)
