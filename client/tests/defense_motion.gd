extends "res://tests/stadium_mouse.gd"

const Practice = preload("res://practice.gd")
const Host = preload("res://tests/defense_host.gd")
const Camera = preload("res://match_camera.gd")
var view := Practice.new()

func event(ms:int, kind:String, actor:int, target:int, x:int, extra:Dictionary={}) -> Dictionary:
	var e := {"kind":kind, "ms":ms, "second":ms/1000, "actor":actor, "target":target,
		"positions":[], "ball":[x,300], "score":[0,0], "skill":""}
	for i in 14:e.positions.append([100+(i%7)*100,100+(i/7)*300])
	e.positions[8]=[590-mini(ms,1000)/20,300]
	e.positions[9]=[600,260]
	e.positions[10]=[535,280]
	e.positions[4]=[500,300]
	e.merge(extra,true)
	return e

func sample_report() -> Dictionary:
	var data := {"rules":"attributes-v1", "seed":71,"players":[],"clubs":["红队","蓝队"],
		"score":[0,0],"saves":[0,1],"shots":[2,0],"events":[
		event(0,"kickoff",4,4,500),event(300,"pass_start",4,6,500),
		event(1000,"bond",4,4,700,{"skill":"联动","detail":"genius","until_ms":2000}),
		event(1000,"intercept",8,4,535,{"detail":"pass","skill":"截传","dribble_skill":"过人"}),
		event(1000,"collision",8,4,535,{"until_ms":1800}),
		event(1000,"foul",8,4,535,{"detail":"direct_free_kick"}),
		event(2000,"dribble",4,10,535),event(2000,"inertia",10,10,535,{"until_ms":2600}),
		event(3000,"shot",4,7,500),event(3400,"intercept",8,4,541,{"detail":"block"}),
		event(3400,"deflect",8,8,541),event(4200,"shot",4,7,500,{"height":150}),
		event(4600,"save",7,4,950,{"detail":"held"}),event(6000,"throw_in",4,4,0),
		event(7500,"intercept",8,4,990,{"skill":"远距"}),
		event(2700000,"halftime",0,0,500),event(5400000,"end",0,0,500)],
		"statuses":[{"kind":"freeze","source":4,"target":11,"stat":0,"start":0,"end":1,"percent":0}],
		"status_ms":[[600,1350]],"incidents":[{"kind":"red","second":1,"player":12}],"incident_ms":[1350],
		"motion":{"version":1,"segments":[
			{"actor":8,"start_ms":0,"end_ms":900,"role":"press","target":0,"points":[[150,588,295],[300,12,20],[600,564,275]]},
			{"actor":8,"start_ms":900,"end_ms":1000,"role":"lane","target":4},
			{"actor":9,"start_ms":300,"end_ms":1000,"role":"lane","points":[[500,583,267],[700,577,273]]},
			{"actor":10,"start_ms":100,"end_ms":1000,"role":"cover"}],
			"attempts":[{"actor":9,"ms":700,"kind":"late"},{"actor":10,"ms":760,"kind":"reach"},
				{"actor":8,"ms":1000,"kind":"reach","event_index":3},{"actor":10,"ms":2000,"kind":"reach","event_index":6}]}}
	for i in 14:data.players.append({"name":"球员%d"%i})
	data.events[2].positions[8]=[999,599]
	data.events[12].positions[7]=[956,300]
	data.events[13].ball[1]=0
	data.events[14].ball[1]=600
	return JSON.parse_string(JSON.stringify(data))

func at(ms:int) -> Dictionary:
	view.elapsed=ms/1000.0
	view.update_frame()
	return view.pitch.frame

func _initialize():run.call_deferred()

