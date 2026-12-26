extends SceneTree

const Fx = preload("res://skill_fx.gd")
const Practice = preload("res://practice.gd")
const Motion = preload("res://match_motion.gd")
const Status = preload("res://match_status.gd")
var failures:=0
var ui

class OfflineNetwork:
	extends "res://network.gd"
	var requests:=[]
	var reply:Dictionary={}
	func send(path:String,data:Dictionary={},_key:="") -> Dictionary:
		requests.append([path,data.duplicate(true)])
		await get_tree().process_frame
		return reply.duplicate(true)

func expect(ok:bool,message:String):
	if not ok:
		failures+=1
		printerr("FAIL: ",message)

func crown_rule() -> Dictionary:
	return {"id":"blue_white_crown","effect":"blue_white_crown","trigger":"shot","dedicated":true,
		"bonus":0,"cooldown":300,"on_target_bonus":15,"goal_bonus":13,"effects":[
			{"scope":"allies","exclude_keeper":false,"kind":"stat","stat":0,"percent":4,"seconds":900}]}

func _initialize():
	_run.call_deferred()

func _run():
	check_rules()
	check_reports()
	check_precise_replay()
	check_status_integrity()
	check_red_black_identity()
	check_miss_chain()
	check_shot_outcomes()
	check_motion()
	check_fx()
	check_team_aura()
	await check_ui()
	if failures==0:print("PASS: preview rules, reports, motion, dedicated UI, replay and layouts")
	quit(1 if failures else 0)

func check_rules():
	var rule:=crown_rule()
	expect(Fx.rule_for({"skill_rule":rule})==rule,"accept real crown rule")
	var fx:=Fx.new()
	var has_description:=fx.has_method("crown_description")
	expect(has_description,"shared crown description must exist")
	if has_description:
		var lines:Array=fx.call("crown_description",rule)
		var text:="\n".join(lines)
		for part in ["80%","95%","15","13","4%","15 分钟","5 分钟","射正后"]:
			expect(text.contains(part),"crown explanation missing "+part)
		expect(fx.call("crown_description",JSON.parse_string(JSON.stringify(rule)))==lines,"JSON numeric rules match")
	for change in [{"on_target_bonus":null},{"on_target_bonus":15.5},{"on_target_bonus":-1},{"on_target_bonus":101},
		{"goal_bonus":"13"},{"goal_bonus":101},{"goal_bonus":-1},{"goal_bonus":0.5},{"trigger":"pass"},
		{"effect":"shot"},{"dedicated":false},{"bonus":20},{"cooldown":301},{"effects":[]}]:
		expect(Fx.rule_for({"skill_rule":rule.merged(change,true)}).is_empty(),"reject malformed crown "+str(change))
	for change in [{"on_target_bonus":14},{"on_target_bonus":16},{"goal_bonus":12},{"goal_bonus":14},{"on_target_bonus":16,"goal_bonus":14}]:
		var broken:=rule.merged(change,true)
		expect(Fx.rule_for({"skill_rule":broken}).is_empty(),"R3 crown requires confirmed 15/13 parameters "+str(change))
		expect(Fx.crown_description(broken).is_empty(),"R3 no description for an unconfirmed crown variant "+str(change))
		var data:=fixture()
		data.players[6].skill_rule=broken
		expect(not Practice.has_preview(data,105),"R3 reject report with changed crown probabilities "+str(change))
	for change in [{"scope":"enemies"},{"exclude_keeper":true},{"exclude_keeper":0},{"kind":"shot_chance"},{"stat":1},{"stat":false},{"percent":5},{"percent":"4"},{"seconds":899},{"seconds":900.5}]:
		var broken:=rule.duplicate(true)
		broken.effects[0].merge(change,true)
		expect(Fx.rule_for({"skill_rule":broken}).is_empty(),"reject malformed crown effect "+str(change))
	var duplicate:=rule.duplicate(true)
	duplicate.effects.append(rule.effects[0].duplicate())
	expect(Fx.rule_for({"skill_rule":duplicate}).is_empty(),"reject duplicate crown effects")
	for change in [{"scope":0},{"kind":false},{"exclude_keeper":0},{"stat":false},{"seconds":"900"},{"percent":null}]:
		var broken:=red_rule()
		broken.effects[0].merge(change,true)
		expect(Fx.red_black_description(broken).is_empty(),"invalid red-black effect must be safe "+str(change))

# Fixtures model the wire protocol only; production never synthesizes reports.
func event(kind:String,second:int,actor:int=6,target:int=7,ball:Array=[800,300],skill:="") -> Dictionary:
	var positions:=[]
	for i in 14:positions.append([80+i%7*110 if i<7 else 920-i%7*110,300])
	positions[0]=[50,300]
	positions[7]=[950,300]
	positions[6]=[750,300]
	return {"kind":kind,"second":second,"actor":actor,"target":target,"ball":ball.duplicate(),
		"positions":positions,"score":[0,0],"skill":skill}

func red_rule() -> Dictionary:
	return {"id":"red_black_soul","effect":"red_black_soul","trigger":"intercept","dedicated":true,
		"bonus":0,"direct_chance":35,"cooldown":900,"effects":[
			{"scope":"allies","exclude_keeper":false,"kind":"stat","stat":1,"percent":6,"seconds":900},
			{"scope":"allies","exclude_keeper":false,"kind":"stat","stat":3,"percent":6,"seconds":900},
			{"scope":"enemies","exclude_keeper":false,"kind":"shot_chance","stat":0,"percent":-8,"seconds":300}]}

