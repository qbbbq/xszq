extends RefCounted

const Track = preload("res://defense_track.gd")
const Camera = preload("res://match_camera.gd")
const Status = preload("res://match_status.gd")
const KEYS := ["wait","jog","run","start","brake","turn","contain","screen","cut","cover","chase","guard",
	"carry","receive","kick","jab","pick","miss","late","stumble","down","locked","save","block",
	"slide_goal","huddle_goal","punch_goal","arms_goal","pass_kick","pass_trap"]
const GoalScene = preload("res://goal_scene.gd")
const RATE:=7.5
var goals:={}
var timeline:=PackedFloat64Array()
var intervals:={}
# Facing right, relative to the sole. Preparation, impulse, follow-through and
# recovery in match milliseconds, corresponding to cells 0, 4, 8 and 11.
const CLIPS := {
	"receive":{"for":["pass","recover"],"timing":[-180,0,160,300],"tip":Vector2(13,-2),"base":"guard"},
	"kick":{"for":["pass_start","shot"],"timing":[-230,0,140,330],"tip":Vector2(12,-4),"base":"carry"},
	"pick":{"for":["intercept"],"timing":[-210,0,180,370],"tip":Vector2(13,-1),"base":"jab"},
	"jab":{"for":["reach"],"timing":[-210,0,180,370],"tip":Vector2(13,-3),"base":"contain"},
	"miss":{"for":["reach","dribble"],"timing":[-210,0,200,420],"tip":Vector2(14,-2),"base":"jab"},
	"late":{"for":["late"],"timing":[-180,0,170,390],"base":"brake"},
	"block":{"for":["intercept"],"detail":"block","timing":[-160,0,170,320],"tip":Vector2(14,-1),"base":"screen"},
	"save":{"for":["save"],"timing":[-260,0,250,600],"tip":Vector2(18,-15),"base":"guard"}
}
var track: Track
var close_up := false
var cues := []
var cue_times: Array[PackedInt32Array] = []
var seed: int
var rolls:={}
var dribbles:={}
const Profile=preload("res://motion_profile.gd")
var profiles:Array[Profile]=[]

static func shot_height(e:Dictionary) -> float:
	return e.get("height",0)*28/100.0

func build(data:Dictionary, parsed:Dictionary):
	for i in 14:
		var players:Array=data.get("players",[])
		profiles.append(Profile.new(players[i] if i<players.size() and players[i] is Dictionary else {}))
	track=Track.new()
	track.build(data.events,parsed)
	seed=hash(str(data.get("seed",0)))
	rolls=injury_windows(data)
	build_timeline(data.events)
	for i in 14:
		cues.append({})
		cue_times.append(PackedInt32Array())
	# An unlinked reach is a miss, never a new possession or skill.
	for i in track.attempts:
		for a in track.attempts[i]:
			var n := int(a.get("event_index",-1))
			var key := "late" if a.kind=="late" else "miss"
			if n>=0 and data.events[n].kind=="intercept":key="pick"
			cue(i,int(a.ms),key,n)
	for n in data.events.size():
		var e:Dictionary=data.events[n]
		var t := int(e.get("ms",0))
		var i := int(e.actor)
		match e.kind:
			"pass_start","shot":
				cue(i,t,"kick",n)
				if e.kind=="shot":
					var style:=profiles[i].shot_style(int(e.get("speed",0)))
					if not style.is_empty():cues[i][t].finish_style=style
				if e.kind=="pass_start":cues[i][t].pass_pose="pass_kick"
				elif n>0 and data.events[n-1].kind=="direct_free_kick" and data.events[n-1].get("ms",0)==t:cues[i][t].free=true
			"pass":
				cue(int(e.target),t,"receive",n)
				cues[int(e.target)][t].pass_pose="pass_trap"
			"dribble":
				if not profiles[i].duel.is_empty():dribbles[t]=pass_span(t,1,profiles[i].duel_time)
			"recover":cue(i,t,"receive",n)
			"save":
				cue(i,t,"save",n)
				var j := track.times.bsearch(t)
				if j>0:
					var shot:Dictionary=data.events[track.play[j-1]]
					if shot.kind=="shot":
						cues[i][t].height=shot_height(shot)
						var lateral:=absf(float(shot.positions[i][1])-float(e.ball[1]))*Track.METRES.y
						if profiles[i].flying and lateral>=1.5:
							cues[i][t].finish_style="fly"
							cues[i][t].launch_ms=int(shot.ms)
			"intercept":
				if e.get("detail")=="block":cue(i,t,"block",n)
				elif not cues[i].has(t):cue(i,t,"pick",n)
				if e.get("detail")=="tackle" and profiles[i].slide and cues[i].has(t) and cues[i][t].key=="pick":
					cues[i][t].slide=true
	for i in 14:time_clips(i)

