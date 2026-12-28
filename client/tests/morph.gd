extends SceneTree
const Studio=preload("res://skill_studio.gd")
const UI=preload("res://ui.gd")
const Plan=preload("res://skill_plan.gd")
var errors:=0
func check(ok:bool,what:String):
	if not ok:printerr("FAIL ",what);errors+=1
func _initialize():run.call_deferred()
func run():
	var ui:=UI.new();root.add_child(ui);ui.setup();ui.theme.default_font=load(UI.WEB_FONT_PATH)
	var studio:=Studio.new();ui.place(ui,studio,0,0,1280,720);studio.set_process(false)
	var film:=studio.film
	var plan:={"version":1,"skill_id":1,"name":"巨型土豆射门","trigger":"shot","scenes":[{"kind":"approach","ms":630,"color":"#FFE4AD","power":3,"text":""},{"kind":"morph","ms":1900,"color":"#DF9D46","power":4,"text":"","form":{"shape":"potato","size":110,"spin":1,"arc":56}},{"kind":"return","ms":480,"color":"#FFE4AD","power":3,"text":""}]}
	var path:=OS.get_environment("MORPH_OUTPUT")
	check(Plan.length_ms(plan)==3010,"duration")
	for key in ["size","spin","arc","shape","uri"]:
		var bad:=plan.duplicate(true);bad.scenes[1].form[key]=500
		check(not Plan.length_ms(bad),"reject "+key)
	var wrong:=plan.duplicate(true);wrong.trigger="pass";check(not Plan.length_ms(wrong),"wrong trigger")
	wrong=plan.duplicate(true);wrong.scenes.insert(2,wrong.scenes[1]);check(not Plan.length_ms(wrong),"duplicate")
	for shape in ["potato","mirror","watermelon","meteor","star","custom"]:
		var example:=plan.duplicate(true);var right:bool=shape=="mirror"
		if not right:example.scenes[1].form.shape=shape
		if shape=="custom":
			example.scenes[1].form.parts=[]
			for i in 5:example.scenes[1].form.parts.append({"shape":["oval","box","triangle","diamond","star"][i],"color":["#5F52CE","#907FF6","#F652B2","#FE6512","#EEEB5F"][i],"x":0,"y":0,"w":170-i*29,"h":160-i*28,"angle":11*i})
		check(film.start(example,9 if right else 6,0 if right else 7),"start "+shape)
		if film.morph==null:quit(2);return
		check(film.morph.side==(-1 if right else 1),"orientation")
		check(film.morph.growth(800)==0 and film.morph.growth(1580)==1 and film.morph.growth(2480)==0,"easing")
		check(film.morph.travel(900)<film.morph.travel(1580) and film.morph.travel(1580)<film.morph.travel(2320),"direction")
		if not path.is_empty():
			var indices:Array=[1580]
			if shape=="potato":indices=range(0,3010,40)
			for ms in indices:
				film.seek(ms);await RenderingServer.frame_post_draw
				check(root.get_texture().get_image().save_png(path+"/%s-%04d.png"%[shape,ms])==OK,"screenshot")
		film.seek(2100);film.seek(1580);check(film.cursor==1580,"seek")
	var plain:=plan.duplicate(true);plain.scenes[1].kind="fire";plain.scenes[1].erase("form")
	check(film.start(plain,6,7) and film.morph==null,"no stale morph")
	if errors==0:print("PASS: morph | both goals, continuous ball replacement, dynamic art, seek, bounds, legacy reset")
	quit(int(errors>0))