extends "res://tests/preview.gd"

# Reuse only the offline wire fixtures and assertions. No production fake data.
var hover
var entries:=PackedStringArray()

class TargetProbe:
	extends "res://player_hover.gd"
	var queries:=0
	func _hovered_target() -> Control:
		queries+=1
		return null

func team_fixture() -> Dictionary:
	var data:=super.team_fixture()
	data.enhancement_chances=[10000,9000,8000,7000,6000,5000,4000,3000]
	data.equipment=[]
	data.cards.append_array([
		{"id":1058,"version_id":105,"level":8,"locked":false,"player_id":null,"growth_level":30,"experience":29000,
		"growth_panel":{"stats":[239,97,179,191,54],"attributes":grown_attributes()}},
		{"id":1051,"version_id":105,"level":1,"locked":false,"player_id":null}])
	for i in 20:data.cards.append({"id":5000+i,"version_id":105,"level":1,"locked":false,"player_id":null})
	for id in range(101,105):
		if id!=101:data.versions.append({"id":id,"player_id":10,"name":"梅西旧版%d"%id,"position":"FW","quality":5,"code":"legend-1"})
		data.version_profiles[str(id)]=profile(105).merged({"skill":"通用射门","skill_level":7,"rating":92,"portrait_file":"114.png",
			"skill_rule":{},"skill_status":"described","preview_key":"","skill_description":"后台说明"},true)
	for i in 7:
		var id:=201+i
		var pos:="FW" if i==0 else ("MF" if i<4 else ("DF" if i<6 else "GK"))
		data.versions.append({"id":id,"player_id":id,"name":"阵容球员%d"%id,"position":pos,"quality":2,"code":"lineup-a"})
		var p:=profile(105).merged({"skill":"","skill_level":null,"portrait_file":"face_default.png",
			"skill_rule":{},"skill_status":"none","preview_key":""},true)
		data.version_profiles[str(id)]=p
		if id==201:p.merge({"skill":"纽卡之子","skill_level":9,"skill_status":"described","skill_description":"希勒说明"},true)
		data.players.append(p.merged({"id":id,"version_id":id,"starter":true,"stats":[170,70,130,140,40],
			"growth_level":4,"experience":3200,"growth_bonus":[5,2,4,4,1],"gear_bonus":[5,3,7,8,3],"card_bonus":[0,0,0,0,0],"skill_active":false},true))
	data.players.append(profile(105).merged({"id":1000,"version_id":105,"starter":false,"stats":[165,67,123,132,37],
		"gear_bonus":[0,0,0,0,0],"card_bonus":[0,0,0,0,0],"skill_active":false},true))
	for i in 3:
		data.players.append(data.players[-1].merged({"id":1001+i,"version_id":301 if i==0 else 101+i},true))
	return data

func grown_attributes() -> Dictionary:
	var values:={}
	for i in 5:
		for key in preload("res://roster.gd").GROUPS[i]:values[key]=[239,97,179,191,54][i]
	return values

func move_to(point:Vector2):
	var motion:=InputEventMouseMotion.new()
	motion.position=point
	root.push_input(motion,true)
	await process_frame
	await process_frame

func mouse_button(point:Vector2,index:=MOUSE_BUTTON_LEFT):
	for down in [true,false]:
		var event:=InputEventMouseButton.new()
		event.position=point
		event.button_index=index
		event.pressed=down
		root.push_input(event,true)
		await process_frame

func popup() -> Control:
	return ui.find_child("PlayerHoverCard",true,false) as Control

func showing() -> bool:
	var card:=popup()
	return card!=null and card.is_visible_in_tree()

