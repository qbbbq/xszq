extends SceneTree

class Offline extends "res://network.gd":
	var team:Dictionary
	var writes:=[]
	func send(path:String,data:Dictionary={},_key:="") -> Dictionary:
		if path=="team":return team.duplicate(true)
		if path!="actions" or data.kind not in ["enhance","card_max"]:
			push_error("Unexpected request: "+path)
			return {"error":"offline","status":400}
		writes.append(data.duplicate())
		print("action ",data)
		for i in 4:await get_tree().process_frame
		if data.kind=="card_max":
			team.wallet.coins-=data.expected_cost
			team.cards[0].growth_level=30
			team.cards[0].experience=29000
			return {"kind":"card_max","card_id":data.card_id}
		var success:bool=writes.size()!=1
		if success:
			team.cards[0].level+=1
			if data.has("material_id"):team.cards.erase(preload("res://roster.gd").find(team.cards,"id",data.material_id))
			else:team.items[data.item-101].available-=1
		else:team.items[2].available-=1
		return {"kind":"enhance","card_id":data.card_id,"level":team.cards[0].level,"success":success,"material_consumed":success,"film_consumed":not success}

class Host extends "res://main.gd":
	func _ready():
		setup()
		add_child(preload("res://card_art.gd").new())
		music=Music.new()
		music.settings_path=""
		add_child(music)
		add_child(net)
		layer=Control.new()
		notice=Control.new()
		overlay=Control.new()
		for node in [layer,notice,overlay]:place(self,node,0,0,1280,720)
		player_hover=PlayerHover.new()
		player_hover.app=self
		add_child(player_hover)

var app:=Host.new()
var net:=Offline.new()
var failures:=0

func _initialize():run.call_deferred()

func check(ok:bool,msg:String):
	if not ok:
		failures+=1
		printerr("FAIL: ",msg)

func button(title:String) -> Button:
	for b in app.find_children("*","Button",true,false):
		if b.text==title and b.is_visible_in_tree():return b
	return null

func click(title:String):
	await process_frame
	var b:=button(title)
	check(b!=null,"missing "+title)
	if not b:return
	var pos:=b.get_global_rect().get_center()
	var motion:=InputEventMouseMotion.new()
	motion.position=pos
	root.push_input(motion,true)
	check(root.gui_get_hovered_control()==b,"covered "+title+str(root.gui_get_hovered_control()))
	for down in [true,false]:
		var e:=InputEventMouseButton.new()
		e.button_index=MOUSE_BUTTON_LEFT
		e.pressed=down
		e.position=pos
		root.push_input(e,true)
	await process_frame

func state(stage:String,enabled:bool,hint:=""):
	var start:=button("开始强化")
	var labels:=""
	for label in app.page.find_children("*","Label",true,false):
		if label.is_visible_in_tree():labels+=label.text+"|"
	var stack:Dictionary=app.team.items[app.lab_source-1] if app.lab_source else {}
	var available:int=app.R.usable(stack) if app.lab_source else app.R.materials(app.team.cards,app.team.cards[0]).size()
	var lab=null
	for child in app.page.get_children():
		if child.get_script()==app.Lab:lab=child
	check(lab!=null,stage+" missing Lab")
	if not lab:return
	print(stage," main=",app.selected," source=",app.lab_source," picking=",lab.choosing_material,
		" sub=",lab.sub_card.get("id",0)," saved=",app.selected_material," available=",available,
		" locked=",stack.get("locked",app.team.cards[1].locked)," enabled=",start!=null and not start.disabled)
	check(start!=null and start.disabled!=enabled,stage+" button")
	check(hint.is_empty() or hint in labels,stage+" missing "+hint)

