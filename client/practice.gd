extends "res://ui.gd"

const Pitch = preload("res://pitch.gd")
const Motion = preload("res://match_motion.gd")
const SkillFx = preload("res://skill_fx.gd")
const Status = preload("res://match_status.gd")
const DefenseTrack = preload("res://defense_track.gd")
const MatchActions = preload("res://match_actions.gd")
const CLOCK_RATE = 45.0
const FULL_MATCH_RATE = MatchActions.RATE
const FINAL = 5400.0
const EVENTS = {"kickoff":"中圈开球", "pass":"传球", "dribble":"带球突破", "intercept":"拦截成功", "shot":"起脚射门", "save":"门将扑救", "goal":"进球！", "domain":"绝对领域阻止进球", "rewind":"时光倒流，越位，进球无效", "miss":"射偏出界", "goal_kick":"门将球门球", "halftime":"中场休息", "end":"全场结束"}
const LOCAL_ACTIONS = {"release":"出球","prepare":"蓄力"}
const NEW_EVENTS={"bond":"羁绊发动","pass_start":"出球","collision":"碰撞倒地","inertia":"惯性滑行","deflect":"反弹","loose":"无人控球","recover":"拿到球权","foul":"犯规","out":"出界","penalty":"点球","direct_free_kick":"直接任意球","indirect_free_kick":"间接任意球","corner":"角球","throw_in":"界外球"}
const DETAILS={"near":"近点","far":"远点","center":"中路","edge":"禁区边缘","short":"短角球","touchline":"边线","goal_line":"底线","skill_rebound":"技能补射回传","block":"封堵","pass":"断传","tackle":"抢断"}
const TEAM_COLORS = [Color("ff7066"),Color("71c6ff")]
var report:Dictionary
const Reel=preload("res://match_reel.gd")
var clips:=[]
var reel_ready:=false
var clip_index:=-1
var clip_cursor:=0.0
var drill:=false
var back_to_album:Callable
var preview_version:=0
var preview_start:=0.0
var back_label:="返回图鉴"
var preview_note:Label
var elapsed:=0.0
var speed:=0.5
var paused:=false
var index:=0
var display_times:=PackedFloat64Array()
var actions:MatchActions
var pitch:Control
var score:Label
var clock:Label
var action:Label
var controls:Control
const Ratings=preload("res://match_ratings.gd")
var analysis_data:={}
var summary:Control
const MatchSound=preload("res://match_sound.gd")
var sound:MatchSound
var app
const SkillTrack=preload("res://skill_track.gd")
var track:SkillTrack

static func integer(n,limit:int) -> bool:
	return (n is float or n is int) and n>=0 and n<=limit and n==int(n)

static func pair(values,x:int,y:int) -> bool:
	return values is Array and values.size()==2 and integer(values[0],x) and integer(values[1],y)

static func timed(data:Dictionary) -> bool:
	return data.get("rules","") is String and data.get("rules","").begins_with("attributes-v1")

static func bond_target(kind:String,source:int,target:int) -> bool:
	if kind=="duo":return source!=target and source/7==target/7
	return source==target

static func valid_timing(e:Dictionary,previous:int) -> bool:
	var ms=e.get("ms",0)
	if not integer(ms,5400000) or ms<previous or int(ms)/1000!=e.second:return false
	if not e.get("detail","") is String or not integer(e.get("height",0),244) or not integer(e.get("wall",0),4) or not integer(e.get("speed",0),2147483647):return false
	if e.has("aim"):
		if not e.aim is Array or e.aim.size()!=2:return false
		for n in e.aim:
			if not (n is float or n is int) or not integer(absf(n),2147483647):return false
	if e.kind in ["collision","inertia"]:
		if not integer(e.get("until_ms"),ms+3000) or e.until_ms<=ms:return false
	if e.kind=="bond":
		if not Status.BONDS.has(e.get("detail")) or e.skill.strip_edges().is_empty():return false
		if not bond_target(e.detail,e.actor,e.target):return false
		if not integer(e.get("until_ms"),5400000) or e.until_ms<ms or ms==5400000:return false
		# A dismissal during the same duel can end a link immediately.
		if e.until_ms==ms and e.detail!="duo":return false
	if e.kind=="halftime" and ms!=2700000:return false
	if e.kind=="end" and ms!=5400000:return false
	if e.get("rebound",false) and e.kind!="shot":return false
	return true

