extends "res://tests/hover_live.gd"

var album

func _run():
	for unsafe in ["", "8080", "18080", "08080", "0", "-1", "65536", "bad", "123456"]:
		if not check(test_port(unsafe)==0,"web-album rejects unsafe ports"):return
	var port:=test_port(OS.get_environment("CLUB_TEST_PORT"))
	var password:=OS.get_environment("CLUB_TEST_PASSWORD")
	if not check("--live" in OS.get_cmdline_user_args() and port!=0 and not password.is_empty(),"web-album requires isolated server"):return
	original_size=root.size
	root.size=Vector2i(1280,720)
	ui=load("res://main.tscn").instantiate()
	ui.music_settings_path=""
	root.add_child(ui)
	ui.net.address="http://127.0.0.1:%d/v1/"%port
	await process_frame
	soundtrack=ui.music.player
	soundtrack.finished.connect(func():
		finished_tracks+=1
		last_music_time=0.0)
	await type_input(node(ui.page,"Username"),"whysss")
	await type_input(node(ui.page,"Password"),password)
	await touch("进入俱乐部")
	if failed or not check_home() or not check_grants(ui.team):return
	saved_team=ui.team.duplicate(true)
	saved_remote=await ui.net.send("team")
	if not check(saved_team==saved_remote and not ui.net.token.is_empty() and ui.music.settings_path.is_empty(),"authenticated snapshot and isolated music"):return
	var home:Node=ui.page.get_child(0)
	var selection:=[ui.tab,ui.player_id,ui.selected,ui.bench_position,ui.offset]
	await open_album()
	if failed:return
	await capture("unified-album")
	await filters_and_pages()
	if failed or not await unchanged("filters"):return
	await records()
	if failed:return
	await touch("关闭图鉴",album)
	if not check(not showing() and ui.layer.get_child_count()==0 and ui.page.get_child(0)==home and [ui.tab,ui.player_id,ui.selected,ui.bench_position,ui.offset]==selection,"close restores home and selection"):return
	# The harness edits the real catalog after serializing this final baseline.
	var baseline:Dictionary=await ui.net.send("team",{},"final-baseline")
	if not check(baseline==saved_remote and ui.team==saved_team and baseline.version_profiles["103"].rating==92,"browsing changed snapshot"):return
	await touch("同步")
	# Godot decodes JSON numbers as floats, including nested dictionary values.
	saved_remote.version_profiles["103"].rating=93.0
	saved_team.version_profiles["103"].rating=93.0
	if not await unchanged("admin sync"):return
	await open_album()
	await type_input(album.search,"梅西")
	await visit(node(album,"AlbumCard103"),103)
	if failed:return
	await touch("查看版本 #103",album)
	if not check(has_label(node(album,"AlbumDetail"),"评分 93"),"admin rating not rendered after sync"):return
	await capture("unified-sync")
	await touch("返回图鉴",album)
	await touch("关闭图鉴",album)
	await touch("退出登录")
	if not check_login("whysss"):return
	await type_input(node(ui.page,"Password"),password)
	await touch("进入俱乐部")
	if not check_home() or not check_grants(ui.team) or not await unchanged("second UI login"):return
	root.size=original_size
	await process_frame
	print("PASS: unified %d/78, eight qualities, admin sync and unchanged assets"%RUNTIME_VERSIONS)
	await finish_flow()

func pointer(control:Control,index:=MOUSE_BUTTON_LEFT):
	if failed or not check(control!=null and control.is_visible_in_tree(),"real pointer target must be visible"):return
	await move_to(control.get_global_rect().get_center())
	await mouse_button(control.get_global_rect().get_center(),index)

func input_key(code:int,unicode:=0,ctrl:=false):
	for down in [true,false]:
		var event:=InputEventKey.new()
		event.keycode=code
		event.unicode=unicode
		event.ctrl_pressed=ctrl
		event.pressed=down
		root.push_input(event,true)
	await process_frame

