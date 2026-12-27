extends RefCounted

const Camera = preload("res://match_camera.gd")
const Actions = preload("res://match_actions.gd")
const FIELD = preload("res://assets/seabreeze_field.png")
const NET = preload("res://assets/seabreeze_net.png")
const PLAYERS = preload("res://assets/seabreeze_players.png")
const FINISHING = preload("res://assets/finishing.png")
const FINISH_BANK:={"drive":0,"place":1,"fly":2}
const DUELS = preload("res://assets/duel_styles.png")
const STYLES:={"burst":0,"feint":1,"shield":2,"slide":3,"rise":4,"plant":5}
const CELL := Vector2(52,50)
const PIVOT := Vector2(25,44)
const INK := Color("101932")
const LIGHT := Color("ecfff7")

static func shadow(canvas:Control, at:Vector2, size:Vector2, color:Color):
	canvas.draw_set_transform(at.round(),0,size)
	canvas.draw_circle(Vector2.ZERO,1,color)
	canvas.draw_set_transform(Vector2.ZERO)

static func ground(canvas:Control, f:Dictionary, order:Array):
	if f.camera==Camera.FULL:
		var stands:=Rect2(Vector2.ZERO,Vector2(1280,Camera.FULL.origin.y))
		canvas.draw_texture_rect_region(FIELD,stands,stands)
	canvas.draw_set_transform_matrix(f.camera)
	canvas.draw_texture(FIELD,Vector2.ZERO)
	canvas.draw_set_transform(Vector2.ZERO)
	var unit:float=f.unit
	for i in order:
		var p:Dictionary=f.poses[i]
		var at:Vector2=p.anchor
		if p.action=="save":at.y=p.point.y
		var w:float=p.size*(15 if p.action in ["down","save"] else 9)
		shadow(canvas,at+Vector2(12,3)*unit,Vector2(w+7*unit,4*unit),Color("0c315445"))
		shadow(canvas,at,Vector2(w,6*unit),Color("081d354f"))
		if p.action in ["chase","run","cut","brake","start","stumble"]:
			for k in 3:
				var phase:=fposmod(p.distance*0.74+k*0.33,1.0)
				var off:=Vector2(-p.facing*(6+phase*25),4*k-5-6*sin(PI*phase))
				canvas.draw_rect(Rect2((at+off*unit).round(),Vector2(4,2)*unit),Color("c4ed7b",1-phase))

static func player(canvas:Control, i:int, p:Dictionary):
	var a := Actions.KEYS.find(p.action)
	var tile := Vector2((a%6)*12+p.cell,(a/6)*14+i)
	var at:Vector2=p.anchor
	var sheet:=PLAYERS
	if p.has("style") and not p.has("roll") and not p.action.ends_with("_goal"):
		if FINISH_BANK.has(p.style):
			tile=Vector2(FINISH_BANK[p.style]*12+p.cell,i)
			sheet=FINISHING
		else:
			var bank:int=STYLES[p.style]
			tile=Vector2((bank%3)*12+p.get("style_cell",p.cell),(bank/3)*14+i)
			sheet=DUELS
	var facing:float=p.facing
	var lift:=0
	match p.action:
		"huddle_goal":lift=[0,0,0,3,6,7,7,5,2,0,0,0][p.cell]
		"punch_goal":lift=[0,0,6,17,24,27,25,19,10,0,0,0][p.cell]
		"arms_goal":
			lift=[0,0,5,19,28,31,27,18,7,0,0,0][p.cell]
			if p.cell in [5,6]:facing=-facing
	at.y-=lift*p.size/Camera.ZOOM
	var lean:float=p.get("lean",0.0) if not p.has("style") and p.action in ["jog","run","carry","chase","cover"] else 0.0
	canvas.draw_set_transform(at.round(),lean*facing,Vector2(facing,1)*p.size)
	canvas.draw_texture_rect_region(sheet,Rect2(-PIVOT,CELL),Rect2(tile*CELL,CELL))
	canvas.draw_set_transform(Vector2.ZERO)

static func ball(canvas:Control, f:Dictionary):
	var center:Vector2=f.ball_center.round()
	var unit:float=f.unit
	shadow(canvas,f.ball,Vector2(9,3)*unit,Color("0d254591"))
	if f.trail!=Vector2.ZERO:
		canvas.draw_line(center,center-f.trail,Color("d7f9c891"),5*unit)
		canvas.draw_line(center,center-f.trail*0.55,LIGHT,2*unit)
	canvas.draw_set_transform(center,0,Vector2(2,2)*unit)
	for y in range(-4,5):
		var r:int=[4,4,4,3,2][absi(y)]
		canvas.draw_rect(Rect2(-r,y,2*r+1,1),INK)
		if absi(y)<4:canvas.draw_rect(Rect2(1-r,y,2*r-1,1),LIGHT if y<2 else Color("a8bed9"))
	canvas.draw_rect(Rect2(-1,-1,2,2),INK)
	for k in 5:
		var d:=Vector2.from_angle(k*TAU/5+f.second*7)*3
		canvas.draw_rect(Rect2(d.round(),Vector2(1,1)),INK)
	canvas.draw_set_transform_matrix(f.camera)
	canvas.draw_texture(NET,Vector2.ZERO)
	canvas.draw_set_transform(Vector2.ZERO)

static func bursts(canvas:Control, f:Dictionary):
	for src in f.sources:
		var u:float=src.age/500.0
		var pos:Vector2=f.poses[src.actor].point
		var color:=Color("fbd264")
		if src.kind=="collision":pos=Camera.screen(src.spot,f.camera)
		elif src.kind=="bond":
			color=Color("bc9fff")
			pos.y-=45*f.unit
		else:
			color=Color("91fdea")
			pos.y-=18*f.unit
		color.a=1-u
		for j in 8:
			var d:Vector2=Vector2.from_angle(j*TAU/8+0.18*src.index)*f.unit
			canvas.draw_line(pos+d*(10+32*u),pos+d*(21+38*u),color,3)
