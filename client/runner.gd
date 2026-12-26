extends RefCounted

# tools/court_players.py：同一人的两行只有号码不同，整帧翻转后仍能正读。
const SHEET = preload("res://assets/court_players.png")
const CELL = Vector2(92,128)
const PIVOT = Vector2(46,117)
const KICK_PADDING = {18:5,19:6,20:6,28:-8,29:-12,30:-8}
const RUN_COLUMNS = [0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,36,37,38,39,40,41,42,43]
const FIRST_KICK = 16
const CONTACT = 25
const TRAP = 32
const IDLE = 33
const DIVE = 34
const CATCH = 35
const SHADOW = Color("10240866")
const DIVE_REACH = 24.0
const DIVE_HEIGHT = 10.0

static func gloves(pose:Dictionary) -> Vector2:
	var point:Vector2 = pose.point
	var dive:float = pose.dive
	var height := DIVE_HEIGHT + (20.0 - DIVE_HEIGHT) * (1.0 - dive) * (1.0 - dive)
	return point + Vector2(pose.facing * lerpf(12, DIVE_REACH, dive), -height).rotated(pose.get("tilt",0.0))

static func paint(canvas:Control, i:int, pose:Dictionary) -> void:
	var point:Vector2=pose.point
	var facing:float=pose.facing
	var dive:float=pose.dive
	var hold:float=pose.hold
	var down:bool=pose.get("down",false) and dive==0 and hold==0
	var col:int=pose.get("sprite",IDLE)
	if down:col=IDLE
	elif hold>0:col=CATCH
	elif dive>0:col=DIVE
	# 远端门将横扑时也要覆盖固定尺寸的足球与接球区域。
	var size:=maxf(0.86+0.00038*point.y,dive)
	# 战报点是球落地的位置，不是身体中心。停球时脚掌在球上，射门时鞋尖在球后。
	var anchor:=point-Vector2(facing*pose.get("foot_offset",0.0)*size,0)
	var angle:=facing*(-1.37 if down else 1.04*dive)+float(pose.get("tilt",0))
	if pose.get("inertia",false) and not down:
		angle-=facing*0.32
		for j in 3:
			var end:=point-Vector2(facing*12,6+j*6)
			canvas.draw_line(end,end-Vector2(facing*(19-j*4),0),Color("ffe2acbb"),2,true)
	var spread:=1.0+(0.65 if down else 0.65*dive)
	var center:=anchor+Vector2(sin(angle)*19,0)
	canvas.draw_set_transform(center,0,Vector2(spread,0.32)*size)
	canvas.draw_circle(Vector2.ZERO,13,SHADOW,true,-1,true)
	canvas.draw_set_transform(center+Vector2(10,3)*size,0.20,Vector2(spread,0.16)*size)
	canvas.draw_circle(Vector2.ZERO,19,Color("1024084c"),true,-1,true)
	var body:=Transform2D(angle,Vector2(facing,1)*size*0.53,0.0,anchor)
	canvas.draw_set_transform_matrix(body)
	var cell:=Vector2(col,2*i+int(facing<0))
	var pivot:=PIVOT+Vector2(KICK_PADDING.get(col,0),0)
	canvas.draw_texture_rect_region(SHEET,Rect2(-pivot,CELL),Rect2(cell*CELL,CELL))
	canvas.draw_set_transform(Vector2.ZERO)
	# 足球尺寸固定；门将在起身过程中也要让双掌跟着同一个接球点。
	if hold>0 or pose.has("tilt"):
		var catch_at:=gloves(pose)
		for side in [-1,1]:
			var palm:=catch_at+Vector2(6.0*side,1.0*side)
			canvas.draw_circle(palm,4.4,Color("132039"),true,-1,true)
			canvas.draw_circle(palm,3.4,Color.WHITE,true,-1,true)