func run():
	app.net.free()
	app.net=net
	root.add_child(app)
	var card:={"version_id":101,"id":1,"player_id":null,"level":1,"locked":false}
	net.team={"manager":"测试经理","club":"测试队","wallet":{"vouchers":6000,"coins":200,"films":1},"versions":[{"id":101,"name":"测试前锋","quality":5,"position":"FW","code":"test"}],"players":[],"cards":[card,card.merged({"id":2},true),card.merged({"id":3,"growth_level":2,"experience":1200},true)],"items":[],"equipment":[],"enhancement_chances":[10000,8500,7000,6000,5000,4000,3000,2000],"supreme_enhancement_chances":[10000,10000,9000,8000,7000,6000,5000,4000]}
	for id in [101,102,106]:net.team.items.append({"item":id,"available":1,"frozen":0,"locked":false,"name":"测试","usage":"测试"})
	app.team=net.team.duplicate(true)
	app.show_tab(0)
	await click("合成研究所")
	await click("选择卡片 #1")
	state("lab",true,"副卡  #2")
	await click("更换副卡")
	state("change",false,"请选择副卡")
	check(not app.page.find_child("LabMaterialCard",true,false),"old card still looks selected")
	await click("开始强化")
	await app.refresh()
	state("pending sync",false,"请选择副卡")
	await click("取消更换副卡")
	state("cancel",true,"副卡  #2")
	await click("选择同版材料")
	await click("选择卡片 #3")
	state("manual",true,"副卡  #3")
	await click("更换副卡")
	await click("普通强化卡")
	state("switch during change",true)
	await click("同版 +1")
	state("switch back",true,"副卡  #3")
	await app.refresh()
	state("sync",true,"副卡  #3")
	await click("卡片背包")
	await click("前往强化")
	state("bag",true,"副卡  #2")
	net.team.cards[1].locked=true
	await app.refresh()
	state("locked sub",false,"副卡已锁定")
	net.team.cards[1].locked=false
	await app.refresh()
	state("restored",false,"请重选同版 +1")
	await click("普通强化卡")
	state("normal",true)
	net.team.items[0].available=0
	await app.refresh()
	state("empty",false,"普通强化卡不足")
	await click("至尊强化卡")
	state("supreme",true)
	net.team.items[1].locked=true
	await app.refresh()
	state("locked",false,"至尊强化卡已锁定")
	await click("同版 +1")
	state("back",false,"请重选同版 +1")
	check(net.writes.is_empty(),"unexpected submit")
	await click("选择同版材料")
	await click("选择卡片 #3")
	await click("使用保护膜")
	await click("开始强化")
	await click("取消")
	check(net.writes.is_empty(),"cancel submitted")
	await click("开始强化")
	await click("确认强化")
	check(app.busy,"pending action")
	for i in 6:await process_frame
	check(net.writes==[{"kind":"enhance","card_id":1,"expected_level":1,"film":true,"material_id":3}],"protected request")
	state("protected failure",true,"副卡  #3")
	check(not app.notice.has_node("EnhanceEffect"),"failure played success")
	check(not app.use_film and not button("使用保护膜"),"exhausted film")
	await click("开始强化")
	await click("确认强化")
	for i in 6:await process_frame
	check(net.writes.size()==2 and net.writes.back()=={"kind":"enhance","card_id":1,"expected_level":1,"film":false,"material_id":3},"confirmed request")
	state("consumed",false,"请重选同版 +1")
	check(app.notice.has_node("EnhanceEffect"),"missing success effect")
	if OS.get_environment("CLUB_SHOTS")!="":
		await create_timer(0.43).timeout
		await RenderingServer.frame_post_draw
		check(root.get_texture().get_image().save_png(OS.get_environment("CLUB_SHOTS").path_join("club-enhance-success.png"))==OK,"capture")
	await create_timer(1.5).timeout
	check(not app.notice.has_node("EnhanceEffect"),"effect did not clear")
	net.team.items[0].available=1
	net.team.items[1].locked=false
	await app.refresh()
	for source in [1,2]:
		await click(app.Lab.SOURCES[source])
		state("item",true)
		await click("开始强化")
		for i in 6:await process_frame
		check(net.writes.size()==2+source and net.writes.back()=={"kind":"enhance","card_id":1,"expected_level":1+source,"film":false,"item":100+source},"item request")
		state("depleted",false,app.Lab.SOURCES[source]+"不足")
	await click("同版 +1")
	for key in ["frozen","player_id","level"]:
		await click("选择同版材料")
		await click("选择卡片 #2")
		net.team.cards[1][key]=true if key=="frozen" else 2
		await app.refresh()
		state(key,false)
		net.team.cards[1][key]={"frozen":false,"player_id":null,"level":1}[key]
		await app.refresh()
		state("reset "+key,false,"请重选同版 +1")
	var removed:Dictionary=net.team.cards.pop_front()
	await app.refresh()
	check(app.selected==0 and app.page.find_children("*","Label",true,false).any(func(l):return l.text.contains("主卡已失效")),"missing main hint")
	net.team.cards.push_front(removed)
	net.team.cards[0].level=9
	await app.refresh({"kind":"enhance","level":9,"card_id":1,"success":true,"film_consumed":false,"material_consumed":true})
	check(app.tab==2 and app.notice.has_node("EnhanceEffect"),"max level effect")
	await click("前往强化")
	check(not app.notice.has_node("EnhanceEffect"),"effect survived navigation")
	check(app.selected==1 and app.tab==3,"+9 bag entry")
	net.team.cards[0].growth_level=29
	net.team.cards[0].experience=28000
	await app.refresh()
	await click("选择卡片 #1")
	check(app.selected==1 and not button("开始强化") and net.writes.size()==4,"max enhancement")
	var prices:={1:1000,7:2000,2:5000,3:10000,4:20000,5:30000,6:50000,8:80000}
	for quality in prices:
		net.team.versions[0].quality=quality
		for delta in [-1,0]:
			net.team.wallet.coins=prices[quality]+delta
			await app.refresh()
			var upgrade:=button("一键升级")
			check(upgrade!=null and upgrade.disabled==(delta<0),"price %d delta %d"%[quality,delta])
	if "--lab-shot" in OS.get_cmdline_user_args():
		await RenderingServer.frame_post_draw
		check(root.get_texture().get_image().save_png(ProjectSettings.globalize_path("res://../docs/club-lab-max.png"))==OK,"lab capture")
	await click("一键升级")
	check(app.busy and button("一键升级").disabled,"pending upgrade")
	for i in 6:await process_frame
	check(net.writes.size()==5 and net.writes.back()=={"kind":"card_max","card_id":1,"expected_level":29,"expected_cost":80000},"single upgrade request")
	check(app.selected==1 and app.team.wallet.coins==0 and app.team.cards[0].growth_level==30 and button("一键升级").disabled,"refresh max")
	check(app.layer.get_child_count()==0 and app.notice.get_child_count()==0,"silent upgrade")
	net.team.wallet.coins=80000
	await app.refresh()
	check(button("一键升级")!=null and button("一键升级").disabled,"LV30 with enough coins")
	net.team.cards[0].growth_level=1
	net.team.cards[0].experience=0
	net.team.versions[0].quality=99
	await app.refresh()
	check(button("一键升级")!=null and button("一键升级").disabled,"unknown quality")
	net.team.versions[0].quality=5
	net.team.cards[0].level=1
	for key in ["locked","frozen","player_id"]:
		net.team.cards[0][key]=9 if key=="player_id" else true
		await app.refresh()
		await click("选择卡片 #1")
		check(app.selected==0 and not button("开始强化"),"blocked main "+key)
		net.team.cards[0][key]=null if key=="player_id" else false
	app.queue_free()
	await process_frame
	await process_frame
	if not failures:print("PASS: enhance feedback")
	quit(1 if failures else 0)