static func playable(data:Dictionary) -> bool:
	var modern:=timed(data)
	for key in ["players","clubs","score","shots","saves","events"]:
		if not data.get(key) is Array:return false
		if key!="events" and data[key].size()!=(14 if key=="players" else 2):return false
	if data.events.size()<2 or not data.clubs.all(func(c):return c is String):return false
	for player in data.players:
		if not player is Dictionary or not player.get("name") is String or player.name.strip_edges().is_empty():return false
	if not data.get("statuses",[]) is Array:return false
	if not data.get("incidents",[]) is Array:return false
	if not data.get("marks",[]) is Array:return false
	if not data.get("transfers",[]) is Array:return false
	var timelines:={"status_ms":"statuses","transfer_ms":"transfers","mark_ms":"marks","incident_ms":"incidents"}
	for key in timelines:
		var times=data.get(key,[])
		if not times is Array or times.size()>data.get(timelines[key],[]).size():return false
		for value in times:
			if key in ["status_ms","transfer_ms"]:
				if not pair(value,5400000,5400000) or value[0]>value[1]:return false
			elif not integer(value,5400000):return false
	for mark in data.get("marks",[]):
		if not mark is Dictionary or not integer(mark.get("actor"),13) or not integer(mark.get("target"),13) or not integer(mark.get("second"),5400):return false
	for row in data.get("transfers",[]):
		if not row is Dictionary or not integer(row.get("source"),13) or not integer(row.get("stat"),4):return false
		if not integer(row.get("start"),5400) or not integer(row.get("end"),5400) or row.start>row.end or (not modern and row.start==row.end):return false
		if not row.get("points") is Array or row.points.size()!=14:return false
		for i in 14:
			var n=row.points[i]
			if not (n is float or n is int) or not integer(absf(n),2147483647):return false
			if n!=0 and (n>0)!=(i/7==int(row.source)/7):return false
	var departures:={}
	for entry in data.get("incidents",[]):
		if not entry is Dictionary or not Status.INCIDENTS.has(entry.get("kind")):return false
		if not integer(entry.get("player"),13) or not integer(entry.get("second"),5400):return false
		if entry.kind!="yellow":departures[int(entry.player)]=entry.second
	var intervals:={}
	for i in data.get("statuses",[]).size():
		var s=data.statuses[i]
		if not s is Dictionary:return false
		var bond:=modern and Status.BONDS.has(s.get("kind"))
		if not bond and not Status.KINDS.has(s.get("kind")):return false
		if not integer(s.get("source"),13) or not integer(s.get("target"),13) or not integer(s.get("stat"),14 if s.kind=="attribute" else 4):return false
		if not integer(s.get("start"),5400) or not integer(s.get("end"),5400) or s.start>s.end or (not modern and s.start==s.end):return false
		var percent=s.get("percent")
		if not (percent is int or percent is float) or not integer(absf(percent),2147483647):return false
		if bond and (s.stat!=0 or percent<=0 or not bond_target(s.kind,s.source,s.target)):return false
		if s.kind=="shot_chance" and (percent>=0 or percent < -100):return false
		if s.kind=="injury" and percent>=0:return false
		var key:="%d/%d/%s/%d"%[s.source,s.target,s.kind,s.stat]
		if not intervals.has(key):intervals[key]=[]
		var span:=Status.span(data.get("status_ms",[]),i,s)
		for old in intervals[key]:
			if span[0]<old[1] and old[0]<span[1]:return false
		intervals[key].append(span)
	for key in ["score","shots","saves"]:
		if not pair(data[key],5400,5400):return false
	var previous:=-1
	var last_shot:Dictionary={}
	var rebound_ready:={}
	var prior:Dictionary={}
	for e in data.events:
		if not e is Dictionary or not e.get("skill") is String:return false
		if not EVENTS.has(e.get("kind")) and not (modern and NEW_EVENTS.has(e.get("kind"))):return false
		if not integer(e.get("second"),5400) or (not modern and e.second<=previous):return false
		if not integer(e.get("actor"),13) or not integer(e.get("target"),13):return false
		if not pair(e.get("ball"),1000,600) or not pair(e.get("score"),5400,5400):return false
		if not e.get("positions") is Array or e.positions.size()!=14:return false
		for pos in e.positions:
			if not pair(pos,1000,600):return false
		if not e.get("rebound",false) is bool:return false
		if not e.get("direct_save",false) is bool or (e.get("direct_save",false) and e.kind!="save"):return false
		if not e.get("dribble_skill","") is String or (e.get("dribble_skill","")!="" and e.kind!="intercept"):return false
		if modern:
			if not valid_timing(e,previous):return false
			previous=int(e.get("ms",0))
			continue
		if e.get("rebound",false):
			if e.kind!="shot" or not e.skill.is_empty() or last_shot.is_empty() or last_shot.get("rebound",false):return false
			var actor:=int(e.actor)
			if int(last_shot.actor)/7!=actor/7 or prior.second!=last_shot.second+4 or e.second!=prior.second+1:return false
			if e.score!=prior.score or prior.score!=last_shot.score or departures.get(actor,5401)<=e.second:return false
			if e.second+6>=(2700 if last_shot.second<2700 else 5400) or e.second<rebound_ready.get(actor,0):return false
			var player:Dictionary=data.players[actor]
			if player.get("active")!=true or not player.get("skill_rule") is Dictionary:return false
			var rule=player.skill_rule.get("rebound")
			var condition:String={"miss":"miss","save":"save","intercept":"block"}.get(prior.kind,"")
			if condition=="" or not rule is Dictionary or rule.get(condition)!=true:return false
			if not integer(rule.get("chance"),10000) or not rule.chance or not integer(rule.get("cooldown"),5400) or rule.cooldown<2700:return false
			rebound_ready[actor]=e.second+rule.cooldown
		if e.kind in ["domain","rewind"] and (prior.get("kind")!="shot" or e.score!=prior.score):return false
		if prior.get("kind")=="shot":
			if e.second!=prior.second+4 or prior.target!=(7 if prior.actor<7 else 0):return false
			if e.kind=="save":
				if departures.get(int(e.actor),5401)<=prior.second:return false
				if e.actor!=prior.target or e.target!=prior.actor:return false
			elif e.kind=="intercept":
				var frozen_keeper:bool=data.get("statuses",[]).any(func(s):return s.kind in Status.LOCKS and s.target==prior.target and s.start<=e.second and e.second<s.end)
				if (not frozen_keeper and departures.get(int(prior.target),5401)>prior.second) or e.target!=prior.actor:return false
				if int(e.actor)/7==int(prior.actor)/7 or departures.get(int(e.actor),5401)<=e.second:return false
			elif e.kind in ["rewind","domain"]:
				if e.target!=prior.actor or e.ball!=e.positions[int(e.actor)]:return false
				if e.kind=="rewind" and (e.skill.is_empty() or departures.get(int(e.actor),5401)<e.second):return false
				if e.kind=="domain" and not e.skill.is_empty():return false
				if int(e.actor)/7==int(prior.actor)/7:
					if e.kind=="rewind":return false
					for i in range(int(prior.target),int(prior.target)+7):
						if departures.get(i,5401)>e.second:return false
			elif e.kind in ["goal","miss"]:
				if e.actor!=prior.actor or e.target!=prior.target:return false
			else:return false
		if e.kind=="shot":last_shot=e
		if prior.get("kind")=="miss" and e.kind!="goal_kick" and not e.get("rebound",false):
			if departures.size()!=14 or e.kind not in ["halftime","end"]:return false
		if e.kind=="miss":
			if prior.get("kind")!="shot" or prior.actor!=e.actor or prior.target!=e.target or not e.skill.is_empty():return false
			if e.second!=prior.second+4:return false
			var keeper:=7 if e.actor<7 else 0
			if e.target!=keeper or e.ball[0]!=(1000 if e.actor<7 else 0) or e.ball[1]!=460:return false
		if e.kind=="goal_kick":
			if e.target!=e.actor or not e.skill.is_empty() or departures.get(int(e.actor),5401)<=e.second:return false
			if prior.get("kind")!="miss" or e.ball!=e.positions[int(e.actor)]:return false
			if prior.target!=e.actor and departures.get(int(prior.target),5401)>prior.second:
				if not data.get("statuses",[]).any(func(s):return s.kind in Status.LOCKS and s.target==prior.target and s.start<=e.second and e.second<s.end):return false
			if e.second!=prior.second+2:return false
		previous=int(e.second)
		prior=e
	var first:Dictionary=data.events.front()
	return first.kind=="kickoff" and first.second==0 and (not modern or first.get("ms",0)==0) and data.events.back().second==FINAL and data.events.back().kind=="end" and data.events.back().score==data.score

