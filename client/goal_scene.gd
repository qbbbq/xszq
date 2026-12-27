extends RefCounted

const Track = preload("res://defense_track.gd")
const Camera = preload("res://match_camera.gd")
const STYLES := ["slide_goal","huddle_goal","punch_goal","arms_goal"]
var restart:=false
var kicker:=-1
var scorer:int
var style:String
var friends:Array[int]=[]
var center:Vector2

func _init(track:Track,j:int,events:Array,seed:int,signature:String=""):
	var goal:Dictionary=events[track.play[j]]
	scorer=int(goal.actor)
	# Draw once per goal from the report seed. Seeking never consumes randomness.
	style=STYLES[posmod(hash([seed,track.times[j],scorer]),STYLES.size())]
	if signature in STYLES:style=signature
	for n in range(track.last[j]+1,track.last[j+1]+1):
		if events[n].kind=="kickoff":
			restart=true
			kicker=int(events[n].actor)
	var start:=track.paths[scorer].at(track.times[j])
	var dir:=1 if scorer<7 else -1
	center=(start+Vector2(dir*62,32 if start.y<300 else -32)).clamp(Vector2(65,65),Vector2(935,535))
	if style in ["slide_goal","huddle_goal"]:
		var side:=scorer/7*7
		for i in range(side+1,side+7):
			if i!=scorer:friends.append(i)
		friends.sort_custom(func(a,b):return track.paths[a].at(track.times[j]).distance_to(center)<track.paths[b].at(track.times[j]).distance_to(center))

func sample(f:Dictionary,track:Track,j:int,now:int):
	var start:=track.times[j]
	var stop:=track.times[j+1]
	var u:=(now-start)/float(stop-start)
	var party:=u/0.50 if restart else u
	f.returning=restart and party>=1.0
	f.ready=restart and u>=0.87
	if f.ready:f.focus=kicker
	# Dead ball: stay in the net during the celebration, then reset at the spot.
	f.ball_wire=track.balls[j+1] if restart and u>=0.63 else track.balls[j]
	f.ball=Camera.screen(f.ball_wire,f.camera)
	f.ball_center=f.ball-Vector2(0,8*f.unit)
	var group:Array[int]=[]
	for i in friends:
		var mate:Dictionary=f.poses[i]
		if not (f.out.has(i) or mate.locked or mate.down or mate.inertia):group.append(i)
		if group.size()==3:break
	for i in 14:
		var p:Dictionary=f.poses[i]
		if f.out.has(i) or p.locked or p.down or p.inertia:continue
		var a:=track.paths[i].at(start)
		var b:=track.paths[i].at(stop)
		var pos:=a
		var slot:=group.find(i)
		var actor:=i==scorer or slot>=0
		var return_start:=0.50 if actor else 0.12+0.012*(i%7)
		var travel:=0.0
		if actor:
			var target:=center
			if slot>=0:target+= [Vector2(-33,9),Vector2(33,9),Vector2(0,-29)][slot]
			var arrive:=0.52 if slot>=0 else (0.45 if style=="slide_goal" else 0.16)
			pos=a.lerp(target,smoothstep(0.0,arrive,party))
			travel=((pos-a)*Track.METRES).length()
			p.facing=signf(target.x-a.x) if target.x!=a.x else (1 if i<7 else -1)
			p.action="run"
			p.cell=int(travel*12/2.65)%12
			if party>=0.52 and not group.is_empty():
				p.action="huddle_goal"
				p.facing=1 if slot==0 else -1
				p.cell=clampi(int((party-0.52)*25),0,11)
			elif i==scorer and (party>=0.16 or style=="slide_goal"):
				p.action=style
				var phase:=party/0.52 if style=="slide_goal" else (party-0.16)/0.84
				p.cell=clampi(int(phase*12),0,11)
		else:
			p.action="wait"
			p.cell=int(u*24+i)%12
		if restart and u>=return_start:
			var origin:=pos
			pos=origin.lerp(b,smoothstep(return_start,0.87,u))
			travel+=((pos-origin)*Track.METRES).length()
			p.facing=signf(b.x-origin.x) if absf(b.x-origin.x)>1 and not f.ready else (1 if i<7 else -1)
			if not f.ready and origin.distance_to(b)>3:
				p.action="run" if actor else "jog"
				p.cell=int(travel*12/2.65)%12
			elif p.action!="pass_kick":
				p.action="wait"
				p.cell=int(u*24+i)%12
		var offset:Vector2=p.anchor-p.point if p.action=="pass_kick" else Vector2.ZERO
		p.wire=pos
		p.point=Camera.screen(pos,f.camera)
		p.anchor=p.point+offset
		p.size=Camera.ZOOM*f.unit*(0.91+pos.y*0.000375)
