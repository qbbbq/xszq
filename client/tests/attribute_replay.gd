extends "res://tests/stadium_mouse.gd"

const Practice=preload("res://practice.gd")
const Motion=preload("res://match_motion.gd")
const Runner=preload("res://runner.gd")
var view:=Practice.new()
var events:=[]

func add(ms:int,kind:String,actor:int,target:int,x:int,y:int,extra:Dictionary={}):
	var positions:=[]
	for i in 14:positions.append([60+145*(i%7),180+220*(i/7)])
	positions[7]=[952,300]
	positions[0]=[48,300]
	positions[6]=[700+mini(ms,2000)/10,300]
	var e:={"second":ms/1000,"kind":kind,"actor":actor,"target":target,"positions":positions,"ball":[x,y],"skill":"","score":[0,0]}
	if ms:e.ms=ms
	e.merge(extra,true)
	events.append(e)

func at(ms:int) -> Dictionary:
	view.elapsed=ms/1000.0
	view.update_frame()
	return view.pitch.frame

func _initialize():run.call_deferred()

func run():
	add(0,"kickoff",4,4,500,300)
	add(0,"pass_start",4,6,500,300,{"aim":[1050,-50]})
	add(600,"pass",4,6,760,300,{"skill":"妙传"})
	add(600,"inertia",9,9,760,300,{"until_ms":1400})
	add(600,"collision",6,10,760,300,{"until_ms":2200})
	add(1000,"shot",6,7,800,300,{"aim":[1000,245],"height":220,"speed":110})
	add(1500,"save",7,6,942,250,{"detail":"spill","direct_save":true,"skill":"神扑"})
	add(1500,"deflect",7,7,942,250)
	add(1900,"loose",7,7,900,300)
	add(2100,"recover",6,6,900,300)
	add(2200,"shot",6,7,905,300,{"rebound":true,"height":20})
	add(2450,"save",7,6,949,340,{"detail":"held"})
	add(6000,"out",7,7,1000,390,{"detail":"goal_line"})
	add(18000,"corner",3,3,1000,600,{"detail":"near"})
	add(18000,"pass_start",3,5,1000,600)
	add(18800,"intercept",8,3,882,355)
	add(20400,"intercept",3,8,842,300,{"skill":"铲断","dribble_skill":"强突"})
	add(20400,"foul",3,8,842,300,{"detail":"direct_free_kick"})
	add(46400,"direct_free_kick",8,8,842,300,{"wall":3})
	add(46400,"shot",8,0,842,300,{"detail":"miss"})
	add(49000,"miss",8,0,0,400)
	add(72000,"goal_kick",0,0,30,300)
	add(80000,"throw_in",9,9,130,0)
	add(90000,"indirect_free_kick",5,5,320,200)
	add(120000,"penalty",13,13,180,300)
	add(120000,"shot",13,0,180,300,{"height":120})
	add(120320,"save",0,13,48,300,{"detail":"held"})
	add(124000,"shot",13,0,170,290,{"height":130})
	add(124360,"save",0,13,42,335,{"detail":"spill"})
	add(2700000,"halftime",0,0,500,300)
	add(5399300,"shot",6,7,880,300)
	add(5399900,"goal",6,7,1000,300,{"score":[1,0]})
	add(5400000,"end",0,0,500,300,{"score":[1,0]})
	var report:={"rules":"attributes-v1: demo","events":events,"players":[],"clubs":["红队","蓝队"],"shots":[3,3],"saves":[2,2],"score":[1,0],
		"incidents":[{"kind":"yellow","player":3,"second":20},{"kind":"second_yellow","player":3,"second":50}],
		"marks":[{"second":1,"actor":8,"target":4}],"statuses":[{"kind":"stun","source":4,"target":11,"stat":0,"start":1,"end":3,"percent":0}]}
	for i in 14:report.players.append({"name":"测试队员%d"%i})
	report.transfers=[{"source":1,"stat":0,"points":[1,0,0,0,0,0,0,0,-1,0,0,0,0,0],"start":1,"end":2}]
	report.transfer_ms=[[1990,2990]]
	if not require(Practice.playable(JSON.parse_string(JSON.stringify(report))),"同毫秒新战报应可播放"):return
	events[4].ms=599
	if not require(not Practice.playable(report),"拒绝时间倒序"):return
	events[4].ms=600
	app=load("res://main.tscn").instantiate()
	app.net.free()
	app.net=preload("res://tests/set_pieces.gd").Wire.new()
	app.music_settings_path=""
	root.add_child(app)
	app.clear(app.page)
	var wire_report:Dictionary=JSON.parse_string(JSON.stringify(report))
	var baseline:=wire_report.duplicate(true)
	view.render(app,wire_report)
	view.set_process(false)
	if not require(view.speed==0.5,"战报默认半速"):return
	view.toggle_pause()
	for label in ["×1","×2","×4","×0.5"]:
		view.cycle_speed()
		var labels:=view.controls.find_children("*","Label",false,false).map(func(c):return c.text)
		if not require(label in labels,"倍速显示期望 %s，实际 %s"%[label,labels]):return
		view.advance(1)
		if not require(view.elapsed==0,"暂停切速不能推进战报"):return
	view.toggle_pause()
	if not require(at(1989).statuses.size()==1 and at(1990).statuses.size()==3 and at(2989).statuses.size()==3 and at(2990).statuses.size()==1,"掠夺精确到毫秒"):return
	var f:=at(300)
	if not require(f.ball.is_equal_approx(Motion.project([630,300])) and f.receiver==6 and f.carrier==-1 and f.poses[6].point.is_equal_approx(Motion.project([730,300])) and f.fx.is_empty(),"传球与接应独立，不预告技能"):return
	f=at(600)
	if not require(f.carrier==6 and f.poses[9].inertia and f.poses[10].down and f.fx.name=="妙传","同毫秒技能与碰撞"):return
	f=at(1250)
	if not require(f.ball.is_equal_approx(Motion.project([871,275])) and f.poses[7].dive>0 and f.statuses.size()>0,"射门按实际接触点插值"):return
	f=at(1500)
	if not require(f.ball==Motion.project([942,250]) and f.carrier==-1 and f.poses[7].hold==0 and not f.poses[9].inertia and f.poses[10].down and "脱手" in view.action.text and "飞身" in view.action.text and f.fx.name=="神扑","脱手不抱球，保留扑救技能"):return
	if not require(Runner.gloves(f.poses[7]).distance_to(f.ball-Vector2(0,8+f.height))<0.1,"手套与实际落点一致"):return
	await capture("spill")
	if not require(view.elapsed==1.5,"脱手截图时钟"):return
	if not require(at(1700).ball.is_equal_approx(Motion.project([921,275])) and at(1900).carrier==-1 and at(2100).carrier==6,"反弹后才回收"):return
	if not require(not at(2200).poses[10].down and "补射" in view.action.text,"倒地到期与补射"):return
	f=at(2450)
	if not require(f.carrier==7 and f.poses[7].hold>0 and "倒地" in view.action.text and "抱稳" in view.action.text,"二次扑救"):return
	await capture("held")
	if not require(view.elapsed==2.45,"抱稳截图时钟"):return
	if not require(at(18000).carrier==-1 and "近点" in view.action.text and "角球" in view.action.text,"角球与出球"):return
	if not require(at(20400).fx.get("name")=="铲断" and "犯规" in view.action.text and "强突" in view.action.text,"同时犯规不吞拦截和突破技能"):return
	if not require(at(20500).yellow.has(3) and at(46400).poses[0].dive==0 and "3人墙" in view.action.text and at(52000).out.has(3),"人墙、射偏与纪律"):return
	if not require(at(80000).carrier==9 and "界外球" in view.action.text and at(90000).carrier==5 and "间接任意球" in view.action.text,"界外球和间接任意球"):return
	if not require(at(120000).carrier==-1 and "点球" in view.action.text and at(120320).poses[0].hold==1 and "正面" in view.action.text,"点球正面扑救"):return
	if not require(at(124360).poses[0].dive>0 and "右侧扑" in view.action.text,"另一侧门将侧扑"):return
	at(52000)
	view.toggle_pause()
	view.advance(10)
	if not require(view.elapsed==52,"暂停"):return
	view.toggle_pause()
	view.cycle_speed()
	view.advance(0.1)
	if not require(view.speed==1 and view.elapsed>52,"半速切回原速"):return
	at(5399899)
	if not require(view.score.text=="0 : 0" and at(5399900).shown.kind=="goal" and view.score.text=="1 : 0","进球前不提前改分"):return
	view.finish()
	if not require(view.index==events.size()-1 and view.score.text=="1 : 0","跳过"):return
	view.replay()
	if not require(view.index==1 and view.speed==0.5 and view.pitch.frame.out.is_empty() and wire_report==baseline,"重播"):return
	view.advance(1.0/60)
	if not require(view.index==1 and view.pitch.frame.receiver==6,"正常播放不可一帧跨过传球"):return
	var first_step:=view.elapsed
	view.replay()
	view.cycle_speed()
	view.advance(1.0/120)
	if not require(is_equal_approx(view.elapsed,first_step),"倍速与采样帧率无关"):return
	view.advance(1.0/120)
	if not require(first_step>0 and is_equal_approx(view.elapsed,first_step*2),"同一传球等时长原速进度应为半速两倍"):return
	view.cycle_speed()
	view.advance(60)
	if not require(view.speed==2 and view.elapsed==5400,"两倍速完整播放"):return
	# Seed 1836534967: the final event was selected just below 5400 seconds.
	view.replay()
	at(5399999)
	if not require(view.index==events.size()-2 and view.summary.get_child_count()==0,"最后一毫秒不能提前结算"):return
	view.elapsed=5399.9999999999945
	view.update_frame()
	if not require(view.index==events.size()-1,"终场浮点边界未选中末事件"):return
	view.advance(1.0/60)
	if not require(view.elapsed==5400 and view.summary.get_child_count()>0 and "90 : 00" in view.clock.text,"末事件再次推进应正常结算"):return
	var summary_count:=view.summary.get_child_count()
	view.advance(1.0/60)
	if not require(view.summary.get_child_count()==summary_count,"终场只结算一次"):return
	var drill:=Practice.new()
	drill.render(app,wire_report,true)
	drill.set_process(false)
	for rate in [1,2,4,1]:
		if not require(drill.speed==rate,"演练倍速循环：%d"%rate):return
		drill.cycle_speed()
	drill.finish()
	drill.replay()
	if not require(drill.speed==1 and drill.elapsed==0,"演练重播恢复原速"):return
	print("attribute replay OK")
	quit()
