extends RefCounted

# Distances are measured along the defender's facing. Recompute from the
# timeline on every seek; no particles, physics bodies or gameplay rolls.
const Art=preload("res://match_art.gd")
const Motion=preload("res://motion_profile.gd")
const Effects=preload("res://skill_film_fx.gd")
const Aftermath=preload("res://wreath_aftermath.gd")
const HAIR:=[0x252941,0x433044,0x372844,0x88432b,0x372834,0x373453,0xffb641,0xf2be52,0x9f4629,0x392841,0x39334d,0x342b49,0x402a36,0x292b48]
const LANES:=[Vector2(160,370),Vector2(310,209),Vector2(357,513),Vector2(478,319),Vector2(568,183),Vector2(582,548),Vector2(682,394)]
const FRIENDS:=[Vector2(1150,352),Vector2(1048,218),Vector2(1040,505),Vector2(966,304),Vector2(877,181),Vector2(901,545)]
const CY:=352.0
const ORIGIN:=814.0
var start_ms:=0
var span:=0
var stage:Dictionary
var facing:=1.0
var force:=1.0
var timing:=1.0
var points:Array[Vector2]=[]
var hits:PackedFloat32Array=[]
var reactions:PackedFloat32Array=[]

static func bias(players:Array,i:int,key:String) -> float:
	if i>=players.size() or not players[i] is Dictionary:return 0.0
	var a=players[i].get("attributes")
	return Motion.rating_bias(a,key) if a is Dictionary else 0.0

func setup(plan:Dictionary,defender:int,carrier:int,players:Array):
	facing=1.0 if defender<7 else -1.0
	for scene in plan.scenes:
		if scene.kind=="sweep":
			stage=scene;span=int(scene.ms);break
		start_ms+=int(scene.ms)
	var strength:=bias(players,defender,"strength")
	force=clampf(0.75+stage.power*0.06+strength*0.20,0.62,1.25)
	timing=1.0+0.12*bias(players,defender,"tackling")
	var own:=0
	var rival:=0
	for i in 14:
		var at:=Vector2(870,394)
		if i==carrier:at=LANES.back()
		elif i/7!=defender/7:
			at=LANES[rival];rival+=1
		elif i!=defender:
			at=FRIENDS[own];own+=1
		points.append(at)
		reactions.append(clampf(force-0.17*bias(players,i,"strength")-0.11*bias(players,i,"control"),0.52,1.28))
		# First crossing of the actual curved front at the player's torso.
		var lo:=0.0
		var hi:=0.85
		for j in 12:
			var u:=(lo+hi)*0.5
			var v:=(at.y-34-CY)/width_at(u)
			if absf(v)<=1.0 and blade_x(u,v)<=at.x:hi=u
			else:lo=u
		hits.append(hi)

static func width_at(u:float) -> float:
	return 19.0+249.0*smoothstep(0,0.55,u)

static func blade_x(u:float,v:float) -> float:
	return ORIGIN-844.0*clampf(u/0.84,0.0,1.0)+width_at(u)*0.42*v*v

func screen_x(x:float) -> float:return 1280-x if facing>0 else x

func pulse(i:int,u:float) -> float:
	var t:=u-hits[i]
	return reactions[i]*smoothstep(0,0.075,t)*(1.0-smoothstep(0.19,0.47,t))

# Layered tapered crescents, with independently timed edge trails. All
# geometry is bounded even when the editor seeks backwards between frames.
func edge(c:Control,cam:Transform2D,u:float,tint:Color):
	if u<0 or u>1:return
	var opacity:=smoothstep(0,0.04,u)*(1.0-smoothstep(0.73,0.91,u))
	var white:=tint.lerp(Color.WHITE,0.89)
	for k in range(3,-1,-1):
		var local:=u-k*0.038
		if local<=0:continue
		var radius:=width_at(local)*(1.0-0.10*k)
		var path:=PackedVector2Array()
		var ribbon:=PackedVector2Array()
		for j in 49:
			var v:=j/24.0-1.0
			var x:=blade_x(local,v)
			var y:=CY+v*radius
			var pt:=cam*Vector2(screen_x(x),y)
			path.append(pt);ribbon.append(pt)
		for j in range(47,0,-1):
			var v:=j/24.0-1.0
			var x:=blade_x(local,v)+(1-v*v)*(19+radius*0.19)*force
			ribbon.append(cam*Vector2(screen_x(x),CY+v*radius))
		c.draw_colored_polygon(ribbon,Color(tint,opacity*(0.58 if k==0 else 0.20)))
		if k==0:
			c.draw_polyline(path,Color(tint,opacity*0.21),40*force,true)
			c.draw_polyline(path,Color(tint,opacity*0.55),19*force,true)
		c.draw_polyline(path,Color(white,opacity*(1.0 if k==0 else 0.40)),(7 if k==0 else 2)*force,true)
	for j in 55:
		var age:=fposmod(j*0.618+u*3.0,1.0)
		var v:=sin(j*19.73)*0.99
		var at:=cam*Vector2(screen_x(blade_x(u,v)+(14+age*age*298)*smoothstep(0,0.29,u)),CY+width_at(u)*v)
		var ray:=Vector2(-facing*force*(13+age*107),v*age*11)*smoothstep(0,0.27,u)
		c.draw_line(at,at+ray,Color(white if j%3 else tint,(1-age)*opacity),1+j%3,true)