# Only a paired injury/down from the same source and instant can be a roll.
# Its actual end may precede the configured duration (refresh or final whistle).
static func injury_windows(data:Dictionary) -> Dictionary:
	var rows:Array=data.get("statuses",[])
	var times:Array=data.get("status_ms",[])
	var injuries:={}
	var windows:={}
	for i in rows.size():
		var row:Dictionary=rows[i]
		if row.kind!="injury":continue
		var rule=data.players[int(row.source)].get("skill_rule")
		if not rule is Dictionary or not rule.get("live") is Dictionary:continue
		var seconds=rule.live.get("injury_roll_seconds",0)
		if not Track.whole(seconds,5400) or seconds==0:continue
		var start:=int(Status.span(times,i,row)[0])
		injuries[Vector3i(row.source,row.target,start)]=true
	for i in rows.size():
		var row:Dictionary=rows[i]
		if row.kind!="down":continue
		var interval:=Status.span(times,i,row)
		if injuries.has(Vector3i(row.source,row.target,interval[0])):
			var id:=int(row.target)
			if not windows.has(id):windows[id]=[]
			windows[id].append(interval)
	return windows

# Budget screen time by the distance runners and the ball actually travel.
# Same-ms rows share a single instant, including kickoff and its first pass.
func build_timeline(events:Array):
	timeline.resize(events.size())
	var total:=0.0
	for j in track.times.size()-1:
		var start:=track.times[j]
		var stop:=track.times[j+1]
		var e:Dictionary=events[track.play[j]]
		var far:=0.0
		var legs:=PackedFloat64Array([0.0])
		# A defender may sprint, then hold position for most of a long possession.
		# Keep exact event endpoints but spend more frames on the moving part.
		var sections:=clampi((stop-start)/1000,1,24) if e.kind in ["pass","recover","intercept","dribble"] else 1
		for k in sections:
			var a:=start+(stop-start)*k/sections
			var b:=start+(stop-start)*(k+1)/sections
			var longest:=0.0
			for path in track.paths:
				longest=maxf(longest,path.distance_at(b)-path.distance_at(a))
			far+=longest
			legs.append(far)
		if sections>1 and far>0:
			for k in range(1,sections+1):legs[k]=lerpf(float(k)/sections,legs[k]/far,0.75)
			intervals[track.last[j]]=legs
		var distance:=((track.balls[j+1]-track.balls[j])*Track.METRES).length()
		var duration:=0.14+far/13.0
		if e.kind=="pass_start":duration=maxf(duration,0.24+distance/36.0)
		if e.kind=="shot" and e.get("speed",0)>0:
			# Server speed is km/h. Keep the original ms endpoints and a readable minimum.
			var flight:=distance/clampf(float(e.speed)/3.6,8.0,55.0)
			duration=maxf(duration,0.20+flight)
		elif e.kind in ["shot","deflect"]:duration=maxf(duration,0.30+distance/39.0)
		if e.kind=="goal":
			goals[j]=GoalScene.new(track,j,events,seed,profiles[int(e.actor)].signature)
			duration=5.0 if goals[j].restart else 2.5
		total+=duration
		for n in range(track.last[j]+1,track.last[j+1]+1):timeline[n]=total
	for n in timeline.size():timeline[n]*=5400.0/total
	timeline[-1]=5400.0