static func event_ms(e:Dictionary) -> int:
	return int(e.get("ms",e.second*1000))

# Match the actual roster at the instant of the cast, not the final roster.
# A missing precision entry only lowers the resolution of that particular row.
static func effect_count(data:Dictionary,e:Dictionary,effect:Dictionary,end_ms:int) -> int:
	var start:=event_ms(e)
	var side:=int(e.actor)/7
	if effect.scope=="enemies":side=1-side
	var pending:=range(side*7,side*7+7)
	for i in data.get("incidents",[]).size():
		var entry:Dictionary=data.incidents[i]
		if entry.kind=="yellow" or Status.instant(data.get("incident_ms",[]),i,entry)>start:continue
		if entry.player==e.actor:return -1
		pending.erase(int(entry.player))
	var count:=pending.size()
	var times:Array=data.get("status_ms",[])
	for i in data.get("statuses",[]).size():
		var s:Dictionary=data.statuses[i]
		if s.source!=e.actor or s.kind!=effect.kind or s.percent!=effect.percent or s.stat!=effect.stat:continue
		if i<times.size():
			if times[i][0]!=start or times[i][1]!=end_ms:continue
		elif s.start!=e.second or s.end!=end_ms/1000:continue
		if int(s.target) not in pending:return -1
		pending.erase(int(s.target))
	return count if pending.is_empty() else -1

static func has_red_black_intercept(data:Dictionary) -> bool:
	if not playable(data):return false
	var found:=false
	var matched:=0
	for e in data.events:
		if e.kind!="intercept" or e.skill.is_empty():continue
		var player:Dictionary=data.players[int(e.actor)]
		if not player.get("active") is bool or not player.active:return false
		if not player.get("skill") is String or player.skill.strip_edges().is_empty() or e.skill!=player.skill:return false
		var rule:=SkillFx.rule_for(player)
		if SkillFx.red_black_description(rule).is_empty():return false
		found=true
		# 每次发动都必须有完整的两队状态，不能只播放断球动画。
		for effect in rule.effects:
			var count:=effect_count(data,e,effect,mini(5400000,event_ms(e)+int(effect.seconds)*1000))
			if count<0:return false
			matched+=count
	return found and matched==dedicated_status_count(data)