func _run():
	check_suppressed_queries()
	ui=load("res://main.tscn").instantiate()
	ui.lineup_read_only=true
	ui.net.free()
	ui.net=OfflineNetwork.new()
	ui.music_settings_path=""
	root.add_child(ui)
	ui.team=JSON.parse_string(JSON.stringify(team_fixture()))
	ui.net.token="offline"
	root.size=Vector2i(1280,720)
	ui.show_tab(2)
	await process_frame
	var first:Control=ui.page.find_child("BagCard1059",true,false)
	expect(first!=null,"real bag card is rendered")
	if first:
		await move_to(first.get_global_rect().get_center())
		await create_timer(0.34).timeout
		expect(showing(),"real push_input hover over BagCard1059 must show the player profile after 0.25s")
		expect(first.has_meta("player_hover"),"real bag selection button must be registered")
	if not ui.has_method("attach_player_hover") or popup()==null:
		expect(false,"persistent controller and main attach_player_hover API must exist")
		await finish_hover()
		return
	hover=ui.find_child("PlayerHover",true,false)
	expect(hover!=null and hover.has_method("bind_target") and hover.has_method("dismiss"),"controller public API")
	var web:=popup().find_child("WebPlayerCard",true,false)
	expect(web!=null and popup().size.x==185,"Real hover must render the original 185px web card, not the 348px split panel")
	if web==null:
		await finish_hover()
		return
	expect(popup().size==Vector2(185,284) and popup().find_child("HoverSkillEffects",true,false)==null,"悬浮卡不含附加面板和底部空白")
	var music=ui.music
	var assets:Dictionary=ui.team.duplicate(true)
	for dims in [Vector2i(1280,720),Vector2i(720,1280)]:
		root.size=dims
		await process_frame
		await check_entries()
		await check_edges()
	await check_lifecycle_hover()
	await check_scrolling()
	await check_profiles()
	await check_transitions()
	expect(ui.music==music and ui.find_children("PlayerHover","",true,false).size()==1,"music and hover persist exactly once")
	expect(ui.team==assets,"hover never mutates team or instances")
	expect(ui.net.requests.is_empty(),"hover is entirely offline")
	print("REGISTERED ENTRIES: ",", ".join(entries))
	if failures==0:print("PASS: real hover input, all rendered entries, profiles, lifecycle, clipping, click-through and viewport layouts")
	await finish_hover()

func check_suppressed_queries():
	var probe:=TargetProbe.new()
	probe.dismiss()
	for i in 200:probe._process(0.016)
	expect(probe.queries==0,"Suppressed frames must skip target/pick traversal; observed %d queries"%probe.queries)
	probe._input(InputEventMouseMotion.new())
	probe._process(0.016)
	expect(not probe.suppressed and probe.queries==1,"Mouse movement resumes target lookup after suppression")
	probe.free()

func finish_hover():
	ui.queue_free()
	await create_timer(0.15).timeout
	quit(1 if failures else 0)

