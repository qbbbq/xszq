extends RefCounted

const Profile=preload("res://motion_profile.gd")
const Track=preload("res://defense_track.gd")
const RATE=preload("res://match_actions.gd").RATE
const LIMIT=8

static func point(p:Array) -> Vector2:
	return Vector2(p[0],p[1])*Track.METRES

static func describe(shot:Dictionary,result:Dictionary,players:Array) -> Dictionary:
	var goal:bool=result.kind=="goal"
	var origin:=point(shot.ball)
	var net:=Vector2(60 if int(shot.actor)<7 else 0,20)
	if goal:net.x=60 if result.ball[0]>500 else 0
	var distance:=origin.distance_to(net)
	var speed:=int(shot.get("speed",0))
	var label:="进球" if goal else "门将扑救"
	var actor:=int(shot.actor if goal else result.actor)
	var attrs=players[actor].get("attributes",{})
	var bias:=Profile.rating_bias(attrs,"shooting" if goal else "reaction") if attrs is Dictionary else 0.0
	if not goal:
		var offset:=absf(point(shot.positions[actor]).y-point(result.ball).y)
		if offset>=1.5:label="侧扑救险"
		elif speed>=100:label="化解重炮"
	elif shot.get("rebound",false):label="补射破门"
	elif distance>=18 and speed>=95:label="世界波"
	elif distance>=18:label="远射破门"
	elif distance<=13 and shot.get("detail","")!="wall":
		var opponents:=7 if int(shot.actor)<7 else 0
		var crowd:=0
		var clear:=true
		for i in range(opponents+1,opponents+7):
			var p:=point(shot.positions[i])
			if p.distance_to(origin)<4:crowd+=1
			if p.distance_to(Geometry2D.get_closest_point_to_segment(p,origin,net))<2.5:clear=false
		if crowd>=2:label="门前混战"
		elif clear:label="单刀破门"
	return {"label":label,"weight":(1000 if goal else 0)+(100 if label not in ["进球","门将扑救"] else 0)+mini(speed,200),
		"slow":clampf(0.64-0.18*bias,0.47,0.82),"speed":speed}

# Select once at full time. All bounds use the existing non-linear display clock.
static func build(data:Dictionary,times:PackedFloat64Array) -> Array:
	var candidates:=[]
	var shot:=-1
	var floor_time:=0.0
	var set_piece:=false
	for i in data.events.size():
		var e:Dictionary=data.events[i]
		match e.kind:
			"kickoff","halftime":
				floor_time=times[i]
				shot=-1
				set_piece=false
			"penalty","direct_free_kick":
				set_piece=true
				shot=-1
			"bond","collision","inertia":continue
			"shot":shot=i
			"goal","save":
				if shot<0:continue
				var strike:Dictionary=data.events[shot]
				var start:=maxf(floor_time,times[shot]-1.6*RATE)
				var stop:=minf(times[-1],times[i]+(3.6 if e.kind=="goal" else 1.1)*RATE)
				var j:int=i+1
				while j<times.size() and times[j]<=times[i]:j+=1
				if j<times.size():stop=minf(stop,times[j])
				if stop>start and times[i]>times[shot] and int(e.actor)==int(strike.actor if e.kind=="goal" else strike.target):
					var clip:=describe(strike,e,data.players)
					if set_piece and e.kind=="goal":clip.label="定位球破门"
					clip.merge({"start":start,"stop":stop,"kick":times[shot],"impact":times[i],"goal":e.kind=="goal"})
					candidates.append(clip)
				shot=-1
				set_piece=false
			_:
				shot=-1
				set_piece=false
	candidates.sort_custom(func(a,b):return a.weight>b.weight if a.weight!=b.weight else a.kick<b.kick)
	var selected:=[]
	for c in candidates:
		if selected.any(func(other):return absf(other.impact-c.impact)<1.7*RATE):continue
		selected.append(c)
		if selected.size()==LIMIT:break
	selected.sort_custom(func(a,b):return a.kick<b.kick)
	return selected