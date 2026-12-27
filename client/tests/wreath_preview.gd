extends Control

const CutIn=preload("res://skill_cutin.gd")
const Ceremony=preload("res://wreath_ceremony.gd")
const Field=preload("res://wreath_field.gd")
const START:=Field.START
const CONTACT:=Field.CONTACT
const CASTER:=Field.CASTER
const TARGET:=Field.TARGET
const OUTCOMES:=["离场","受伤","倒地"]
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
	return Field.pose(i,t,CASTER,TARGET)

func caption(text:String,y:float,px:int,color:Color):
	draw_string_outline(font,Vector2(0,y),text,HORIZONTAL_ALIGNMENT_CENTER,1280,px,6,Color("101327"))
	draw_string(font,Vector2(0,y),text,HORIZONTAL_ALIGNMENT_CENTER,1280,px,color)

func _draw():
	var t:=field_time
	var hit:=maxf(0,t-START-CONTACT) if holder()==CASTER else t-START-CONTACT
	Field.paint(self,t,CASTER,TARGET,outcome,roll_seconds)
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
