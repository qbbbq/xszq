extends Control

const CutIn=preload("res://skill_cutin.gd")
const Ceremony=preload("res://wreath_ceremony.gd")
const Art=preload("res://match_art.gd")
const Camera=preload("res://match_camera.gd")
const Aftermath=preload("res://wreath_aftermath.gd")
const START:=1.35
const CONTACT:=0.48
const CASTER:=8
const TARGET:=6
const OUTCOMES:=["离场","受伤","倒地"]
const SPOTS:=[Vector2(145,378),Vector2(260,292),Vector2(311,482),Vector2(490,229),Vector2(463,458),Vector2(552,555),Vector2(640,378),
	Vector2(1132,378),Vector2(740,378),Vector2(985,486),Vector2(938,279),Vector2(782,197),Vector2(846,542),Vector2(654,280)]
var overlay:=CutIn.new()
var font:=SystemFont.new()
var paused:=false
var outcome:=0
var elapsed:=0.0
var field_time:=0.0
var export_movie:=false
var rate:=1.0
var roll_seconds:=3.0 # Standalone example, not a balance default.

func duration() -> float:
	return START+Ceremony.LENGTH+CONTACT+[6.1,roll_seconds+1.1,2.4][outcome]

func holder() -> int:
	return TARGET if field_time+0.000001<START+CONTACT else CASTER

func _ready():
	texture_filter=CanvasItem.TEXTURE_FILTER_NEAREST
	font.font_names=PackedStringArray(["Microsoft YaHei UI","Microsoft YaHei","Noto Sans CJK SC"])
	font.font_weight=700
	add_child(overlay)
	overlay.configure(Ceremony.new(CASTER,TARGET),Ceremony.LENGTH,Ceremony.FADE_IN,Ceremony.FADE_OUT)
	seek(0.0)

func seek(seconds:float):
	elapsed=clampf(seconds,0,duration())
	var after:=overlay.seek(elapsed-START)
	field_time=minf(START,elapsed)+after
	queue_redraw()

func _process(delta:float):
	if paused:return
	var t:=elapsed+delta*rate
	if t>=duration():
		t-=duration()
		outcome=(outcome+1)%OUTCOMES.size()
	seek(t)

func _unhandled_key_input(event:InputEvent):
	if not event is InputEventKey or not event.pressed or event.echo:return
	match event.keycode:
		KEY_ESCAPE:get_tree().quit()
		KEY_SPACE:paused=not paused
		KEY_R:seek(0);paused=false
		KEY_LEFT,KEY_RIGHT:
			paused=true
			seek(elapsed+(0.1 if event.keycode==KEY_RIGHT else -0.1))
		KEY_1,KEY_2,KEY_3:
			outcome=event.keycode-KEY_1
			seek(0)
			paused=false
		KEY_S:rate=0.5 if rate==1 else 1.0
		KEY_MINUS,KEY_EQUAL:
			roll_seconds=clampf(roll_seconds+(1 if event.keycode==KEY_EQUAL else -1),1,5400)
			seek(elapsed)
	queue_redraw()

func pose(i:int,t:float) -> Dictionary:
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
	return {"point":pos,"anchor":pos,"size":size_px,"action":action,"cell":cell,"facing":face,"distance":t*5}

func caption(text:String,y:float,px:int,color:Color):
	draw_string_outline(font,Vector2(0,y),text,HORIZONTAL_ALIGNMENT_CENTER,1280,px,6,Color("101327"))
	draw_string(font,Vector2(0,y),text,HORIZONTAL_ALIGNMENT_CENTER,1280,px,color)

func _draw():
	var t:=field_time
	var hit:=maxf(0,t-START-CONTACT) if holder()==CASTER else t-START-CONTACT
	var f:={"camera":Camera.FULL,"unit":0.625,"poses":[],"second":t,"trail":Vector2.ZERO}
	var order:=range(14)
	for i in 14:f.poses.append(pose(i,t))
	if hit>=0:order.erase(TARGET)
	order.sort_custom(func(a,b):return f.poses[a].point.y<f.poses[b].point.y)
	Art.ground(self,f,order)
	var caster:Vector2=f.poses[CASTER].point
	var victim:Vector2=f.poses[TARGET].point
	if hit>=-CONTACT and hit<0.42:
		var u:=smoothstep(-CONTACT,0.42,hit)
		for k in 16:
			var angle:=k*TAU/16+u*3
			var pos:=caster+Vector2(cos(angle),sin(angle)*0.34)*(24+u*51)
			draw_circle(pos,4,Color(0.91,0.77,1,1-u))
	for i in order:Art.player(self,i,f.poses[i])
	if hit>=0:Aftermath.paint(self,TARGET,victim,hit,outcome,roll_seconds)
	if hit>=0 and hit<0.68:
		var u:=hit/0.68
		for j in 24:
			var r:=Vector2.from_angle(j*TAU/24)*((42+14*(j%4))*sqrt(u))
			var at:=Vector2(675,369)+r+Vector2(-17*u,65*u*u)
			draw_set_transform(at,5*u+j)
			draw_rect(Rect2(-5,-2,10,5),Color(1,0.95,0.78,1-u))
		draw_set_transform(Vector2.ZERO)
	f.ball=victim+Vector2(18+sin(t*14)*3,0) if hit<0 else caster+Vector2(-18-sin(hit*14)*3,0)
	f.ball_center=f.ball-Vector2(0,5)
	Art.ball(self,f)
	draw_rect(Rect2(0,0,1280,118),Color("101222ea"))
	caption("防守技能    ·    罗花圈",55,32,Color("ffe4a5"))
	var message:="蓝方 2 号  ·  逼近持球队员" if hit<0 else "蓝方 2 号  ·  断球"
	if hit>=0:message="蓝方 2 号断球   /   红方 7 号  ·  "+OUTCOMES[outcome]
	if hit>=0 and outcome==1:message+="   翻滚 %.0f 秒"%roll_seconds
	caption(message,96,24,Color.WHITE)
	draw_rect(Rect2(0,647,1280,73),Color("101222"))
	if export_movie:caption("技能演示    /    "+OUTCOMES[outcome]+"分支",692,22,Color("ffe4a5"))
	else:caption("1 离场    2 受伤    3 倒地    − / + 翻滚 %.0f 秒    空格 暂停    ← → 逐步    S 倍速    R 重播    Esc 退出"%roll_seconds,690,19,Color("e4e3f5"))
	if paused:caption("暂停    %.1f 秒"%elapsed,633,18,Color.WHITE)
	draw_rect(Rect2(0,716,1280*elapsed/duration(),4),Color("eac173"))