func recoil(c:Control,i:int,at:Vector2,size:float,hit:float,u:float):
	# Pivot the upper body about the planted hip, then let the knees give.
	var turn:=facing*hit*0.64
	var hip:=at-Vector2(0,12*size)
	var tile:=Vector2(12,42+i)*Art.CELL # stumble, first frame
	var flip:=Vector2(-facing,1)*size
	c.draw_set_transform(at.round(),0,flip)
	c.draw_texture_rect_region(Art.PLAYERS,Rect2(-25,-12,52,18),Rect2(tile+Vector2(0,32),Vector2(52,18)))
	# Curve short tapered locks in screen space. They stay swept back rather
	# than pointing into the ground as the torso tilts; roots sit under hair.
	var ink:=Color.hex((HAIR[i]<<8)|255)
	var crown:=hip+Vector2(facing*2,-16).rotated(turn)*size
	c.draw_set_transform(crown.round(),0,Vector2(facing,1)*size)
	for j in 4:
		var root:=Vector2(0,j*1.5-1.5)
		var end:=root+Vector2(3+hit*(8+j%2*3),hit*(-4+j+1.5*sin(u*47+j*1.3)))
		var mid:=root.lerp(end,0.52)+Vector2(0,-1.35*hit)
		var band:=PackedVector2Array([root+Vector2(0,-1.6),mid+Vector2(0,-1),end,mid+Vector2(0,1),root+Vector2(0,1.6)])
		c.draw_colored_polygon(band,ink.lightened(0.10 if j%2 else 0.0))
		c.draw_line(mid+Vector2(0,0.8),end,ink.darkened(0.45),0.85)
	c.draw_set_transform(hip.round(),turn,flip)
	c.draw_texture_rect_region(Art.PLAYERS,Rect2(-25,-32,52,33),Rect2(tile,Vector2(52,33)))
	c.draw_set_transform(Vector2.ZERO)
	var head:=hip+Vector2(0,-15*size).rotated(turn)
	for j in 5:
		var q:=head+Vector2(facing*(19+fposmod(j*17+u*280,59)),j*8-20)
		c.draw_line(q,q+Vector2(facing*(21+j*3),-2),Color("f6fdff",0.68*hit),2,true)

# Roll from the landing into the close-up. The result is known before the
# cut-in, but cannot change a single pose before the wave touches the carrier.
func grounded(c:Control,i:int,b:Vector2,size:float,film,u:float):
	var style:Dictionary=film.plan.outcomes[film.outcome]
	var age:=clampf((u-hits[i]-0.37)/0.45,0,1)
	var past:float=maxf(0,film.cursor-film.common_ms)/style.ms
	var strain:float=(0.75+style.power*0.05)
	var roll:bool=film.outcome=="injury"
	var angle:=PI*(age*2+past*4)
	var twist:=sin(angle)*strain if roll else 0.0
	var frame:=8+roundi(8*twist)
	var point:=b+Vector2(-facing*4*twist,-3*absf(twist))*size
	var tint:=Color(style.color)
	Art.shadow(c,b,Vector2(16,3)*size,Color("081d3545"))
	c.draw_set_transform(point.round(),0,Vector2(-facing,1)*size)
	c.draw_texture_rect_region(Aftermath.SHEET,Rect2(-24,-34,48,40),Rect2(frame*48,i*40,48,40))
	if roll:
		for j in 2:
			var v:=fposmod((age+past*2)*1.8+j*0.5,1)
			var p:=Vector2(-14+j*5,-14-6*v-2*absf(twist))
			var bolt:=PackedVector2Array([p,p+Vector2(-2,-3),p+Vector2(1,-3),p+Vector2(-1,-6)])
			c.draw_polyline(bolt,Color("4e2821",1-v),2.5)
			c.draw_polyline(bolt,Color(tint.lerp(Color.WHITE,0.60),1-v),1.2)
	else:
		for j in 7:
			var v:=clampf(age*3 if past==0 else past*2,0,1)
			var direction:=Vector2.from_angle(TAU*j/7+0.13)*Vector2(1,0.32)
			var tip:=direction*(18+v*12*strain)
			c.draw_line(tip-direction*6,tip,Color(tint,(1-v)*0.9),1.5)
	c.draw_set_transform(Vector2.ZERO)