func control_cases() -> bool:
	var data:=sample_report()
	var run:=Practice.new()
	var start:=event(0,"kickoff",4,4,500)
	var kick:=event(8000,"shot",4,7,900,{"height":150})
	kick.positions[4]=[900,300]
	var force:Dictionary=kick.duplicate(true)
	force.kind="inertia"
	force.erase("height")
	force.until_ms=8600
	var save:=event(8400,"save",7,4,950,{"detail":"held"})
	save.positions[4]=[900,300]
	save.positions[7]=[950,300]
	data.events=[start,kick,force,save,event(5400000,"end",0,0,500)]
	data.motion={"version":1,"segments":[{"actor":8,"role":"cover","start_ms":100,"end_ms":6000}]}
	data=JSON.parse_string(JSON.stringify(data))
	if not Practice.playable(data):
		printerr("无效对照战报")
		run.free()
		return false
	run.render(app,data)
	run.set_process(false)
	var good:=true
	for ms in [2000,8200,8400]:
		run.elapsed=ms/1000.0
		run.update_frame()
		var f:Dictionary=run.pitch.frame
		if ms==2000 and f.ball.distance_to(f.poses[4].point)>1:
			printerr("带球人球分离：",f.ball.distance_to(f.poses[4].point))
			good=false
		if ms==8200 and (f.height<=0 or f.trail==Vector2.ZERO):
			printerr("同刻受力覆盖射门")
			good=false
		if ms==8400 and (f.height!=42 or f.poses[7].contact.distance_to(f.ball_center)>1):
			printerr("同刻受力导致扑救触点错误：%.15f，手套 %s，球心 %s"%[f.height,f.poses[7].contact,f.ball_center])
			good=false
	run.free()
	return good

func attribute_cases() -> bool:
	var samples:=[]
	for value in [40,240]:
		var data:=sample_report()
		for player in data.players:
			player.attributes={}
			for key in ["speed","stamina","ball_control","control","shooting","reaction","handling","positioning","tackling","passing","strength","interference"]:
				player.attributes[key]=value
		# Start the keeper on his line, not 50 metres from the save.
		data.events[11].positions[7]=[950,300]
		data.events[11].speed=60 if value==40 else 140
		var original:=data.duplicate(true)
		var a:=Practice.MatchActions.new()
		a.build(data,Practice.DefenseTrack.parse(data.motion,data.events))
		var mid:=Practice.Motion.sample_timed(data,11,4.4,a)
		var end:=Practice.Motion.sample_timed(data,12,4.6,a)
		if end.poses[7].cell!=4 or end.poses[7].contact.distance_to(end.ball_center)>1:return false
		if mid!=Practice.Motion.sample_timed(data,11,4.4,a) or data!=original:return false
		samples.append([a,mid])
	var slow=samples[0][0]
	var fast=samples[1][0]
	var low=samples[0][1]
	var high=samples[1][1]
	if low.ball_wire!=high.ball_wire or low.carrier!=high.carrier or low.trail.length()>=high.trail.length():return false
	if fast.timeline[12]-fast.timeline[11]>=slow.timeline[12]-slow.timeline[11]:return false
	if slow.profiles[4].stride<=fast.profiles[4].stride or slow.profiles[4].touch<=fast.profiles[4].touch:return false
	if slow.profiles[4].loss(5300000)<=fast.profiles[4].loss(5300000):return false
	if slow.cues[7][4600].start<=fast.cues[7][4600].start or slow.cues[7][4600].end<=fast.cues[7][4600].end:return false
	return slow.cues[4][4200].start<fast.cues[4][4200].start and slow.cues[8][1000].start<fast.cues[8][1000].start