func visit(anchor:Control,id:int):
	expect(anchor!=null,"rendered hover entry exists for "+str(id))
	if anchor==null:return
	if not anchor.name.begins_with("HoverTest") and not entries.has(anchor.name):entries.append(anchor.name)
	expect(anchor.has_meta("player_hover"),"registered real entry "+anchor.name)
	if anchor.name.begins_with("AlbumPortrait") or anchor.name.begins_with("PreviewPortrait"):
		expect(anchor.find_child("WebCardBackground",true,false)!=null and anchor.size==Vector2(185,224),"Detail and preview share the original web renderer "+anchor.name)
	expect(anchor.tooltip_text.is_empty(),"old tooltip cleared "+anchor.name)
	var ancestor:Control=anchor.get_parent_control()
	while ancestor:
		expect(ancestor.tooltip_text.is_empty(),"ancestor tooltip cannot cause double layer "+anchor.name)
		ancestor=ancestor.get_parent_control()
	await move_to(Vector2(1,root.get_visible_rect().size.y-1))
	expect(not showing(),"moving out dismisses previous profile")
	if anchor.name in ["AlbumPortrait105","PreviewPortrait105"]:
		var folder:=shot_folder()
		if not folder.is_empty() and DisplayServer.get_name()!="headless":
			await RenderingServer.frame_post_draw
			expect(root.get_texture().get_image().save_png(folder.path_join("fixture-profile-%dx%d-%s.png"%[root.size.x,root.size.y,anchor.name]))==OK,"Unobstructed offline fixture detail capture")
	await move_to(anchor.get_global_rect().get_center())
	await create_timer(0.10).timeout
	expect(not showing(),"hover has a real delay "+anchor.name)
	await create_timer(0.22).timeout
	expect(showing(),"real mouse hover shows "+anchor.name+" hit="+str(root.gui_get_hovered_control())+" rect="+str(anchor.get_global_rect())+" front="+str(hover._pick_control(ui)))
	if not showing():return
	expect(popup().get_meta("version_id",0)==id,"hover updates version "+anchor.name)
	await check_card_layout()
	var shots:=shot_folder()
	if not shots.is_empty() and DisplayServer.get_name()!="headless" and anchor.name in ["BagCard1059","BagPortraitHover","LineupPortraitHover","AlbumPortrait105","AlbumPortrait301","PreviewPortrait105","LabMainCard"]:
		await RenderingServer.frame_post_draw
		var file:="fixture-hover-%dx%d-%s.png"%[root.size.x,root.size.y,anchor.name]
		var frame:=root.get_texture().get_image()
		expect(frame.save_png(shots.path_join(file))==OK,"optional offline fixture render "+file)
		if root.size==Vector2i(1280,720) and anchor.name in ["BagCard1059","AlbumPortrait301"]:
			var crop:=Rect2i(popup().global_position.round(),Vector2i(popup().get_global_rect().size.round()))
			expect(frame.get_region(crop).save_png(shots.path_join("fixture-web-native-%d.png"%id))==OK,"Native-size Godot card capture")

func shot_folder() -> String:
	var folder:=OS.get_environment("CLUB_HOVER_SHOTS")
	for arg in OS.get_cmdline_user_args():
		if arg.begins_with("--shots="):folder=arg.trim_prefix("--shots=")
	return folder

func check_card_layout():
	var card:=popup()
	expect(root.get_visible_rect().grow(1).encloses(card.get_global_rect()),"hover stays in actual viewport "+str(root.get_visible_rect()))
	expect(not card.get_global_rect().intersects(ui.music.toggle.get_global_rect()),"hover avoids persistent music control")
	for node in [hover,card]+card.find_children("*","Control",true,false):
		expect(node.mouse_filter==Control.MOUSE_FILTER_IGNORE,"hover never intercepts input "+node.name)
		expect(node.tooltip_text.is_empty(),"hover has no nested tooltip "+node.name)
	for label in card.find_children("*","Label",true,false):
		var count:int=label.text.split("\n").size()
		expect(label.text_overrun_behavior==TextServer.OVERRUN_NO_TRIMMING,"Original pixel text is not ellipsized")
		expect(label.size.y+1>=15*count,"all actual pixel text lines fit: "+label.text)
		expect(card.get_global_rect().grow(1).encloses(label.get_global_rect()),"full long label remains in card")