static func dedicated_status_count(data:Dictionary) -> int:
	var count:=0
	for s in data.get("statuses",[]):
		if Status.BONDS.has(s.kind):continue
		var rule=data.players[int(s.source)].get("skill_rule")
		if rule is Dictionary and rule.get("id") is String and rule.id in [SkillFx.CROWN,SkillFx.RED_BLACK]:count+=1
	return count

static func has_preview(data:Dictionary,version:int) -> bool:
	if version not in [105,301] or not playable(data):return false
	var actor:=6 if version==105 else 1
	var player:Dictionary=data.players[actor]
	var rule:=SkillFx.rule_for(player)
	var id:String=SkillFx.CROWN if version==105 else SkillFx.RED_BLACK
	if not player.get("active") is bool or not player.active or not player.get("skill") is String or player.skill.is_empty():return false
	if rule.get("id")!=id:return false
	if version==301:return not SkillFx.red_black_description(rule).is_empty() and has_red_black_intercept(data) and data.events.any(func(e):return e.actor==actor and e.kind==rule.trigger and e.skill==player.skill)
	var found:=false
	var matched:=0
	for i in data.events.size():
		var e:Dictionary=data.events[i]
		if e.actor!=actor or e.kind!=rule.trigger or e.skill.is_empty():continue
		if e.skill!=player.skill:return false
		found=true
		var end:=mini(5400000,event_ms(e)+int(rule.effects[0].seconds)*1000)
		# 同来源定时效果会在下一次真实发动时刷新，旧区间可能提前结束。
		for next in data.events.slice(i+1):
			if next.actor==actor and next.kind==rule.trigger and next.skill==player.skill:
				end=mini(end,event_ms(next))
				break
		var count:=effect_count(data,e,rule.effects[0],end)
		if count<0:return false
		matched+=count
	return found and matched==dedicated_status_count(data)

static func preview_time(data:Dictionary,version:int) -> float:
	var actor:=6 if version==105 else 1
	for i in range(1,data.events.size()):
		var e:Dictionary=data.events[i]
		if e.actor!=actor or e.skill.is_empty() or e.kind!=("shot" if version==105 else "intercept"):continue
		var prior:=i-1
		while prior>0 and data.events[prior].kind=="bond":prior-=1
		var previous:float=data.events[prior].second
		if version==105:return lerpf(previous,e.second,Motion.CHARGE_START*0.75)
		return maxf(0,e.second-CLOCK_RATE)
	return 0.0

var contest_title:=""
var nation_opponent:=false
var actor_photo:TextureRect
var photo_actor:=-1

func actor_profile(actor:int) -> Dictionary:
	var player:Dictionary=report.players[actor]
	if player.has("portrait_file"):return player
	var id=player.get("id",0)
	if not (id is int or id is float) or id<=0 or not app.get("team") is Dictionary:return {}
	# National opponents use version IDs; club reports use owned player IDs.
	var version=player.get("version_id")
	if version==null:
		if nation_opponent and actor>=7:version=id
		else:version=R.find(app.team.get("players",[]),"id",id).get("version_id")
	if version==null or R.find(app.team.get("versions",[]),"id",version).get("name")!=player.name:return {}
	return R.profile_for(app.team.get("version_profiles"),version)
var on_friendly_end:=Callable()

func render(host,data:Dictionary,is_drill:=false):
	if not playable(data):return
	render_validated(host,data,is_drill)

