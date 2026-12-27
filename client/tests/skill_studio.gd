extends SceneTree

const Studio=preload("res://skill_studio.gd")
const Track=preload("res://skill_track.gd")
const Plan=preload("res://skill_plan.gd")
const UI=preload("res://ui.gd")
var fails:=0
var studio:=Studio.new()
var capture:=false

func check(ok:bool,context:String):
	if not ok:
		fails+=1
		printerr("FAIL: ",context)

func scene(kind:String,ms:int,caption:String) -> Dictionary:
	return {"kind":kind,"ms":ms,"color":"#45C8FF","power":4,"text":caption}

func sample() -> Dictionary:
	return {"version":1,"skill_id":801,"name":"恶狼扑食","trigger":"intercept","scenes":[scene("approach",650,"逼近持球队员"),scene("focus",450,"锁定目标"),scene("aura",500,"蓄势"),scene("wolf",1200,"狼影突袭"),scene("lightning",450,"雷霆一击"),scene("impact",400,"断球"),scene("shockwave",450,"气浪扩散"),scene("return",700,"回到球场")]}

func _initialize():run.call_deferred()

func shot(at:int,key:String):
	studio.film.seek(at)
	await process_frame
	if capture:
		await RenderingServer.frame_post_draw
		var img:=root.get_texture().get_image()
		var path:="res://tests/skill-"+key+".png"
		check(img!=null and img.save_png(path)==OK,"screenshot "+key)
		print(ProjectSettings.globalize_path(path))

func run():
	capture="capture" in OS.get_cmdline_user_args()
	root.content_scale_aspect=Window.CONTENT_SCALE_ASPECT_KEEP
	var ui:=UI.new()
	root.add_child(ui)
	ui.setup()
	ui.place(ui,studio,0,0,1280,720)
	studio.set_process(false)
	var p:=sample()
	var raw:={"seq":1,"playing":true,"speed":0.5,"seek_ms":500,"plan":p}
	check(studio.apply_packet(JSON.stringify(raw)),"JSON packet")
	studio._process(0.4)
	check(studio.film.cursor==700 and not studio.apply_packet(JSON.stringify(raw)),"slow, seq")
	raw.seq=2;raw.playing=false;raw.seek_ms=950
	check(studio.apply_packet(JSON.stringify(raw)),"pause")
	studio._process(2)
	check(studio.film.cursor==950 and studio.film.scene_index==1,"paused seek")
	raw.seq=3;raw.playing=true;raw.speed=1;raw.seek_ms=0
	check(studio.apply_packet(JSON.stringify(raw)),"replay")
	studio._process(8)
	check(not studio.playing and studio.film.cursor==4800,"stop at end")
	for patch in [{"kind":"script"},{"ms":300.5},{"ms":299},{"power":6},{"power":0},{"color":"#GGDD55"},{"text":"x".repeat(25)}]:
		var bad:=sample()
		bad.scenes[2].merge(patch,true)
		check(Plan.length_ms(bad)==0,"reject "+str(patch))
	var long:=sample()
	for s in long.scenes:s.ms=2500
	check(Plan.length_ms(long)==0,"reject duration")
	for t in [0,650,1150,1800,2820,3490,3900,4800]:
		studio.film.seek(t)
		await process_frame
	await shot(2180,"wolf")
	var wreath:=sample()
	wreath.name="罗花圈"
	wreath.scenes=[scene("approach",700,"逼近"),scene("wreath",1900,""),scene("impact",450,"断球"),scene("return",650,"回场")]
	check(studio.film.start(wreath,8,6),"wreath plan")
	await shot(1800,"wreath")
	check(studio.film.overlay.visible and studio.film.overlay.scene.bow_frame(2)==15,"wreath frame")
	await shot(3350,"return")
	check(not studio.film.overlay.visible,"return to pitch")
	for action in Plan.TRIGGERS:
		var example:=sample()
		example.trigger=action
		check(studio.film.start(example,6,3 if action=="pass" else 8),action)
		studio.film.seek(3440)
		await process_frame
	var track:=Track.new()
	track.bind(ui)
	var roster:=[]
	for i in 14:roster.append({"id":i+1,"version_id":801 if i==8 else 100+i})
	roster[3].skill="盯防";roster[6].skill="突破";roster[8].skill=p.name
	var report:={"players":roster,"events":[{"second":1,"ms":1100,"kind":"intercept","actor":8,"target":6,"skill":""},{"second":2,"ms":2100,"kind":"intercept","actor":8,"target":6,"skill":p.name,"dribble_skill":"突破"}],"marks":[{"actor":3,"target":9,"second":4}],"mark_ms":[4010]}
	var orig:=report.duplicate(true)
	var marker:=sample();marker.trigger="mark";marker.skill_id=103;marker.name="盯防"
	var attacker:=sample();attacker.trigger="dribble";attacker.skill_id=106;attacker.name="突破"
	track.prepare([{},p,marker,attacker],report,[],false,0)
	check(track.cues.size()==2 and track.cues.back().at==4010,"only mark and successful defender; no defeated attacker")
	track.tick(2099,0.4)
	check(not track.film.visible,"precise event boundary")
	track.tick(2100,0.1)
	check(track.film.visible and track.film.caster==8,"version match")
	track.tick(4100,1.3)
	check(track.film.cursor==1300 and track.next==2,"overlap isolation")
	track.tick(4300,6)
	check(not track.film.visible and report==orig,"no report changes")
	track.reset(0);track.tick(2200,0.1)
	check(track.film.visible,"replay track")
	check(Track.version_of({"id":801},8,[],true)==801 and Track.version_of({"id":801},8,[],false)==0,"national vs owned IDs")
	check(Track.version_of({"id":1},0,[{"id":1,"version_id":801}],false)==801,"owned ID")
	for key in {"custom_801":801,"version_901":901,"blue_white_crown":105,"red_black_soul":301,"version_801x":0,"version_0801":0}:
		check(Track.version_of({"id":13,"skill_rule":{"id":key}},9,[],false)=={"custom_801":801,"version_901":901,"blue_white_crown":105,"red_black_soul":301,"version_801x":0,"version_0801":0}[key],"public report "+key)
	await check_wind_fire(ui)
	check_outcomes(ui)
	await check_branches(ui)
	for mode in ["success","failed","renamed","branch"]:check_match_clock(mode)
	if fails==0:print("PASS: Skill Studio | 11 scene types, 6 triggers, validation, seek, pause, half speed, replay, end, timing isolation, version/name binding, failed action fallback")
	quit(1 if fails else 0)

