extends Control

const Plan=preload("res://skill_plan.gd")
const Art=preload("res://match_art.gd")
const Camera=preload("res://match_camera.gd")
const Ceremony=preload("res://wreath_ceremony.gd")
const CutIn=preload("res://skill_cutin.gd")
const Effects=preload("res://skill_film_fx.gd")
const SPOTS:=[Vector2(145,360),Vector2(260,282),Vector2(311,482),Vector2(450,229),Vector2(408,458),Vector2(552,555),Vector2(515,344),
	Vector2(1132,360),Vector2(786,348),Vector2(985,486),Vector2(938,279),Vector2(782,197),Vector2(846,542),Vector2(770,456)]
var plan:Dictionary={}
var caster:=8
var target:=6
var duration:=0
var cursor:=0.0
var scene_index:=0
var phase:=0.0
var overlay:=CutIn.new()
var live:=false
var impact_at:=0.0
var flight_ms:=420.0
var contact:=0.0
var title_font:=FontVariation.new()

func _init():
	add_child(overlay)
	hide()

func _ready():
	mouse_filter=MOUSE_FILTER_IGNORE
	texture_filter=CanvasItem.TEXTURE_FILTER_NEAREST
	size=Vector2(1280,648 if live else 720)
	clip_contents=true
	title_font.base_font=get_theme_default_font()
	title_font.variation_embolden=0.7

func start(data:Dictionary,actor:int,other:int) -> bool:
	var length:=Plan.length_ms(data)
	if not length or actor<0 or actor>=14 or other<0 or other>=14 or actor==other:return false
	plan=data
	caster=actor
	target=other
	duration=length
	var enemy:=target if target/7!=caster/7 else (8 if caster<7 else 6)
	impact_at=duration-float(plan.scenes.back().ms)
	flight_ms=420.0
	var offset:=0.0
	for part in plan.scenes:
		if part.kind=="wreath":overlay.configure(Ceremony.new(caster,enemy),Ceremony.LENGTH,Ceremony.FADE_IN,Ceremony.FADE_OUT)
		# Launch inside the first fire shot, not after the flames have ended.
		if part.kind=="fire" and plan.trigger in ["shot","pass"] and offset<impact_at:
			impact_at=offset+part.ms*0.16
			flight_ms=part.ms*0.8
		if part.kind=="impact":impact_at=minf(impact_at,offset+part.ms*0.24)
		offset+=part.ms
	seek(0)
	return true

func seek(ms:float):
	if plan.is_empty():return
	cursor=clampf(ms,0,duration)
	var local:=cursor
	scene_index=0
	while scene_index<plan.scenes.size()-1 and local>=plan.scenes[scene_index].ms:
		local-=plan.scenes[scene_index].ms
		scene_index+=1
	var scene:Dictionary=plan.scenes[scene_index]
	phase=local/float(scene.ms)
	contact=smoothstep(impact_at-175,impact_at+285,cursor)
	if scene.kind=="wreath":overlay.seek(phase*Ceremony.LENGTH)
	else:overlay.hide()
	visible=not live or cursor<duration
	if live:modulate.a=smoothstep(0,115,cursor)*(1-smoothstep(duration-190,duration,cursor))
	queue_redraw()

func pose(i:int,cam:Transform2D,unit:float,approach:float,leave:float) -> Dictionary:
	var side:=1 if caster<7 else -1
	var face:=1 if i<7 else -1
	var pos:Vector2=SPOTS[i]
	var action:="guard" if i%7==0 else "jog"
	var cell:=int(cursor*0.015+i*5)%12
	pos.y+=sin(i+cursor*0.003)*5
	pos.x+=face*24*(approach+leave-1)
	var trigger:String=plan.trigger
	if i==caster:
		pos=Vector2(640-side*(175-112*approach-35*contact),402)
		action="chase" if trigger in ["intercept","mark"] else ("guard" if trigger=="save" else "carry")
		if cursor>=impact_at-175:
			action={"intercept":"pick","mark":"contain","pass":"pass_kick","shot":"kick","save":"save","dribble":"cut"}[trigger]
			cell=clampi(roundi(contact*11),0,11)
		if trigger in ["dribble","intercept"]:
			pos+=Vector2(side*121,-37)*leave
			if leave>0.28:action="carry";cell=int(cursor*0.021)%12
	elif i==target:
		pos=Vector2(640+side*(159-109*approach-19*contact),400)
		if trigger in ["pass","shot","save"]:pos.x+=side*(130+40*leave)
		action="carry" if trigger in ["intercept","save"] else ("guard" if trigger=="shot" else "contain")
		if trigger=="pass":action="pass_trap" if leave>0.5 else "run"
		if cursor>=impact_at and trigger in ["intercept","dribble"]:
			action="stumble" if cursor<impact_at+185 else "down"
			cell=clampi(int((cursor-impact_at)*0.035),0,11)
			pos.x+=side*contact*23
	var at:=cam*pos
	return {"point":at,"anchor":at,"action":action,"cell":cell,"size":unit*Camera.ZOOM,"facing":face,"distance":cursor*0.004}

