extends SceneTree
const Studio=preload("res://skill_studio.gd")
const Track=preload("res://skill_track.gd")
const Plan=preload("res://skill_plan.gd")
const UI=preload("res://ui.gd")
var studio:=Studio.new()
var errors:=0
func _initialize():run.call_deferred()
func check(ok:bool,what:String):
	if not ok:
		printerr("FAIL ",what);errors+=1
func scene(kind:String,ms:int):return {"kind":kind,"color":"#62E8FF","ms":ms,"power":5,"text":""}
func run():
	var ui:=UI.new();root.add_child(ui);ui.setup()
	ui.theme.default_font=load(UI.WEB_FONT_PATH)
	ui.place(ui,studio,0,0,1280,720);studio.set_process(false)
	var film:=studio.film
	var plan:={"version":1,"name":"横扫","trigger":"intercept","skill_id":804,"scenes":[scene("approach",620),scene("sweep",1800),scene("return",420)],"outcomes":{}}
	for k in ["down","injury","exit"]:
		var tail:Dictionary=scene("",2100 if k=="injury" else 1200);tail.erase("kind")
		tail.color="#FF985C" if k=="injury" else "#FFCE54"
		if k=="down":tail.power=4
		plan.outcomes[k]=tail
	var dir:=OS.get_environment("SWEEP_OUTPUT")
	var capture:=OS.get_environment("SWEEP_MOVIE")=="1"
	var bad:=plan.duplicate(true);bad.trigger="pass";check(not Plan.length_ms(bad),"no passing")
	bad=plan.duplicate(true);bad.scenes.insert(1,scene("sweep",500));check(not Plan.length_ms(bad),"duplicate wave")
	check(not film.start(plan,8,9),"never strike teammate")
	check(not film.start(plan,8,6,"exit"),"no exit film")
	bad=plan.duplicate(true);bad.scenes.insert(2,scene("wreath",900));check(not Plan.length_ms(bad),"incompatible ceremony")
	var weak:Array=[]
	for i in 14:weak.append({"attributes":{"strength":20 if i==8 else 180,"tackling":60,"control":150}})
	check(film.start(plan,8,6,"",weak),"weak start")
	var baseline=film.sweep
	check(baseline.timing<1 and baseline.force<1.0 and baseline.reactions[6]<baseline.force,"strong carrier resists recoil")
	for branch in ["","down","injury","mirror"]:
		var reverse:bool=branch=="mirror"
		var outcome:String="" if reverse else branch
		check(film.start(plan,2 if reverse else 8,10 if reverse else 6,outcome),"start")
		if film.sweep==null:quit(1);return
		var wave=film.sweep
		check(wave.width_at(0.0)<25 and wave.width_at(0.6)>255,"pitch width")
		check(wave.hits[film.target]<wave.hits[0 if not reverse else 7],"carrier before far keeper")
		for i in 14:
			if i/7!=film.caster/7:check(wave.pulse(i,wave.hits[i]-0.001)==0 and wave.pulse(i,wave.hits[i]+0.1)>0,"front contact")
		if dir!="":
			var indices:=[550,805,1090,1410,1680,1960,2350,2800,1410] if branch=="" else ([1410] if reverse else [1170,1410,2980,3260,3650])
			if capture and not reverse:
				indices=range(0,film.duration,50)
			var prior:=PackedByteArray()
			for ms in indices:
				film.seek(ms);await process_frame;await RenderingServer.frame_post_draw
				var img:=root.get_texture().get_image()
				if ms==1410:
					if prior.size():check(prior==img.get_data(),"same frame after backward seek")
					prior=img.get_data()
				check(img.save_png(dir+"/"+branch+"-%04d.png"%ms)==OK,"save")
	var track:=Track.new();track.bind(ui)
	var report:={"players":[],"events":[{"ms":1050,"second":1,"actor":8,"target":6,"kind":"intercept","skill":"横扫"}],"contact_results":[]}
	for i in 14:report.players.append({"version_id":804 if i==8 else 1,"attributes":{"tackling":180,"strength":200 if i==8 else 100}})
	for kind in ["down","injury","", "other","duplicate","exit","late"]:
		var hit:={"ms":1051 if kind=="late" else 1050,"actor":8,"target":5 if kind=="other" else 6,"kind":"injury" if kind in ["other","duplicate","late"] else kind}
		report.contact_results=[] if kind=="" else ([hit,hit] if kind=="duplicate" else [hit])
		var old=report.duplicate(true);track.prepare([plan],report,[],false,0);track.tick(1049,0.01);check(not track.film.visible,"no early effect");track.tick(1050,0.01)
		check(track.film.outcome==(kind if kind in ["injury","down"] else ""),"report branch "+kind)
		check(track.film.sweep.timing>1 and track.film.sweep.force>1.05,"final attributes")
		track.tick(2000,6);check(not track.film.visible and report==old,"unchanged report")
	for change in [{"skill":"旧版"},{"target":8},{"target":-1},{"kind":"pass"}]:
		var invalid:=report.duplicate(true);invalid.events[0].merge(change,true)
		track.prepare([plan],invalid,[],false,0);track.tick(1200,0.01);check(not track.film.visible,"bad or unrelated event")
	if errors==0:print("PASS sweep | 7 opponents, mirror, hair, arc, exact carrier contact, injury/down/neutral, attributes, deterministic seek")
	quit(1 if errors else 0)