func fixture(version:=105) -> Dictionary:
	var data:={"clubs":["红方训练队","蓝方训练队"],"players":[],"score":[0,0],"shots":[3,0] if version==105 else [0,0],"saves":[0,1] if version==105 else [0,0],
		"seed":2 if version==105 else 2338,"statuses":[],"events":[]}
	for i in 14:data.players.append({"name":"训练队%d"%i,"active":false,"skill":"","skill_rule":{}})
	var actor:=6 if version==105 else 1
	var skill:="蓝白加冕" if version==105 else "红黑之魂"
	var rule:=crown_rule() if version==105 else red_rule()
	data.players[actor].merge({"active":true,"skill":skill,"skill_rule":rule},true)
	data.events=[event("kickoff",0,6,6,[500,300])]
	if version==105:
		data.events.append_array([event("dribble",277,6,8,[750,300]),event("shot",337,6,7,[850,300],skill),
			event("save",341,7,6,[950,300]),event("pass",500,7,8,[700,300]),
			event("dribble",3765,6,8,[750,300]),event("shot",3825,6,7,[875,380],skill),
			event("miss",3829,6,7,[1000,460]),event("goal_kick",3831,7,7,[950,300]),
			event("pass",3900,7,8,[700,300]),event("dribble",4381,6,8,[750,300]),
			event("shot",4441,6,7,[875,380],skill),event("miss",4445,6,7,[1000,460]),
			event("goal_kick",4447,7,7,[950,300])])
	else:
		data.events.append_array([event("dribble",191,10,1,[420,300]),event("intercept",251,1,10,[380,300],skill),
			event("pass",311,1,3,[480,300])])
	data.events.append(event("end",5400))
	for index in data.events.size():
		var e:Dictionary=data.events[index]
		if e.skill.is_empty():continue
		for effect in rule.effects:
			var end:=mini(5400,e.second+effect.seconds)
			for next in data.events.slice(index+1):
				if next.actor==actor and next.skill==skill:
					end=mini(end,next.second)
					break
			for target in range(0 if effect.scope=="allies" else 7,7 if effect.scope=="allies" else 14):
				data.statuses.append({"source":actor,"target":target,"start":e.second,"end":end,
					"kind":effect.kind,"stat":effect.stat,"percent":effect.percent})
	return data

func red_twice_fixture() -> Dictionary:
	var data:=fixture(301)
	data.events.insert(4,event("intercept",1151,1,10,[380,300],"红黑之魂"))
	for effect in red_rule().effects:
		for target in range(0 if effect.scope=="allies" else 7,7 if effect.scope=="allies" else 14):
			data.statuses.append({"source":1,"target":target,"kind":effect.kind,"stat":effect.stat,
				"percent":effect.percent,"start":1151,"end":1151+effect.seconds})
	return data

func precise_fixture(version:int) -> Dictionary:
	var data:=fixture(version)
	data.rules="attributes-v1: timing"
	data.status_ms=[]
	for e in data.events:
		e.ms=e.second*1000+(335 if e.skill!="" else 0)
		if e.kind=="shot":e.ball=e.positions[e.actor].duplicate()
	for s in data.statuses:data.status_ms.append([s.start*1000+335,s.end*1000+335])
	return data

func check_precise_replay():
	var red:=precise_fixture(301)
	red.incidents=[{"player":13,"kind":"second_yellow","second":250},{"player":6,"kind":"red","second":251},
		{"player":0,"kind":"yellow","second":251},{"player":7,"kind":"exit","second":251}]
	red.incident_ms=[250998,251334,251000,251336]
	for i in range(red.statuses.size()-1,-1,-1):
		if red.statuses[i].target in [6,13]:
			red.statuses.remove_at(i)
			red.status_ms.remove_at(i)
	expect(red.statuses.size()==18 and Practice.has_red_black_intercept(red) and Practice.has_preview(JSON.parse_string(JSON.stringify(red)),301),"18 effects for the two six-player teams")
	for change in ["missing","duplicate","out","late","duration","cast","source"]:
		var bad:=red.duplicate(true)
		match change:
			"missing":
				bad.statuses.pop_back()
				bad.status_ms.pop_back()
			"duplicate":bad.statuses[0].target=1
			"out":bad.statuses[0].target=6
			"late":bad.incident_ms[1]=251336
			"duration":bad.status_ms[0][1]-=1
			"cast":bad.status_ms[0][0]-=1
			"source":bad.incidents.append({"player":1,"kind":"exit","second":250})
		expect(not Practice.has_red_black_intercept(bad),"reject bad red-black "+change)
	red.marks=[{"actor":1,"target":7,"second":251}]
	red.mark_ms=[251335]
	red.transfers=[{"source":1,"stat":0,"points":[1,0,0,0,0,0,0,0,-1,0,0,0,0,0],"start":251,"end":251}]
	red.transfer_ms=[[251335,251900]]
	var before:=Motion.sample_timed(red,1,251.333)
	expect(not before.out.has(6) and before.yellow.has(0) and before.statuses.is_empty() and before.notices.size()==2,"no early mark, departure or effect")
	var cast:=Motion.sample_timed(red,2,251.335)
	expect(cast.out.has(6) and not cast.out.has(7) and cast.statuses.size()==18 and cast.notices.size()==4,"paired incident and mark timestamps at cast")
	var mixed:=red.duplicate(true)
	mixed.status_ms.resize(1)
	mixed.incident_ms=[0,251334,251000,251336]
	expect(Practice.has_preview(mixed,301) and Motion.sample_timed(mixed,0,0).out.has(13),"zero is precise, missing rows fall back to seconds")
	var refresh:=precise_fixture(105)
	expect(Practice.has_preview(refresh,105),"precise crown refresh")
	refresh.status_ms[7][1]-=1
	expect(not Practice.has_preview(refresh,105),"reject a one-ms gap at refresh")
	for name in ["incident_ms","mark_ms","transfer_ms","status_ms"]:
		var bad:=red.duplicate(true)
		bad[name][0]=[10,9] if name in ["transfer_ms","status_ms"] else -1
		expect(not Practice.playable(bad),"invalid timeline "+name)
	var crown:=precise_fixture(105)
	var prep:=Motion.sample_timed(crown,1,lerpf(277,337.335,0.8))
	var fx:=Fx.sample(prep,crown.events[1],crown.events[2],crown.players)
	expect(fx.get("stage")=="charge" and fx.get("effect")==Fx.CROWN and prep.carrier==6,"timed charge until actual kick")
	expect(Motion.sample_timed(crown,1,337.334).statuses.is_empty(),"charge never grants buffs early")
	var flight:=Motion.sample_timed(crown,2,337.335)
	expect(Fx.sample(flight,crown.events[2],crown.events[3],crown.players).stage=="flight" and flight.statuses.size()==7,"flight at shot")
	var last:=Motion.sample_timed(crown,4,1237.334)
	expect(Fx.crown_targets(last,crown.players)==range(7) and Motion.sample_timed(crown,4,1237.335).statuses.is_empty(),"aura exact half-open interval")
	crown.events[1].kind="pass_start"
	crown.events[1].skill="妙传"
	crown.players[6].skill_rule={"id":"test_pass","trigger":"pass","effect":"pass","dedicated":false,"bonus":1,"cooldown":5}
	var release:=Motion.sample_timed(crown,1,277)
	expect(Fx.sample(release,crown.events[1],crown.events[2],crown.players).get("effect")=="pass" and release.carrier==-1,"pass skill on release")
	crown.events[2].kind="pass"
	crown.events[2].skill=""
	expect(Fx.sample(Motion.sample_timed(crown,2,337.335),crown.events[2],crown.events[3],crown.players).is_empty(),"no recast at reception")

