extends RefCounted

const Runner = preload("res://runner.gd")
const Status = preload("res://match_status.gd")
const Actions = preload("res://match_actions.gd")
const BALL_CENTER = 8.0
# 战报事件通常是动作结束帧，shot 是球路中点，4 比赛秒后才有结果。
# 球路、姿势和解说只采样比赛时钟，不积累渲染帧状态。
const PASS_RELEASE = 0.20
const KEEPER_RELEASE = 0.48
const CHARGE_START = 0.42
const SHOT_RELEASE = 0.69
const ARRIVAL = 0.96

# 触球前后分别采样，保证射门与短传都在战报离脚时准确落到第 25 列。
static func kick_frame(swing:float,shooting:bool) -> int:
	if swing<0:
		var start:=Runner.FIRST_KICK if shooting else 21
		var span:=0.27 if shooting else 0.14
		return roundi(lerpf(start,Runner.CONTACT,clampf(1+swing/span,0,1)))
	return roundi(lerpf(Runner.CONTACT,31,clampf(swing/0.20,0,1)))

# 与 tools/pitch_art.py 的四个边角和球门共用同一透视投影。
static func project(pos:Array) -> Vector2:
	var v:float=pos[1]/600.0
	return Vector2(640+(pos[0]/1000.0-0.5)*(1010+144*v),171+445*v)

const RESTARTS=["kickoff","penalty","direct_free_kick","indirect_free_kick","corner","goal_kick","throw_in"]

static func between(a:Array,b:Array,t:float) -> Vector2:
	return project([lerpf(a[0],b[0],t),lerpf(a[1],b[1],t)])

# The last event owns the coordinates. Fold simultaneous actions in wire order,
# and reconstruct short-lived effects on seek rather than mutating the report.
static func sample_timed(report:Dictionary,index:int,second:float,actions:Actions=null) -> Dictionary:
	var events:Array=report.events
	var a:Dictionary=events[index]
	var b:Dictionary=events[mini(index+1,events.size()-1)]
	var start:=int(a.get("ms",0))
	var now:=second*1000.0+0.000001
	var t:=clampf((now-start)/maxf(1,b.get("ms",0)-start),0,1)
	var state:=Status.sample(report.get("statuses",[]),second,start/1000.0,report.get("incidents",[]),report)
	state.merge({"shown":a,"second":second,"action_progress":t,"poses":[],"ball":between(a.ball,b.ball,t),"height":0.0,
		"carrier":-1,"receiver":-1,"focus":-1,"trail":Vector2.ZERO,"restart":{},"save_style":"","timed":true})
	var drift:={}
	var force:={}
	if actions:state.sources=[]
	var first:=index
	while first>0 and events[first-1].get("ms",0)>=mini(start, floori(now)-3000):first-=1
	var save:Dictionary={}
	var shot:Dictionary={}
	for j in range(first,index+1):
		var e:Dictionary=events[j]
		if e.get("until_ms",0)>now:
			if e.kind=="inertia":drift[int(e.actor)]=true
			if e.kind=="collision":state.down[int(e.target)]=true
			if e.kind in ["inertia","collision"]:force[int(e.actor if e.kind=="inertia" else e.target)]=e
		if actions and now-e.get("ms",0)<500:
			var origin := {"index":j,"age":floori(now)-int(e.get("ms",0)),"spot":Vector2(e.ball[0],e.ball[1])}
			if e.get("dribble_skill","")!="":state.sources.append(origin.merged({"actor":int(e.target),"kind":"dribble","name":e.dribble_skill}))
			if e.skill!="" or e.kind=="collision":state.sources.append(origin.merged({"actor":int(e.actor),"kind":e.kind,"name":e.skill}))
		if e.get("ms",0)!=start:continue
		# A bond announces a buff, not a native cast or a change of possession.
		if e.kind=="bond":
			if not state.has("bonds"):state.bonds=[]
			state.bonds.append(e.skill)
			var target:=" → %d号"%(int(e.target)%7+1) if e.detail=="duo" else ""
			state.notices.append("%s%d号 羁绊【%s】%s"%["红" if e.actor<7 else "蓝",int(e.actor)%7+1,e.skill,target])
			continue
		if e.skill!="":state.cast=e
		if e.get("dribble_skill","")!="":state.duel=e
		if e.kind=="deflect" and e.get("detail")=="skill_rebound":state.notices.append("技能补射回传 · %d号接应"%[int(e.target)%7+1])
		if e.kind in RESTARTS and j<index:state.restart=e
		if e.kind=="save":
			save=e
			if j>0 and events[j-1].kind=="shot":shot=events[j-1]
		if e.kind in ["inertia","collision"]:continue
		if e.kind!="deflect" or state.shown.kind not in ["intercept","save","miss"]:state.shown=e
		match e.kind:
			"pass":state.carrier=int(e.target)
			"pass_start":
				state.receiver=int(e.target)
				state.carrier=-1
			"save":state.carrier=-1 if e.get("detail")=="spill" else int(e.actor)
			"shot","miss","deflect","loose","out","foul","goal","halftime","end":state.carrier=-1
			_:state.carrier=int(e.actor)
	var shown:Dictionary=state.shown
	if state.out.has(state.carrier) or state.down.has(state.carrier) or drift.has(state.carrier):state.carrier=-1
	if state.out.has(state.receiver):state.receiver=-1
	if shown.kind not in ["halftime","end"] and not state.out.has(int(shown.actor)):state.focus=int(shown.actor)
	if a.kind=="shot" and b.kind=="save":
		shot=a
		save=b
	if actions:
		if save:
			var pos:=actions.track.times.bsearch(start)
			if pos>0 and int(save.get("ms",0))==start:shot=events[actions.track.play[pos-1]]
			state.save_style=keeper_style(save,shot)
		actions.sample(state,events,floori(now),drift,force)
	else:base_poses(state,a,b,t,second,drift,shot,save)
	for i in report.get("marks",[]).size():
		var mark:Dictionary=report.marks[i]
		var at:=Status.instant(report.get("mark_ms",[]),i,mark)/1000.0
		if at<=second and second<at+3:
			state.notices.append("%s%d号 盯防 %d号"%["红" if mark.actor<7 else "蓝",int(mark.actor)%7+1,int(mark.target)%7+1])
	return state

