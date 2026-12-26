extends Control

var silver:=false
var elapsed:=0.0

func _ready():
	var clip:=Control.new()
	clip.mouse_filter=MOUSE_FILTER_IGNORE
	clip.clip_contents=true
	clip.position=Vector2(5,5)
	clip.size=Vector2(109,152)
	get_parent().add_child(clip)
	visibility_changed.connect(clip.hide)
	var shine:=TextureRect.new()
	shine.mouse_filter=MOUSE_FILTER_IGNORE
	var gradient:=GradientTexture1D.new()
	gradient.gradient=Gradient.new()
	gradient.gradient.colors=PackedColorArray([Color(1,1,1,0),Color(1,1,1,0.86),Color(1,1,1,0)])
	gradient.gradient.offsets=PackedFloat32Array([0,0.5,1])
	gradient.width=50
	shine.texture=gradient
	shine.size=Vector2(50,240)
	shine.rotation=deg_to_rad(26)
	shine.position=Vector2(-60,-40)
	clip.add_child(shine)
	var sweep:=create_tween()
	sweep.tween_interval(0.09)
	for i in (2 if silver else 1):
		sweep.tween_property(shine,"position:x",225.0,1.0 if silver else 0.78).from(-60.0).set_trans(Tween.TRANS_SINE)
	sweep.tween_callback(clip.queue_free)

func _process(delta:float):
	elapsed+=delta
	queue_redraw()
	if elapsed>=(2.14 if silver else 1.32):set_process(false)

func _draw():
	var edge:=Color("e6f3ff") if silver else Color("ffdc78")
	var pale:=Color.WHITE if silver else Color("fff6c2")
	var t:=minf(1,elapsed/(1.65 if silver else 1.1))
	var center:=size/2
	var burst:=sin(PI*pow(t,0.55))
	draw_set_transform(center,0,Vector2(1.49 if silver else 1.38,1))
	for i in 24:draw_circle(Vector2.ZERO,(124-i*4)*(1+0.14*burst),Color(edge,0.012+0.035*burst))
	for i in 18:
		var angle:=i*TAU/18+t*0.38
		var ray:=Vector2.from_angle(angle)*(85+50*burst)
		draw_colored_polygon(PackedVector2Array([Vector2.ZERO,ray.rotated(-0.02),ray.rotated(0.02)]),Color(edge,burst*0.48))
	draw_set_transform(center)
	for i in (2 if silver else 1):
		var duration:float=[0.8,1.1][i] if silver else 0.55
		var p:=(elapsed-0.28*i)/duration
		if p>0 and p<1:
			draw_arc(Vector2.ZERO,55+71*(1-pow(1-p,2)),0,TAU,96,Color(pale if i==0 else Color("ffe3a0"),sin(p*PI)),2 if silver and i==0 else 1,true)
	for i in (26 if silver else 16):
		var p:=(elapsed-i*(0.044 if silver else 0.028))/0.85
		if p<=0 or p>=1:continue
		var offset:=Vector2.from_angle(i*2.39996)*Vector2(88+i%4*14,106+i%3*7)
		var radius:=(8 if i%3==0 else 4)*sin(PI*p)
		draw_set_transform(center+offset*(0.56+0.61*(1-pow(1-p,2))),0,Vector2(radius,radius*1.4))
		draw_colored_polygon(PackedVector2Array([Vector2.UP,Vector2(0.2,-0.2),Vector2.RIGHT,Vector2(0.2,0.2),Vector2.DOWN,Vector2(-0.2,0.2),Vector2.LEFT,Vector2(-0.2,-0.2)]),Color(pale,sin(PI*p)))
