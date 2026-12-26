extends RefCounted

const Motion = preload("res://match_motion.gd")
const ACTIONS = {"shot":"射门","pass":"传球","intercept":"拦截","save":"扑救","dribble":"突破"}
const AMBER = Color("ffac30")
const CORE = Color("fff5b1")
const RED_BLACK = "red_black_soul"
const CROWN = "blue_white_crown"

static func rule_for(player:Dictionary) -> Dictionary:
	var rule=player.get("skill_rule")
	if not rule is Dictionary or not ACTIONS.has(rule.get("trigger")):return {}
	if not rule.get("id") is String or rule.id.strip_edges().is_empty():return {}
	if not rule.get("effect") is String or not rule.get("dedicated") is bool:return {}
	for key in ["bonus","cooldown"]:
		var value=rule.get(key)
		if not (value is int or value is float) or not is_finite(value) or value>2147483647 or value!=int(value):return {}
		if key=="cooldown" and value<0:return {}
		if key=="bonus" and value< -10000:return {}
	if rule.id==RED_BLACK or rule.effect==RED_BLACK:
		if rule.id!=RED_BLACK or rule.effect!=RED_BLACK or rule.trigger!="intercept" or not rule.dedicated:return {}
		var chance=rule.get("direct_chance")
		if not (chance is int or chance is float) or chance<1 or chance>100 or chance!=int(chance):return {}
	if rule.id==CROWN or rule.effect==CROWN:
		if rule.id!=CROWN or rule.effect!=CROWN or rule.trigger!="shot" or not rule.dedicated:return {}
		if rule.bonus!=0 or rule.cooldown!=300:return {}
		for key in ["on_target_bonus","goal_bonus"]:
			var value=rule.get(key)
			if not (value is int or value is float) or not is_finite(value) or value<0 or value>100 or value!=int(value):return {}
		if rule.on_target_bonus!=15 or rule.goal_bonus!=13:return {}
		var effects=rule.get("effects")
		if not effects is Array or effects.size()!=1 or not effects[0] is Dictionary:return {}
		var e:Dictionary=effects[0]
		if not e.get("scope") is String or e.scope!="allies" or not e.get("kind") is String or e.kind!="stat":return {}
		if not e.get("exclude_keeper") is bool or e.exclude_keeper:return {}
		var required:={"stat":0,"percent":4,"seconds":900}
		for key in required:
			var value=e.get(key)
			if not (value is int or value is float) or value!=required[key]:return {}
	return rule

static func crown_description(rule:Dictionary,skill_level:Variant=9) -> Array:
	if rule_for({"skill_rule":rule}).get("id")!=CROWN:return []
	var activation:="正式比赛激活门槛暂无资料。"
	if (skill_level is int or skill_level is float) and skill_level>=1 and skill_level<=9 and skill_level==int(skill_level):
		activation="正式比赛须佩戴同版本 +%d 卡激活。"%skill_level
	return ["本次射正率 +%d 个百分点；基础 80%%，技能发动为 %d%%。"%[rule.on_target_bonus,mini(100,80+rule.on_target_bonus)],
		"射正后：旧公式条件进球率 +%d 个百分点（上限 100%%）。"%rule.goal_bonus,
		"出脚后己方全队（含门将）进攻 +4%，持续 15 分钟。",
		"试用规则：冷却 %s；仅本版采用两段判定。"%duration(rule.cooldown),
		"射偏不计扑救；"+activation]

