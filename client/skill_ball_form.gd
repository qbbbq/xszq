extends RefCounted

# A renderer, never a second simulation: contact and the shot's outcome come
# from the match. The whole projection is a function of the seek cursor.
const Art=preload("res://match_art.gd")
const Camera=preload("res://match_camera.gd")
const INK:=Color("372339")
const EYES:=[[-58,-24,6],[-28,-48,4],[23,-37,7],[53,-18,4],[72,11,6],[29,31,5],[-18,19,7],[-50,39,4],[-77,9,4],[6,52,3],[8,-6,3]]
const SHAPES:=["potato","watermelon","meteor","star","custom"]
const PARTS:=["oval","box","diamond","triangle","star"]
var form:Dictionary
var start:=0.0
var span:=0.0
var kick:=0.0
var flight:=0.0
var side:=1.0
var outline:=PackedVector2Array()

func setup(scene:Dictionary,offset:float,actor:int,players:Array):
	form=scene.form;start=offset;span=scene.ms;side=1.0 if actor<7 else -1.0
	var skill:=100.0
	if actor<players.size() and players[actor] is Dictionary:
		var attrs=players[actor].get("attributes",{})
		if attrs is Dictionary and (attrs.get("shooting") is float or attrs.get("shooting") is int):skill=clampf(attrs.shooting,1,240)
	kick=start+span*0.14
	flight=span*clampf(0.68-(skill-100)*0.00085,0.58,0.74)
	for i in 64:
		var a:=TAU*i/64.0
		var r:=1.0+0.036*sin(3*a+0.3)+0.048*cos(4*a+1.6)+0.018*cos(7*a)
		outline.append(Vector2(cos(a)*103,sin(a)*71)*r)

func camera(close:float) -> Transform2D:
	var z:=lerpf(1.0,1.55,close)
	return Transform2D(0,Vector2.ONE*z,0,Vector2(1280*(1-z) if side>0 else 0,52*(1-close)+352*(1-z)))

func place(p:Dictionary,actor:bool,cam:Transform2D,approach:float,ms:float):
	var pos:=Vector2(640+side*(18-70*(1-approach)),406) if actor else Vector2(640+side*488,359)
	p.point=cam*pos;p.anchor=p.point
	if actor and ms>=kick-180:
		p.action="kick";p.cell=clampi(roundi((ms-kick+180)*11/430),0,11)
	elif not actor:p.action="guard";p.cell=int(ms*0.009)%12

func travel(ms:float) -> float:
	var u:=clampf((ms-kick)/flight,0,1)
	return u*(1.24-0.24*u)
func growth(ms:float) -> float:
	return smoothstep(0,0.21,(ms-kick)/flight)*(1.0-smoothstep(0.84,1.12,(ms-kick)/flight))

static func oval(c:Control,at:Vector2,rx:float,ry:float,col:Color,angle:float=0):
	var v:=PackedVector2Array()
	for i in 24:v.append(at+(Vector2.from_angle(TAU*i/24)*Vector2(rx,ry)).rotated(angle))
	c.draw_colored_polygon(v,col)

static func polygon(c:Control,shape:String,at:Vector2,half:Vector2,turn:float,col:Color):
	if shape=="oval":oval(c,at,half.x,half.y,col,turn);return
	var pts:=PackedVector2Array()
	if shape=="box":
		for v in [Vector2(-1,-1),Vector2(1,-1),Vector2(1,1),Vector2(-1,1)]:pts.append(at+(v*half).rotated(turn))
	else:
		var n:=10 if shape=="star" else (3 if shape=="triangle" else 4)
		for i in n:
			var r:=0.48 if n==10 and i%2 else 1.0
			pts.append(at+(Vector2.from_angle(-PI/2+TAU*i/n)*half*r).rotated(turn))
	c.draw_colored_polygon(pts,col)