func check_reports():
	var view:=Practice.new()
	var has_check:=view.has_method("has_preview")
	expect(has_check,"dedicated preview report validator must exist")
	for version in [105,301]:
		var data:=fixture(version)
		expect(Practice.playable(data),"new events playable "+str(version))
		if not has_check:continue
		expect(view.call("has_preview",data,version),"complete real-protocol preview "+str(version))
		expect(view.call("has_preview",JSON.parse_string(JSON.stringify(data)),version),"JSON wire preview "+str(version))
		expect(not view.call("has_preview",data,301 if version==105 else 105),"reject mismatched dedicated report")
		for mutate in ["missing","keeper","active","active_type","skill","rule","duration"]:
			var broken:=data.duplicate(true)
			var actor:=6 if version==105 else 1
			match mutate:
				"missing":broken.erase("statuses")
				"keeper":broken.statuses=broken.statuses.filter(func(s):return s.target!=0)
				"active":broken.players[actor].active=false
				"active_type":broken.players[actor].active=1
				"skill":broken.players[actor].skill="unrelated"
				"rule":broken.players[actor].skill_rule.effects=[]
				"duration":broken.statuses[0].end-=1
			expect(not view.call("has_preview",broken,version),"reject incomplete %s %d"%[mutate,version])
	var data:=fixture()
	var red:=fixture(301)
	red.events[1].second=241
	expect(is_equal_approx(Practice.preview_time(red,301),206),"301 starts a real second before intercept even across prior event")
	for change in [{"actor":6},{"target":6},{"ball":[940,300]}]:
		var broken:=data.duplicate(true)
		broken.events[8].merge(change,true)
		expect(not Practice.playable(broken),"reject invalid goal kick keeper/ball "+str(change))
	for change in [{"ball":[500,460]},{"target":8}]:
		var broken:=data.duplicate(true)
		broken.events[7].merge(change,true)
		expect(not Practice.playable(broken),"reject invalid miss boundary/keeper "+str(change))
	var shot:Dictionary=data.events[2]
	var players:Array=data.players
	expect(Motion.sample(data.events[1],shot,336,data.statuses).statuses.is_empty(),"buff not visible before recorded shot")
	var at:=Motion.sample(shot,data.events[3],337,data.statuses)
	expect(at.statuses.size()==7 and at.totals.get(0,{}).get(0)==4,"recorded crown includes keeper")
	expect(Motion.sample(shot,data.events[3],1237,data.statuses).statuses.is_empty(),"crown status expires")
	var status_helper:=Status.new()
	expect(status_helper.has_method("timer_end"),"countdown must not expose future refresh interval")
	if status_helper.has_method("timer_end"):
		var refreshing:Dictionary=data.statuses.filter(func(s):return s.start==3825)[0]
		expect(refreshing.end==4441 and status_helper.call("timer_end",refreshing,players[6])==4725,"natural crown countdown derives from start and duration, not next activation")
	view.free()

func check_status_integrity():
	for version in [105,301]:
		var data:=fixture(version)
		for change in [{},{"start":data.statuses[0].start+1,"end":data.statuses[0].end+1}]:
			var broken:=data.duplicate(true)
			broken.statuses.append(data.statuses[0].merged(change,true))
			expect(not Practice.playable(broken),"R1 reject duplicate/overlapping status "+str(version)+str(change))
			expect(not Practice.has_preview(broken,version),"R1 dedicated preview rejects double-counted status "+str(version))
			if version==301:expect(not Practice.has_red_black_intercept(broken),"R1 legacy red-black rejects double-counted status")
		for change in [{"stat":2},{"target":13},{"percent":1},{"kind":"confuse"},
			{"start":data.statuses[0].end,"end":data.statuses[0].end+10}]:
			var broken:=data.duplicate(true)
			broken.statuses.append(data.statuses[0].merged(change,true))
			expect(not Practice.has_preview(broken,version),"R1 reject surplus dedicated status "+str(version)+str(change))
			if version==301:expect(not Practice.has_red_black_intercept(broken),"R1 legacy red-black rejects surplus dedicated status "+str(change))
		var other:=data.duplicate(true)
		other.players[13]=data.players[6 if version==105 else 1].duplicate(true)
		other.statuses.append(data.statuses[0].merged({"source":13},true))
		expect(not Practice.has_preview(other,version),"R1 reject unrecorded extra dedicated source "+str(version))
		if version==301:expect(not Practice.has_red_black_intercept(other),"R1 legacy rejects unrecorded extra dedicated source")
		other.players[13].skill_rule.effects=[]
		expect(not Practice.has_preview(other,version),"R1 malformed extra dedicated source cannot hide surplus states "+str(version))
		var foreign:=data.duplicate(true)
		foreign.players[13].skill_rule=red_rule() if version==105 else crown_rule()
		foreign.statuses.append(data.statuses[0].merged({"source":13},true))
		expect(not Practice.has_preview(foreign,version),"R1 reject surplus states from the other dedicated skill "+str(version))
		if version==301:expect(not Practice.has_red_black_intercept(foreign),"R1 legacy rejects surplus crown states")
		var independent:=data.duplicate(true)
		independent.statuses.append(data.statuses[0].merged({"source":5},true))
		expect(Practice.playable(independent),"R1 distinct sources may still stack")
	# Red-black cooldown equals duration: a new activation may start at the old end.
	var red:=fixture(301)
	var wrong_stat:=red.duplicate(true)
	wrong_stat.statuses[14].stat=2
	expect(not Practice.has_red_black_intercept(wrong_stat),"R1 red-black shot-chance stat must match its effect")
	red=red_twice_fixture()
	expect(Practice.playable(red) and Practice.has_preview(red,301) and Practice.has_red_black_intercept(red),"R1 legal adjacent red-black refresh remains valid")
	var crown:=fixture()
	expect(Practice.playable(crown) and Practice.has_preview(crown,105),"R1 legal truncated adjacent crown refresh remains valid")