func render_validated(host,data:Dictionary,is_drill:=false):
	name="Practice"
	drill=is_drill
	app=host
	report=data
	if timed(report):
		var parsed:=DefenseTrack.parse(report.get("motion"),report.events)
		if not parsed.is_empty():
			actions=MatchActions.new()
			actions.build(report,parsed)
			display_times=actions.timeline
		else:display_times=playback_times(report.events)
	speed=default_speed()
	if preview_version in [105,301]:
		preview_start=preview_time(report,preview_version)
		elapsed=preview_start
	bold_font=app.bold_font
	place(app.page,self,0,0,1280,720)
	var stadium:TextureRect=image(self,Pitch.GRASS if not actions else load("res://assets/seabreeze_field.png"),0,0,1280,720)
	stadium.stretch_mode=TextureRect.STRETCH_KEEP_ASPECT_COVERED
	stadium.modulate=Color("656977")
	stadium.mouse_filter=Control.MOUSE_FILTER_STOP
	cover_window(stadium)
	pitch=Pitch.new()
	place(self,pitch,0,0,1280,720)
	var bar:=box(self,296,12,688,61,Color("17191aee"),Color("c0c0c0"),8)
	for i in 2:
		box(bar,10+i*661,8,7,45,TEAM_COLORS[i],Color.TRANSPARENT,2)
		center(bar,report.clubs[i],23+410*i,5,232,50,22,Color.WHITE,true)
	box(bar,261,4,166,53,Color("deded9"),Color("ffffff"),4)
	score=center(bar,"",262,3,164,54,31,Color("202327"),true)
	box(self,515,74,250,36,Color("131515e8"),Color("777777"),6)
	clock=center(self,"",515,74,250,36,19,Color.WHITE,true)
	box(self,0,648,1280,72,Color("161717f5"),Color("797979"),0)
	text(self,contest_title if contest_title!="" else ("技能演练" if drill else "练习赛"),15,655,110,56,20,GOLD,true)
	if preview_version==105:
		var note:=box(self,158,586,964,60,Color("111e2dec"),Color("81bce6"),5)
		preview_note=center(note,"",8,0,948,60,16,Color("d5f3ff"),true)
		preview_note.name="PreviewStatus"
	elif contest_title.is_empty() and back_to_album.is_valid():
		var rule:=SkillFx.rule_for(report.players[1])
		var lines:=SkillFx.red_black_description(rule)
		if not lines.is_empty():
			var note:=box(self,158,613,964,33,Color("211414e8"),Color("915252"),5)
			center(note,lines[3].replace("上述效果","团队效果")+"  "+lines[4],0,0,964,33,16,GOLD,true)
	box(self,127,665,1,37,Color("777777"))
	action=text(self,"",149,655,532,56,20,Color.WHITE,true)
	actor_photo=image(self,null,141,660,48,48)
	actor_photo.name="MatchPortrait"
	if preview_version==0 and "net" in app and app.net!=null and app.net.get_script()==preload("res://network.gd") and not app.net.token.is_empty():
		track=SkillTrack.new()
		track.bind(self)
		app.net.message_request("skill-animations",{},receive_films)
	controls=Control.new()
	place(self,controls,0,0,1280,720)
	summary=Control.new()
	place(self,summary,0,0,1280,720)
	refresh_buttons()
	update_frame()
	if "match_crowd" in app and elapsed<FINAL:
		sound=MatchSound.new()
		add_child(sound)
		sound.setup(app)
		sound.reset(index,elapsed==0)

func refresh_buttons():
	clear(controls)
	if back_to_album.is_valid():
		app.dialog_button(controls,back_label,1110,662,144,44,back_to_album).name="PreviewBackButton"
	else:
		app.dialog_button(controls,"返回阵容" if drill else "返回主城",1110,662,144,44,app.show_tab.bind(1 if drill else 0))
	if elapsed>=FINAL and preview_version==0:
		if not clips.is_empty():app.dialog_button(controls,"精彩集锦",814,662,147,44,play_clip.bind(0),true).name="Highlights"
		app.dialog_button(controls,"重播",977,662,115,44,replay,true)
		return
	app.dialog_button(controls,"继续" if paused else "暂停",698,662,110,44,toggle_pause).name="PauseButton"
	var rate:Button=app.dialog_button(controls,"倍速",824,662,137,44,cycle_speed)
	rate.name="SpeedButton"
	rate.add_theme_constant_override("h_separation",0)
	rate.alignment=HORIZONTAL_ALIGNMENT_LEFT
	for state in ["normal","hover","pressed"]:
		rate.get_theme_stylebox(state).content_margin_left=20
	center(controls,"×"+String.num(speed).trim_suffix(".0"),894,662,56,44,20,GOLD,true)
	if clip_index>=0:
		var c:Dictionary=clips[clip_index]
		var badge:=box(controls,16,22,264,47,Color("101e2cef"),GOLD,6)
		center(badge,"%d/%d  %s%s"%[clip_index+1,clips.size(),c.label,"  %d km/h"%c.speed if c.speed>0 else ""],0,0,264,47,17,GOLD,true)
		app.dialog_button(controls,"下一段" if clip_index+1<clips.size() else "结束",977,662,115,44,play_clip.bind(clip_index+1),true)
		app.dialog_button(controls,"退出集锦",1120,22,134,44,finish)
	elif preview_version>0:
		app.dialog_button(controls,"重播技能",977,662,115,44,replay_skill,true).name="ReplaySkillButton"
	else:app.dialog_button(controls,"跳过",977,662,115,44,finish,true)

func toggle_pause():
	paused=not paused
	if sound:sound.set_paused(paused)
	refresh_buttons()

func default_speed() -> float:
	return 1.0 if actions or drill or preview_version>0 else 0.5

func cycle_speed():
	speed=(1.0 if drill or preview_version>0 else 0.5) if speed==4 else speed*2
	refresh_buttons()

func receive_films(data:Dictionary):
	if track and not data.has("error"):
		track.prepare(data.get("items"),report,app.team.get("players",[]),nation_opponent,Status.clock_ms(elapsed))

func _process(delta:float):
	advance(delta)
	if track and not paused and elapsed<FINAL:track.tick(Status.clock_ms(elapsed),delta*speed)
	if sound and not paused and elapsed<FINAL:sound.update(report.events,index)