func check_entries():
	ui.show_tab(1)
	await process_frame
	for node in ui.page.find_children("Starter*","Button",true,false)+ui.page.find_children("Bench*","Button",true,false):
		expect(node.has_meta("player_hover"),"every real lineup button registered "+node.name)
		if node.has_meta("player_hover"):await visit(node,int(node.get_meta("player_hover").version.id))
	for i in 7:expect(ui.page.find_child("Starter%d"%i,true,false).has_meta("player_hover"),"every starter registered")
	for i in 4:expect(ui.page.find_child("Bench%d"%(7+i),true,false).has_meta("player_hover"),"every visible bench registered")
	expect(ui.page.find_children("WebPlayerMini*","Control",true,false).size()==11,"all starters and bench use profile minis")
	var face:Control=ui.page.find_child("LineupPortraitHover",true,false)
	await visit(face,201)
	expect(not labels(popup()).contains("LV4") and popup().size.is_equal_approx(Vector2(185,284)),"悬停不展示成长详情：%s %s"%[popup().size,labels(popup())])
	if face:
		await mouse_button(face.get_global_rect().get_center())
		expect(not showing() and labels(ui.layer).contains("属性明细"),"small portrait hot area preserves original detail click")
		expect(labels(ui.layer).contains("成长") and labels(ui.layer).contains("200/1000"),"growth bonus and current experience")
		ui.clear(ui.layer)
	ui.show_tab(2)
	await process_frame
	await visit(ui.page.find_child("BagCard1059",true,false),105)
	for node in ui.page.find_children("BagCard*","Button",true,false):expect(node.has_meta("player_hover"),"all rendered bag cards registered")
	expect(popup().find_child("WebRating",true,false).get_meta("value")=="113" and not labels(popup()).contains("等级未知") and not labels(popup()).contains("实例强化"),"保留评分，不追加等级与强化")
	var state:Label=ui.page.find_child("BagState1059",true,false)
	expect(state!=null and state.text.contains("+9"),"Bag external state retains +9 even for maxed cards")
	await mouse_button(ui.page.find_child("BagCard3019",true,false).get_global_rect().get_center())
	expect(ui.selected==3019 and not showing(),"real original card click selects card and dismisses hover")
	await visit(ui.page.find_child("BagPortraitHover",true,false),301)
	ui.selected=1059
	ui.show_tab(2)
	await click(ui.page,"技能预览")
	await visit(ui.layer.find_child("PreviewPortrait105",true,false),105)
	await click(ui.layer,"关闭预览")
	expect(not showing(),"closing skill preview dismisses hover")
	ui.selected=3019
	ui.show_tab(2)
	await click(ui.page,"技能预览")
	await visit(ui.layer.find_child("PreviewPortrait301",true,false),301)
	await click(ui.layer,"关闭预览")
	ui.selected=1058
	ui.show_tab(3,1058)
	await process_frame
	for node_name in ["LabMainCard","LabMaterialCard","LabSuccessHover","LabCard1051"]:
		await visit(ui.page.find_child(node_name,true,false),105)
		var shown:=labels(popup()).replace("\n","")
		if node_name=="LabMainCard":
			expect(not shown.contains("培养 LV30") and not shown.contains("实例强化") and not shown.contains("进攻 239") and not shown.contains("速度239"),"强化主卡不追加属性")
			var legacy:Dictionary=ui.page.find_child(node_name,true,false).get_meta("player_hover").duplicate(true)
			legacy.instance.erase("growth_panel")
			legacy.instance.erase("growth_level")
			hover._build(legacy)
			expect(not labels(popup()).contains("培养 LV30") and not labels(popup()).contains("成长属性"),"legacy experience without growth panel")
		else:expect(not shown.contains("培养 LV30"),"no main card growth on other entries")
	await visit(ui.page.find_child("LabCard1059",true,false),105)
	var actual_scroll:ScrollContainer=ui.page.find_child("LabCard1059",true,false).get_parent().get_parent()
	actual_scroll.scroll_vertical=160
	await process_frame
	await process_frame
	expect(not showing(),"actual lab list clipping invalidates old hover without pointer motion")
	actual_scroll.scroll_vertical=0
	await process_frame
	var lab=ui.page.find_child("LabMainCard",true,false).get_parent().get_parent().get_parent()
	# Enter material mode through the original button, then test the actual material list.
	await mouse_button(ui.page.find_child("LabMaterialCard",true,false).get_global_rect().get_center())
	await visit(ui.page.find_child("LabCard1051",true,false),105)
	for node in ui.page.find_children("LabCard*","Button",true,false):expect(node.has_meta("player_hover"),"all rendered materials registered")
	expect(lab.choosing_material,"material replacement button retains business action")
	ui.show_tab(2)
	load("res://album.gd").new().render(ui)
	await process_frame
	await visit(ui.layer.find_child("AlbumCard105",true,false),105)
	for node in ui.layer.find_children("AlbumCard*","Button",true,false):expect(node.has_meta("player_hover"),"all rendered album cards registered")
	await mouse_button(ui.layer.find_child("AlbumCard105",true,false).get_global_rect().get_center())
	await visit(ui.layer.find_child("AlbumPortrait105",true,false),105)
	await click(ui.layer,"返回图鉴")
	await click(ui.layer,"查看版本 #301")
	await visit(ui.layer.find_child("AlbumPortrait301",true,false),301)
	await click(ui.layer,"返回图鉴")
	await click(ui.layer,"关闭图鉴")
	expect(not showing(),"closing album dismisses hover")

