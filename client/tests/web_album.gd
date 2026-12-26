extends "res://tests/hover.gd"

const Fixture = preload("res://tests/web_catalog.gd")
const EXPECTED_QUALITY = ["", "绿色", "优秀", "球星", "元老", "传奇", "时刻", "不错", "至尊"]
var album

func check_bag_qualities():
	var saved:Dictionary=ui.team
	ui.team=team_fixture()
	ui.team.cards=[]
	ui.team.versions=[]
	ui.team.version_profiles={}
	for q in range(1,9):
		ui.team.versions.append({"id":100+q,"player_id":10,"name":"周明","source_id":"source-%d"%q,"code":"custom-%d"%q,"quality":q,"position":"FW"})
		ui.team.cards.append({"id":200+q,"version_id":100+q,"level":1,"locked":false,"player_id":null})
	ui.show_tab(2)
	var search:LineEdit=ui.page.find_child("BagSearch",true,false)
	for q in range(1,9):
		var label:String=EXPECTED_QUALITY[q]
		search.text=label
		search.text_changed.emit(label)
		var hits:=ui.page.find_children("BagCard*","Button",true,false) as Array
		expect(hits.size()==1 and hits[0].name=="BagCard%d"%(200+q) and ui.selected==200+q,"quality-only bag search %d: %s"%[q,label])
		expect(labels(ui.page).split("\n").has("周明 "+label),"exact bag caption: "+label)
	ui.team=saved
	ui.bag_query=""
	ui.selected=0

func press(control:Control):
	expect(control!=null,"real input target exists")
	if control==null:return
	var point:=control.get_global_rect().get_center()
	await move_to(point)
	await mouse_button(point)
	await process_frame

func query(value:String):
	await press(album.search)
	for i in range(-2,value.length()):
		for down in [true,false]:
			var event:=InputEventKey.new()
			event.keycode=KEY_A if i==-2 else (KEY_BACKSPACE if i==-1 else 0)
			event.ctrl_pressed=i==-2
			event.unicode=value.unicode_at(i) if i>=0 else 0
			event.pressed=down
			root.push_input(event,true)
		await process_frame
	expect(album.search.text==value,"keyboard search "+value)

func cards() -> Array:
	return album.results.find_children("AlbumCard*","Button",true,false)

func _run():
	ui=load("res://main.tscn").instantiate()
	ui.net.free()
	ui.net=OfflineNetwork.new()
	ui.music_settings_path=""
	root.add_child(ui)
	hover=ui.player_hover
	var team:=team_fixture()
	team.players=[]
	team.cards.resize(3)
	ui.team=JSON.parse_string(JSON.stringify(Fixture.populate(team)))
	ui.net.token="offline"
	root.size=Vector2i(1280,720)
	check_bag_qualities()
	ui.show_tab(2)
	var music=ui.music.player
	var page:Node=ui.page.get_child(0)
	var original:Dictionary=ui.team.duplicate(true)
	album=load("res://album.gd").new()
	album.render(ui)
	await process_frame
	expect(not album.board.has_node("WebAlbumEntry") and not FileAccess.file_exists("res://web_catalog.gd") and not FileAccess.file_exists("res://web_album.gd"),"only one runtime album")
	expect(labels(album).contains("当前收集  3 / 926") and cards().size()==12 and labels(album).contains("1 / 78"),"active collection denominator, 78 pages")
	var order:=[8,5,6,4,3,2,7,1]
	var qualities:=[]
	for v in album.catalog:
		if qualities.is_empty() or qualities.back()!=int(v.quality):qualities.append(int(v.quality))
	expect(qualities==order,"explicit quality order")
	expect(ui.R.QUALITY==EXPECTED_QUALITY,"numeric quality labels must match admin")
	for q in order:expect(find_button(album,EXPECTED_QUALITY[q])!=null,"album quality button: "+EXPECTED_QUALITY[q])
	if failures:
		await finish_hover()
		return
	await press(find_button(album,"下页"))
	expect(labels(album).contains("2 / 78"),"next page")
	album.show_page(77)
	expect(cards().size()==2 and album.results.find_children("*","Button",true,false).any(func(b):return b.text=="下页" and b.disabled),"last page")
	for i in order.size():
		await press(find_button(album,EXPECTED_QUALITY[order[i]]))
		var count:int=Fixture.COUNTS[i]
		expect(labels(album).contains(" / %d\n"%count) and album.quality==order[i],"quality count %d"%count)
		await press(find_button(album,"中场"))
		for b in cards():
			var v:Dictionary=b.get_meta("player_hover").version
			expect(v.position=="MF" and v.quality==order[i],"position intersection")
		await press(find_button(album,"全部位置"))
	await press(find_button(album,"全部品质"))
	await query("不存在球员")
	expect(cards().is_empty(),"empty search")
	await query("newyear1")
	expect(not cards().is_empty() and cards()[0].get_meta("player_hover").version.source_id=="newyear1","source ID differs from name")
	await query("梅西(世界冠军)")
	var nodes:Array=album.results.get_children()
	var entry:Control=album.find_child("AlbumCard105",true,false)
	await visit(entry,105)
	await press(entry)
	expect(not showing() and not album.board.visible,"click through hover")
	await visit(album.find_child("AlbumPortrait105",true,false),105)
	expect(labels(album).contains("疑似占位") and labels(album).contains("1980.01.01"),"source date and note")
	await press(find_button(album,"返回图鉴"))
	expect(album.results.get_children()==nodes and album.search.text=="梅西(世界冠军)" and not showing(),"same list and query")
	expect(original==ui.team,"read-only browsing")
	var p:Dictionary=ui.team.version_profiles["201"]
	p.merge({"rating":123,"birthday":"2000.02.03","portrait_file":"114.png","bio":"长简介".repeat(400)+"末尾","skill":"新技能","skill_description":"新说明".repeat(120)+"结束"},true)
	ui.R.find(ui.team.versions,"id",201).name="后台姓名"
	await query("后台姓名")
	entry=album.find_child("AlbumCard201",true,false)
	await visit(entry,201)
	for scope in [popup(),entry.get_parent()]:
		expect(scope.find_child("WebRating",true,false).get_meta("value")=="123" and scope.find_child("PlayerPortrait201",true,false).texture.resource_path.ends_with("/114.png"),"server rating and portrait win")
	await press(entry)
	var scroll:=album.find_child("AlbumInfoScroll",true,false) as ScrollContainer
	expect(scroll!=null and scroll.get_v_scroll_bar().max_value>scroll.size.y,"long detail scrolls")
	for part in [p.bio,p.skill_description,p.birthday,p.skill,"该技能暂未接入实战","源ID：希勒"]:expect(labels(album).contains(part),"full detail "+part.left(12))
	if scroll:
		await move_to(scroll.get_global_rect().get_center())
		await mouse_button(scroll.get_global_rect().get_center(),MOUSE_BUTTON_WHEEL_DOWN)
		expect(scroll.scroll_vertical>0,"wheel input")
	await press(find_button(album,"返回图鉴"))
	await press(find_button(album,"关闭图鉴"))
	expect(page==ui.page.get_child(0) and ui.music.player==music and music.playing and ui.net.requests.is_empty(),"original page, continuous music, no requests")
	await check_refresh()
	if failures==0:print("PASS: single album, 926 profiles, filters, input, hover, scroll, updates and music")
	await finish_hover()

