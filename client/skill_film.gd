extends Control

const Plan=preload("res://skill_plan.gd")
const Art=preload("res://match_art.gd")
const Camera=preload("res://match_camera.gd")
const Ceremony=preload("res://wreath_ceremony.gd")
const CutIn=preload("res://skill_cutin.gd")
const Effects=preload("res://skill_film_fx.gd")
const Field=preload("res://wreath_field.gd")
const Aftermath=preload("res://wreath_aftermath.gd")
const TAIL_SECONDS:={"exit":6.1,"injury":4.1,"down":2.4}
const TAIL_INDEX:={"exit":0,"injury":1,"down":2}
const TAIL_LABEL:={"exit":"伤退","injury":"受伤","down":"倒地"}
const SPOTS:=[Vector2(145,360),Vector2(260,282),Vector2(311,482),Vector2(450,229),Vector2(408,458),Vector2(552,555),Vector2(515,344),
	Vector2(1132,360),Vector2(786,348),Vector2(985,486),Vector2(938,279),Vector2(782,197),Vector2(846,542),Vector2(770,456)]
const Sweep=preload("res://skill_sweep.gd")
const Morph=preload("res://skill_ball_form.gd")
var morph:Morph
var sweep:Sweep
var plan:Dictionary={}
var caster:=8
var target:=6
var duration:=0
var common_ms:=0
var outcome:=""
var short_opening:=false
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

func start(data:Dictionary,actor:int,other:int,result:String="",players:Array=[]) -> bool:
	var length:=Plan.length_ms(data)
	if not length or actor<0 or actor>=14 or other<0 or other>=14 or actor==other:return false
	if result!="" and (not data.has("outcomes") or result not in Plan.OUTCOMES):return false
	var use_sweep:bool=data.scenes.any(func(part):return part.kind=="sweep")
	if use_sweep and (actor/7==other/7 or result=="exit"):return false
	sweep=null
	morph=null
	if use_sweep:
		sweep=Sweep.new();sweep.setup(data,actor,other,players)
	plan=data
	caster=actor
	target=other
	common_ms=length
	outcome=result
	duration=length+(int(plan.outcomes[result].ms) if result!="" else 0)
	short_opening=plan.has("outcomes") and plan.trigger=="intercept" and plan.scenes.size()==3 and plan.scenes[1].kind=="wreath" and caster/7!=target/7
	var enemy:=target if target/7!=caster/7 else (8 if caster<7 else 6)
	impact_at=common_ms-float(plan.scenes.back().ms)
	flight_ms=420.0
	var offset:=0.0
	for part in plan.scenes:
		if part.kind=="wreath":overlay.configure(Ceremony.new(caster,enemy),Ceremony.LENGTH,Ceremony.FADE_IN,Ceremony.FADE_OUT)
		# Launch inside the first fire shot, not after the flames have ended.
		if part.kind=="fire" and plan.trigger in ["shot","pass"] and offset<impact_at:
			impact_at=offset+part.ms*0.16
			flight_ms=part.ms*0.8
		if part.kind=="impact":impact_at=minf(impact_at,offset+part.ms*0.24)
		if part.kind=="morph":
			morph=Morph.new();morph.setup(part,offset,caster,players)
		offset+=part.ms
	if morph!=null:impact_at=morph.kick;flight_ms=morph.flight
	seek(0)
	return true

func seek(ms:float):
	if plan.is_empty():return
	cursor=clampf(ms,0,duration)
	var local:=minf(cursor,common_ms)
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
		if not plan.has("outcomes") and cursor>=impact_at and trigger in ["intercept","dribble"]:
			action="stumble" if cursor<impact_at+185 else "down"
			cell=clampi(int((cursor-impact_at)*0.035),0,11)
			pos.x+=side*contact*23
	var at:=cam*pos
	return {"point":at,"anchor":at,"action":action,"cell":cell,"size":unit*Camera.ZOOM,"facing":face,"distance":cursor*0.004}

func in_tail() -> bool:
	return outcome!="" and cursor>=common_ms

func tail_time() -> float:
	if not in_tail():return 0.0
	return (cursor-common_ms)/(duration-common_ms)*float(TAIL_SECONDS[outcome])

# Keep the film's original 1.35s run-up, frozen field during the bow and
# 0.48s tackle. Edited scenes rescale these phases, not the match clock.
func wreath_time() -> float:
	if scene_index==0:return Field.START*phase
	if scene_index==1:return Field.START
	return Field.START+Field.CONTACT*phase+tail_time()