func edge_button(point:Vector2) -> Button:
	var b:Button=ui.button(ui.page,"edge",0,0,44,40,func():pass)
	b.name="HoverTestEdge"
	b.top_level=true
	b.position=point
	b.tooltip_text="legacy"
	ui.attach_player_hover(b,ui.team.versions[0],ui.team.cards[0])
	return b

func check_edges():
	ui.show_tab(2)
	var rect:=root.get_visible_rect()
	for p in [rect.position+Vector2(2,2),Vector2(rect.end.x-46,2),rect.end-Vector2(46,42),Vector2(2,rect.end.y-42)]:
		var b:=edge_button(p)
		await visit(b,105)
		b.free()
		await process_frame
		await process_frame
		expect(not showing(),"freeing edge anchor dismisses immediately")

func check_lifecycle_hover():
	ui.show_tab(2)
	await process_frame
	var b:=edge_button(Vector2(15,180))
	b.top_level=false
	b.global_position=Vector2(15,180)
	await move_to(b.get_global_rect().get_center())
	await create_timer(0.08).timeout
	await move_to(Vector2(1,1))
	await create_timer(0.25).timeout
	expect(not showing(),"quick enter/exit never flashes")
	await visit(b,105)
	hover.dismiss()
	await create_timer(0.32).timeout
	expect(hover.suppressed and not showing(),"Dismissed stationary anchor remains suppressed beyond the hover delay")
	await move_to(b.get_global_rect().get_center()+Vector2(1,0))
	expect(not hover.suppressed,"Real mouse movement within the same anchor clears suppression")
	await create_timer(0.10).timeout
	expect(not showing(),"Resuming after suppression still uses the original delay")
	await create_timer(0.22).timeout
	expect(showing(),"Real hover resumes after a new mouse movement and delay")
	var was_paused:bool=ui.music.player.stream_paused
	await mouse_button(ui.music.toggle.get_global_rect().get_center())
	expect(ui.music.player.stream_paused!=was_paused and not showing(),"Real music click remains usable while hovering")
	await mouse_button(ui.music.toggle.get_global_rect().get_center())
	expect(ui.music.player.stream_paused==was_paused,"Music state restored after offline input check")
	await visit(b,105)
	b.hide()
	await process_frame
	await process_frame
	expect(not showing(),"hidden anchor invalidated each frame, not by timer")
	b.show()
	await move_to(b.get_global_rect().get_center())
	await create_timer(0.08).timeout
	b.hide()
	await create_timer(0.26).timeout
	expect(not showing(),"hidden pending target never appears")
	b.show()
	await visit(b,105)
	var cover:Control=ui.screen_layer(ui.page,Color("000000b0"))
	await process_frame
	await process_frame
	expect(not showing(),"new input-blocking overlay invalidates stationary GUI hit without an explicit dismiss")
	cover.free()
	await visit(b,105)
	ui.dialog("遮挡","modal","确定",func():pass)
	expect(not showing(),"programmatic modal open dismisses synchronously")
	await move_to(b.get_global_rect().get_center())
	await create_timer(0.30).timeout
	expect(not showing(),"background target cannot hover through modal")
	ui.clear(ui.layer)
	await visit(b,105)
	ui.wait_for_server(true)
	expect(not showing(),"busy transition dismisses synchronously")
	ui.wait_for_server(false)
	await visit(b,105)
	ui.show_tab(2)
	expect(not showing(),"page refresh dismisses synchronously")
	await process_frame
	await visit(ui.page.find_child("BagCard1059",true,false),105)
	var search:LineEdit=ui.page.find_child("BagSearch",true,false)
	search.text="#3019"
	search.text_changed.emit(search.text)
	expect(not showing(),"search redraw dismisses synchronously")
	await process_frame
	await visit(ui.page.find_child("BagCard3019",true,false),301)
	var bag=search.get_parent().get_parent()
	bag.change_page(1)
	expect(not showing(),"pagination redraw dismisses synchronously")
	await process_frame
	expect(ui.page.find_child("BagCard1059",true,false)==null,"pagination replaces old actual card nodes")
	ui.bag_query=""
	ui.show_tab(2)
	load("res://album.gd").new().render(ui)
	await process_frame
	await visit(ui.layer.find_child("AlbumCard105",true,false),105)
	var album=ui.layer.find_child("AlbumSearch",true,false).get_parent().get_parent().get_parent()
	album.show_page(1)
	expect(not showing(),"album pagination dismisses synchronously")
	await process_frame
	for node in ui.layer.find_children("AlbumCard*","Button",true,false):expect(node.has_meta("player_hover"),"second album page entries registered")
	album.show_page(0)
	await process_frame
	await visit(ui.layer.find_child("AlbumCard105",true,false),105)
	album.search.text="马尔蒂尼"
	album.search.text_changed.emit(album.search.text)
	expect(not showing(),"album search invalidates hover synchronously")
	ui.clear(ui.layer)