func type_input(edit:LineEdit,value:String):
	if failed:return
	await pointer(edit)
	await input_key(KEY_A,0,true)
	await input_key(KEY_BACKSPACE)
	for ch in value:await input_key(0,ch.unicode_at(0))
	await process_frame
	check(edit.text==value,"real keyboard input must reach the focused field")

func open_album():
	await pointer(node(ui.page,"AlbumIcon"))
	album=ui.layer.get_child(0)
	if not check(ui.layer.get_child_count()==1 and album.find_child("WebAlbum*",true,false)==null and not FileAccess.file_exists("res://web_catalog.gd") and not FileAccess.file_exists("res://web_album.gd"),"only one runtime album"):return
	if not check(album.held.size()==15 and has_label(album,"当前收集  15 / %d"%RUNTIME_VERSIONS) and has_label(album,"筛选收集  15 / %d"%RUNTIME_VERSIONS) and has_label(album,"1 / 78"),"deduplicated 15/%d"%RUNTIME_VERSIONS):return
	var versions:={}
	var source_count:=0
	var orange_cr_count:=0
	for v in saved_remote.versions:versions[int(v.id)]=v
	for v in album.catalog:
		var data:Dictionary=saved_remote.version_profiles[str(int(v.id))]
		if not check(versions.get(int(v.id))==v and v.source_id==data.source_id and ui.R.has_profile(data),"numeric catalog and complete profiles must match Go"):return
		var orange_cr:=int(v.id)==2601001
		if orange_cr:
			orange_cr_count+=1
			if not check(v.code=="shop-cr7-orange-92" and v.name=="C罗" and int(v.quality)==3 and int(data.rating)==92,"商城橙卡 C 罗版本或评分异常"):return
		if not check(v.source_id.is_empty()==(v.code.begins_with("jp26-") or orange_cr),"意外的目录来源："+v.code):return
		if not v.source_id.is_empty():source_count+=1
		versions.erase(int(v.id))
	check(versions.is_empty() and album.catalog.size()==RUNTIME_VERSIONS and source_count==SOURCE_VERSIONS and orange_cr_count==1,"926 个来源版本、七个日本队版本及一张橙卡 C 罗")

func filters_and_pages():
	var cards:Array=album.results.find_children("AlbumCard*","Button",true,false)
	if not check(cards.size()==12,"12 versions per page"):return
	await visit(cards[0],int(cards[0].get_meta("player_hover").version.id))
	await touch("下页",album)
	if not check(not showing() and has_label(album,"2 / 78"),"next page dismisses hover"):return
	await touch("上页",album)
	for row in [[8,"至尊",0,30],[5,"传奇",5,307],[6,"时刻",2,99],[4,"元老",7,78],[3,"球星",1,91],[2,"优秀",0,89],[7,"不错",0,110],[1,"绿色",0,130]]:
		await touch(row[1],album)
		if not check(album.quality==row[0] and has_label(album,"筛选收集  %d / %d"%[row[2],row[3]]),"quality and ownership: "+row[1]):return
		for pos in ["MF","FW"]:
			await touch("中场" if pos=="MF" else "前锋",album)
			var ids:Array=saved_remote.versions.filter(func(v):return v.position==pos and v.quality==row[0]).map(func(v):return int(v.id))
			ids.sort()
			if not check_album_page(ids.slice(0,12),1,ceili(ids.size()/12.0)):return
		await touch("全部位置",album)
	await touch("不错",album)
	await touch("中场",album)
	await touch("下页",album)
	var entries:Array=album.results.get_children()
	var anchor:Button=album.results.find_children("AlbumCard*","Button",true,false)[0]
	var id:=int(anchor.get_meta("player_hover").version.id)
	await pointer(anchor)
	await visit(node(album,"AlbumPortrait%d"%id),id)
	var paused:bool=soundtrack.stream_paused
	await pointer(ui.music.toggle)
	if not check(soundtrack.stream_paused!=paused and not showing(),"music click through hover"):return
	await pointer(ui.music.toggle)
	await touch("返回图鉴",album)
	if not check(soundtrack.stream_paused==paused and album.results.get_children()==entries and album.quality==7 and album.position_filter=="MF" and all_text(album.results).contains("2 / "),"same filtered second page and music"):return
	await touch("全部位置",album)
	await touch("全部品质",album)
	await type_input(album.search,"no-such-player-xyz")
	if not check_album_page([]):return

