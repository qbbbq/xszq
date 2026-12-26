extends Control

const R = preload("res://roster.gd")
const Card = preload("res://web_player_card.gd")
const DURATION = 1.4
var progress:=0.0

static func play(app,result:Dictionary):
	if not result.has_all(["card_id", "level"]):return
	var instance:=R.find(app.team.cards,"id",result.card_id)
	if instance.is_empty() or instance.level!=result.level:return
	var fx:=new()
	fx.name="EnhanceEffect"
	app.place(app.notice,fx,640,243,0,0)
	var version:Dictionary=app.version(instance)
	var face:=Card.new()
	app.place(fx,face,-37.5,-33.5,75,67)
	face.pivot_offset=face.size/2
	face.render(version,R.profile_for(app.team.get("version_profiles",{}),version.id),true)
	var banner:Panel=app.box(fx,-182,77,364,51,Color("291907f5"),Color("ffd96d"),22)
	app.center(banner,"★  强化成功   +%d → +%d  ★"%[result.level-1,result.level],0,0,364,51,24,Color("ffe597"),true)
	var tween:=fx.create_tween().set_parallel()
	tween.tween_method(fx.advance,0.0,1.0,DURATION)
	tween.tween_property(face,"scale",Vector2.ONE*1.95,0.32).set_trans(Tween.TRANS_BACK).set_ease(Tween.EASE_OUT)
	tween.tween_property(face,"scale",Vector2.ONE*1.55,0.35).set_delay(0.32)
	tween.tween_property(face,"modulate",Color.WHITE,0.48).from(Color(2.6,2.2,1.4))
	tween.tween_property(banner,"modulate:a",1.0,0.18).from(0.0).set_delay(0.12)
	tween.tween_property(fx,"modulate:a",0.0,0.28).set_delay(DURATION-0.28)
	tween.chain().tween_callback(fx.queue_free)

func advance(value:float):
	progress=value
	queue_redraw()

func _draw():
	var burst:=1.0-pow(1.0-progress,4.0)
	for i in range(14,0,-1):
		draw_circle(Vector2.ZERO,(55+7*i)*burst,Color(1,0.69,0.08,0.09*(1-progress)))
	for i in 22:
		var angle:=i*TAU/22
		var pos:=Vector2(cos(angle),sin(angle)*0.76)*(55+burst*(55+i%4*21))
		var radius:=(6+i%3*3)*sin(PI*pow(progress,0.65))
		var points:=PackedVector2Array()
		for j in 8:
			points.append(pos+Vector2.RIGHT.rotated(j*PI/4+progress)*(radius if j%2==0 else radius*0.26))
		if radius>0.1:draw_colored_polygon(points,Color("ffda56") if i%2 else Color("fff6c0"))