func duel_cases() -> bool:
	for kind in ["burst","feint","shield",""]:
		var data:=sample_report()
		if kind!="":
			data.players[4].attributes={"speed":240 if kind=="burst" else 100,"ball_control":240 if kind=="feint" else 100,"strength":240 if kind=="shield" else 100,"control":100}
			data.players[8].attributes={"aggression":210,"tackling":230}
		data.events[3].detail="tackle"
		var a:=Practice.MatchActions.new()
		a.build(data,Practice.DefenseTrack.parse(data.motion,data.events))
		var before:=Practice.Motion.sample_timed(data,2,0.99,a)
		var hit:=Practice.Motion.sample_timed(data,5,1.0,a)
		var up:=Practice.Motion.sample_timed(data,5,1.72,a)
		var escaped:=Practice.Motion.sample_timed(data,7,2.0,a)
		if escaped.carrier!=4 or escaped.poses[4].get("style","")!=kind:return false
		if before.poses[8].has("style") or hit.poses[8].cell!=4:return false
		if hit.poses[8].get("style","")!=("slide" if kind!="" else ""):return false
		if not up.poses[4].down or up.poses[4].get("style","")!=("rise" if kind!="" else ""):return false
		if Practice.Motion.sample_timed(data,5,1.8,a).poses[4].has("style"):return false
		if escaped!=Practice.Motion.sample_timed(data,7,2.0,a):return false
		if kind=="":continue
		var p:Dictionary=escaped.poses[4].duplicate(true)
		p.past=Vector2(0.7,0)
		p.future=Vector2.ZERO
		p.erase("style")
		escaped.carrier=-1
		a.body(p,4,escaped,2200)
		if p.action!="brake" or p.get("style")!="plant":return false
	return true