const Practice=preload("res://practice.gd")

func branched() -> Dictionary:
	var p:=sample()
	p.name="罗花圈"
	p.scenes=[scene("approach",1350,"逼近持球队员"),scene("wreath",1900,""),scene("return",480,"回场断球")]
	p.outcomes={
		"down":{"ms":2400,"color":"#FFCE54","power":3,"text":"倒地"},
		"injury":{"ms":4100,"color":"#FE9056","power":4,"text":"受伤"},
		"exit":{"ms":6100,"color":"#BDA4FF","power":5,"text":"伤退"}}
	return p

func check_branches(ui:Control):
	var p:=branched()
	check(Plan.length_ms(p)==3730,"common time excludes optional tails")
	for patch in [{"ms":999},{"ms":7001},{"ms":1000.5},{"power":0},{"color":"#xyz123"},{"text":"x".repeat(25)},{"text":"a\nb"},{"odds":50}]:
		var bad:=branched();bad.outcomes.exit.merge(patch,true)
		check(Plan.length_ms(bad)==0,"reject branch "+str(patch))
	for tails in [null,[],{}, {"down":p.outcomes.down}, {"down":p.outcomes.down,"injury":p.outcomes.injury,"exit":null}]:
		var bad:=branched();bad.outcomes=tails
		check(not Plan.length_ms(bad),"reject incomplete outcomes")
	var film:=studio.film
	var cmd:={"seq":50,"plan":p,"outcome":"","seek_ms":2450,"playing":false,"speed":1}
	check(studio.apply_packet(JSON.stringify(cmd)) and film.duration==3730 and film.overlay.visible,"public preview")
	check(film.short_opening and film.overlay.scene.bow_frame(2)==15 and film.wreath_time()==1.35,"short opening")
	var folder:=OS.get_environment("SKILL_TEST_OUTPUT")
	for kind in ["down","injury","exit"]:
		cmd.outcome=kind;cmd.seek_ms=3730
		check(studio.apply_packet(JSON.stringify(cmd)),"same plan switch "+kind)
		check(film.duration==3730+p.outcomes[kind].ms and film.in_tail() and film.tail_time()==0 and is_equal_approx(film.wreath_time(),1.83),"contact boundary")
		film.seek(3729);check(not film.in_tail() and not film.overlay.visible,"last common ms")
		var at:int=3730+{"down":210,"injury":1200,"exit":3850}[kind]
		var pixels:=PackedByteArray()
		for ms in [at,film.duration,2450,at]:
			film.seek(ms)
			await process_frame
			if ms==film.duration:check(is_equal_approx(film.tail_time(),film.TAIL_SECONDS[kind]),"whole tail")
			if folder!="" and ms==at:
				await RenderingServer.frame_post_draw
				var img:=root.get_texture().get_image()
				if pixels.is_empty():
					pixels=img.get_data()
					check(img.save_png(folder.path_join(kind+".png"))==OK,"result screenshot")
				else:check(pixels==img.get_data(),"seek pixels "+kind)
	cmd.outcome="";cmd.seek_ms=17000
	check(studio.apply_packet(JSON.stringify(cmd)) and not film.in_tail() and film.cursor==3730,"switch back to common")
	cmd.outcome="unknown";cmd.seq=51
	check(not studio.apply_packet(JSON.stringify(cmd)),"reject branch name")
	cmd.outcome="exit";cmd.plan=sample()
	check(not studio.apply_packet(JSON.stringify(cmd)),"no branch on legacy")
	var other:=sample();other.outcomes=p.outcomes.duplicate(true);other.outcomes.exit.ms=7000
	for part in other.scenes:part.ms=1250
	cmd.plan=other;cmd.seek_ms=17001
	check(not studio.apply_packet(JSON.stringify(cmd)),"seek cap")
	cmd.seek_ms=17000
	check(studio.apply_packet(JSON.stringify(cmd)) and film.cursor==17000 and not film.short_opening and film.in_tail(),"10s base plus 7s custom ending")
	film.seek(13500);check(is_equal_approx(film.tail_time(),3.05),"scaled tail")
	await process_frame
	var track:=Track.new();track.bind(ui)
	var data:={"events":[{"kind":"intercept","ms":1234,"second":1,"actor":8,"target":6,"skill":p.name}],"players":[]}
	for i in 14:data.players.append({"version_id":801 if i==8 else i+1,"skill":p.name})
	var row:={"ms":1234,"actor":8,"target":6,"kind":"down"}
	for rows in [null,[],[{}],[row,row],[row,{"ms":1234,"actor":8,"target":6,"kind":"exit"}]]:
		if rows!=null:data.contact_results=rows
		track.prepare([p],data,[],false,0);track.tick(1234,0)
		check(track.film.duration==3730 and track.film.outcome=="","missing or ambiguous contact")
	for patch in [{"ms":1235},{"ms":1234.5},{"actor":7},{"target":5},{"kind":"other"}]:
		data.contact_results=[row.merged(patch,true)]
		track.prepare([p],data,[],false,0);track.tick(1234,0)
		check(track.film.outcome=="","mismatched contact")
	for kind in Plan.OUTCOMES:
		data.contact_results=[row.merged({"kind":kind},true)]
		var original:Dictionary=data.duplicate(true)
		track.prepare([p],data,[],false,0);track.tick(1234,0);track.tick(1235,3.85)
		check(track.film.outcome==kind and track.film.in_tail() and original==data,"exact result "+kind)
		track.reset(0);track.tick(1234,0)
		check(track.film.outcome==kind and track.film.cursor==0,"repeatable replay")
		track.tick(1300,11);check(not track.film.visible,"live ending hides")
	data.events.append(data.events[0])
	track.prepare([p],data,[],false,0);track.tick(1234,0)
	check(track.film.outcome=="","duplicate cue not assigned twice")
	track.prepare([],data,[],false,0)
	check(track.cues.is_empty() and not track.film.visible,"unpublished plan resets old cues")
	check(film.start(p,4,12,"exit"),"mirrored interception")
	film.seek(7600);await process_frame
	check(film.start(sample(),8,6) and film.outcome=="" and not film.short_opening,"reset legacy mode")
	if fails==0:print("PASS: wreath branch preview + replay, exact contacts, ambiguous fallback, 17s, scaled actions, legacy reset")