static func red_black_description(rule:Dictionary) -> Array:
	if rule.get("id")!=RED_BLACK or not rule.get("effects") is Array or rule.effects.size()!=3:return []
	var stats:={}
	var pressure:={}
	for e in rule.effects:
		if not e is Dictionary or not e.get("exclude_keeper") is bool or e.exclude_keeper:return []
		if not e.get("scope") is String or not e.get("kind") is String:return []
		if not (e.get("stat") is int or e.get("stat") is float):return []
		for key in ["seconds","percent"]:
			var n=e.get(key)
			if not (n is float or n is int) or absf(n)>5400 or n!=int(n):return []
		if e.seconds<=0:return []
		if e.get("scope")=="allies" and e.get("kind")=="stat" and (e.get("stat")==1 or e.get("stat")==3):
			stats[int(e.stat)]=e
		elif e.get("scope")=="enemies" and e.get("kind")=="shot_chance":pressure=e
	if stats.size()!=2 or pressure.is_empty() or pressure.percent>=0 or pressure.percent< -100:return []
	var defense:Dictionary=stats[1]
	if defense.percent<=0 or defense.percent!=stats[3].percent or defense.seconds!=stats[3].seconds:return []
	return ["防守时 %d%% 概率直接断球，未触发仍可普通抢断。"%rule.direct_chance,
		"直接断球后：己方全队防守、身体 +%d%%，持续 %s。"%[defense.percent,duration(defense.seconds)],
		"对方进攻机会 %d%%，持续 %s。"%[pressure.percent,duration(pressure.seconds)],
		"试用规则：仅直接断球触发上述效果，冷却 %s。"%duration(rule.cooldown),
		"对方有 %d%% 概率放弃本次射门，改为传球或突破。"%absf(pressure.percent)]

static func duration(seconds:int) -> String:
	return "%d 分钟"%(seconds/60) if seconds%60==0 else "%d 秒"%seconds

# 只消费战报实际记录的发动；射门可以先蓄力，扑救和拦截绝不预告。
static func sample(frame:Dictionary,a:Dictionary,b:Dictionary,players:Array) -> Dictionary:
	var event:Dictionary=frame.get("cast",frame.shown)
	var t:float=frame.action_progress
	var stage:="action"
	var power:=1.0
	if b.kind=="shot" and b.skill!="" and t>=Motion.CHARGE_START:
		event=b
		var release:=1.0 if frame.get("timed",false) else Motion.SHOT_RELEASE
		stage="charge" if t<release else "flight"
		power=smoothstep(Motion.CHARGE_START,release,t)
	elif a.kind=="shot":stage="flight"
	if event.kind=="bond" or event.skill=="":return {}
	var actor:=int(event.actor)
	var rule:=rule_for(players[actor])
	var effect:="basic"
	var trigger:String="pass" if event.kind=="pass_start" else event.kind
	if rule.get("trigger")==trigger and (rule.effect==trigger or (trigger=="shot" and rule.dedicated and rule.effect=="heavy_cavalry")):
		effect=rule.effect
	if event.kind=="intercept" and rule.get("id")==RED_BLACK:effect=RED_BLACK
	if event.kind=="shot" and rule.get("id")==CROWN:effect=CROWN
	return {"effect":effect,"actor":actor,"name":event.skill,"stage":stage,"power":power}

static func crown_targets(frame:Dictionary,players:Array) -> Array:
	var targets:={}
	for i in frame.get("statuses",[]).size():
		var s:Dictionary=frame.statuses[i]
		if s.kind!="stat" or s.stat!=0 or s.percent!=4 or int(s.source)/7!=int(s.target)/7:continue
		var times:=Motion.Status.span(frame.get("status_ms",[]),i,s)
		if frame.second<times[0]/1000.0 or frame.second>=times[1]/1000.0:continue
		if rule_for(players[int(s.source)]).get("id")==CROWN:targets[int(s.target)]=true
	var ids:=targets.keys()
	ids.sort()
	return ids