func run():
	if not require(duel_cases(),"过人风格、滑铲、急停与起身时序"):return
	if not require(attribute_cases(),"属性、射速、时钟和手套触点"):return
	app=Host.new()
	root.add_child(app)
	if not require(control_cases(),"带球和同刻受力"):return
	var injured:=sample_report()
	injured.players[6].skill_rule={"live":{"injury_roll_seconds":3}}
	injured.statuses=[{"source":6,"target":8,"kind":"injury","stat":0,"percent":-15,"start":1,"end":5400},
		{"source":6,"target":8,"kind":"down","stat":0,"percent":0,"start":1,"end":4}]
	injured.status_ms=[[1990,5400000],[1990,4990]]
	var actions:=Practice.MatchActions.new()
	actions.build(injured,Practice.DefenseTrack.parse(injured.motion,injured.events))
	for ms in [1989,1990,3210,4989,4990]:
		var index:=actions.track.last[actions.track.times.bsearch(ms,false)-1]
		var state:=Practice.Motion.sample_timed(injured,index,ms/1000.0,actions)
		if not require(state.poses[8].has("roll")== (ms>=1990 and ms<4990),"受伤翻滚区间 %d"%ms):return
	injured.statuses[1].source=5
	if not require(Practice.MatchActions.injury_windows(injured).is_empty(),"不同技能来源不能合成翻滚"):return
	injured.statuses[1].source=6
	injured.players[6].skill_rule.live.erase("injury_roll_seconds")
	if not require(Practice.MatchActions.injury_windows(injured).is_empty(),"旧战报不应新增翻滚"):return
	var data:=sample_report()
	var copy:=data.duplicate(true)
	if not require(Practice.playable(data),"主战报必须通过原校验"):return
	view.render(app,data)
	view.set_process(false)
	var f:=at(600)
	if not require(f.has("camera") and f.poses[8].has("wire"),"真实跑位和镜头尚未接入 Practice"):return
	if not require(f.poses[8].wire==Vector2(564,275) and f.poses[8].target==0 and f.poses[8].role=="press","跨事件路径及目标零"):return
	if not require(at(300).poses[8].wire==Vector2(575,300) and at(900).poses[8].role=="lane" and at(1000).poses[8].role=="","事件权威及相邻半开段"):return
	var distance:float=at(300).poses[8].distance
	for ms in range(300,601,5):
		var p:Dictionary=at(ms).poses[8]
		if not require(p.wire.x>=564 and p.wire.x<=575 and p.wire.y>=275 and p.wire.y<=300 and p.distance>=distance,"分轴限幅和累计行程"):return
		distance=p.distance
	if not require(at(700).poses[9].action=="late" and at(760).poses[10].action=="miss" and at(760).carrier==-1,"迟到、扑空不造球权"):return
	if not require(at(600).poses[11].action=="locked" and at(1350).poses[11].action!="locked" and not view.pitch.draw_order().has(12),"锁定解除和离场"):return
	f=at(999)
	if not require(f.poses[8].action=="jab" and f.poses[8].cell<4 and f.ball_wire.x<535 and f.fx.is_empty(),"同刻末条坐标插值，不能泄露成功"):return
	f=at(1000)
	if not require(f.carrier==-1 and f.shown.kind=="foul" and f.poses[8].action=="pick" and f.poses[8].cell==4 and f.poses[8].event_index==3,"原序号触球和同刻死球"):return
	if not require(f.poses[8].wire==Vector2(540,300) and f.poses[8].contact.distance_to(f.ball_center)<9 and f.sources.size()==4,"触点与羁绊、原生、突破、碰撞并存"):return
	if not require(at(1001).poses[4].action=="down" and at(1800).poses[4].action!="down" and at(1001).carrier==-1,"碰撞和死球恢复"):return
	if not require(at(2000).poses[10].action=="miss" and at(2001).poses[10].action=="stumble" and at(2600).poses[10].action!="stumble","接触后惯性有效区间"):return
	if not require(at(3400).poses[8].action=="block" and at(3400).carrier==-1,"射门封堵不是抢断"):return
	f=at(4600)
	if not require(f.poses[7].action=="save" and f.poses[7].contact.distance_to(f.ball_center)<1,"手套对准真实球心"):return
	if not require(at(7500).poses[8].action!="pick" and at(7500).poses[8].point.distance_to(at(7500).ball)>300,"远距技能不瞬移"):return
	var fixed:=view.score.global_position
	var safe:=Rect2(0,142,1280,479)
	for corner in [Vector2.ZERO,Vector2(1000,0),Vector2(0,600),Vector2(1000,600)]:
		if not require(safe.has_point(Camera.screen(corner,Camera.FULL)),"边线被界面遮挡"):return
	if not require(safe.encloses(Camera.FULL*Rect2(35,246,1211,128)),"两侧球门必须完整可见"):return
	for ms in range(0,8000,17):
		f=at(ms)
		if not require(f.camera==Camera.FULL and view.score.global_position==fixed,"全场相机与比分必须固定"):return
		if not require(safe.has_point(f.ball_center),"固定全场不可丢球 %d"%ms):return
	var first:=at(945).duplicate(true)
	view.toggle_pause()
	for rate in [2,4,0.5,1]:
		view.cycle_speed()
		view.advance(0.1)
		if not require(view.speed==rate and view.pitch.frame==first,"暂停变速"):return
	view.pitch.hints=false
	at(5399999)
	if not require(at(945)==first,"倒带和关提示不得改变身体动作"):return
	view.finish()
	view.replay()
	if not require(at(945)==first and data==copy,"重播不改变战报或采样"):return
	await capture("defense-motion")
	for motion in [null,{"version":9}, {"version":1,"segments":[null]}]:
		var other:=data.duplicate(true)
		other.motion=motion
		if motion==null:other.erase("motion")
		var backup:=Practice.new()
		backup.render(app,other)
		if not require(backup.pitch!=null and not backup.pitch.frame.has("camera"),"可选字段异常不拒绝合法主战报"):return
		backup.free()
	var legacy:=data.duplicate(true)
	legacy.erase("rules")
	legacy.erase("statuses")
	legacy.erase("status_ms")
	legacy.events=[legacy.events[0],legacy.events[-1]]
	var old:=Practice.new()
	old.render(app,legacy)
	if not require(old.pitch!=null and not old.pitch.frame.has("camera"),"秒级战报不解析旁路字段"):return
	old.free()
	var bad:=Practice.new()
	data.events[0].positions.pop_back()
	bad.render(app,data)
	if not require(bad.pitch==null,"主战报非法不能建轨"):return
	bad.free()
	app.free()
	print("PASS: 防守动作")
	quit()
