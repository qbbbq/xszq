extends "res://tests/stadium_mouse.gd"

const Host = preload("res://tests/defense_host.gd")
const Screen = preload("res://tests/defense_screen.gd")
const Actions = preload("res://match_actions.gd")
var view := Screen.new()

func _initialize():run.call_deferred()

func run():
	var args:=OS.get_cmdline_user_args()
	if not require(args.size()==1,"需要 Go 模拟战报"):return
	var data:Dictionary=JSON.parse_string(FileAccess.get_file_as_string(args[0]))
	var original:=data.duplicate(true)
	app=Host.new()
	root.add_child(app)
	for omit in ["segments","attempts"]:
		var partial:=data.duplicate(true)
		partial.motion.erase(omit)
		var backup:=Screen.new()
		var opened:=backup.boot(app,partial)
		if not require(backup.actions!=null and not opened,"可选轨道不完整仍可播放主战报，但不能宣称具备四段演示"):return
		backup.free()
	if not require(view.boot(app,data),"没有找到四类实战片段"):return
	view.set_process(false)
	print("实战片段：",view.clips)
	if not require(not view.pitch.hints and view.speed==1,"默认净画面和原速"):return
	if not require(view.pitch.art.PLAYERS.get_size()==Vector2(3744,3500),"图集尺寸"):return
	var count:=0
	var at := 0
	for i in data.events.size():
		var e:Dictionary=data.events[i]
		at=Screen.event_ms(e)
		if i+1<data.events.size() and at==Screen.event_ms(data.events[i+1]):continue
		view.elapsed=at/1000.0
		view.update_frame()
		var f:Dictionary=view.pitch.frame
		if not require(f.ball_wire==Vector2(e.ball[0],e.ball[1]) and view.index==i,"真实球路错位 %d"%i):return
		for k in 14:
			var p:Dictionary=f.poses[k]
			if not require(p.wire==Vector2(e.positions[k][0],e.positions[k][1]) and p.action in Actions.KEYS and p.cell>=0 and p.cell<12,"实战事件人物错位"):return
		count+=1
	var attempts:=0
	for a in data.motion.attempts:
		view.elapsed=a.ms/1000.0
		view.update_frame()
		var p:Dictionary=view.pitch.frame.poses[int(a.actor)]
		if view.pitch.frame.out.has(int(a.actor)) or p.locked:continue
		var expected:="late" if a.kind=="late" else "miss"
		if a.has("event_index") and data.events[int(a.event_index)].kind=="intercept":expected="pick"
		if not require(p.action==expected and p.cell==4,"真实尝试 %s，实际 %s @%s"%[expected,p.action,a.ms]):return
		if expected=="pick" and not require(p.contact.distance_to(view.pitch.frame.ball_center)<9,"夺球触点偏离 %s"%a.ms):return
		attempts+=1
	print("事件坐标组 ",count,"，可见尝试 ",attempts,"/",data.motion.attempts.size())
	for k in 4:
		view.buttons[k].pressed.emit()
		var clip:Dictionary=view.clips[k]
		for offset in [-900,-180,0,190,800]:
			view.slider.value=clip.at-clip.start+offset
			if not require(view.paused and Screen.Status.clock_ms(view.elapsed)==clip.at+offset,"定位失败"):return
			var f:Dictionary=view.pitch.frame
			if not require(f.camera.get_scale()==Vector2(2,2),"四段演示保留特写"):return
			var p:Dictionary=f.poses[clip.actor]
			if not require(Rect2(10,60,1260,562).has_point(p.anchor),"片段焦点出画 %d %d %s"%[k,offset,p.anchor]):return
			if k==2 and offset==0:
				if not require(p.action=="late" and p.anchor.distance_to(f.ball)>30,"未及片段不应看似触球"):return
				for n in 14:
					if n!=clip.actor and not f.out.has(n) and not require(f.poses[n].anchor.distance_to(p.anchor)>30,"未及动作被遮挡"):return
			await capture("sea-%d-%d"%[k,offset])
		var sample:Dictionary=view.pitch.frame.duplicate(true)
		view._process(0.5)
		if not require(view.pitch.frame==sample,"暂停漂移"):return
		view.restart()
		view.seek(clip.at-clip.start+800)
		if not require(view.pitch.frame==sample,"重播采样漂移"):return
	view.hints_button.pressed.emit()
	if not require(view.pitch.hints and view.hud.has_node("Traits") and view.hud.get_node("Traits").visible,"提示开关应提供当前球员实战属性"):return
	await capture("sea-hints")
	view.hints_button.pressed.emit()
	view.choose(0)
	var window:=DisplayServer.get_name()!="headless"
	if window and not require(root.size==Vector2i(1152,648),"窗口尺寸"):return
	for rate in [1.0,2.0,4.0,0.5]:
		view.restart()
		var start:=view.elapsed
		if not require(view.speed==rate,"变速顺序"):return
		var costs:=PackedFloat64Array()
		var cpu:=0
		var tick:=Time.get_ticks_usec()
		for j in 60:
			var before:=Time.get_ticks_usec()
			view._process(1.0/60)
			cpu+=Time.get_ticks_usec()-before
			if window:await RenderingServer.frame_post_draw
			var current:=Time.get_ticks_usec()
			costs.append((current-tick)/1000.0)
			tick=current
		if not require(absf(view.elapsed-start-rate)<0.00001,"片段倍速漂移"):return
		costs.sort()
		print("倍率 ",rate,"，采样均值 %.3f ms，帧间隔中位 %.2f ms / P95 %.2f ms"%[cpu/60000.0,costs[30],costs[56]])
		view.speed_button.pressed.emit()
	view.choose(4)
	for rate in [1.0,2.0,4.0,0.5]:
		view.restart()
		var duration:float=720.0/rate
		view._process(duration*0.5)
		if not require(not view.paused and view.pitch.frame.camera==Actions.Camera.FULL,"全场中途必须保持固定镜头"):return
		view._process(duration*0.5)
		if not require(view.elapsed==5400 and view.paused and view.index==data.events.size()-1,"全场压缩时钟"):return
		view.seek(5399999)
		view.pause()
		view._process(0.1)
		if not require(view.index==data.events.size()-1 and view.pitch.frame.second==5400 and view.time_label.text=="90 : 00","终场倒带后漏刷末帧"):return
		view.change_speed()
	view.pause_button.pressed.emit()
	if not require(view.elapsed==0 and not view.paused and data==original,"全场重播与战报只读"):return
	if window:
		view.choose(0)
		view.set_process(true)
		var begin:=Time.get_ticks_msec()
		var frames:=0
		var played:={}
		while Time.get_ticks_msec()-begin<21000 and (played.size()<4 or view.selected!=0):
			await RenderingServer.frame_post_draw
			var k:=view.selected
			var clip:Dictionary=view.clips[k]
			var p:Dictionary=view.pitch.frame.poses[clip.actor]
			if not played.has(k):played[k]={}
			played[k][p.action+str(p.cell)]=true
			frames+=1
		view.set_process(false)
		if not require(played.size()==4 and view.selected==0,"实时时钟未完整轮播"):return
		for k in 4:
			if not require(played[k].size()>12,"片段缺少全身动作变化 %d"%k):return
		print("1× 窗口实际轮播：",frames," 帧 / ",Time.get_ticks_msec()-begin," ms；焦点动作帧数 ",played.values().map(func(v):return v.size()))
	app.free()
	print("PASS: 海风球场窗口" if window else "PASS: 实战采样")
	quit()