func check_red_black_identity():
	var data:=red_twice_fixture()
	expect(Practice.playable(data) and Practice.has_red_black_intercept(data) and Practice.has_preview(data,301),"Q2 both correctly named active intercepts remain valid")
	for index in [2,4]:
		var broken:=data.duplicate(true)
		broken.events[index].skill="错误技能名"
		expect(not Practice.has_red_black_intercept(broken),"Q2 legacy validator rejects one wrong name at event "+str(index))
		expect(not Practice.has_preview(broken,301),"Q2 one correct activation cannot mask a wrong name at event "+str(index))
	for value in [false,1,null]:
		var broken:=data.duplicate(true)
		broken.players[1].active=value
		expect(not Practice.has_red_black_intercept(broken),"Q2 legacy requires boolean true active "+str(value))
		expect(not Practice.has_preview(broken,301),"Q2 preview requires boolean true active "+str(value))
	for value in ["",1,null,"错误技能名"]:
		var broken:=data.duplicate(true)
		broken.players[1].skill=value
		expect(not Practice.has_red_black_intercept(broken),"Q2 actor skill must be a nonempty matching string "+str(value))
	var blank:=data.duplicate(true)
	blank.players[1].skill="   "
	for e in blank.events:
		if e.kind=="intercept":e.skill="   "
	expect(not Practice.has_red_black_intercept(blank) and not Practice.has_preview(blank,301),"Q2 whitespace is not a valid activation name")
	var inactive_actor:=data.duplicate(true)
	inactive_actor.players[2]=data.players[1].duplicate(true)
	inactive_actor.players[2].active=false
	inactive_actor.events[4].actor=2
	for s in inactive_actor.statuses:
		if s.start==1151:s.source=2
	expect(not Practice.has_red_black_intercept(inactive_actor) and not Practice.has_preview(inactive_actor,301),"Q2 each actual interceptor must be active, not just red number two")

func check_miss_chain():
	var data:=fixture()
	for index in [8,13]:
		var broken:=data.duplicate(true)
		broken.events.remove_at(index)
		expect(not Practice.playable(broken) and not Practice.has_preview(broken,105),"R2 reject missing goal kick at index "+str(index))
	for second in [3828,3830]:
		var broken:=data.duplicate(true)
		broken.events[7].second=second
		expect(not Practice.playable(broken),"R2 miss must be exactly four seconds after shot "+str(second))
	for second in [3830,3832]:
		var broken:=data.duplicate(true)
		broken.events[8].second=second
		expect(not Practice.playable(broken),"R2 goal kick must be exactly two seconds after miss "+str(second))
	var replaced:=data.duplicate(true)
	replaced.events[8].kind="pass"
	expect(not Practice.playable(replaced),"R2 miss cannot resume with an arbitrary pass")
	var interrupted:=data.duplicate(true)
	interrupted.events.insert(8,event("dribble",3830))
	expect(not Practice.playable(interrupted),"R2 no intermediate event allowed between miss and goal kick")
	var mirror:=data.duplicate(true)
	for index in [6,7,8,11,12,13]:
		var e:Dictionary=mirror.events[index]
		e.actor=0 if e.kind=="goal_kick" else 13
		e.target=0
		e.ball[0]=1000-e.ball[0]
		if e.kind=="goal_kick":e.ball=e.positions[0].duplicate()
	expect(Practice.playable(data) and Practice.playable(mirror),"R2 complete four-second/two-second chains valid in both directions")

func check_shot_outcomes():
	var deleted:=fixture()
	deleted.events.remove_at(8)
	deleted.events.remove_at(7)
	expect(not Practice.playable(deleted) and not Practice.has_preview(deleted,105),"Q1 deleting both miss and goal kick cannot leave shot to pass")
	for shooter in [6,13]:
		var side:int=int(shooter)/7
		var keeper:=7 if side==0 else 0
		for outcome in ["goal","save","miss"]:
			# Complete legacy-format reports, not the two-event Motion sampling fragments.
			var data:=fixture(301)
			data.statuses=[]
			data.shots=[0,0]
			data.shots[side]=1
			data.saves=[0,0]
			if outcome=="save":data.saves[1-side]=1
			if outcome=="goal":data.score[side]=1
			var result:=event(outcome,64,keeper if outcome=="save" else shooter,shooter if outcome=="save" else keeper,
				[950 if side==0 else 50,300] if outcome=="save" else [1000 if side==0 else 0,460 if outcome=="miss" else 300])
			result.score=data.score.duplicate()
			var last:=event("end",5400)
			last.score=data.score.duplicate()
			data.events=[event("kickoff",0,shooter,shooter,[500,300]),event("shot",60,shooter,keeper),result]
			if outcome=="miss":data.events.append(event("goal_kick",66,keeper,keeper,[950 if side==0 else 50,300]))
			data.events.append(last)
			expect(Practice.playable(data),"Q1 valid legacy shot result "+outcome+str(shooter))
			expect(Practice.playable(JSON.parse_string(JSON.stringify(data))),"Q1 valid JSON shot result "+outcome+str(shooter))
			for change in [{"kind":"pass"},{"second":63},{"second":65},{"actor":(int(result.actor)+1)%14},{"target":(int(result.target)+1)%14}]:
				var broken:=data.duplicate(true)
				broken.events[2].merge(change,true)
				expect(not Practice.playable(broken),"Q1 reject mismatched "+outcome+str(shooter)+str(change))
			var missing:=data.duplicate(true)
			if outcome=="miss":missing.events.remove_at(3)
			missing.events.remove_at(2)
			expect(not Practice.playable(missing),"Q1 shot cannot jump directly to end "+outcome+str(shooter))
			var reversed:=data.duplicate(true)
			reversed.events[2].actor=result.target
			reversed.events[2].target=result.actor
			expect(not Practice.playable(reversed),"Q1 shooter/keeper result roles cannot reverse "+outcome+str(shooter))
			var wrong_keeper:=data.duplicate(true)
			wrong_keeper.events[1].target=keeper+1
			if outcome=="save":wrong_keeper.events[2].actor=keeper+1
			else:wrong_keeper.events[2].target=keeper+1
			expect(not Practice.playable(wrong_keeper),"Q1 result must use the opposing goalkeeper "+outcome+str(shooter))