func check_refresh():
	var reply:Dictionary=ui.team.duplicate(true)
	var id:=4294967312
	var added:Dictionary=ui.R.find(reply.versions,"id",105).duplicate()
	added.merge({"id":id,"code":"custom","name":"后台球员","quality":7,"source_id":""},true)
	reply.versions.append(added)
	reply.version_profiles[str(id)]=reply.version_profiles["105"].merged({"source_id":"","skill":"","skill_status":"none","skill_level":null,"skill_rule":{},"preview_key":"","skill_description":""},true)
	var data:Dictionary=reply.version_profiles["105"]
	data.merge({"rating":147,"birthday":"2001.03.04","birthday_note":"校订","portrait_file":"114.png","level":22,"club":"后台俱乐部"},true)
	reply.equipment=[]
	reply.enhancement_chances=[10000,9000,8000,7000,6000,5000,4000,3000]
	for version in [105,id]:
		reply.players.append({"id":version,"version_id":version,"starter":version==105,"stats":data.base_stats,"skill_active":false,"rating":1,"skill":"过期技能","club":"旧俱乐部"})
		reply.cards.append({"id":version,"version_id":version,"level":1,"locked":false,"player_id":null})
	reply.cards.append({"id":501,"version_id":105,"level":2,"locked":false,"player_id":null})
	ui.net.reply=JSON.parse_string(JSON.stringify(reply))
	ui.selected=1059
	await ui.refresh()
	expect(ui.net.requests==[["team",{}]],"single team refresh")
	var main:Dictionary=ui.R.find(ui.team.cards,"id",501)
	expect(ui.players_for(main).size()==1 and ui.players_for(main)[0].version_id==105,"exact equip version, not shared player identity")
	expect(ui.R.materials(ui.team.cards,main)==[ui.R.find(ui.team.cards,"id",105)],"same player different version is not material")
	check_updated(ui.page.find_child("BagPortraitHover",true,false))
	await click(ui.page,"技能预览")
	check_updated(ui.layer)
	expect(labels(ui.layer).contains("LV22") and labels(ui.layer).contains(data.birthday),"refreshed preview")
	await click(ui.layer,"关闭预览")
	var search:LineEdit=ui.page.find_child("BagSearch",true,false)
	search.text="不错"
	search.text_changed.emit(search.text)
	expect(ui.selected==id and find_button(ui.page,"技能预览")==null,"blue filter, large numeric id, no borrowed preview")
	ui.show_tab(3,501)
	check_updated(ui.page)
	ui.lineup_read_only=true
	ui.show_tab(1)
	check_updated(ui.page)
	expect(labels(ui.page).contains(data.club) and not labels(ui.page).contains("过期技能"),"lineup ignores stale player fields")
	expect(ui.page.find_child("LineupFace",true,false).texture.resource_path.ends_with("/114.png"),"selected portrait updated")
	await visit(ui.page.find_child("Starter0",true,false),105)
	check_updated(popup())
	expect(labels(popup()).contains(data.birthday),"updated hover birthday")
	album=load("res://album.gd").new()
	album.render(ui)
	expect(labels(album).contains("当前收集  4 / 927"),"admin version included in active denominator")
	await query("后台球员")
	await press(find_button(album,"查看版本 #%d"%id))
	expect(labels(album).contains("无技能") and not labels(album).contains("缺少版本资料") and not labels(album).contains("激活"),"no skill is valid")

func check_updated(scope:Node):
	expect(scope.find_child("WebRating",true,false).get_meta("value")=="147" and scope.find_child("PlayerPortrait105",true,false).texture.resource_path.ends_with("/114.png"),"refreshed card "+scope.name)
