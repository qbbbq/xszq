extends "res://tests/hover.gd"

const BASE={"speed":190,"shooting":200,"free_kick":105,"aggression":67,"interference":68,"tackling":66,
	"ball_control":123,"passing":124,"awareness":122,"control":132,"stamina":133,"strength":131,
	"reaction":37,"positioning":38,"handling":36,"hidden":987654}
const Order=preload("res://exchange_order.gd")

func shot(key:String):
	await process_frame
	if DisplayServer.get_name()=="headless" or shot_folder().is_empty():return
	await RenderingServer.frame_post_draw
	expect(root.get_texture().get_image().save_png(shot_folder().path_join("attr-"+key+".png"))==OK,key)

func check_values(scope:Node,value:int):
	var content:=labels(scope)
	for part in ["速度","射门","任意球","侵略性","干扰","抢断","控球","传球","意识","控制","体能","力量","反应","位置感","手控球",str(value)]:
		expect(content.contains(part),str(scope.name)+" 缺少 "+part)
	expect(not content.contains("987654"),"隐藏属性")

func _run():
	var roster=preload("res://roster.gd")
	var base:={}
	for key in roster.ATTR_NAMES:base[key]=100
	var profile:={"base_attributes":base}
	var card:={"experience":29000,"level":8}
	for quality in range(1,9):
		var expected:int=[147,150,153,153,147,147,148,147][quality-1]
		var panel:Dictionary=roster.preview_growth(profile,quality,card,9)
		expect(panel.stats[0]==expected and panel.attributes.speed==expected,"成长品质 %d"%quality)
	expect(roster.preview_growth(profile,3,card,0).stats[0]==135,"橙卡满级")
	expect(roster.preview_growth(profile,4,{},0).stats[0]==100,"元老初始")
	profile.growth_factor=150
	expect(roster.preview_growth(profile,6,card,9).stats[0]==162,"定制成长和半入")
	base.speed=24
	expect(roster.preview_growth(profile,6,{"growth_level":2},1).attributes.speed==24,"成长与强化分别取整")
	ui=load("res://main.tscn").instantiate()
	ui.net.free()
	ui.net=OfflineNetwork.new()
	ui.music_settings_path=""
	ui.lineup_read_only=true
	root.add_child(ui)
	ui.net.token="offline"
	var data:=team_fixture()
	var zero:={}
	for key in BASE:zero[key]=0
	for id in ["105","201"]:data.version_profiles[id].base_attributes=BASE
	data.players[0].merge({"base_attributes":BASE,"attributes":BASE.merged({"shooting":332},true),
		"growth_attributes":zero.merged({"shooting":58},true),"gear_attributes":zero.merged({"shooting":38},true),
		"card_attributes":zero.merged({"shooting":36},true),"rounding_delta":[1,0,0,0,0]},true)
	data.equipment=[{"id":23,"kind":"boots","name":"疾风球鞋","level":9,"player_id":null,"locked":false,"bonus":[13,0,0,0,0],
		"base_attributes":zero.merged({"shooting":20},true),"attributes":zero.merged({"shooting":38},true)}]
	ui.team=JSON.parse_string(JSON.stringify(data))
	root.size=Vector2i(1280,720)
	ui.show_tab(1)
	await process_frame
	var face:Control=ui.page.find_child("LineupPortraitHover",true,false)
	await move_to(face.get_global_rect().get_center())
	await create_timer(0.35).timeout
	check_compact_hover()
	await shot("hover")
	ui.team.lineup={"valid":true,"slots":[202,201],"slot_attributes":[
		{"slot_id":2,"final_attributes":BASE.merged({"shooting":365},true),"final_stats":[187,70,130,140,40]},
		{"slot_id":1,"final_attributes":BASE}]}
	await mouse_button(face.get_global_rect().get_center())
	ui.team.erase("lineup")
	check_values(ui.layer,332)
	for part in ["+58","+38","+36","舍入","170","上阵","365"]:expect(labels(ui.layer).contains(part),part)
	await shot("player")
	ui.clear(ui.layer)
	ui.selected=1059
	ui.show_tab(2)
	await shot("bag")
	await click(ui.page,"基础属性")
	check_values(ui.layer,200)
	ui.clear(ui.layer)
	ui.selected=1058
	ui.show_tab(2)
	await click(ui.page,"成长属性")
	check_values(ui.layer,239)
	ui.clear(ui.layer)
	var quote:=Order.snapshot(ui,"card",roster.find(ui.team.cards,"id",1058))
	expect(Order.goods_text(quote).contains("速度239"),"上架预览保留成长面板")
	ui.player_hover._build({"version":ui.team.versions[0],"instance":quote})
	popup().show()
	check_compact_hover()
	ui.player_hover.dismiss()
	var album=load("res://album.gd").new()
	album.render(ui)
	album.detail(ui.team.versions[0])
	check_values(ui.layer,200)
	await shot("album")
	ui.clear(ui.layer)
	ui.bag_kind="gear"
	ui.show_tab(2)
	await click(ui.page,"装备属性")
	check_values(ui.layer,38)
	expect(labels(ui.layer).contains("20"),"装备基础")
	await shot("gear")
	ui.clear(ui.layer)
	var row:={"kind":"card","level":3,"stats":[150,74,125,138,24],"attributes":BASE.merged({"shooting":211},true)}
	row.merge({"name":"快照球员","quality":5,"unit_price":100,"version_id":105})
	ui.team.wallet.vouchers=500
	Order.new().open(ui,ui.layer,"buy",row,{},Callable())
	check_values(ui.layer,211)
	await shot("order")
	ui.clear(ui.layer)
	expect(Order.goods_text(row).contains("组织 125") and not Order.goods_text(row).contains("987654"),"成交记录白名单")
	expect(Order.goods_text(row.merged({"kind":"item"},true)).is_empty(),"普通道具不展示")
	expect(Order.snapshot(ui,"card",ui.team.cards[0]).attributes.shooting==200,"上架仅用版本基础")
	var binding:={"version":ui.team.versions[0],"instance":row}
	ui.player_hover._build(binding)
	popup().show()
	check_compact_hover()
	row.attributes=zero
	expect(not Order.goods_text(row).contains("手控球"),"历史零占位")
	ui.player_hover._build(binding)
	check_compact_hover()
	expect(Order.goods_text(row).contains("身体 138"),"旧交易详情仍显示快照五维")
	row.stats=[0,0,0,0,0]
	ui.player_hover._build(binding)
	check_compact_hover()
	expect(Order.goods_text(row).contains("射门0"),"交易详情保留合法零值")
	root.size=Vector2i(720,1280)
	ui.player_hover.dismiss()
	ui.show_tab(1)
	await process_frame
	face=ui.page.find_child("LineupPortraitHover",true,false)
	await mouse_button(face.get_global_rect().get_center())
	check_values(ui.layer,332)
	await shot("narrow")
	expect(ui.net.requests.is_empty(),"离线")
	if failures==0:print("PASS: 十五项属性展示")
	await finish_hover()

func check_compact_hover():
	expect(showing() and popup().get_child_count()==1 and popup().find_child("WebPlayerCard",true,false)!=null,"悬浮仅展示资料卡")
	expect(not labels(popup()).contains("手控球") and not labels(popup()).contains("身体 138"),"悬浮不追加属性")