# Reserve screen time for subsecond actions, then normalize to the original
# match duration. Equal timestamps remain a single ordered group.
static func playback_times(events:Array) -> PackedFloat64Array:
	var times:=PackedFloat64Array([0.0])
	var minimum:=0.0
	for i in events.size()-1:
		var e:Dictionary=events[i]
		var span:float=events[i+1].get("ms",0)-e.get("ms",0)
		if e.kind in ["shot","save","deflect","goal"] or e.skill!="":minimum=24000.0
		elif e.kind in ["pass_start","collision","inertia"]:minimum=maxf(minimum,8000)
		times.append(times[i]+(maxf(minimum,span) if span>0 else 0.0))
		if span>0:minimum=0.0
	var scale_factor:=FINAL/times[-1]
	for i in times.size():times[i]*=scale_factor
	times[-1]=FINAL
	return times

func play_clip(n:int):
	if n>=clips.size():
		finish()
		return
	clear(summary)
	clip_index=n
	clip_cursor=clips[n].start
	paused=false
	speed=1.0
	seek_clip()
	if track:track.reset(Status.clock_ms(elapsed))
	if sound:
		sound.set_paused(false)
		sound.reset(index,false)
	refresh_buttons()

func seek_clip():
	index=clampi(display_times.bsearch(clip_cursor,false)-1,0,display_times.size()-2)
	var t:=inverse_lerp(display_times[index],display_times[index+1],clip_cursor)
	t=actions.progress(index,t,false)
	elapsed=lerpf(report.events[index].get("ms",0),report.events[index+1].ms,t)/1000.0
	update_frame()

func advance_clip(delta:float):
	var c:Dictionary=clips[clip_index]
	var slow:=smoothstep(c.kick-0.4*FULL_MATCH_RATE,c.kick,clip_cursor)*(1.0-smoothstep(c.impact,c.impact+0.45*FULL_MATCH_RATE,clip_cursor))
	# Very short reports stretch one flight across minutes of normalized time.
	var step:=delta*speed*FULL_MATCH_RATE*lerpf(1.0,c.slow,slow)
	if clip_cursor<c.kick:clip_cursor=minf(c.kick,clip_cursor+step)
	elif clip_cursor<c.impact:
		var compression:=maxf(1.0,(c.impact-c.kick)/(2.0*FULL_MATCH_RATE))
		clip_cursor=minf(c.impact,clip_cursor+step*compression)
	else:clip_cursor+=step
	if clip_cursor>=c.stop:play_clip(clip_index+1)
	else:seek_clip()

func advance(delta:float, match_seconds:=false):
	if paused or elapsed>=FINAL:return
	if clip_index>=0:
		advance_clip(delta)
		return
	var step:=delta*(FULL_MATCH_RATE if actions else CLOCK_RATE)*speed
	if match_seconds:elapsed=minf(FINAL,elapsed+delta*speed)
	elif display_times.is_empty():elapsed=minf(FINAL,elapsed+step)
	else:
		var events:Array=report.events
		if index+1>=events.size():
			finish(true)
			return
		var t:=inverse_lerp(events[index].get("ms",0),events[index+1].ms,elapsed*1000.0)
		if actions:t=actions.progress(index,t,true)
		var cursor:=lerpf(display_times[index],display_times[index+1],t)+step
		while index+1<events.size() and display_times[index+1]<=cursor:index+=1
		if index+1==events.size():elapsed=FINAL
		else:
			t=inverse_lerp(display_times[index],display_times[index+1],cursor)
			if actions:t=actions.progress(index,t,false)
			elapsed=lerpf(events[index].get("ms",0),events[index+1].ms,t)/1000.0
	if Status.clock_ms(elapsed)>=5400000:finish(true)
	else:update_frame()