static func base_poses(state:Dictionary,a:Dictionary,b:Dictionary,t:float,second:float,drift:Dictionary,shot:Dictionary,save:Dictionary):
	var delta:Vector2=project(b.ball)-project(a.ball)
	if a.kind in ["shot","pass_start","deflect"]:
		state.height=sin(t*PI)*minf(20,delta.length()*0.06)
		state.trail=delta.normalized()*minf(36,delta.length()*t)
		if a.kind=="shot":state.height+=t*a.get("height",0)*0.14
	for i in 14:
		var from:=project(a.positions[i])
		var to:=project(b.positions[i])
		var locked:bool=state.down.has(i) or state.recover.get(i,0)>second
		var moving:=not locked and from.distance_to(to)>4 and not drift.has(i)
		var phase:=floori(second*1.25+i)%24
		var pose:={"point":between(a.positions[i],b.positions[i],t),"down":state.down.has(i),"inertia":drift.has(i),
			"facing":1.0 if i<7 else -1.0,"sprite":Runner.RUN_COLUMNS[phase] if moving else Runner.IDLE,
			"foot_offset":0.0,"dive":0.0,"hold":0.0}
		if absf(to.x-from.x)>4:pose.facing=signf(to.x-from.x)
		if i==state.carrier:
			pose.foot_offset=11.5
			if not moving:pose.sprite=Runner.TRAP
		if not locked and a.kind in ["shot","pass_start"] and i==a.actor and t<0.7:
			pose.sprite=kick_frame(t*0.3,a.kind=="shot")
			pose.foot_offset=14.5*(1-smoothstep(0.3,0.7,t))
			if delta.x!=0:pose.facing=signf(delta.x)
		if save and i==save.actor:
			keeper(state,pose,save,shot,t,a.kind=="shot",a.kind=="deflect")
		state.poses.append(pose)

static func keeper_style(save:Dictionary,shot:Dictionary) -> String:
	var height:=int(shot.get("height",0))
	var side:=signf(save.ball[1]-300) if absf(save.ball[1]-300)>18 else 0.0
	var direction:="左" if side<0 else ("右" if side>0 else "正面")
	var style:="飞身扑救" if height>162 else ("倒地扑救" if height<81 else ("侧扑" if side else "扑救"))
	return direction+style