# Express anticipation and follow-through in viewing time, not the much longer
# simulation clock of the previous possession.
func pass_span(t:int, side:int, seconds:float) -> int:
	var j:=track.times.bsearch(t)
	var k:=j+side
	if k<0 or k>=track.times.size():return 0
	var duration:=absf(timeline[track.last[k]]-timeline[track.last[j]])/RATE
	var part:=minf(0.48,seconds/duration)
	var row:=track.last[mini(j,k)]
	var fraction:=progress(row,part,false) if side>0 else 1.0-progress(row,1.0-part,false)
	return roundi(absi(track.times[k]-t)*minf(0.48,fraction))

func progress(index:int,t:float,to_screen:bool) -> float:
	if not intervals.has(index):return t
	var legs:PackedFloat64Array=intervals[index]
	var count:=legs.size()-1
	if to_screen:
		var i:=clampi(floori(t*count),0,count-1)
		return lerpf(legs[i],legs[i+1],t*count-i)
	var i:=clampi(legs.bsearch(t,false)-1,0,count-1)
	return (i+inverse_lerp(legs[i],legs[i+1],t))/count

func time_clips(i:int):
	var sorted:Array=cues[i].keys()
	sorted.sort()
	cue_times[i]=PackedInt32Array(sorted)
	for j in sorted.size():
		var t:int=sorted[j]
		var c:Dictionary=cues[i][t]
		var marks:Array=CLIPS[c.key].timing
		var lower := Track.HALF if t>=Track.HALF else 0
		var upper := lower+Track.HALF
		if j>0:lower=maxi(lower,(sorted[j-1]+t+1)/2)
		if j+1<sorted.size():upper=mini(upper,(t+sorted[j+1]+1)/2)
		var profile:=profiles[i]
		var key:String="free" if c.get("free",false) else c.get("pass_pose",c.key)
		var prepare:float=1.0+profile.prep.get(key,0.0)
		var recover:float=1.0+profile.recovery.get(key,0.0)
		# A short flight can be briefer than the keeper’s usual wind-up.
		if c.has("launch_ms"):lower=maxi(lower,c.launch_ms)
		c.start=maxi(lower,t+roundi(marks[0]*prepare))
		c.end=mini(upper,t+roundi(marks[3]*recover))
		c.follow=mini(t+marks[2],t+maxi(1,(c.end-t)*2/3))
		if c.has("pass_pose"):
			c.start=maxi(lower,t-pass_span(t,-1,0.17*prepare))
			c.end=mini(upper,t+pass_span(t,1,0.21*recover))
			c.follow=t+maxi(1,(c.end-t)/2)

func cue(i:int, t:int, key:String, n:int):
	var pos := track.paths[i].at(t)
	var delta := track.ball(t)-pos
	# Skill range is not leg length. A distant cast still gets a source layer.
	if key=="pick" and (delta*Track.METRES).length()>1.55:return
	var look := delta.x
	if key=="kick":look=track.ball(t+120).x-track.ball(t).x
	elif key in ["save","receive"] or absf(look)<2:look=track.ball(t-120).x-pos.x
	var face := signf(look) if absf(look)>1 else (1.0 if i<7 else -1.0)
	cues[i][t]={"key":key,"at":t,"event_index":n,"face":face}

func active_cue(i:int, now:int) -> Dictionary:
	var times := cue_times[i]
	var right := times.bsearch(now,false)
	for j in [right-1,right]:
		if j<0 or j>=times.size():continue
		var c:Dictionary=cues[i][times[j]]
		if now>=c.start and now<c.end:return c
	return {}

static func clip_cell(c:Dictionary, now:int) -> int:
	if now<c.at:return 4*(now-c.start)/(c.at-c.start)
	if now<c.follow:return 4+4*(now-c.at)/(c.follow-c.at)
	return 8+4*(now-c.follow)/(c.end-c.follow)