static func field(canvas:Control,frame:Dictionary):
	# 团队增益只读当前状态，射门光效结束后仍持续，到期即消失。
	for id in crown_targets(frame,canvas.players):
		var point:Vector2=frame.poses[id].point
		var phase:float=frame.second*0.08+id*0.7
		canvas.draw_set_transform(point,0,Vector2(1,0.4))
		canvas.draw_arc(Vector2.ZERO,25+sin(phase),0,TAU,40,Color("71d5ffb3"),3,true)
		canvas.draw_arc(Vector2.ZERO,18,phase,phase+PI*1.35,32,Color("ecfaffc4"),2,true)
		canvas.draw_set_transform(Vector2.ZERO)
		for i in 2:
			var angle:=phase+i*PI
			var star:=point+Vector2(cos(angle)*26,sin(angle)*10-3)
			canvas.draw_line(star-Vector2(3,0),star+Vector2(3,0),Color("ecfaffd9"),1.5,true)
			canvas.draw_line(star-Vector2(0,3),star+Vector2(0,3),Color("71d5ffd9"),1.5,true)
	var fx:Dictionary=frame.fx
	if fx.is_empty():return
	var p:Vector2=frame.poses[fx.actor].point
	var time:float=frame.second
	if fx.effect==RED_BLACK:
		var cast:Dictionary=frame.get("cast",frame.shown)
		red_black_wave(canvas,p,time-cast.get("ms",cast.second*1000)/1000.0)
		return
	if fx.effect==CROWN:
		crown_wave(canvas,p,time,float(fx.power))
		return
	var heavy:bool=fx.effect=="heavy_cavalry"
	var tint:=AMBER if heavy else Color("ffdc55")
	if fx.effect in ["intercept","save"]:tint=Color("66eaff")
	if fx.effect in ["pass","dribble"]:tint=Color("85ff99")
	var power:float=fx.power
	if heavy:
		canvas.draw_rect(Rect2(0,0,1280,648),Color(0.025,0.025,0.065,0.48*power))
		for i in 6:
			canvas.draw_circle(p-Vector2(0,23),90-i*11,Color(tint,0.047*power))
	canvas.draw_set_transform(p,0,Vector2(1,0.39))
	var radius:=29.0+power*(12 if heavy else 4)+3*sin(time*0.24)
	canvas.draw_arc(Vector2.ZERO,radius,0,TAU,48,Color(tint,0.42),10,true)
	canvas.draw_arc(Vector2.ZERO,radius,0,TAU,48,CORE,3,true)
	for i in 8:
		var angle:=time*0.055+i*PI/4
		canvas.draw_arc(Vector2.ZERO,radius+9,angle,angle+0.48,8,tint,4,true)
	canvas.draw_set_transform(Vector2.ZERO)
	for j in 14:
		var angle:=j*TAU/14
		var lift:=fposmod(time*0.065+j*0.41,1.0)
		var tip:=p+Vector2(cos(angle)*radius,sin(angle)*12-lift*(90 if heavy else 45))
		canvas.draw_line(tip,tip+Vector2(0,7+lift*10),Color(tint,1-lift),2,true)
		canvas.draw_circle(tip,1.8,Color(CORE,1-lift))

static func red_black_wave(canvas:Control,point:Vector2,elapsed:float):
	canvas.draw_rect(Rect2(0,0,1280,648),Color("16000959"))
	canvas.draw_set_transform(point,0,Vector2(1,0.44))
	for i in 3:
		var t:=fposmod(elapsed/19.0+i/3.0,1.0)
		var radius:=44.0+119.0*t
		var opacity:=1.0-t*0.72
		canvas.draw_arc(Vector2.ZERO,radius,0,TAU,72,Color(0.06,0.01,0.03,opacity),22,true)
		canvas.draw_arc(Vector2.ZERO,radius+5,0,TAU,72,Color(1,0.07,0.11,opacity),10,true)
		for j in 6:
			var angle:=j*TAU/6+elapsed*0.13+i
			canvas.draw_arc(Vector2.ZERO,radius+10,angle,angle+0.48,12,Color(1,0.81,0.61,opacity),3,true)
	canvas.draw_set_transform(Vector2.ZERO)