func check_motion():
	for direction in [1,-1]:
		var striker:=6 if direction==1 else 13
		var keeper:=7 if direction==1 else 0
		var shot:=event("shot",100,striker,keeper,[875 if direction==1 else 125,380])
		var miss:=event("miss",104,striker,keeper,[1000 if direction==1 else 0,460])
		var restart:=event("goal_kick",106,keeper,keeper,[950 if direction==1 else 50,300])
		var passed:=event("pass",166,keeper,keeper+1,[700 if direction==1 else 300,300])
		for i in 21:
			var t:=i/20.0
			var f:=Motion.sample(shot,miss,100+4*t)
			expect(f.carrier==-1 and f.poses[keeper].hold==0,"miss flight never held")
			expect((f.ball.x-Motion.project(shot.ball).x)*direction>=-0.01,"miss flight never reverses")
			expect(f.shown.kind=="shot","miss result not revealed during flight")
		var last:=Motion.sample(shot,miss,103.999)
		var dead:=Motion.sample(miss,restart,104)
		expect(last.ball.distance_to(dead.ball)<1,"miss arrival continuous")
		for t in [104.0,104.1,105.0,105.999]:
			var f:=Motion.sample(miss,restart,t)
			expect(f.carrier==-1 and f.ball==Motion.project(miss.ball),"dead miss cannot fly back or award keeper early")
			expect(f.poses[keeper].hold==0 and f.poses[keeper].dive==0,"miss is not a keeper catch")
		var first:=Motion.sample(restart,passed,106)
		expect(first.carrier==keeper and first.ball==first.poses[keeper].point,"goal kick explicitly returns ball at keeper")
		for t in [0.0,0.1,Motion.PASS_RELEASE-0.001,Motion.PASS_RELEASE,0.4,0.97]:
			var f:=Motion.sample(restart,passed,106+60*t)
			expect(f.poses[keeper].hold==0 and f.poses[keeper].dive==0,"restart keeper never dives or catches")
			if t<Motion.PASS_RELEASE:expect(f.carrier==keeper and f.ball.distance_to(f.poses[keeper].point)<0.1,"keeper ball stays at foot until release")
			elif t<Motion.ARRIVAL:expect(f.carrier==-1,"keeper releases before passing")
		var a:=Motion.sample(restart,passed,106+60*(Motion.PASS_RELEASE-0.00001))
		var b:=Motion.sample(restart,passed,106+60*(Motion.PASS_RELEASE+0.00001))
		expect(a.ball.distance_to(b.ball)<1,"keeper release has no teleport through body")

func check_fx():
	var data:=fixture()
	var a:Dictionary=data.events[1]
	var b:Dictionary=data.events[2]
	for t in [0.58,0.90]:
		var frame:=Motion.sample(a,b,lerpf(a.second,b.second,t),data.statuses)
		var fx:=Fx.sample(frame,a,b,data.players)
		expect(fx.get("effect")=="blue_white_crown" and fx.get("stage")==("charge" if t<Motion.SHOT_RELEASE else "flight"),"real event activates crown charge and flight")
		var plain:=b.duplicate(true)
		plain.skill=""
		expect(Fx.sample(Motion.sample(a,plain,lerpf(a.second,b.second,t)),a,plain,data.players).is_empty(),"configuration never fabricates activation")

func check_team_aura():
	var fx:=Fx.new()
	var has_targets:=fx.has_method("crown_targets")
	expect(has_targets,"R5 state-driven team crown aura must exist")
	if not has_targets:return
	var data:=fixture()
	for second in [336.0,337.0,400.0,1236.999,1237.0,3825.0,4441.0,5341.0]:
		var frame:=Motion.sample(data.events[0],data.events[-1],second,data.statuses)
		frame.fx={}
		var targets:Array=fx.call("crown_targets",frame,data.players)
		var active:bool=second in [337.0,400.0,1236.999,3825.0,4441.0]
		expect(targets==(range(7) if active else []),"R5 blue-white aura matches all seven current allies including keeper at "+str(second))
		if second==400:
			var snapshot:=frame.duplicate(true)
			snapshot.shown={"kind":"pass","actor":7,"skill":""}
			expect(fx.call("crown_targets",snapshot,data.players)==range(7),"R5 team aura persists without an active skill FX or future event")
	var frame:=Motion.sample(data.events[0],data.events[-1],400,data.statuses)
	frame.statuses=[]
	frame.fx={"effect":"blue_white_crown","actor":6}
	expect(fx.call("crown_targets",frame,data.players).is_empty(),"R5 event/configuration alone cannot create a team aura")
	frame.statuses=data.statuses.duplicate(true)
	frame.second=336.0
	expect(fx.call("crown_targets",frame,data.players).is_empty(),"R5 even unsampled future statuses never draw early")
	frame.second=400.0
	frame.statuses=Status.sample(data.statuses,400,0).statuses
	frame.statuses.append(frame.statuses[0].merged({"target":7},true))
	expect(fx.call("crown_targets",frame,data.players)==range(7),"R5 enemies never receive the allied aura")
	data.players[13]=data.players[6].duplicate(true)
	frame.statuses=frame.statuses.filter(func(s):return s.target<7)
	for s in frame.statuses:
		s.source=13
		s.target+=7
	expect(fx.call("crown_targets",frame,data.players)==range(7,14),"R5 mirrored team includes blue keeper and excludes red team")
	data.players[13].skill_rule=red_rule()
	expect(fx.call("crown_targets",frame,data.players).is_empty(),"R5 unrelated skills do not paint crown auras")