func update_frame():
	var events:Array=report.events
	var modern:=timed(report)
	var key:="ms" if modern else "second"
	var now:=Status.clock_ms(elapsed) if modern else floori(elapsed)
	while index>0 and events[index].get(key,0)>now:index-=1
	while index+1<events.size() and events[index+1].get(key,0)<=now:index+=1
	var e:Dictionary=events[index]
	# Bond rows precede the actual shot at the same instant. Keep its charge cue.
	var upcoming:=mini(index+1,events.size()-1)
	while events[upcoming].kind=="bond" and upcoming+1<events.size() and event_ms(events[upcoming+1])==event_ms(events[upcoming]):upcoming+=1
	var next:Dictionary=events[upcoming]
	var frame:=Motion.sample_timed(report,index,elapsed,actions) if modern else Motion.sample(e,next,elapsed,report.get("statuses",[]),report.get("incidents",[]))
	Status.append_transfers(frame,report.get("transfers",[]),elapsed,report.get("transfer_ms",[]))
	frame.fx=SkillFx.sample(frame,e,next,report.players)
	var shown:Dictionary=frame.shown
	if modern and frame.fx.get("stage")=="charge":
		shown={"kind":"prepare","actor":frame.fx.actor}
		frame.focus=int(frame.fx.actor)
	pitch.present(frame,report.players)
	score.text="%d : %d"%e.score
	var phase:="上半场" if elapsed<2700 else "下半场"
	if e.kind=="halftime":phase="中场"
	if elapsed>=FINAL:phase="终场"
	clock.text="%s    %02d : %02d"%[phase,int(elapsed)/60,int(elapsed)%60]
	var actor:=int(shown.actor)
	if actor_photo:
		if photo_actor!=actor:
			photo_actor=actor
			actor_photo.texture=face_texture(actor_profile(actor))
		actor_photo.visible=actor_photo.texture!=null and e.kind not in ["halftime","end"]
		action.position.x=199 if actor_photo.visible else 149
		action.size.x=681-action.position.x
	var side:=actor/7
	var verb:String=LOCAL_ACTIONS.get(shown.kind,EVENTS.get(shown.kind,NEW_EVENTS.get(shown.kind)))
	if shown.get("rebound",false):verb="立即补射"
	if shown.get("direct_save",false):verb="直接扑救成功"
	if shown.kind=="goal_kick" and actor%7!=0:verb="开球门球"
	if modern:
		var detail:String=shown.get("detail","")
		if shown.kind=="save":verb=("直接" if shown.get("direct_save",false) else "")+frame.save_style+("脱手" if detail=="spill" else "抱稳")
		if shown.kind=="foul":verb+=" · "+NEW_EVENTS.get(detail,"判罚")
		if shown.kind in ["corner","out","intercept","deflect"] and DETAILS.has(detail):verb+=" · "+DETAILS[detail]
		if shown.kind=="shot" and shown.get("speed",0)>0:verb+="  %d km/h"%shown.speed
		if shown.get("wall",0):verb+=" · %d人墙"%shown.wall
		if frame.restart:
			var restart:Dictionary=frame.restart
			var label:String=NEW_EVENTS.get(restart.kind,EVENTS.get(restart.kind))
			if restart.kind=="corner":label+=" · "+DETAILS.get(restart.get("detail",""),"自动")
			if restart.get("wall",0):label+=" · %d人墙"%restart.wall
			verb=label+"  "+verb
	action.text="%s  %d 号   %s"%["红队" if side==0 else "蓝队",actor%7+1,verb]
	if frame.get("ready",false):action.text="%s  中圈准备开球"%["蓝队" if side==0 else "红队"]
	if shown.kind=="pass":action.text+="  →  %d 号"%[int(shown.target)%7+1]
	if not frame.fx.is_empty():action.text+="    【%s】"%frame.fx.name
	var duel:Dictionary=frame.get("duel",shown)
	if duel.get("dribble_skill","")!="":
		var target:=int(duel.target)
		action.text+="\n%s  %d 号   突破被断【%s】"%["红队" if target<7 else "蓝队",target%7+1,duel.dribble_skill]
	elif frame.has("bonds"):
		action.text+="\n羁绊【%s】"%"】【".join(frame.bonds)
	action.add_theme_color_override("font_color",TEAM_COLORS[side])
	if e.kind in ["halftime","end"]:
		action.text="中场休息" if e.kind=="halftime" else ("全场结束" if contest_title!="" else "本场练习结束，不消耗道具或发放奖励")
		action.add_theme_color_override("font_color",LIGHT)
	if is_instance_valid(preview_note):
		var rule:=SkillFx.rule_for(report.players[6])
		var current:bool=frame.fx.get("effect")==SkillFx.CROWN
		var first:="本次射正率 +%d 个百分点（%d%%）  |  射正后条件进球率 +%d 个百分点"%[rule.on_target_bonus,mini(100,80+rule.on_target_bonus),rule.goal_bonus] if current else "试用规则：基础射正 80% / 技能 95%，射正后条件进球 +13 个百分点"
		var second:="冷却 5 比赛分钟；增益从真实出脚时刻开始，不改变俱乐部资产。"
		for i in frame.statuses.size():
			var s:Dictionary=frame.statuses[i]
			if s.source==6 and s.kind=="stat" and s.stat==0 and s.percent==4:
				var remaining:=Status.remaining_seconds(Status.timer_end(s,report.players[6],frame.status_ms[i]),elapsed)
				second="全队进攻 +4%%（含门将）  %02d:%02d   |   冷却 5 比赛分钟"%[remaining/60,remaining%60]
				break
		preview_note.text=first+"\n"+second

func finish(natural:=false):
	if summary.get_child_count()>0:return
	clip_index=-1
	if not reel_ready and actions and preview_version==0:
		clips=Reel.build(report,display_times)
		reel_ready=true
	if track:track.film.hide()
	if sound:sound.stop(natural)
	elapsed=FINAL
	update_frame()
	refresh_buttons()
	if preview_version==0 and analysis_data.is_empty():analysis_data=Ratings.build(report)
	show_result()
	if on_friendly_end.is_valid():
		var settle:=on_friendly_end
		on_friendly_end=Callable()
		settle.call()

func mvp_text() -> String:
	var winners:Array=analysis_data.winners
	if winners.is_empty():return "暂无突出表现"
	var i:int=winners[0]
	var r:Dictionary=analysis_data.rows[i]
	if winners.size()>1:return "并列 MVP  ·  %d 人    %.1f 分"%[winners.size(),r.rating]
	return "MVP  %s · %s   %.1f 分   |   %s"%[report.clubs[i/7],report.players[i].name,r.rating,Ratings.highlights(r)]