func check_scrolling():
	ui.show_tab(2)
	var scroll:=ScrollContainer.new()
	ui.page.add_child(scroll)
	scroll.top_level=true
	scroll.position=Vector2(10,240)
	scroll.size=Vector2(140,90)
	var content:=Control.new()
	content.custom_minimum_size=Vector2(120,500)
	scroll.add_child(content)
	var b:Button=ui.button(content,"scroll anchor",0,0,110,40,func():pass)
	b.name="HoverTestScroll"
	ui.attach_player_hover(b,ui.team.versions[0])
	await process_frame
	await visit(b,105)
	await mouse_button(b.get_global_rect().get_center(),MOUSE_BUTTON_WHEEL_DOWN)
	expect(not showing(),"real wheel input dismisses without swallowing scroll")
	expect(scroll.scroll_vertical>0,"real wheel still scrolls the original container")
	scroll.scroll_vertical=0
	await process_frame
	await visit(b,105)
	scroll.scroll_vertical=150
	await process_frame
	await process_frame
	expect(not showing(),"programmatic scroll outside clipping region invalidates anchor")
	scroll.free()

func check_profiles():
	ui.show_tab(2)
	var b:=edge_button(Vector2(15,150))
	for id in [105,301,101,102,103,104,201]:
		var v:Dictionary=ui.R.find(ui.team.versions,"id",id)
		ui.attach_player_hover(b,v,{"level":9})
		await visit(b,id)
		var text:=labels(popup())
		expect(text.contains(ui.team.version_profiles[str(id)].skill) and not text.contains("实例强化") and not text.contains("等级未知"),"保留卡内技能名称")
		if id==105:
			expect(popup().find_child("WebRating",true,false).get_meta("value")=="113","Crown bitmap rating 113")
			expect(not text.contains("疑似占位") and not text.contains("15 分钟"),"不追加生日备注和冷却")
		elif id==301:
			expect(popup().find_child("WebRating",true,false).get_meta("value")=="104","Maldini bitmap rating 104")
			expect(not text.contains("15 分钟"),"不追加技能效果")
		elif id<=104:expect(not text.contains("后台说明") and not text.contains("该技能暂未接入实战"),"不追加后台说明")
		else:expect(not text.contains("重甲骑兵") and text.contains("纽卡之子"),"201 does not borrow another version's skill")
	var saved:Dictionary=ui.team.version_profiles
	ui.team.version_profiles={}
	ui.attach_player_hover(b,ui.team.versions[0])
	await visit(b,105)
	expect(labels(popup()).contains("暂无资料") and not labels(popup()).contains("113"),"missing profile never fabricates project data")
	ui.team.version_profiles=saved
	var original:Dictionary=saved["105"].duplicate(true)
	saved["105"].club="长说明用于验证网页所属最多六字。".repeat(220)
	saved["105"].bio="介".repeat(73)+"第七行可见"
	ui.attach_player_hover(b,ui.team.versions[0])
	await visit(b,105)
	expect(not labels(popup()).contains("长说明用于验证网页所属最多六字。"),"Web club is capped at six characters, not an unbounded modern paragraph")
	expect(popup().size.y==284 and labels(popup()).contains("第七行可见"),"悬浮简介应能显示第七行")
	saved["105"].bio="介".repeat(125)+"\n完整简介末句。"
	ui.attach_player_hover(b,ui.team.versions[0])
	await visit(b,105)
	expect(popup().size.y>284 and labels(popup()).contains("完整简介末句。"),"超过80字和七行的简介应显示到最后一句")
	saved["105"]=original
	b.free()