func _draw():
	if plan.is_empty():return
	var s:Dictionary=plan.scenes[scene_index]
	var style:Dictionary=plan.outcomes[outcome] if in_tail() else s
	var color:=Color(style.color)
	var t:=cursor/1000
	if sweep!=null:
		sweep.paint(self,self,s)
	elif short_opening:
		Field.paint(self,wreath_time(),caster,target,TAIL_INDEX[outcome] if in_tail() else -1,3.0,style if in_tail() else {})
	else:
		draw_action(s,t,Color(s.color))
	draw_labels(s,style,color,t)

func draw_action(s:Dictionary,t:float,color:Color):
	var approach:=smoothstep(0,plan.scenes.front().ms,cursor)
	var leave:=smoothstep(common_ms-plan.scenes.back().ms,common_ms,cursor)
	var close:=smoothstep(0,plan.scenes.front().ms+240,cursor)*(1-leave)
	var zoom:=lerpf(1,Camera.ZOOM+0.32,close)
	var shake:Vector2=Vector2(sin(t*94),cos(t*76))*s.power*2.4*sin(PI*phase) if s.kind=="impact" else Vector2.ZERO
	var cam:=Transform2D(0,Vector2.ONE*zoom,0,Vector2(640,354)-Vector2(640,354)*zoom+shake+Camera.FULL.origin*(1-close))
	if morph!=null:cam=morph.camera(close);zoom=cam.x.x
	var f:={"camera":cam,"unit":zoom/Camera.ZOOM,"poses":[],"second":t,"trail":Vector2.ZERO}
	var order:=range(14)
	for i in order:f.poses.append(pose(i,cam,f.unit,approach,leave))
	if morph!=null:
		morph.place(f.poses[caster],true,cam,approach,cursor)
		morph.place(f.poses[target],false,cam,approach,cursor)
	order.sort_custom(func(a,b):return f.poses[a].point.y<f.poses[b].point.y)
	draw_rect(Rect2(0,0,1280,720),Color("09162b"))
	if in_tail():order.erase(target)
	Art.ground(self,f,order)
	var a:Vector2=f.poses[caster].point
	var b:Vector2=f.poses[target].point
	for i in order:
		if i!=caster and i!=target:Art.player(self,i,f.poses[i])
	draw_rect(Rect2(0,0,1280,720),Color("040c23",close*(0.39+0.045*s.power)))
	var side:=1.0 if caster<7 else -1.0
	if s.kind=="wind":Effects.wind(self,a,side,phase,color,int(s.power),false)
	else:Effects.paint(self,s,a,b,phase,t,color)
	if in_tail():
		var style:Dictionary=plan.outcomes[outcome]
		var hit:=tail_time()
		if hit<0.5:
			var u:=hit*2.0
			draw_arc(b,20+u*(35+style.power*6),0,TAU,64,Color(Color(style.color),1-u),2+style.power,true)
		Aftermath.paint(self,target,b,hit,TAIL_INDEX[outcome],3.0)
	else:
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
	if morph!=null:
		var u:=morph.travel(cursor)
		f.ball=(a+foot).lerp(b-foot,u);f.trail=foot*2*sin(PI*u)
		arc=sin(PI*u)*float(morph.form.arc)+morph.growth(cursor)*float(morph.form.size)*0.68
	f.ball_center=f.ball-Vector2(0,5*zoom+arc)
	if s.kind=="fire":Effects.fire(self,f.ball_center,direction,phase,color,int(s.power))
	if s.kind=="morph":morph.paint(self,f,cursor,color,int(s.power))
	else:Art.ball(self,f)

func draw_labels(s:Dictionary,style:Dictionary,color:Color,t:float):
	var caption:String=style.text.strip_edges()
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
		var line:="%02d  /  %02d      ·      %s"%[scene_index+1,plan.scenes.size(),{"approach":"接近","focus":"特写","wreath":"花圈过场","wolf":"狼影","lightning":"雷电","impact":"命中","aura":"气场","shockwave":"冲击波","wind":"旋风","morph":"足球变形","sweep":"横扫刀光","fire":"火焰","return":"回场"}[s.kind]]
		if in_tail():line="结果    ·    "+TAIL_LABEL[outcome]+"    /    强度 %d"%style.power
		draw_string(title_font,Vector2(44,692),line,HORIZONTAL_ALIGNMENT_LEFT,550,22,accent)
		# Keep the clock on a fixed glyph grid. No per-frame text shaping /
		# cache turnover when dragging the scrubber or capturing every frame.
		var clock:="%.2f  /  %.2f s"%[t,duration/1000.0]
		for j in clock.length():
			if clock[j]!=" ":draw_char(title_font,Vector2(1236-(clock.length()-j)*14,692),clock[j],22,Color.WHITE)
		draw_rect(Rect2(0,715,1280*cursor/duration,5),accent)