static func crown_wave(canvas:Control,point:Vector2,time:float,power:float):
	var blue:=Color("68cfff")
	var white:=Color("edfaff")
	canvas.draw_rect(Rect2(0,0,1280,648),Color(0.01,0.06,0.16,0.50*power))
	for i in 5:canvas.draw_circle(point-Vector2(0,28),76-i*12,Color(0.27,0.65,1,0.035*power))
	canvas.draw_set_transform(point,0,Vector2(1,0.4))
	for i in 2:
		var radius:=34+power*13+i*19
		canvas.draw_arc(Vector2.ZERO,radius,0,TAU,72,Color(blue,0.27+power*0.4),7,true)
		canvas.draw_arc(Vector2.ZERO,radius-3,0,TAU,72,white,2,true)
		for j in 5:
			var angle:=time*0.075*(1 if i==0 else -1)+j*TAU/5
			canvas.draw_arc(Vector2.ZERO,radius+4,angle,angle+0.35,8,white,3,true)
	canvas.draw_set_transform(Vector2.ZERO)
	var crest:=point+Vector2(0,-65-power*13)
	var crown:=PackedVector2Array([Vector2(-28,0),Vector2(-34,-26),Vector2(-14,-14),Vector2(0,-39),Vector2(14,-14),Vector2(34,-26),Vector2(28,0)])
	for i in crown.size():crown[i]+=crest
	canvas.draw_colored_polygon(crown,Color(blue,0.30+power*0.45))
	canvas.draw_polyline(crown,white,2.5,true)
	canvas.draw_line(crest+Vector2(-25,7),crest+Vector2(25,7),blue,4,true)
	for i in 12:
		var phase:=fposmod(time*0.035+i*0.137,1.0)
		var p:=point+Vector2(sin(i*2.4)*65*(1-phase),-20-phase*112)
		var r:=2.0+2.0*sin(phase*PI)
		canvas.draw_line(p-Vector2(r,0),p+Vector2(r,0),Color(white,1-phase),1.5,true)
		canvas.draw_line(p-Vector2(0,r),p+Vector2(0,r),Color(blue,1-phase),1.5,true)

static func shot_trail(canvas:Control,frame:Dictionary,pt:Vector2):
	var fx:Dictionary=frame.fx
	if fx.get("effect") not in ["heavy_cavalry",CROWN] or fx.stage!="flight":return
	var origin:Vector2=frame.poses[fx.actor].point-Vector2(0,Motion.BALL_CENTER)
	var axis:=pt-origin
	var length:=minf(axis.length(),190)
	if length<3:return
	canvas.draw_set_transform(pt,axis.angle())
	if fx.effect==CROWN:
		for side in [-1,1]:
			var points:=PackedVector2Array()
			for i in 17:
				var t:=i/16.0
				points.append(Vector2(-length*t,side*(3+11*t)+sin(t*TAU*1.5-frame.second*0.3)*5*t))
			canvas.draw_polyline(points,Color("72d6ffc9") if side==1 else Color("effaffeb"),4,true)
		canvas.draw_line(Vector2(-length,0),Vector2(8,0),Color("b8eeff"),3,true)
		canvas.draw_circle(Vector2.ZERO,14,Color("72d6ff55"),true,-1,true)
		canvas.draw_set_transform(Vector2.ZERO)
		return
	for i in 4:
		var size:float=(22-i*5)*minf(1.0,length/50)
		var trail:=PackedVector2Array([Vector2(-length,0),Vector2(-length*0.24,-size),Vector2(8,0),Vector2(-length*0.24,size)])
		canvas.draw_colored_polygon(trail,[Color("ff42264d"),Color("ff782da6"),AMBER,CORE][i])
	for side in [-1,1]:
		for j in 3:
			var x:float=-length*(0.22+j*0.25)
			var y:float=side*(15+j*4)
			canvas.draw_line(Vector2(x,y),Vector2(x-0.19*length,y+side*5),AMBER,2,true)
	canvas.draw_circle(Vector2.ZERO,18,Color("ffd23864"),true,-1,true)
	canvas.draw_set_transform(Vector2.ZERO)