func movement(p:Dictionary, i:int, f:Dictionary, now:int) -> String:
	var past:Vector2=p.past
	var future:Vector2=p.future
	var v := (past+future)/0.28
	var speed := v.length()
	var target:Vector2=f.poses[p.target].wire if p.target>=0 and not f.out.has(p.target) else f.ball_wire
	var face := 1.0 if i<7 else -1.0
	if absf(target.x-p.wire.x)>2:face=signf(target.x-p.wire.x)
	p.facing=signf(v.x) if absf(v.x)>0.32 else face
	var phase := (seed+i*137)%120
	var profile:=profiles[i]
	p.cell=posmod(floori(p.distance*12.0/profile.stride)+phase,12)
	if speed>0.16:
		p.lean=(profile.lean+profile.loss(now)*0.48)*smoothstep(0.16,4.0,speed)
	if past.length()>0.14 and future.length()>0.14 and past.normalized().dot(future.normalized())<0.1:
		p.cell=clampi(roundi(11*past.length()/(past.length()+future.length())),0,11)
		return "turn" if past.dot(future)<0 else "cut"
	if past.length()>0.28 and future.length()<past.length()*0.42:
		p.cell=clampi(roundi(9*(1-future.length()/past.length())),0,11)
		return "brake"
	if future.length()>0.28 and past.length()<future.length()*0.42:
		p.cell=clampi(roundi(14*past.length()/future.length()),0,6)
		return "start"
	if speed<0.16:
		p.cell=posmod(now/125+phase,12)
		p.facing=face
	if f.carrier==i and speed>=0.16:return "carry"
	match p.role:
		"press":
			if ((target-p.wire)*Track.METRES).length()<2.65 or speed<1.2:
				p.facing=face
				return "contain"
		"lane":
			if speed<1.35:
				p.facing=face
				return "screen"
			if absf(v.y)>1.0 and absf(v.x)>0.5:return "cut"
		"cover":
			if speed>=0.16:return "cover"
		"recover_run":
			if speed>2.5:return "chase"
	if speed<0.16:return "guard" if i%7==0 or p.role!="" or i==f.receiver else "wait"
	return "run" if speed>=3.4 else "jog"

func body(p:Dictionary, i:int, f:Dictionary, now:int):
	p.action=movement(p,i,f,now)
	var c := active_cue(i,now)
	var impact:bool=not c.is_empty() and now==c.at
	var constrained:bool=p.locked or p.down or p.inertia or f.out.has(i)
	if constrained and not (impact and p.force_start==now and not p.locked and not f.out.has(i)):
		p.action="down" if p.down else ("stumble" if p.inertia and not p.locked else "locked")
		p.cell=clampi((now-p.force_start)*12/maxi(1,p.force_end-p.force_start),0,11) if p.inertia else now/150%12
		p.role=""
		var duration:=mini(profiles[i].rise_ms,(p.force_end-p.force_start)/2)
		if p.down and not p.locked and not f.out.has(i) and p.get("collision",false) and duration>0 and now>=p.force_end-duration:
			p.style="rise"
			p.style_cell=clampi(12*(now-p.force_end+duration)/duration,0,11)
		return
	var unit:float=f.unit
	if i==f.carrier and p.point.distance_to(f.ball)<12*unit:
		p.anchor.x-=p.facing*(15+profiles[i].touch*sin(p.distance*TAU/profiles[i].stride))*unit
	if c.is_empty():
		var profile:=profiles[i]
		if i==f.carrier and f.shown.kind=="dribble" and not profile.duel.is_empty():
			var at:=int(f.shown.get("ms",0))
			var span:=int(dribbles.get(at,0))
			if now>=at and now<at+span:
				p.style=profile.duel
				p.style_cell=clampi((now-at)*12/span,0,11)
		elif p.action in ["brake","cut","turn"] and profile.rise_ms>0:
			p.style="plant"
			p.style_cell=clampi(roundi(p.cell*(1.0+0.32*profile.plant)),0,11)
		return
	p.action=c.get("pass_pose",c.key)
	if now<c.at and c.key in ["pick","miss"]:p.action="jab"
	p.facing=c.face
	p.cell=clip_cell(c,now)
	if c.has("finish_style"):p.style=c.finish_style
	if now>=c.at and c.get("slide",false):p.style="slide"
	p.event_index=c.event_index if now>=c.at else -1
	if c.key in ["late","miss"]:return
	var tip:Vector2=CLIPS[c.key].tip
	var scale:Vector2=Vector2(p.facing,1)*p.size
	var ball := Camera.screen(track.ball(c.at),f.camera)
	var sole := Camera.screen(track.paths[i].at(c.at),f.camera)
	var hand:bool=c.key=="save"
	var dest := ball-Vector2(0,8+c.get("height",0.0))*unit
	if not hand:dest-=Vector2(5*p.facing,-2)*unit
	var correction := dest-sole-tip*scale
	var weight := smoothstep(c.start,c.at,now) if now<c.at else 1-smoothstep(c.at,c.end,now)
	p.anchor=p.anchor.lerp(p.point+correction.limit_length((85 if hand else 56)*unit),weight)
	p.contact=p.anchor+tip*scale