func check_wind_fire(ui:Control):
	var p:=sample()
	p.name="旋风烈焰射门";p.trigger="shot";p.skill_id=106
	var wind:=scene("wind",900,"旋风蓄力")
	var fire:=scene("fire",900,"烈焰射门")
	fire.color="#FF641A";fire.power=5
	p.scenes=[scene("approach",700,"带球接近"),wind,fire,scene("impact",450,"冲击"),scene("return",700,"回场")]
	var cmd:={"seq":10,"playing":false,"speed":1,"seek_ms":1150,"plan":p}
	check(studio.apply_packet(JSON.stringify(cmd)),"wind and fire accepted through bridge")
	var film:=studio.film
	check(film.duration==3650 and film.scene_index==1 and is_equal_approx(film.phase,0.5),"wind midpoint")
	check(film.impact_at==1744 and film.flight_ms==720,"launch during fire")
	var folder:=OS.get_environment("SKILL_TEST_OUTPUT")
	for key in ["wind","fire","wind-seek"]:
		var at:=2170 if key=="fire" else 1150
		film.seek(at)
		await process_frame
		if folder!="":
			await RenderingServer.frame_post_draw
			var img:=root.get_texture().get_image()
			if key=="wind-seek":
				var original:=Image.load_from_file(folder.path_join("wind.png"))
				check(original.get_data()==img.get_data(),"seek produces the identical wind frame")
			else:
				var path:=folder.path_join(key+".png")
				check(img.save_png(path)==OK,"external frame capture")
				print(path)
	var invalid:=p.duplicate(true)
	invalid.scenes[0].kind="wind"
	check(Plan.length_ms(invalid)==0,"wind not allowed at start")
	invalid=p.duplicate(true);invalid.scenes.back().kind="fire"
	check(Plan.length_ms(invalid)==0,"fire not allowed at end")
	var roster:=[]
	for i in 14:roster.append({"skill":p.name,"version_id":106 if i==13 else i+1})
	var report:={"players":roster,"events":[{"kind":"shot","actor":13,"target":0,"skill":p.name,"second":1},{"kind":"goal","actor":13,"target":0,"skill":"","second":2}]}
	var track:=Track.new();track.bind(ui)
	track.prepare([p],report,[],false,0);track.tick(1000,0)
	check(track.film.visible and track.film.caster==13 and track.film.impact_at==film.impact_at,"blue team mirrored live shot")
	for ms in [700,1150,1600,1744,2170,2499,2500,3650]:
		track.film.seek(ms);film.seek(ms)
		check(film.phase==track.film.phase and film.scene_index==track.film.scene_index,"shared wind/fire timeline")
		await process_frame
	report.events[1].kind="miss"
	track.prepare([p],report,[],false,0);track.tick(1000,0)
	check(not track.film.visible and track.cues.is_empty(),"missed fire shot falls back")
	check(film.start(sample(),8,6) and film.flight_ms==420,"legacy plan after fire")
	print("PASS: wind + fire | mirrored shot, seek, preview/live timing, miss fallback, legacy reset")