func profile(version:int) -> Dictionary:
	return {"rating":113 if version==105 else 104,"level":null,"country":"阿根廷" if version==105 else "意大利",
		"source_id":"梅西(世界冠军)" if version==105 else "马尔蒂尼","birthday":"1980.01.01" if version==105 else "1968.06.26",
		"birthday_note":"网页疑似占位日期" if version==105 else "","bio":"后台简介","portrait_file":"h171_089.png" if version==105 else "h171_100.png",
		"skill_status":"implemented","preview_key":"crown" if version==105 else "red_black",
		"club":"世界冠军" if version==105 else "传奇巨星","base_stats":[165,67,123,132,37] if version==105 else [75,139,95,111,32],
		"skill":"蓝白加冕" if version==105 else "红黑之魂","skill_level":9,"skill_rule":crown_rule() if version==105 else red_rule()}

func team_fixture() -> Dictionary:
	return {"manager":"离线预览","club":"测试俱乐部","wallet":{"coins":0,"films":0},"players":[],"dismantle_per_level":100,
		"cards":[{"id":1059,"version_id":105,"level":9,"locked":false,"player_id":null},
			{"id":3019,"version_id":301,"level":9,"locked":false,"player_id":null},
			{"id":1019,"version_id":101,"level":9,"locked":false,"player_id":null}],
		"versions":[{"id":105,"player_id":10,"name":"梅西（世界冠军）","source_id":"梅西(世界冠军)","position":"FW","quality":6,"code":"web-105"},
			{"id":301,"player_id":301,"name":"马尔蒂尼","source_id":"马尔蒂尼","position":"DF","quality":5,"code":"web-301"},
			{"id":101,"player_id":10,"name":"梅西","position":"FW","quality":5,"code":"legend-1"}],
		"version_profiles":{"105":profile(105),"301":profile(301)}}

func labels(scope:Node) -> String:
	var values:=PackedStringArray()
	for label in scope.find_children("*","Label",true,false):
		if label.is_visible_in_tree():values.append(label.text)
	return "\n".join(values)

func find_button(scope:Node,title:String) -> Button:
	if not is_instance_valid(scope):return null
	for b in scope.find_children("*","Button",true,false):
		if b.text==title and b.is_visible_in_tree() and not b.disabled:return b
	return null

func click(scope:Node,title:String):
	var b:=find_button(scope,title)
	expect(b!=null,"visible button "+title)
	if b:b.pressed.emit()
	await process_frame
	while ui.busy:await process_frame
	await process_frame

func check_ui():
	ui=load("res://main.tscn").instantiate()
	ui.net.free()
	ui.net=OfflineNetwork.new()
	ui.music_settings_path=""
	root.add_child(ui)
	ui.team=JSON.parse_string(JSON.stringify(team_fixture()))
	ui.net.token="offline"
	await check_timed_charge()
	var has_entry:bool=ui.has_method("start_card_preview")
	expect(has_entry,"main dedicated preview entry exists")
	if not has_entry:
		ui.queue_free()
		await create_timer(0.15).timeout
		return
	for dims in [Vector2i(1280,720),Vector2i(720,1280)]:
		root.size=dims
		await process_frame
		for version in [105,301]:await check_bag_preview(version)
		await check_full_names()
	await check_profile_errors()
	await check_lifecycle()
	await check_errors()
	await check_album()
	ui.queue_free()
	await create_timer(0.15).timeout

func check_timed_charge():
	ui.clear(ui.page)
	var view:=Practice.new()
	view.preview_version=105
	view.render(ui,JSON.parse_string(JSON.stringify(precise_fixture(105))),true)
	view.set_process(false)
	view.elapsed=lerpf(277,337.335,0.6)
	view.update_frame()
	expect(view.pitch.frame.fx.get("stage")=="charge" and view.pitch.frame.statuses.is_empty() and "蓄力" in view.action.text,"charge caption and no early buff")
	var folder:=OS.get_environment("CLUB_SHOTS")
	if folder!="" and DisplayServer.get_name()!="headless":
		await RenderingServer.frame_post_draw
		expect(root.get_texture().get_image().save_png(folder.path_join("offline-charge.png"))==OK,"charge screenshot")
	view.elapsed=337.335
	view.update_frame()
	expect(view.pitch.frame.fx.stage=="flight" and "15:00" in view.preview_note.text,"exact crown countdown")
	view.elapsed=4441.334
	view.update_frame()
	expect("04:45" in view.preview_note.text,"natural countdown before refresh")
	view.elapsed=4441.335
	view.update_frame()
	expect("15:00" in view.preview_note.text and view.pitch.frame.statuses.size()==7,"refresh on exact millisecond")
	# Shift the second and third casts together, keeping their refresh interval.
	for i in range(5,view.report.events.size()-1):
		var e:Dictionary=view.report.events[i]
		e.ms-=862797
		e.second=int(e.ms)/1000
	for i in range(7,view.report.statuses.size()):
		var span:Array=view.report.status_ms[i]
		span[0]-=862797
		span[1]-=862797
		view.report.statuses[i].start=int(span[0])/1000
		view.report.statuses[i].end=int(span[1])/1000
	for pair in [[3578537,"04:45"],[3578538,"15:00"],[3579537,"15:00"],[3579538,"14:59"]]:
		view.elapsed=pair[0]/1000.0
		view.update_frame()
		expect(pair[1] in view.preview_note.text,"%d ms expected %s: %s"%[pair[0],pair[1],view.preview_note.text])
	ui.clear(ui.page)

