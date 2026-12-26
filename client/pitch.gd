extends Control

const GRASS = preload("res://assets/pitch.png")
const Runner = preload("res://runner.gd")
const Motion = preload("res://match_motion.gd")
const SkillFx = preload("res://skill_fx.gd")
const Status = preload("res://match_status.gd")
const GOLD = Color("ffe74a")
const CYAN = Color("76ffff")
const INK = Color("131920")
const NAME_SIZE = 17
var frame:Dictionary
var players:Array
var hints:=true
var art
var injury_art

func _ready():
	texture_filter=CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS

func present(state:Dictionary,roster:Array):
	if state.has("camera") and not art:
		art=load("res://match_art.gd")
		texture_filter=CanvasItem.TEXTURE_FILTER_NEAREST
		clip_contents=true
	frame=state
	players=roster
	queue_redraw()

func _draw():
	if not frame.has("camera"):draw_texture(GRASS,Vector2.ZERO)
	if frame.is_empty():return
	var poses:Array=frame.poses
	var effect:Dictionary=frame.shown
	var modern:=frame.has("camera")
	var order:=draw_order()
	if modern:art.ground(self,frame,order)
	else:SkillFx.field(self,frame)
	var radius:float=21*frame.get("unit",1.0)
	if hints and frame.carrier>=0:ring(poses[frame.carrier].point,GOLD,radius)
	if hints and frame.receiver>=0:ring(poses[frame.receiver].point,CYAN,radius,true)
	for i in order:
		if modern and poses[i].has("roll"):
			if not injury_art:injury_art=load("res://wreath_aftermath.gd")
			var roll:Vector2=poses[i].roll
			injury_art.paint(self,i,poses[i].point,roll.x,1,roll.y)
		elif modern:art.player(self,i,poses[i])
		else:Runner.paint(self,i,poses[i])
		if hints and frame.yellow.has(i):draw_rect(Rect2(poses[i].point+Vector2(-23,-49),Vector2(9,14)),GOLD)
	if modern:
		art.ball(self,frame)
		if not hints:return
		art.bursts(self,frame)
	Status.paint(self,frame,get_theme_default_font())
	if not modern:draw_ball()
	var font:=get_theme_default_font()
	for j in frame.notices.size():
		var pos:=Vector2(370,188+22*j)
		draw_string_outline(font,pos,frame.notices[j],HORIZONTAL_ALIGNMENT_CENTER,540,18,5,INK)
		draw_string(font,pos,frame.notices[j],HORIZONTAL_ALIGNMENT_CENTER,540,18,GOLD)
	if (effect.kind=="goal" and not frame.get("returning",false)) or not frame.fx.is_empty():
		var caption:String="进 球 ！" if effect.kind=="goal" else frame.fx.name
		draw_string_outline(font,Vector2(370,156),caption,HORIZONTAL_ALIGNMENT_CENTER,540,35,9,Color("352311"))
		draw_string(font,Vector2(370,156),caption,HORIZONTAL_ALIGNMENT_CENTER,540,35,Color("fff18a"))
	for tag in name_tags(font):
		var rect:Rect2=tag.rect
		var pos:=rect.position+Vector2(0,18)
		var color:Color=CYAN if tag.id==frame.receiver else GOLD
		var head:Vector2=poses[tag.id].point-Vector2(0,56 if rect.end.y<poses[tag.id].point.y else -7)
		var anchor:=head.clamp(rect.position,rect.end)
		if head.distance_to(anchor)>9:
			draw_line(anchor,head,INK,3,true)
			draw_line(anchor,head,color,1.5,true)
		draw_string_outline(font,pos,tag.text,HORIZONTAL_ALIGNMENT_CENTER,rect.size.x,NAME_SIZE,6,INK)
		draw_string(font,pos,tag.text,HORIZONTAL_ALIGNMENT_CENTER,rect.size.x,NAME_SIZE,color)

func draw_order() -> Array:
	# 身位接近时优先看清触球和接应者，仍保留前后场深度。
	var depths:=[]
	for i in 14:
		var bias:=18 if i==frame.focus else (12 if i==frame.receiver else 0)
		depths.append(frame.poses[i].point.y+bias)
	var order:=range(14)
	for id in frame.out:order.erase(id)
	order.sort_custom(func(a,b):return depths[a]<depths[b])
	return order

func draw_ball():
	var ground:Vector2=frame.ball
	var pt:=ground-Vector2(0,Motion.BALL_CENTER+frame.height)
	if frame.carrier>=0 and not frame.get("timed",false):
		var pose:Dictionary=frame.poses[frame.carrier]
		if pose.hold>0:pt=pt.lerp(Runner.gloves(pose),pose.hold)
	if frame.trail!=Vector2.ZERO:
		SkillFx.shot_trail(self,frame,pt)
		draw_line(pt,pt-frame.trail,Color("ffe86394"),7,true)
		draw_line(pt,pt-frame.trail*0.67,Color.WHITE,3,true)
	draw_circle(ground,5,Runner.SHADOW)
	draw_circle(pt,6.3,INK,true,-1,true)
	draw_circle(pt,5.3,Color.WHITE,true,-1,true)
	draw_circle(pt,2.2,INK,true,-1,true)
	for i in 5:draw_circle(pt+Vector2.from_angle(i*TAU/5+frame.second*0.11)*4.9,1.5,INK,true,-1,true)

func ring(p:Vector2,tint:Color,radius:float,dashed:=false):
	draw_set_transform(p,0,Vector2(1,0.44))
	if dashed:
		for i in 8:draw_arc(Vector2.ZERO,radius,i*PI/4,(i+0.66)*PI/4,6,tint,5,true)
	else:draw_arc(Vector2.ZERO,radius,0,TAU,36,tint,4,true)
	draw_set_transform(Vector2.ZERO)

# 两人靠近时优先错层；顶部中央给计时、技能和进球提示留白。
func name_tags(font:Font) -> Array:
	var tags:=[]
	var reserved:=[Rect2(360,0,560,164)]
	for id in [frame.focus,frame.receiver]:
		if id<0:continue
		var player_name:String=players[id].name.strip_edges().replace("\n"," ").replace("\r"," ")
		if player_name.length()>8:player_name=player_name.left(7)+"…"
		var text:=("接应 · " if id==frame.receiver else "")+player_name
		var width:=ceilf(font.get_string_size(text,HORIZONTAL_ALIGNMENT_LEFT,-1,NAME_SIZE).x)+8
		var p:Vector2=frame.poses[id].point
		if frame.has("camera") and not Rect2(0,0,1280,648).has_point(p):continue
		var rect:=Rect2(clampf(p.x-width/2,6,1274-width),p.y-85,width,25)
		var best:=rect
		var fewest:=100
		for offset in [0,-29,-58,101,130,159]:
			rect.position.y=p.y-85+offset
			if rect.position.y<76 or rect.end.y>642 or reserved.any(func(r):return r.intersects(rect)):continue
			var overlaps:=0
			for pose in frame.poses:
				if rect.intersects(Rect2(pose.point-Vector2(18,59),Vector2(36,65))):overlaps+=1
			if overlaps<fewest:
				best=rect
				fewest=overlaps
			if overlaps==0:break
		reserved.append(best.grow(3))
		tags.append({"id":id,"text":text,"rect":best})
	return tags
