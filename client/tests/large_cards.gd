extends "res://tests/hover.gd"

# Same 1,000 physical cards and 500 extra catalog entries in each run.
func _run():
	ui=load("res://main.tscn").instantiate()
	ui.lineup_read_only=true
	ui.net.free()
	ui.net=OfflineNetwork.new()
	ui.music_settings_path=""
	ui.game_settings_path=""
	root.add_child(ui)
	var data:=team_fixture()
	data.cards=[]
	for i in 500:
		data.versions.append({"id":9000+i,"player_id":9000+i,"name":"测试球员%d"%i,"position":"FW","quality":1,"code":"test"})
		data.version_profiles[str(9000+i)]=data.version_profiles["105"]
	for i in 1000:
		data.cards.append({"id":20000+i,"version_id":9000+i%500,"level":1,"locked":false,"player_id":null})
	ui.team=JSON.parse_string(JSON.stringify(data))
	ui.manager_page=0
	ui.show_tab(0)
	await process_frame
	for tab in [2,3]:
		var start:=Time.get_ticks_usec()
		ui.show_tab(tab)
		var pane=ui.page.get_child(-1)
		print("LARGE tab=",tab," open_us=",Time.get_ticks_usec()-start," nodes=",pane.grid.get_child_count())
		await process_frame
		await process_frame
		start=Time.get_ticks_usec()
		pane.pick(ui.team.cards[1])
		print("LARGE tab=",tab," pick_us=",Time.get_ticks_usec()-start)
		await process_frame
		if tab==2:
			pane.change_page(1)
			expect(pane.cells.has(20018) and pane.grid.get_child_count()==18,"bag page 2 and size")
			continue
		expect(pane.grid.get_child_count()<=24 and pane.cells.has(20001),"only visible cards mounted")
		var bar:VScrollBar=pane.scroll.get_v_scroll_bar()
		var times:=[]
		for row in range(1,11):
			start=Time.get_ticks_usec()
			pane.scroll.scroll_vertical=row*112+17
			times.append(Time.get_ticks_usec()-start)
			await process_frame
			expect(pane.cells.size()==24 and pane.cells.has(20000+row*6) and pane.cells.has(20000+row*6+23),"both partial rows visible")
		times.sort()
		print("LARGE scroll_median_us=",(times[4]+times[5])/2)
		pane.scroll.scroll_vertical=int(bar.max_value)
		await process_frame
		var bottom:int=pane.scroll.scroll_vertical
		expect(bottom==164*112 and pane.cells.has(20999) and not pane.cells.has(20001),"last partial row and stale cells")
		var last=pane.grid.find_child("LabCard20999",true,false)
		if last:
			expect(last.get_meta("player_hover").version.id==9499,"last row hover maps to correct profile")
			last.pressed.emit()
			await process_frame
			await process_frame
			expect(ui.selected==20999 and pane.scroll.scroll_vertical==bottom and pane.cells[20999].label.text=="主卡","last row selection stays on screen")
			pane.set_mode(true)
			await process_frame
			expect(pane.cells.size()==1 and pane.cells.has(20499),"only the matching material")
			pane.pick(ui.team.cards[499])
			expect(pane.sub_card.id==20499,"select matching material")
		else:expect(false,"last button is reachable")
		for query in ["#20988","不存在的卡","", "#20003"]:
			pane.search.text=query
			pane.search.text_changed.emit(query)
			await process_frame
			expect(pane.scroll.scroll_vertical==0,"reset after search")
			if query.begins_with("#"):expect(pane.cells.size()==1 and pane.cells.has(int(query.substr(1))),"exact search across full list")
			elif query!="":expect(pane.cells.is_empty(),"empty result")
			else:expect(pane.cells.size()==18,"cleared search restores top")
	ui.switch_lab(1)
	await process_frame
	await process_frame
	var fusion=ui.page.get_child(-1)
	fusion.scroll.scroll_vertical=5600
	await process_frame
	expect(fusion.cells.size()==18 and fusion.cells.has(20300),"fusion virtualization")
	fusion.pick(ui.team.cards[300])
	expect(fusion.cells[20300].label.text=="已放入" and fusion.scroll.scroll_vertical==5600,"fusion mark and scroll")
	fusion.pick(ui.team.cards[300])
	expect(not fusion.cells[20300].highlight.visible,"remove fusion mark")
	expect(ui.net.requests.is_empty(),"no network calls")
	await preload("res://tests/scene_cleanup.gd").close(self,ui)
	print("LARGE_DONE failures=",failures)
	quit(1 if failures else 0)