func check_bag_preview(version:int):
	ui.show_tab(2)
	var bag=ui.page.find_child("Bag",true,false)
	# ArtBoard historically has no root name, use the actual search owner as fallback.
	if bag==null:bag=ui.page.find_child("BagSearch",true,false).get_parent().get_parent()
	var search:LineEdit=ui.page.find_child("BagSearch",true,false)
	search.text="#%d"%(version*10+9)
	search.text_changed.emit(search.text)
	var state:=[ui.bag_query,ui.bag_filter,ui.offset,ui.selected]
	var assets:Dictionary=ui.team.duplicate(true)
	await click(bag,"技能预览")
	var popup=ui.layer.find_child("SkillPreview",true,false)
	expect(popup!=null,"independent metallic skill profile")
	if popup==null:return
	for part in ["+9","等级未知",str(profile(version).rating),profile(version).country,profile(version).skill,"试用规则"]:
		expect(labels(popup).contains(part),"preview profile missing "+str(part))
	for value in profile(version).base_stats:expect(labels(popup).contains(str(value)),"complete base stats")
	expect(find_button(popup,"播放技能")!=null and find_button(popup,"关闭预览")!=null,"preview actions")
	await assert_layout(popup)
	await click(popup,"关闭预览")
	expect(is_instance_valid(bag) and bag.is_visible_in_tree() and state==[ui.bag_query,ui.bag_filter,ui.offset,ui.selected],"close retains original bag state")
	await click(bag,"技能预览")
	popup=ui.layer.find_child("SkillPreview",true,false)
	ui.net.reply=JSON.parse_string(JSON.stringify(fixture(version)))
	ui.net.requests.clear()
	await click(popup,"播放技能")
	expect(ui.net.requests==[["crown-drill" if version==105 else "red-black-drill",{}]],"authenticated empty-object dedicated route")
	var view=ui.page.find_child("Practice",true,false)
	expect(view!=null,"dedicated playback opened")
	if view==null:return
	view.set_process(false)
	expect(not popup.is_visible_in_tree() and not ui.layer.visible,"old modal layers hidden during playback")
	expect(view.preview_version==version and view.preview_start>0 and view.elapsed>=view.preview_start,"dedicated preview identity and start")
	var data:Dictionary=view.report.duplicate(true)
	if version==105:
		var charge_start:float=lerpf(277,337,Motion.CHARGE_START)
		expect(view.preview_start>=277 and view.preview_start<charge_start,"crown starts before first charge, not at kickoff or after shot")
	else:expect(is_equal_approx(view.preview_start,206),"intercept begins one real second before 251")
	for title in ["暂停","倍速","重播技能","返回背包"]:expect(find_button(view,title)!=null,"preview control "+title)
	await assert_layout(view)
	view.index=0
	view.elapsed=337 if version==105 else 251
	view.update_frame()
	var frozen:Dictionary=view.pitch.frame.duplicate(true)
	await click(view,"暂停")
	var second:float=view.elapsed
	view.advance(10)
	expect(view.elapsed==second and view.pitch.frame==frozen,"pause freezes FX and status clock")
	if version==105:
		expect(labels(view).contains("本次射正") and labels(view).contains("13") and labels(view).contains("15:00"),"probability and timed crown buff shown from shot")
	await click(view,"倍速")
	await click(view,"继续")
	view.advance(1)
	expect(view.elapsed==second+90 and view.speed==2,"preview speed uses same match clock")
	for rate in [4,1,2]:
		await click(view,"倍速")
		expect(view.speed==rate,"preview speed cycle: %d"%rate)
	for repeat in 2:
		await click(view,"重播技能")
		expect(view.elapsed==view.preview_start and view.speed==1 and not view.paused and view.report==data,"repeat restores same skill start without request")
		expect(view.pitch.frame.statuses.is_empty(),"no future buff at replay start")
		if version==105:expect(not labels(view).contains("全队进攻 +4%"),"no pre-event buff description masquerading as active")
		view.index=0
		view.elapsed=second
		view.update_frame()
		expect(view.pitch.frame==frozen,"repeat same-time FX and states identical")
	if version==105:
		view.elapsed=3825
		view.update_frame()
		expect(labels(view).contains("15:00"),"crown refresh is not foreshadowed by a shortened countdown")
	view.finish()
	expect(find_button(view,"重播技能")!=null and find_button(view,"返回背包")!=null,"preview remains replayable at final whistle")
	await click(view,"重播技能")
	expect(view.elapsed==view.preview_start and view.summary.get_child_count()==0,"skill replay clears final summary")
	await click(view,"返回背包")
	expect(is_instance_valid(bag) and bag.is_visible_in_tree() and popup.is_visible_in_tree(),"playback restores same bag and popup nodes")
	await click(popup,"关闭预览")
	expect(ui.team==assets and state==[ui.bag_query,ui.bag_filter,ui.offset,ui.selected],"preview never mutates assets, query, filter, offset or selection")
	search.text="#1019"
	search.text_changed.emit(search.text)
	expect(find_button(bag,"技能预览")==null,"ordinary card has no fake preview action")

func assert_layout(scope:Node):
	await process_frame
	var viewport:=root.get_visible_rect()
	for b in scope.find_children("*","Button",true,false):
		if b.is_visible_in_tree():expect(viewport.grow(1).encloses(b.get_global_rect()),"button within tall or desktop canvas "+b.text)
	for label in scope.find_children("*","Label",true,false):
		if label.is_visible_in_tree():expect(label.clip_text or label.autowrap_mode!=TextServer.AUTOWRAP_OFF,"long labels constrained")
		if label.is_visible_in_tree() and label.text in Fx.crown_description(crown_rule()):
			var width:float=label.get_theme_font("font").get_string_size(label.text,HORIZONTAL_ALIGNMENT_LEFT,-1,label.get_theme_font_size("font_size")).x
			expect(width<=label.size.x,"complete crown explanation cannot be ellipsized: "+label.text)

func check_full_names():
	expect("梅西（世界冠军）".length()==8,"R4 regression uses the actual eight-character name")
	ui.bag_query="#1059"
	ui.selected=1059
	ui.show_tab(2)
	await process_frame
	assert_full_label(ui.page.find_child("Bag",true,false),"梅西（世界冠军） 时刻","bag list")
	load("res://album.gd").new().render(ui)
	await process_frame
	assert_full_label(ui.layer,"梅西（世界冠军）","album list")
	await click(ui.layer,"关闭图鉴")

