extends SceneTree

const Album=preload("res://album.gd")
var failed:=false
var album:Album

class Offline extends "res://main.gd":
	func _ready():
		setup()
		net.free()
		layer=Control.new()
		notice=Control.new()
		overlay=Control.new()
		for surface in [layer,notice,overlay]:place(self,surface,0,0,1280,720)
		player_hover=PlayerHover.new()
		player_hover.app=self
		add_child(player_hover)

func _initialize():
	run.call_deferred()

func check(ok:bool,message:String):
	if not ok:
		failed=true
		push_error(message)

func button(title:String) -> Button:
	for b in album.find_children("*","Button",true,false):
		if b.is_visible_in_tree() and b.text==title:return b
	return null

func has_label(value:String) -> bool:
	return album.find_children("*","Label",true,false).any(func(l):return l.is_visible_in_tree() and l.text==value)

func check_crown_threshold():
	var rule:={"id":"blue_white_crown","effect":"blue_white_crown","trigger":"shot","dedicated":true,
		"bonus":0,"cooldown":300,"on_target_bonus":15,"goal_bonus":13,"effects":[
			{"scope":"allies","exclude_keeper":false,"kind":"stat","stat":0,"percent":4,"seconds":900}]}
	var original:="".join(Album.SkillFx.crown_description(rule))
	check(original.contains("同版本 +9 卡激活"),"旧调用默认门槛仍为 +9")
	var profile:={"skill_rule":rule,"skill":"蓝白加冕","skill_status":"implemented"}
	for level in [1,6.0,9]:
		profile.skill_level=level
		check("".join(Album.WebCard.effect_lines(profile))==original.replace("+9 卡","+%d 卡"%level),"#105 使用真实门槛 +%d"%level)
	profile.erase("skill_level")
	var unknown:="".join(Album.WebCard.effect_lines(profile))
	check(unknown.contains("射偏不计扑救") and not unknown.contains("同版本 +"),"缺少门槛不能臆造等级或丢失技能说明")
	for level in [null,0,-1,10,3.5,"8",true,INF,NAN]:
		profile.skill_level=level
		check("".join(Album.WebCard.effect_lines(profile))==unknown,"无效门槛："+str(level))
	profile.skill_status="described"
	profile.skill_description="后台说明"
	check(Album.WebCard.effect_lines(profile)==["后台说明","该技能暂未接入实战"],"仅描述不套用实战门槛")
	profile.skill_status="none"
	check(Album.WebCard.effect_lines(profile)==["无技能"],"无技能不套用规则")

