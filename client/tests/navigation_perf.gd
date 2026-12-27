extends "res://tests/hover.gd"

# Offline, deterministic measurement of synchronous work only, not frame times.
var timings:Dictionary={}

func sample(key:String,action:Callable,record:bool):
	var started:=Time.get_ticks_usec()
	action.call()
	var elapsed:=Time.get_ticks_usec()-started
	if record:
		if not timings.has(key):timings[key]=[]
		timings[key].append(elapsed)
	await process_frame

func _run():
	ui=load("res://main.tscn").instantiate()
	ui.lineup_read_only=true
	ui.net.free()
	ui.net=OfflineNetwork.new()
	ui.music_settings_path=""
	ui.game_settings_path=""
	root.add_child(ui)
	ui.team=JSON.parse_string(JSON.stringify(team_fixture()))
	ui.manager_page=0
	ui.show_tab(0)
	await process_frame
	for i in 12:
		var record:=i>=2
		var home=ui.page.get_child(0)
		await sample("bag",ui.show_tab.bind(2),record)
		expect(is_instance_valid(home) and not home.settings_button.is_visible_in_tree(),"home action under bag must stay hidden")
		await sample("lab",ui.show_tab.bind(3),record)
		var lab=ui.page.get_child(-1)
		var original_button=lab.grid.find_child("LabCard1051",true,false)
		await sample("main-card",lab.pick.bind(ui.team.cards[6]),record)
		await sample("change-card",lab.pick.bind(ui.team.cards[7]),record)
		expect(ui.selected==ui.team.cards[7].id and lab.sub_card.id!=ui.selected,"selected lab card and material")
		expect(is_instance_valid(original_button) and lab.cells[ui.selected].label.text=="主卡" and lab.cells[int(lab.sub_card.id)].label.text=="副卡","grid retained, current marks")
		await sample("home",ui.show_tab.bind(0),record)
		expect(is_instance_valid(home) and home.settings_button.is_visible_in_tree(),"restore interactive home")
		await sample("lineup",ui.show_tab.bind(1),record)
		var original_slot=ui.page.find_child("Starter0",true,false)
		await sample("player",ui.pick_player.bind(202),record)
		await sample("bench",ui.pick_player.bind(1000),record)
		expect(ui.page.get_child(0).picked.id==1000 and ui.page.find_child("LineupFace",true,false)!=null,"selected bench player")
		expect(is_instance_valid(original_slot) and original_slot==ui.page.find_child("Starter0",true,false),"lineup retained the original drag target")
		await sample("return",ui.show_tab.bind(0),record)
	for key in timings:
		var data:Array=timings[key]
		data.sort()
		print("UI_TIME ",key," n=",data.size()," median_us=",(data[4]+data[5])/2," max_us=",data[-1])
	expect(ui.net.requests.is_empty(),"offline navigation sent unexpected requests")
	ui.wait_for_server(true)
	expect(ui.overlay.find_children("*","Label",true,false).is_empty(),"no flash for fast requests")
	await create_timer(0.48).timeout
	var status=ui.overlay.find_children("*","Label",true,false)
	expect(status.size()==1 and status[0].text=="正在处理…","show processing hint after 350 ms")
	ui.wait_for_server(true)
	ui.show_tab(2)
	expect(ui.tab==0 and ui.busy,"do not accept repeated actions while busy")
	await create_timer(1.78).timeout
	expect(status.size()==1 and is_instance_valid(status[0]) and status[0].text.begins_with("网络较慢"),"slow request hint uses original timer")
	ui.wait_for_server(false)
	expect(ui.overlay.get_child_count()==0 and not ui.busy,"close slow hint on completion")
	await preload("res://tests/scene_cleanup.gd").close(self,ui)
	print("UI_DONE failures=",failures)
	quit(1 if failures else 0)