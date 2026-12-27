extends RefCounted

const Art=preload("res://match_art.gd")
const Camera=preload("res://match_camera.gd")
const Aftermath=preload("res://wreath_aftermath.gd")
const START:=1.35
const CONTACT:=0.48
const CASTER:=8
const TARGET:=6
const SPOTS:=[Vector2(145,378),Vector2(260,292),Vector2(311,482),Vector2(490,229),Vector2(463,458),Vector2(552,555),Vector2(640,378),
	Vector2(1132,378),Vector2(740,378),Vector2(985,486),Vector2(938,279),Vector2(782,197),Vector2(846,542),Vector2(654,280)]

# Use the original short film's blocking, swapping the two roles into their
# slots and reflecting the pitch for an interception in the opposite direction.
static func slot(i:int,actor:int,other:int) -> int:
	var mirror:=actor<7
	var a:=(actor+7)%14 if mirror else actor
	var b:=(other+7)%14 if mirror else other
	var j:=(i+7)%14 if mirror else i
	if j==a:return CASTER
	if j==b:return TARGET
	if j==CASTER:return a
	if j==TARGET:return b
	return j

static func pose(player:int,t:float,actor:int,other:int) -> Dictionary:
	var i:=slot(player,actor,other)
	var pos:Vector2=SPOTS[i]
	var face:=1 if i<7 else -1
	var action:="jog"
	var cell:=int(t*16+i*5)%12
	var phase:=t-START
	var hit:=phase-CONTACT
	var approach:=clampf(t/(START+CONTACT),0,1)
	var size_px:=1.25
	if i==TARGET:
		pos.x=468+approach*187
		action="carry"
		cell=int(approach*47)%12
	elif i==CASTER:
		pos.x=829-approach*137
		pos.y+=31*(1-approach)
		action="chase"
		if phase>=0:
			action="pick"
			cell=clampi(int(phase/CONTACT*4) if hit<0 else 4+int(hit*16),0,11)
			if hit>0.5:
				action="carry"
				cell=int((hit-0.5)*24)%12
				pos+=Vector2(-327,-104)*smoothstep(0.5,4.6,hit)
				if hit>4.6:action="wait"
	else:
		if i%7==0:action="guard"
		else:pos.x+=face*(minf(t,START+CONTACT)-1)*37-clampf(hit-0.45,0,4)*34
		pos.y+=sin(i+t*1.8)*6
	if actor<7:
		pos.x=1280-pos.x
		face=-face
	return {"point":pos,"anchor":pos,"size":size_px,"action":action,"cell":cell,"facing":face,"distance":t*5}

static func paint(canvas:Control,t:float,actor:int,other:int,outcome:int,roll_seconds:float,style:Dictionary={}) -> void:
	var side:=1.0 if actor>=7 else -1.0
	var hit:=t-START-CONTACT
	if absf(hit)<0.000001:hit=0.0
	var f:={"camera":Camera.FULL,"unit":0.625,"poses":[],"second":t,"trail":Vector2.ZERO}
	var order:=range(14)
	for i in 14:f.poses.append(pose(i,t,actor,other))
	if hit>=0 and outcome>=0:order.erase(other)
	order.sort_custom(func(a,b):return f.poses[a].point.y<f.poses[b].point.y)
	Art.ground(canvas,f,order)
	var caster:Vector2=f.poses[actor].point
	var victim:Vector2=f.poses[other].point
	if hit>=-CONTACT and hit<0.42:
		var u:=smoothstep(-CONTACT,0.42,hit)
		for k in 16:
			var angle:=k*TAU/16+u*3
			var pos:=caster+Vector2(cos(angle),sin(angle)*0.34)*(24+u*51)
			canvas.draw_circle(pos,4,Color(0.91,0.77,1,1-u))
	for i in order:Art.player(canvas,i,f.poses[i])
	if hit>=0 and outcome>=0:Aftermath.paint(canvas,other,victim,hit,outcome,roll_seconds)
	if hit>=0 and hit<0.68:
		var u:=hit/0.68
		var tint:=Color(1,0.95,0.78) if style.is_empty() else Color(style.color).lerp(Color.WHITE,0.25)
		for j in (24 if style.is_empty() else 12+int(style.power)*4):
			var r:=Vector2.from_angle(j*TAU/24)*((42+14*(j%4))*sqrt(u))
			var at:=Vector2(675 if actor>=7 else 605,369)+r+Vector2(-17*u,65*u*u)
			canvas.draw_set_transform(at,5*u+j)
			canvas.draw_rect(Rect2(-5,-2,10,5),Color(tint,1-u))
		canvas.draw_set_transform(Vector2.ZERO)
	f.ball=victim+Vector2(signf(side)*(18+sin(t*14)*3),0) if hit<0 else caster+Vector2(-side*(18+sin(hit*14)*3),0)
	f.ball_center=f.ball-Vector2(0,5)
	Art.ball(canvas,f)