func records():
	var longest:Dictionary={}
	var youth:Dictionary={}
	for p in saved_remote.version_profiles.values():
		if p.source_id.is_empty():continue
		if p.birthday_note=="青训资料日期" and youth.is_empty():youth=p
		if longest.is_empty() or p.bio.length()+p.skill_description.length()>longest.bio.length()+longest.skill_description.length():longest=p
	if not check(not youth.is_empty(),"youth birthday marker"):return
	for key in ["newyear1","埃尔顿","梅西","梅西(第48周最佳)",longest.source_id,youth.source_id,"梅西(世界冠军)","马尔蒂尼"]:
		var v:Dictionary=ui.R.find(saved_remote.versions,"source_id",key)
		var id:=int(v.id)
		var p:Dictionary=saved_remote.version_profiles[str(id)]
		await type_input(album.search,key)
		var entry:=node(album,"AlbumCard%d"%id)
		if failed or not check_web(entry.get_parent(),id,true):return
		if key=="newyear1" and not check(v.name=="达格利什" and p.portrait_default and p.portrait_file=="face_default.png","source ID and default face"):return
		if key=="梅西" and not check(id==103 and p.rating==92 and p.portrait_file=="114.png","ordinary Messi"):return
		var entries:Array=album.results.get_children()
		await visit(entry,id)
		if failed:return
		if id==105:await capture("unified-hover")
		await pointer(entry)
		var detail:=node(album,"AlbumDetail")
		var portrait:=node(detail,"AlbumPortrait%d"%id)
		if not check(not showing() and not album.board.visible,"click through hover") or not check_web(portrait,id):return
		var text:=all_text(detail)
		for part in [v.name,"源ID："+key,p.country,p.club,p.birthday,p.birthday_note,p.bio,p.skill_description,"等级未知","已持有" if album.held.has(id) else "未持有"]:
			if not part.is_empty() and not check(text.contains(part),"full unified profile: "+key+" / "+part.left(15)):return
		if not check(not text.contains("仅参考") and not text.contains("不计收集"),"no reference-only catalog"):return
		if id in [105,301]:
			var drill:bool=detail.find_children("*","Button",true,false).any(func(b):return b.text==p.skill+"演练" and b.is_visible_in_tree() and not b.disabled)
			if not check(p.skill_status=="implemented" and p.skill_level==9 and text.contains("同版本 +9 卡激活") and drill,"dedicated drill: "+key):return
			for line in preload("res://web_player_card.gd").effect_lines(p):
				if not check(text.contains(line),"missing gameplay effect: "+line):return
		if id==105:await capture("unified-player")
		await visit(portrait,id)
		if failed:return
		if key==longest.source_id:
			var scroll:=node(detail,"AlbumInfoScroll") as ScrollContainer
			for i in 30:
				await pointer(scroll,MOUSE_BUTTON_WHEEL_DOWN)
				if scroll.scroll_vertical+scroll.size.y>=scroll.get_v_scroll_bar().max_value-2:break
			if not check(scroll.clip_contents and scroll.scroll_vertical>0 and scroll.scroll_vertical+scroll.size.y>=scroll.get_v_scroll_bar().max_value-2 and not showing(),"long copy scrolls to end"):return
		await touch("返回图鉴",detail)
		if not check(not showing() and album.search.text==key and album.results.get_children()==entries,"same search and list nodes"):return
		if key=="newyear1":
			await type_input(album.search,v.name)
			if not check(node(album,"AlbumCard%d"%id)!=null,"search by display name"):return