func assert_full_label(scope:Node,value:String,context:String):
	var found:=false
	for label in scope.find_children("*","Label",true,false):
		if not label.is_visible_in_tree() or label.text!=value:continue
		found=true
		var font:Font=label.get_theme_font("font")
		var px:int=label.get_theme_font_size("font_size")
		var width:=font.get_string_size(value,HORIZONTAL_ALIGNMENT_LEFT,-1,px).x
		expect(width<=label.size.x,"R4 full name must fit without ellipsis in %s: %.1f > %.1f"%[context,width,label.size.x])
		expect(font.get_height(px)<=label.size.y,"R4 full name height fits "+context)
		expect(root.get_visible_rect().grow(1).encloses(label.get_global_rect()),"R4 name remains inside canvas "+context)
	expect(found,"R4 actual rendered label exists "+context)

func check_profile_errors():
	var saved:Dictionary=ui.team.duplicate(true)
	for broken in [null,{},profile(105).merged({"skill_rule":{}},true),profile(105).merged({"base_stats":[165,67,123,132,"bad"]},true),profile(105).merged({"skill_level":"9"},true)]:
		ui.team=saved.duplicate(true)
		ui.team.version_profiles["105"]=broken
		ui.bag_query="#1059"
		ui.selected=1059
		ui.show_tab(2)
		expect(find_button(ui.page,"技能预览")==null,"incomplete profile cannot be played or fabricate stats")
	for change in [{"preview_key":"red_black"},{"skill_status":"described"},{"preview_key":""},{"source_id":"其他版本"}]:
		ui.team=saved.duplicate(true)
		ui.team.version_profiles["105"].merge(change,true)
		ui.show_tab(2)
		expect(find_button(ui.page,"技能预览")==null,"reject mismatched preview "+str(change))
	ui.team=saved.duplicate(true)
	ui.team.version_profiles["301"].skill_rule.erase("effects")
	ui.bag_query="#3019"
	ui.selected=3019
	ui.show_tab(2)
	expect(find_button(ui.page,"技能预览")==null,"red-black needs complete dedicated effects")
	ui.team=saved

func check_lifecycle():
	ui.show_tab(2)
	var source:=Control.new()
	ui.page.add_child(source)
	ui.net.reply=fixture()
	ui.net.requests.clear()
	ui.call_deferred("start_card_preview",105,source)
	ui.call_deferred("start_card_preview",105,source)
	for i in 4:await process_frame
	expect(ui.net.requests.size()==1,"concurrent clicks issue exactly one request")
	var view=ui.page.find_child("Practice",true,false)
	expect(view!=null,"valid source can preview without player body")
	if view:
		source.free()
		await click(view,"返回背包")
		expect(ui.layer.visible,"source destroyed during playback cannot leave modal layer hidden")
		ui.layer.show()
	else:source.free()

func check_errors():
	ui.show_tab(2)
	var bag=ui.page.find_child("BagSearch",true,false).get_parent().get_parent()
	ui.net.requests.clear()
	await ui.start_card_preview(105,null)
	await ui.start_card_preview(101,bag)
	bag.hide()
	await ui.start_card_preview(105,bag)
	bag.show()
	expect(ui.net.requests.is_empty(),"invalid source or unsupported card never requests")
	ui.busy=true
	await ui.start_card_preview(105,bag)
	ui.busy=false
	expect(ui.net.requests.is_empty(),"busy prevents duplicate request")
	for reply in [{"status":404,"error":"missing"},{"status":0,"error":"offline"},fixture(301),fixture()]:
		if reply.get("seed")==2:reply.statuses=[]
		ui.net.reply=reply
		await ui.start_card_preview(105,bag)
		expect(ui.page.find_child("Practice",true,false)==null and bag.is_visible_in_tree() and not ui.busy,"errors retain source and never substitute report")
		expect(not labels(ui.notice).is_empty(),"error explanation visible")

func check_album():
	ui.show_tab(2)
	load("res://album.gd").new().render(ui)
	await click(ui.layer,"查看版本 #105")
	var detail=ui.layer.find_child("AlbumDetail",true,false)
	expect(detail!=null and labels(detail).contains("蓝白加冕") and labels(detail).contains("射正后"),"album crown dedicated shared explanation")
	if detail:
		await assert_layout(detail)
		ui.net.reply=fixture()
		await click(detail,"蓝白加冕演练")
		var view=ui.page.find_child("Practice",true,false)
		if view:await click(view,"返回图鉴")
		expect(detail.is_visible_in_tree(),"album crown returns to original detail")
		await click(ui.layer,"返回图鉴")
	await click(ui.layer,"查看版本 #301")
	ui.net.reply=fixture(301)
	await click(ui.layer,"红黑之魂演练")
	var legacy=ui.page.find_child("Practice",true,false)
	expect(legacy!=null,"legacy 301 dedicated playback still opens")
	if legacy:
		legacy.set_process(false)
		expect(legacy.preview_version==0 and find_button(legacy,"跳过")!=null,"legacy 301 keeps old controls")
		legacy.finish()
		await click(legacy,"重播")
		expect(legacy.elapsed==0 and legacy.index==0,"legacy 301 whole-match replay still resets to zero")
		await click(legacy,"返回图鉴")
	for invalid in ["name","active"]:
		ui.net.reply=red_twice_fixture()
		if invalid=="name":ui.net.reply.events[4].skill="错误技能名"
		else:ui.net.reply.players[1].active=false
		await click(ui.layer,"红黑之魂演练")
		var unexpected=ui.page.find_child("Practice",true,false)
		expect(unexpected==null,"Q2 legacy album entry refuses invalid second intercept "+invalid)
		if unexpected:await click(unexpected,"返回图鉴")
		expect(ui.layer.find_child("AlbumDetail",true,false).is_visible_in_tree() and not ui.busy,"Q2 rejected legacy preview retains original detail "+invalid)
	ui.net.reply={"status":404,"error":"missing"}
	await click(ui.layer,"红黑之魂演练")
	expect(ui.layer.find_child("AlbumDetail",true,false).is_visible_in_tree(),"legacy 301 failure retains detail")
	ui.net.reply={"status":401,"error":"expired"}
	await ui.start_card_preview(105,ui.layer.get_child(0),"返回图鉴")
	expect(ui.team.is_empty() and ui.net.token.is_empty() and not ui.busy,"401 returns safely to login")