func _draw():
	if plan.is_empty():return
	var s:Dictionary=plan.scenes[scene_index]
	var color:=Color(s.color)
	var t:=cursor/1000
	var approach:=smoothstep(0,plan.scenes.front().ms,cursor)
	var leave:=smoothstep(duration-plan.scenes.back().ms,duration,cursor)
	var close:=smoothstep(0,plan.scenes.front().ms+240,cursor)*(1-leave)
	var zoom:=lerpf(1,Camera.ZOOM+0.32,close)
	var shake:Vector2=Vector2(sin(t*94),cos(t*76))*s.power*2.4*sin(PI*phase) if s.kind=="impact" else Vector2.ZERO
	var cam:=Transform2D(0,Vector2.ONE*zoom,0,Vector2(640,354)-Vector2(640,354)*zoom+shake+Camera.FULL.origin*(1-close))
	var f:={"camera":cam,"unit":zoom/Camera.ZOOM,"poses":[],"second":t,"trail":Vector2.ZERO}
	var order:=range(14)
	for i in order:f.poses.append(pose(i,cam,f.unit,approach,leave))
	order.sort_custom(func(a,b):return f.poses[a].point.y<f.poses[b].point.y)
	draw_rect(Rect2(0,0,1280,720),Color("09162b"))
	Art.ground(self,f,order)
	var a:Vector2=f.poses[caster].point
	var b:Vector2=f.poses[target].point
	for i in order:
		if i!=caster and i!=target:Art.player(self,i,f.poses[i])
	draw_rect(Rect2(0,0,1280,720),Color("040c23",close*(0.39+0.045*s.power)))
	var side:=1.0 if caster<7 else -1.0
	if s.kind=="wind":Effects.wind(self,a,side,phase,color,int(s.power),false)
	else:Effects.paint(self,s,a,b,phase,t,color)
	Art.player(self,target,f.poses[target])
	Art.player(self,caster,f.poses[caster])
	var foot:=Vector2(14*zoom*f.poses[caster].facing,0)
	if s.kind=="wind":Effects.wind(self,a,side,phase,color,int(s.power),true)
	var direction:=Vector2(side,0)
	var arc:=0.0
	f.ball=a+foot
	match plan.trigger:
		"intercept":f.ball=(b-foot).lerp(a+foot,contact)
		"mark":f.ball=b-foot
		"save":
			f.ball=(b-foot).lerp(a+foot,approach*0.67+0.33*contact)
			arc=contact*20*zoom
		"pass","shot":
			var fly:=smoothstep(impact_at,impact_at+flight_ms,cursor)
			direction=b-a-foot*2-Vector2(0,PI*cos(PI*fly)*36*zoom)
			f.ball=(a+foot).lerp(b-foot,fly)
			arc=sin(PI*fly)*36*zoom
			f.trail=foot*3*sin(PI*fly)
	f.ball_center=f.ball-Vector2(0,5*zoom+arc)
	if s.kind=="fire":Effects.fire(self,f.ball_center,direction,phase,color,int(s.power))
	Art.ball(self,f)
	var caption:String=s.text.strip_edges()
	var ink:=Color("08152c")
	var accent:=color.lerp(Color.WHITE,0.4)
	draw_rect(Rect2(0,0,1280,84),Color("07152bf5"))
	draw_rect(Rect2(0,82,1280,2),Color(accent,0.75))
	var px:=mini(40,floori(1120.0/maxi(plan.name.length(),1)))
	draw_string_outline(title_font,Vector2(0,57),plan.name,HORIZONTAL_ALIGNMENT_CENTER,1280,px,6,ink)
	draw_string(title_font,Vector2(0,57),plan.name,HORIZONTAL_ALIGNMENT_CENTER,1280,px,Color("fff1be"))
	if not caption.is_empty():
		draw_string_outline(title_font,Vector2(0,607),caption,HORIZONTAL_ALIGNMENT_CENTER,1280,30,8,ink)
		draw_string(title_font,Vector2(0,607),caption,HORIZONTAL_ALIGNMENT_CENTER,1280,30,Color.WHITE)
	if not live:
		draw_rect(Rect2(0,646,1280,74),Color("08162cf8"))
		var line:="%02d  /  %02d      ·      %s"%[scene_index+1,plan.scenes.size(),{"approach":"接近","focus":"特写","wreath":"花圈过场","wolf":"狼影","lightning":"雷电","impact":"命中","aura":"气场","shockwave":"冲击波","wind":"旋风","fire":"火焰","return":"回场"}[s.kind]]
		draw_string(title_font,Vector2(44,692),line,HORIZONTAL_ALIGNMENT_LEFT,550,22,accent)
		draw_string(title_font,Vector2(660,692),"%.2f   /   %.2f  s"%[t,duration/1000.0],HORIZONTAL_ALIGNMENT_RIGHT,576,22,Color.WHITE)
		draw_rect(Rect2(0,715,1280*cursor/duration,5),accent)