func check_transitions():
	ui.bag_query=""
	ui.selected=1059
	ui.show_tab(2)
	await process_frame
	await visit(ui.page.find_child("BagCard1059",true,false),105)
	await move_to(ui.page.find_child("BagCard3019",true,false).get_global_rect().get_center())
	expect(not showing(),"switching directly to another anchor closes old card before new delay")
	await create_timer(0.31).timeout
	expect(showing() and popup().get_meta("version_id")==301,"new hover target replaces old data")
	var anchor:Control=ui.page.find_child("BagCard3019",true,false)
	anchor.get_parent().get_parent().get_parent().hide()
	await process_frame
	await process_frame
	expect(not showing(),"hidden source panel closes active child hover")
	ui.show_tab(2)
	await click(ui.page,"技能预览")
	await visit(ui.layer.find_child("PreviewPortrait105",true,false),105)
	ui.net.reply=JSON.parse_string(JSON.stringify(fixture(105)))
	await click(ui.layer,"播放技能")
	expect(not showing() and ui.page.find_child("Practice",true,false)!=null,"dedicated playback immediately removes old hover")
	await click(ui.page,"返回背包")
	await click(ui.layer,"关闭预览")
	expect(ui.net.requests==[["crown-drill",{}]],"only explicit offline playback action requests a report")
	ui.net.requests.clear()
	await visit(ui.page.find_child("BagCard1059",true,false),105)
	await move_to(Vector2(1,1))
	var emulated:=InputEventMouseMotion.new()
	emulated.position=ui.page.find_child("BagCard1059",true,false).get_global_rect().get_center()
	emulated.device=InputEvent.DEVICE_ID_EMULATION
	root.push_input(emulated,true)
	await create_timer(0.32).timeout
	expect(not showing(),"touch-emulated mouse motion does not introduce mobile hover")
	await visit(ui.page.find_child("BagCard1059",true,false),105)
	ui.net.reply=ui.team.duplicate(true)
	ui.refresh()
	expect(not showing() and ui.busy,"refresh dismisses before awaiting the offline response")
	while ui.busy:await process_frame
	await process_frame
	expect(ui.net.requests==[["team",{}]],"explicit refresh uses only offline team request")
	ui.net.requests.clear()
	await visit(ui.page.find_child("BagCard1059",true,false),105)
	var snapshot:Dictionary=ui.team.duplicate(true)
	ui.login_screen()
	expect(not showing(),"login transition dismisses synchronously")
	ui.team=snapshot
