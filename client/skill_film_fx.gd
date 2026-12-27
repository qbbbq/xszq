extends RefCounted

# Sample all noise from scene time, so scrubbing never consumes gameplay RNG.
static func paint(c:Control,s:Dictionary,a:Vector2,b:Vector2,u:float,t:float,tint:Color):
	var power:=float(s.power)
	var glow:=tint.lerp(Color.WHITE,0.36)
	var pulse:=sin(PI*u)
	var center:=a-Vector2(0,52)
	if s.kind in ["approach","return","wreath"]:return
	if s.kind in ["shockwave","impact"]:center=a.lerp(b,0.5)-Vector2(0,48)
	if s.kind in ["aura","wolf","focus","lightning"]:
		for j in 4:
			var v:=fposmod(t*1.6+j*0.25,1)
			c.draw_set_transform(a,0,Vector2(1,0.31))
			c.draw_arc(Vector2.ZERO,38+v*(62+power*11),t+j,t+j+TAU*0.92,64,Color(glow,pulse*(1-v)),5-v*3,true)
		c.draw_set_transform(Vector2.ZERO)
		for j in 36:
			var v:=fposmod(t*1.4+0.618*j,1)
			var at:=a+Vector2(sin(j*13+t*3)*(50+8*power),-v*(150+power*26))
			c.draw_line(at,at+Vector2(5*sin(j),8+v*20),Color(glow,(1-v)*pulse),2+j%4,true)
	if s.kind=="wolf":
		var p:=a.lerp(b,smoothstep(0.54,1,u))-Vector2(0,204-110*smoothstep(0.72,1,u))
		wolf(c,p,(0.7+power*0.12)*(0.75+0.25*pulse),tint,smoothstep(0,0.18,u)*(1-smoothstep(0.8,1,u)))
	if s.kind=="lightning":
		for j in 3:
			var start:=center+Vector2((j-1)*202,-360)
			var prev:=start
			for i in range(1,15):
				var at:=start.lerp(center,i/14.0)+Vector2(43*sin(j*17+i*31.7+floor(t*17))*sin(PI*i/14),0)
				c.draw_line(prev,at,Color(tint,pulse*0.7),6+power*2,true)
				c.draw_line(prev,at,Color(Color.WHITE,pulse),3,true)
				prev=at
	if s.kind in ["impact","shockwave","focus","wolf"]:
		var inward:bool=s.kind in ["focus","wolf"]
		var spread:=1-u if inward else u
		for j in 46:
			var dir:=Vector2.from_angle(j*2.4)
			var r:=((315 if inward else 14)+spread*(140+power*39))*(0.75+0.05*(j%9))
			c.draw_line(center+dir*r,center+dir*(r+18+j%6*14),Color(glow,pulse*0.76),1+j%4,true)
		if not inward:
			for k in 3:
				var r:=sqrt(u)*(145+power*38)-k*25
				if r>0:c.draw_arc(center,r,0,TAU,96,Color(glow,(1-u)*0.85),3+k*2,true)
			if s.kind=="impact":c.draw_circle(center,96*pulse,Color(Color.WHITE,0.66*(1-u)))

# Elliptical ribbons cross behind the torso and in front of the boots. Use
# scene phase for all samples: slow motion and backward seeks are identical.
static func wind(c:Control,at:Vector2,side:float,u:float,tint:Color,power:int,front:bool):
	var fade:=smoothstep(0,0.18,u)*(1-smoothstep(0.82,1,u))
	if fade<=0:return
	var size:=(0.76+0.068*power)*(0.78+0.22*fade)
	var spin:=TAU*(1.2+power*0.16)*u
	var ice:=tint.lerp(Color.WHITE,0.8)
	c.draw_set_transform(at,0,Vector2(side,1)*size)
	if not front:
		for j in 5:
			c.draw_set_transform(at,0,Vector2(1,0.26)*size)
			c.draw_circle(Vector2.ZERO,68+j*19,Color(tint,0.09*fade))
		c.draw_set_transform(at,0,Vector2(side,1)*size)
	# Two rising helixes with staggered leading edges and thin tracer lines.
	for band in 2:
		var prev:=Vector2.ZERO
		for j in 101:
			var h:=j/100.0
			var angle:=spin+h*TAU*1.68+band*PI
			var radius:=74+108*h*h+8*sin(angle*2+u*6)
			var pt:=Vector2(cos(angle)*radius+42*h*h,-226*h+sin(angle)*radius*0.24)
			if j>0 and (sin(angle)>0)==front:
				var edge:=pow(sin(PI*h),0.55)
				var w:=(9+power*2)*edge*(0.75+0.25*cos(angle+spin))
				var alpha:=fade*(0.78 if front else 0.55)
				c.draw_line(prev,pt,Color(tint,0.35*alpha),w*2.3,true)
				c.draw_line(prev,pt,Color(tint,alpha),w,true)
				c.draw_line(prev,pt,Color(ice,alpha),maxf(1,w*0.22),true)
				var d:=Vector2(0,13+band*4)
				c.draw_line(prev+d,pt+d,Color(ice,alpha*0.64),2,true)
			prev=pt
	for j in 18+power*4:
		var h:=fposmod(0.618*j+u*1.3,1)
		var a:=j*2.4+spin*1.4
		if (sin(a)>0)!=front:continue
		var r:=106+85*h+12*(j%4)
		var p:=Vector2(r*cos(a),-h*233+sin(a)*r*0.24)
		var dir:=Vector2(-sin(a),0.24*cos(a)-0.12)
		c.draw_line(p,p+dir*(13+j%5*6),Color(ice if j%3 else tint,fade*sin(PI*h)),2+j%3,true)
	c.draw_set_transform(Vector2.ZERO)