static func keeper(state:Dictionary,pose:Dictionary,save:Dictionary,shot:Dictionary,t:float,incoming:bool,deflected:bool):
	var height:=int(shot.get("height",0))
	var side:=signf(save.ball[1]-300) if absf(save.ball[1]-300)>18 else 0.0
	state.save_style=keeper_style(save,shot)
	var amount:=smoothstep(0,1,t) if incoming else 1-smoothstep(0.12,0.65,t)
	if not incoming:
		state.height+=height*0.14*(1-t if deflected else amount)
		if not deflected and save.get("detail")=="held":pose.hold=amount
	if amount<=0:return
	pose.facing=1.0 if save.actor<7 else -1.0
	pose.foot_offset=0.0
	pose.dive=amount*(1.0 if height<81 else (0.78 if height>162 else (0.52 if side else 0.0)))
	pose.sprite=Runner.DIVE if pose.dive else Runner.CATCH
	pose.tilt=side*pose.facing*amount*0.48
	var contact:=project(save.ball)-Vector2(0,BALL_CENTER+height*0.14)
	pose.point+=(contact-Runner.gloves(pose))*amount

static func sample(a:Dictionary,b:Dictionary,second:float,intervals:Array=[],incidents:Array=[]) -> Dictionary:
	var state:=Status.sample(intervals,second,a.second,incidents)
	var clock:float=(second-a.second)/maxf(1,b.second-a.second)
	var t:=clock
	var owner:=int(a.target if a.kind=="pass" else a.actor)
	if b.get("rebound",false):owner=int(b.actor)
	# 关键帧对抗在结束时结算。中途起身者只能用余下时间完成动作。
	if b.kind in ["shot","dribble"] and state.recover.has(owner):
		var start_time:float=state.recover[owner]
		t=maxf(0,(second-start_time)/maxf(1,b.second-start_time))
	var dead:bool=a.kind in ["goal","end","halftime","miss"] and not b.get("rebound",false)
	var reset:bool=b.kind=="kickoff" and t>=0.86
	var release:=KEEPER_RELEASE if a.kind=="save" else PASS_RELEASE
	if b.kind=="shot":release=SHOT_RELEASE
	var start:=project(a.ball)
	var finish:=project(b.ball)
	state.merge({"shown":a,"second":second,"action_progress":t,"poses":[],"ball":start,"height":0.0,
		"carrier":-1 if dead or a.kind=="shot" else owner,"receiver":-1,
		"focus":-1 if reset or a.kind in ["end","halftime","miss"] else owner,"trail":Vector2.ZERO})
	for i in 14:
		var from:=project(a.positions[i])
		var to:=project(b.positions[i])
		var progress:=clock
		var recovery:float=state.recover.get(i,a.second)
		if b.kind=="kickoff":progress=1.0 if reset else 0.0
		else:
			if i==owner and b.kind in ["pass","intercept"]:progress=inverse_lerp(release,1.0,maxf(t,release))
			elif b.kind=="pass" and i==b.target:progress=minf(1,t/ARRIVAL)
			if recovery>a.second:
				var resume:=maxf(0,(second-recovery)/maxf(1,b.second-recovery))
				progress=minf(progress,resume)
		var moving:=from.distance_to(to)>5 and progress>0 and progress<1
		var facing:=1.0 if i<7 else -1.0
		if moving and absf(to.x-from.x)>8:facing=signf(to.x-from.x)
		var phase:=second*0.32+i
		var running:=moving and second>=recovery
		var pose:={"point":from.lerp(to,progress),"down":state.down.has(i),"facing":facing,"stride":sin(phase)*5 if running else 0.0,
			"sprite":Runner.RUN_COLUMNS[floori(phase/TAU*24)%24] if running else Runner.IDLE,"foot_offset":0.0,
			"kick":0.0,"receive":0.0,"dive":0.0,"hold":0.0}
		if i==owner and not dead and a.kind!="shot" and not pose.down and (b.kind=="dribble" or t<release):
			if not running:pose.sprite=Runner.TRAP
			pose.foot_offset=11.5
		if i==owner and b.kind=="shot" and t>=release+0.2:
			# 图集内部已完成随摆。到收脚结束才允许整个身体回到战报站位。
			pose.foot_offset=14.5*(1.0-smoothstep(release+0.2,1.0,t))
		elif i==owner and b.kind in ["shot","pass","intercept"] and t<release+0.2:
			if finish.x!=start.x:pose.facing=signf(finish.x-start.x)
			var swing:=t-release
			if a.kind=="save" and swing<0:swing*=2.0
			pose.kick=-smoothstep(-0.18,-0.08,swing)+2*smoothstep(-0.06,0.01,swing)-smoothstep(0.04,0.2,swing)
			if not pose.down and swing>=(-0.27 if b.kind=="shot" else -0.14):
				pose.sprite=kick_frame(swing,b.kind=="shot")
				pose.foot_offset=14.5 if b.kind=="shot" else lerpf(14.5,0,smoothstep(0.085,0.20,swing))
		if b.kind=="pass" and i==b.target and t>0.62:
			if start.x!=finish.x:pose.facing=signf(start.x-finish.x)
			pose.receive=smoothstep(0.62,0.88,t)*(1-smoothstep(0.92,1.0,t))
			if not pose.down:
				pose.foot_offset=11.5*smoothstep(0.72,0.94,t)
				if t>=0.87:pose.sprite=Runner.TRAP
		# 无论射中还是被扑，门将都向来球伸手，结果帧后才抱住球或起身。
		if b.kind=="shot" and i==b.target:pose.dive=0.5*smoothstep(0.8,1.0,t)
		if a.kind=="shot" and i==a.target:
			pose.dive=0.5*(1-smoothstep(0,0.35,t)) if b.kind=="miss" else 0.5+0.5*t
		if (a.kind=="save" and i==owner) or (a.kind=="goal" and i==a.target):
			pose.dive=1-smoothstep(0.22,0.35,t)
			if a.kind=="save":pose.hold=1-smoothstep(0.32,0.39,t)
		if pose.dive>0 and state.statuses.any(func(s):return s.target==i and s.kind=="confuse_lock"):
			pose.dive=0.0
		if pose.dive>0 or pose.hold>0:
			pose.facing=1.0 if i<7 else -1.0
			pose.foot_offset=0.0
			pose.sprite=Runner.CATCH if pose.hold>0 else Runner.DIVE
		# 战报门将坐标是接触点。后移倒地姿势的脚部支点，让手套接住原球路，近射也不倒飞。
		if pose.dive>0:
			pose.point+=Vector2(-pose.facing*Runner.DIVE_REACH,Runner.DIVE_HEIGHT-BALL_CENTER)*pose.dive
		state.poses.append(pose)
	if state.out.has(owner):
		state.carrier=-1
		state.focus=-1
	if a.kind=="shot" and b.kind=="intercept":
		state.ball=start.lerp(finish,t)
		state.height=14*cos(t*PI/2)
		return state
	if dead:
		if reset:state.ball=finish
		return state
	match b.kind:
		"pass","intercept":
			var arrival:=ARRIVAL if b.kind=="pass" and not state.recover.has(int(b.target)) else 1.0
			var flight:=clampf(inverse_lerp(release,arrival,t),0,1)
			state.ball=start.lerp(finish,flight)
			state.height=sin(flight*PI)*minf(25,start.distance_to(finish)*0.09)
			if t>=release:state.carrier=-1
			if b.kind=="intercept" and t>=release:
				# 战报没有记录被断前的意图，不能推断传球目标或提前宣布拦截。
				state.shown={"kind":"release","actor":owner,"skill":""}
			if b.kind=="pass" and t>=release:
				state.shown=b
				state.receiver=int(b.target)
				if t>=arrival:
					state.carrier=int(b.target)
					state.focus=state.carrier
					state.receiver=-1
		"dribble":
			if t>=0.12:state.shown=b
			var tap:=absf(sin(t*TAU*2))
			state.ball=state.poses[owner].point+(finish-start).normalized()*tap*12
			state.height=tap*4
		"shot","save","goal","miss":
			var shooting:bool=b.kind=="shot"
			# 进入射门准备后即结束上一动作的解说和技能，不提前显示射门结果。
			if shooting and t>=CHARGE_START:state.shown={"kind":"prepare","actor":owner,"skill":""}
			var flight:=maxf(0,inverse_lerp(release,1.0,t)) if shooting else t
			# 球离脚后立即前进，不让随摆的鞋尖追上慢启动的球。
			if shooting:flight=flight*(2.0-flight)
			state.ball=start.lerp(finish,flight)
			state.height=14*(sin(flight*PI/2) if shooting else cos(flight*PI/2))
			if not shooting or t>=release:
				state.carrier=-1
				state.shown=b if shooting else a
				state.trail=(finish-start).normalized()*minf(38,start.distance_to(finish)*(flight if shooting else 1.0))
	return state