func sample(f:Dictionary, events:Array, now:int, drift:Dictionary, force:Dictionary):
	f.camera=Camera.close_up(track,now) if close_up else Camera.FULL
	# Slightly enlarge the wide-view sprites for legibility. All body and ball
	# offsets share this scale; pitch coordinates stay at native resolution.
	var unit:=1.0 if close_up else 0.625
	f.unit=unit
	f.ball_wire=track.ball(now)
	f.ball=Camera.screen(f.ball_wire,f.camera)
	var j := track.times.bsearch(now,false)-1
	var t := int(track.times[j])
	var next := mini(j+1,track.times.size()-1)
	var delta := Camera.screen(track.balls[next],f.camera)-Camera.screen(track.balls[j],f.camera)
	f.height=0.0
	f.trail=Vector2.ZERO
	var e:Dictionary=events[track.play[j]]
	if e.kind in ["pass_start","shot","deflect"]:
		f.height=sin(PI*f.action_progress)*minf(27,delta.length()*0.052/unit)
		if e.kind=="shot":f.height+=shot_height(e)*f.action_progress
		var length:=40.0
		if e.kind=="shot" and e.get("speed",0)>0:
			length=clampf(e.speed*0.46,16,78)
		f.trail=delta.normalized()*minf(length*unit,delta.length()*f.action_progress)
	if f.shown.kind=="save" and next>j:
		var prev:Dictionary=events[track.play[maxi(0,j-1)]]
		if prev.kind=="shot":f.height+=shot_height(prev)*(1-smoothstep(t,mini(t+600,track.times[next]),now))
	f.ball_center=f.ball-Vector2(0,8+f.height)*unit
	var locks:={}
	for s in f.statuses:
		if s.kind in Status.LOCKS or s.kind=="stun":locks[int(s.target)]=true
	for i in 14:
		var p:=track.sample(i,now)
		p.point=Camera.screen(p.wire,f.camera)
		p.anchor=p.point
		p.size=Camera.ZOOM*unit*(0.91+p.wire.y*0.000375)
		p.locked=locks.has(i)
		p.down=f.down.has(i)
		p.inertia=drift.has(i)
		if p.down:p.collision=force.get(i,{}).get("kind")=="collision"
		p.force_start=force.get(i,{}).get("ms",-1)
		p.force_end=force.get(i,{}).get("until_ms",0)
		if f.carrier==i and (p.locked or p.down or p.inertia):f.carrier=-1
		f.poses.append(p)
	for i in 14:body(f.poses[i],i,f,now)
	for i in rolls:
		if not f.down.has(i) or f.out.has(i):continue
		for window in rolls[i]:
			if window[0]<=now and now<window[1]:
				f.poses[i].roll=Vector2((now-window[0])/1000.0,(window[1]-window[0])/1000.0)
	if goals.has(j):goals[j].sample(f,track,j,now)