func show_ratings(side:int):
	if elapsed<FINAL or analysis_data.is_empty():return
	clear(summary)
	screen_layer(summary,Color("070d19aa"),false)
	var panel:=box(summary,72,51,1136,558,Color("101e30fc"),Color("506681"),12)
	panel.name="RatingsPanel"
	text(panel,"赛后评分",28,12,166,48,26,GOLD,true)
	for team in 2:
		var tab:Button=app.dialog_button(panel,report.clubs[team],202+team*294,14,278,46,show_ratings.bind(team),team==side)
		tab.clip_text=true
		tab.name="TeamStats%d"%team
	app.dialog_button(panel,"返回比分",950,14,160,46,show_result).name="BackToScore"
	var shots:=int(report.shots[side])
	var goals:=int(report.score[side])
	var conversion:="转化率 %.0f%%"%(100.0*goals/shots) if shots>0 else "未形成射门"
	text(panel,mvp_text(),30,66,730,40,20,GOLD,true)
	text(panel,"%d 射门   %d 进球   %s"%[shots,goals,conversion],768,66,334,40,18,LIGHT,false,HORIZONTAL_ALIGNMENT_RIGHT)
	var titles:=["评分","进球","助攻","射门","传成","过人","抢截","封堵","扑救","犯规","黄/红"]
	var fields:=["goals","assists","shots","passes","dribbles","cuts","blocks","saves","fouls"]
	box(panel,18,110,1100,38,Color("263a50"),Color.TRANSPARENT,4)
	text(panel,"位置    球员",32,110,240,38,17,LIGHT,true)
	for col in titles.size():center(panel,titles[col],280+col*75,110,75,38,17,LIGHT,true)
	for slot in 7:
		var i:=side*7+slot
		var r:Dictionary=analysis_data.rows[i]
		var y:=150+slot*46
		var best:bool=i in analysis_data.winners
		box(panel,18,y,1100,44,Color("493f26") if best else (Color("192c41") if slot%2==0 else Color("142438")),Color.TRANSPARENT,4)
		center(panel,Ratings.ROLES.get(r.role,"球员"),23,y,58,44,16,TEAM_COLORS[side],true)
		text(panel,report.players[i].name,90,y,185,44,19,GOLD if best else LIGHT,true)
		center(panel,"%.1f"%r.rating,280,y,75,44,22,GOLD if best else Color("7fe7ce"),true).name="Rating%d"%i
		for col in fields.size():
			var value:int=r[fields[col]]
			center(panel,str(value),355+75*col,y,75,44,19,LIGHT if value else Color("8095af"))
		center(panel,"%d/%d"%[r.yellow,r.red],1030,y,75,44,18,Color("ff947c") if r.red else (GOLD if r.yellow else LIGHT))
	center(panel,"基础 6.0 分  ·  按位置侧重得分、组织、防守或扑救，犯规与吃牌扣分。金色行标记 MVP。",20,479,1096,34,17,LIGHT)
	center(panel,"传成只计队友接到的传球；助攻只计同一回合进球前的最后一次传球，补射不计。",20,511,1096,32,16,Color("9cb4ce"))

func show_result():
	clear(summary)
	screen_layer(summary,Color("00000070"),false)
	move_child(controls,get_child_count()-1)
	var stats:=not analysis_data.is_empty()
	var panel:=box(summary,354,132 if stats else 185,572,442 if stats else 335,Color("252626fa"),Color("cacaca"),10)
	panel.get_theme_stylebox("panel").set_border_width_all(2)
	box(panel,4,4,564,54,Color("191919"),Color.TRANSPARENT,7)
	center(panel,"全场结束",20,4,532,54,26,GOLD,true)
	for i in 2:
		center(panel,report.clubs[i],12+316*i,75,232,43,21,TEAM_COLORS[i],true)
		center(panel,str(int(report.shots[i])),15+316*i,185,226,40,23,Color.WHITE,true)
		center(panel,str(int(report.saves[i])),15+316*i,230,226,40,23,Color.WHITE,true)
	center(panel,score.text,110,110,352,68,43,Color.WHITE,true)
	center(panel,"射门",206,185,160,40,19)
	center(panel,"扑救",206,230,160,40,19)
	if stats:
		center(panel,mvp_text(),12,321,548,42,18,GOLD,true).name="MatchMVP"
		app.dialog_button(panel,"球员评分与数据",146,373,280,50,show_ratings.bind(0),true).name="MatchRatings"
	center(panel,contest_title if contest_title!="" else ("技能演练  ·  固定训练队" if drill else "练习赛  ·  电脑对手"),26,275,520,41,17,Color("bbbbbb"))


func replay():
	clip_index=-1
	if sound:sound.set_paused(false)
	if track:track.reset(0)
	clear(summary)
	index=0
	elapsed=0.0
	paused=false
	speed=default_speed()
	refresh_buttons()
	update_frame()

	if sound:sound.reset(index,true)

func replay_skill():
	clear(summary)
	index=0
	elapsed=preview_start
	paused=false
	speed=default_speed()
	refresh_buttons()
	update_frame()
	if sound:sound.reset(index,elapsed==0)