func check_outcomes(ui:Control):
	var track:=Track.new()
	track.bind(ui)
	var roster:=[]
	for i in 14:roster.append({"version_id":100+i,"skill":"旧技能"})
	var plan:=sample();plan.skill_id=106;plan.name="旧技能"
	var cast:={"second":1,"kind":"dribble","actor":6,"target":8,"skill":"旧技能"}
	var data:={"players":roster,"events":[cast]}
	plan.trigger="dribble"
	track.prepare([plan],data,[],false,0)
	check(track.cues.size()==1,"successful dribble")
	data.events=[{"second":1,"kind":"intercept","actor":8,"target":6,"skill":"","dribble_skill":"旧技能"}]
	track.prepare([plan],data,[],false,0);track.tick(1000,0.1)
	check(track.cues.is_empty() and not track.film.visible,"failed dribble without defensive skill")
	data.events=[cast];plan.name="新技能"
	track.prepare([plan],data,[],false,0)
	check(track.cues.is_empty(),"archived skill renamed")
	roster[6].skill="新技能"
	track.prepare([plan],data,[],false,0)
	check(track.cues.is_empty(),"event mismatch despite matching roster")
	roster[6].skill="旧技能";cast.skill="新技能"
	track.prepare([plan],data,[],false,0)
	check(track.cues.is_empty(),"roster mismatch despite matching event")
	plan.trigger="mark";data.events=[];data.marks=[{"second":1,"actor":6,"target":8}]
	for name in ["旧技能","","新技能"]:
		roster[6].skill=name
		track.prepare([plan],data,[],false,0)
		check(track.cues.size()==int(name==plan.name),"mark requires matching frozen name")
	data.marks=[]
	for trigger in ["shot","pass"]:
		plan.trigger=trigger
		cast.kind="shot" if trigger=="shot" else "pass_start"
		cast.target=7 if trigger=="shot" else 4
		var success:="goal" if trigger=="shot" else "pass"
		for outcome in [success,"save","miss","intercept","domain","rewind","loose","out","foul","end","unfinished"]:
			data.events=[cast]
			if outcome!="unfinished":data.events.append({"second":2,"kind":outcome,"actor":6,"target":cast.target,"skill":""})
			track.prepare([plan],data,[],false,0)
			check(track.cues.size()==int(outcome==success),trigger+" -> "+outcome)
	var keeper:=sample();keeper.trigger="save";keeper.skill_id=107;keeper.name="旧技能"
	plan.trigger="shot";cast.kind="shot";cast.target=7
	data.events=[cast,{"second":2,"kind":"save","actor":7,"target":6,"skill":"旧技能"}]
	track.prepare([plan,keeper],data,[],false,0)
	check(track.cues.size()==1 and track.cues[0].actor==7,"save not hidden by failed shot")