# Local +X follows the ball. A hot core, split flame tips and drifting sparks
# trail behind it; the actual match ball is drawn last and stays readable.
static func fire(c:Control,ball:Vector2,velocity:Vector2,u:float,tint:Color,power:int):
	var fade:=smoothstep(0,0.16,u)*(1-smoothstep(0.8,1,u))
	if fade<=0:return
	var heat:=tint.lerp(Color.WHITE,0.64)
	var rim:=Color.from_hsv(fposmod(tint.h-0.06,1),tint.s,1)
	var gold:=Color.from_hsv(fposmod(tint.h+0.075,1),tint.s*0.76,1)
	var scale:=0.74+power*0.074
	var length:=(86+power*30)*(0.36+0.64*smoothstep(0,0.46,u))*fade
	c.draw_set_transform(ball,velocity.angle(),Vector2.ONE*scale)
	for j in 7:c.draw_circle(Vector2.ZERO,32+6*j,Color(tint,0.085*fade))
	for j in 9:
		var offset:=float(j-4)/4
		var wave:=sin(23*u+j*4.7)
		var reach:=length*(1-0.49*absf(offset))*(1+0.17*wave)
		var root:=Vector2(8,offset*24)
		var bend:=offset*41+wave*12
		var tip:=Vector2(-reach,bend+sin(j+u*30)*13)
		var mid:=Vector2(-reach*0.52,bend*0.64)
		var width:=10+4*(1-absf(offset))
		for layer in 2:
			var dy:=Vector2(0,width*(1.0 if layer==0 else 0.43))
			var color:=rim if layer==0 else (gold if j%2 else tint)
			c.draw_colored_polygon(PackedVector2Array([root-dy,mid-dy*0.81,tip,mid+dy*0.81,root+dy]),Color(color,fade*0.94))
	c.draw_colored_polygon(PackedVector2Array([Vector2(0,-19),Vector2(-length*0.67,-4),Vector2(-length*0.41,1),Vector2(-length*0.83,6),Vector2(0,20)]),Color(heat,fade))
	for j in 15+power*5:
		var age:=fposmod(j*0.618+u*2.7,1)
		var p:=Vector2(-age*(length+98),sin(j*4.3)*(34+age*58))
		c.draw_line(p,p+Vector2(5+16*age,cos(j)*3),Color(heat if j%3 else tint,(1-age)*fade),2+j%4,true)
	c.draw_circle(Vector2.ZERO,31,Color(gold,fade))
	c.draw_circle(Vector2.ZERO,23,Color(heat,fade))
	for j in 3:
		var a:=u*18+j*TAU/3
		c.draw_arc(Vector2.ZERO,36+3*j,a,a+1.52,16,Color(heat,fade),3,true)
	c.draw_set_transform(Vector2.ZERO)

static func wolf(c:Control,p:Vector2,k:float,tint:Color,alpha:float):
	var edge:=Color(tint.lerp(Color.WHITE,0.48),alpha)
	var dark:=Color(Color("060d20").lerp(tint,0.12),alpha)
	var fur:=Color(Color("192642").lerp(tint,0.29),alpha)
	var moon:=Color(tint.lerp(Color.WHITE,0.22),alpha*0.8)
	for j in 9:c.draw_circle(p,(120+j*9)*k,Color(tint,alpha*0.056))
	c.draw_arc(p,121*k,0,TAU,96,edge,3,true)
	for side in [-1,1]:
		c.draw_set_transform(p,0,Vector2(side,1)*k)
		var contour:=PackedVector2Array([Vector2(0,-82),Vector2(37,-73),Vector2(100,-120),Vector2(86,-37),Vector2(129,-9),Vector2(99,-8),Vector2(140,46),Vector2(84,30),Vector2(107,75),Vector2(53,56),Vector2(32,92),Vector2(0,117)])
		c.draw_colored_polygon(contour,dark)
		c.draw_polyline(contour,edge,3,true)
		c.draw_colored_polygon(PackedVector2Array([Vector2(54,-59),Vector2(91,-102),Vector2(74,-39)]),fur)
		c.draw_colored_polygon(PackedVector2Array([Vector2(0,-75),Vector2(44,-62),Vector2(82,-22),Vector2(34,-42),Vector2(0,-9)]),fur)
		c.draw_colored_polygon(PackedVector2Array([Vector2(84,-13),Vector2(52,16),Vector2(28,23),Vector2(46,39),Vector2(94,59),Vector2(69,29),Vector2(111,34)]),fur)
		c.draw_colored_polygon(PackedVector2Array([Vector2(68,-21),Vector2(37,5),Vector2(14,6),Vector2(28,-8)]),Color(Color("ff244b"),alpha))
		c.draw_line(Vector2(22,2),Vector2(46,-8),Color(Color("fff1db"),alpha),3,true)
		c.draw_colored_polygon(PackedVector2Array([Vector2(0,2),Vector2(23,34),Vector2(42,45),Vector2(27,58),Vector2(0,48)]),moon)
		c.draw_colored_polygon(PackedVector2Array([Vector2(0,33),Vector2(17,35),Vector2(0,47)]),dark)
		c.draw_colored_polygon(PackedVector2Array([Vector2(18,55),Vector2(33,54),Vector2(17,83)]),edge)
		c.draw_line(Vector2(0,99),Vector2(14,89),moon,4,true)
	c.draw_set_transform(Vector2.ZERO)