func potato(c:Control,col:Color):
	var shadow:=col.darkened(0.42).lerp(Color("913e18"),0.3)
	c.draw_colored_polygon(outline,INK)
	c.draw_colored_polygon(Transform2D(0,Vector2(0.955,0.935),0,Vector2.ZERO)*outline,shadow)
	c.draw_colored_polygon(Transform2D(0,Vector2(0.90,0.818),0,Vector2(-3,-7))*outline,col)
	c.draw_colored_polygon(Transform2D(0,Vector2(0.8,0.63),0,Vector2(-8,-16))*outline,col.lightened(0.15))
	oval(c,Vector2(-36,-38),27,7,col.lightened(0.6),-0.24)
	oval(c,Vector2(0,-48),7,3,col.lightened(0.65))
	for eye in EYES:
		var v:=Vector2(eye[0],eye[1]);var r:=float(eye[2]);var turn:=sin(v.x)*0.6
		oval(c,v+Vector2(0,2),r*1.12,r*0.84,col.lightened(0.42),turn)
		oval(c,v,r,r*0.76,shadow,turn)
		oval(c,v+Vector2(0,-1),r*0.55,r*0.4,INK.lerp(shadow,0.36),turn)
	for i in 27:
		var a:=i*2.39996;var d:=sqrt((i+1)/28.0)
		c.draw_circle(Vector2(cos(a)*90,sin(a)*62)*d,1.0+(i%4)*0.4,Color(shadow,0.48))

func draw_form(c:Control,col:Color):
	match form.shape:
		"potato":potato(c,col)
		"watermelon":
			oval(c,Vector2.ZERO,99,84,INK);oval(c,Vector2.ZERO,94,79,col)
			for i in range(-2,3):
				var points:=PackedVector2Array()
				for j in 21:
					var t:=j/10.0-1;points.append(Vector2(i*(38-23*t*t)+3*sin(j*2.3),t*(74-absf(i)*5)))
				c.draw_polyline(points,col.darkened(0.55),8,true)
			oval(c,Vector2(-31,-48),23,6,Color("ffffffad"),-0.4)
		"star":
			polygon(c,"star",Vector2.ZERO,Vector2.ONE*106,0,INK);polygon(c,"star",Vector2.ZERO,Vector2.ONE*96,0,col);polygon(c,"star",Vector2(-3,-4),Vector2.ONE*62,0,col.lightened(0.6))
		"meteor":
			c.draw_circle(Vector2.ZERO,92,INK);c.draw_circle(Vector2.ZERO,86,col)
			for i in 7:
				var pos:=Vector2.from_angle(i*2.4)*sqrt(i/7.0)*68
				c.draw_circle(pos,12+i,col.lightened(0.38));c.draw_circle(pos+Vector2(1,-4),11+i,col.darkened(0.5))
		"custom":
			for p in form.parts:polygon(c,p.shape,Vector2(p.x,p.y),Vector2(p.w,p.h)*0.5,deg_to_rad(p.angle),Color(p.color))

func paint(c:Control,f:Dictionary,ms:float,col:Color,power:int):
	var u:=travel(ms);var grow:=growth(ms)
	if grow<=0:Art.ball(c,f);return
	var r:=lerpf(10,form.size,grow);var at:Vector2=f.ball_center
	Art.shadow(c,f.ball,Vector2(r*0.8,r*0.15),Color("09213770"))
	var hot:=col.lerp(Color.WHITE,0.52)
	for i in 3+power:
		var shift:=fposmod(ms*0.0018+i*0.327,1.0)
		var v:=at+Vector2(-side*r*(0.38+shift),r*(sin(i*4.25)*0.61))
		c.draw_line(v,v+Vector2(-side*(50+shift*115)*grow,18*grow),Color(hot,(1-shift)*0.85*grow),2+(i%4),true)
	if u<0.32:
		var pulse:=u/0.32
		c.draw_arc(at,r+90*pulse,0,TAU,48,Color(hot,1-pulse),5*(1-pulse)+1,true)
	c.draw_set_transform(at,side*(-0.26+TAU*form.spin*u),Vector2(side,1)*r/100)
	draw_form(c,col)
	c.draw_set_transform_matrix(f.camera);c.draw_texture(Art.NET,Vector2.ZERO);c.draw_set_transform(Vector2.ZERO)