func check_match_clock(mode:String):
	var data:={"events":[],"players":[],"clubs":["红","蓝"],"score":[0,0],"shots":[0,0],"saves":[0,0]}
	var spots:=[]
	for i in 14:
		spots.append([50+65*i,300])
		data.players.append({"name":"球员%d"%i,"skill_rule":{"id":"custom_801" if i==8 else ""}})
	for ev in [["kickoff",0,6,6,""],["intercept",9,8,6,"恶狼扑食"],["end",5400,6,6,""]]:
		data.events.append({"kind":ev[0],"second":ev[1],"actor":ev[2],"target":ev[3],"skill":ev[4],"positions":spots,"score":[0,0],"ball":[500,300]})
	var published:=sample()
	if mode=="branch":
		published=branched();data.events[1].skill=published.name
		data.contact_results=[{"actor":8,"target":6,"ms":9000,"kind":"exit"}]
	elif mode=="failed":
		data.events[1].skill=""
		data.events[1].dribble_skill=published.name
		data.players[6].skill_rule.id="custom_106"
		published.skill_id=106;published.trigger="dribble"
	elif mode=="renamed":published.name="新版技能"
	var baseline:=Practice.new()
	var live:=Practice.new()
	for view in [baseline,live]:
		view.pitch=Practice.Pitch.new()
		view.action=Label.new();view.clock=Label.new();view.score=Label.new()
		for node in [view.pitch,view.action,view.clock,view.score]:view.add_child(node)
		view.report=data.duplicate(true)
		view.speed=1.0
	live.track=Track.new()
	live.track.bind(live)
	live.track.prepare([published],live.report,[],false,0)
	for delta in [0.21,0.08,0.0,0.44,1.9,2.99,5.1]:
		for view in [baseline,live]:view._process(delta)
		check(live.elapsed==baseline.elapsed and live.index==baseline.index and live.score.text==baseline.score.text and live.report==baseline.report,"match clock and report")
		if delta==0.08:
			check(live.track.film.visible==(mode in ["success","branch"]),"Practice._process: "+mode)
			var pos:=live.track.film.cursor
			live.paused=true;live._process(1.0);live.paused=false
			check(live.track.film.cursor==pos and live.elapsed==baseline.elapsed,"pause both clocks")
	check(not live.track.film.visible,"return to baseline")
	baseline.free();live.free()