func run():
	check_crown_threshold()
	var ui:=Offline.new()
	ui.music_settings_path=""
	root.add_child(ui)
	var stats:=[0,50,100,150,240]
	var profile:={"rating":88,"level":17,"country":"中国","club":"测试队","base_stats":stats,"skill_status":"implemented",
		"skill":"飞身扑救","skill_level":4,"skill_rule":{"id":"save","trigger":"save","effect":"save",
		"dedicated":false,"bonus":17,"cooldown":180}}
	ui.team={"players":[{"version_id":1}],"cards":[{"version_id":1},{"version_id":13}],
		"versions":[],"version_profiles":{"1":profile,"2":null}}
	for id in range(1,14):
		ui.team.versions.append({"id":id,"name":"球员%d"%id,"position":"GK","quality":1,"code":"base"})
	album=Album.new()
	album.render(ui)
	await process_frame
	check(album.search.get_parent().get_parent().get_parent()==album,"搜索框层级")
	check(has_label("当前收集  2 / 13") and has_label("筛选收集  2 / 13"),"按版本去重并统计全部页")
	var progress:=album.find_child("AlbumProgress",true,false) as ProgressBar
	check(progress!=null and progress.size.y==8 and is_equal_approx(progress.ratio,2.0/13),"持有进度条应反映真实比例")
	check(not album.board.has_node("WebAlbumEntry"),"不允许第二图鉴入口")
	var spine:=album.find_child("AlbumSpine",true,false) as Control
	check(spine!=null and spine.find_children("AlbumRing*","Control",true,false).size()==6,"中缝六枚银环")
	var cards:=album.find_children("AlbumCard*","Button",true,false)
	check(cards.size()==12 and cards[1].get_global_rect().end.x<640 and cards[2].global_position.x>640,"双页四列三行")
	check(cards[0].get_parent().find_child("WebPlayerMini",true,false).size==Vector2(75,67) and cards[0].has_meta("player_hover"),"原生小卡与悬停")
	var hover:=cards[0].get_theme_stylebox("hover") as StyleBoxFlat
	check(hover.bg_color.a==0 and hover.border_width_top==1 and hover.border_color==Album.CHAMPAGNE,"悬停只显示金色细描边")
	check(album.find_children("AlbumCorner","Control",true,false).size()==1,"仅当前页持有版本显示金色折角")
	for title in ["至尊","传奇","时刻","元老","球星","优秀","不错","绿色"]:
		check(button(title).get_theme_color("font_color")==Color.WHITE,"未选品质应统一银白："+title)
	button("绿色").pressed.emit()
	button("门将").pressed.emit()
	for title in ["绿色","门将"]:
		check(button(title).get_theme_color("font_color")==Color("ffe3a1"),"选中筛选应为浅金字："+title)
	album.search.text="无匹配"
	album.search.text_changed.emit(album.search.text)
	var reset:=button("清空筛选")
	check(has_label("没有匹配的球员") and reset!=null,"空结果应提供清空筛选")
	if reset:reset.pressed.emit()
	else:
		album.search.text=""
		album.select_filters(0,"")
	check(album.search.text=="" and album.quality==0 and album.position_filter=="" and has_label("1 / 2"),"清空全部条件并返回首页")
	button("下页").pressed.emit()
	check(button("查看版本 #13")!=null and has_label("2 / 2"),"次页显示剩余版本")
	button("上页").pressed.emit()
	button("查看版本 #1").pressed.emit()
	await process_frame
	var detail:=album.get_node("AlbumDetail")
	var portrait:=detail.find_child("AlbumPortrait1",true,false) as Control
	check(portrait.size==Vector2(185,224) and portrait.has_meta("player_hover"),"原生大卡与悬停")
	var bars:=detail.find_children("AlbumStat*","ProgressBar",true,false)
	check(bars.size()==5,"详情五维短条")
	for i in bars.size():
		check(has_label(str(stats[i])) and bars[i].size.y==5 and is_equal_approx(bars[i].ratio,clampf(stats[i]/200.0,0,1)),"属性数值和比例 %d"%i)
	check(has_label("评分 88") and has_label("同版本 +4 卡激活") and has_label("门将    基础版  ·  版本 #1"),"真实评分、激活等级和版本")
	for line in Album.WebCard.effect_lines(profile):check(has_label(line),"完整技能描述："+line)
	var skill:=detail.get_node("WebSkillEffects") as Panel
	for label in skill.find_children("*","Label",true,false):
		check(skill.get_global_rect().encloses(label.get_global_rect()) and label.get_visible_line_count()==label.get_line_count(),"技能文字未裁切："+label.text)
	button("返回图鉴").pressed.emit()
	await process_frame
	button("查看版本 #2").pressed.emit()
	check(has_label("缺少版本资料，请更新服务端。"),"空资料保护")
	button("返回图鉴").pressed.emit()
	button("关闭图鉴").pressed.emit()
	ui.team.versions=[]
	album=Album.new()
	album.render(ui)
	check(has_label("当前收集  0 / 0") and has_label("没有匹配的球员") and button("下页").disabled,"空目录保护")
	ui.queue_free()
	await process_frame
	if not failed:print("PASS: 图鉴双页、持有比例、筛选、详情五维与缺资料")
	quit(1 if failed else 0)