func paint(c:Control,film,s:Dictionary):
	var now:float=film.cursor
	var u:float=(now-start_ms)/span*timing
	var t:=now/1000.0
	var defender:int=film.caster
	var carrier:int=film.target
	var tint:=Color(stage.color)
	var early:=1.0-smoothstep(-0.12,0.43,u)
	var close:=smoothstep(0.81,1.14,u)
	var zoom:=1.0+early*1.05+close*1.13
	var focus:=Vector2(screen_x(640+early*132+close*91),353)
	var shake:=Vector2(sin(t*90),sin(t*132))*pulse(carrier,u)*3.1
	var cam:=Transform2D(0,Vector2.ONE*zoom,0,Vector2(640,354)-focus*zoom+shake)
	var f:={"camera":cam,"unit":zoom/2,"poses":[],"second":t,"trail":Vector2.ZERO}
	var order:=range(14)
	var step:=smoothstep(0,start_ms,now)
	var take:=smoothstep(hits[carrier],hits[carrier]+0.20,u)
	var fell:bool=film.outcome in ["down","injury"]
	for i in order:
		var pos:=points[i]
		var hit:=pulse(i,u) if i/7!=defender/7 else 0.0
		var act:="wait" if i%7 else "guard"
		var cell:=int(t*10+i)%12
		if i==defender:
			pos.x+=85*(1-step)-34*smoothstep(-0.08,0.09,u)-83*close
			act="chase" if u< -0.11 else ("pick" if u<0.36 else "carry")
			if act=="pick":cell=clampi(roundi(11*smoothstep(-0.11,0.30,u)),0,11)
		elif i==carrier:
			pos.x-=66*(1-step)
			if take<0.5:act="carry"
			if fell and u>hits[i]:pos.x-=42*take
		pos.x-=hit*17
		var pt:=cam*Vector2(screen_x(pos.x),pos.y)
		f.poses.append({"point":pt,"anchor":pt,"action":act,"size":zoom*(1.68 if i==defender or i==carrier else 1.35),"cell":cell,"distance":t*3,"facing":1 if i<7 else -1,"hit":hit})
	order.sort_custom(func(a,b):return f.poses[a].point.y<f.poses[b].point.y)
	c.draw_rect(Rect2(0,0,1280,720),Color("08172d"));Art.ground(c,f,order)
	var a:Vector2=f.poses[defender].point
	var b:Vector2=f.poses[carrier].point
	var power:=smoothstep(-0.27,0.01,u)*(1-smoothstep(0.70,1.06,u))
	c.draw_rect(Rect2(0,0,1280,720),Color("02102c",0.17+0.40*power))
	if u<=0.12:
		var center:=a+Vector2(facing*23,-29)*zoom
		for j in 14:
			var dir:=Vector2.from_angle(TAU*j/14+t)
			var r:=(1-step)*128+11+6*sin(t*28+j)
			c.draw_line(center+dir*r,center+dir*(r+39),Color(tint,step*(1-smoothstep(0,0.12,u))),2,true)
	var release:=smoothstep(-0.07,0.01,u)*(1.0-smoothstep(0.01,0.19,u))
	if release>0:
		var flash:=cam*Vector2(screen_x(ORIGIN),CY)
		for j in 3:
			c.draw_circle(flash,zoom*(9.0+13*j)*release,Color(tint,release*(0.46-j*0.15)))
		c.draw_line(flash-Vector2(facing*51,49)*release,flash+Vector2(facing*51,49)*release,Color(Color.WHITE,release),4*release,true)
	if s.kind=="wind":Effects.wind(c,a,facing,film.phase,Color(s.color),s.power,false)
	elif s.kind not in ["sweep","fire"]:Effects.paint(c,s,a,b,film.phase,t,Color(s.color))
	for i in order:
		var pose:Dictionary=f.poses[i]
		if i==carrier and fell and u>=hits[i]+0.37:
			grounded(c,i,b,pose.size,film,u)
		elif i==carrier and fell and u>hits[i]+0.175:
			pose.action="down";pose.cell=clampi(int((u-hits[i]-0.175)*63),0,11);Art.player(c,i,pose)
		elif pose.hit>0.03:recoil(c,i,pose.point,pose.size,pose.hit,u)
		else:Art.player(c,i,pose)
	if s.kind=="wind":Effects.wind(c,a,facing,film.phase,Color(s.color),s.power,true)
	edge(c,cam,u,tint)
	var foot:=Vector2(facing*19*zoom,0)
	f.ball=(b-foot).lerp(a+foot,take)
	f.ball_center=f.ball-Vector2(0,zoom*(7+12*sin(PI*take)))
	if s.kind=="fire":Effects.fire(c,f.ball_center,Vector2(facing,0),film.phase,Color(s.color),int(s.power))
	Art.ball(c,f)