extends "res://tests/preview_live.gd"

const FACES = {101:"114.png",105:"h171_089.png",301:"h171_100.png"}
var saved_team:Dictionary
var saved_remote:Dictionary
var original_size:Vector2i

func _run():
	for unsafe in ["", "8080", "18080", "08080", "0", "65536", "bad"]:
		if not check(test_port(unsafe)==0,"hover 不接受游戏端口或无效端口"):return
	var port:=test_port(OS.get_environment("CLUB_TEST_PORT"))
	var password:=OS.get_environment("CLUB_TEST_PASSWORD")
	if not check("--live" in OS.get_cmdline_user_args() and port!=0 and not password.is_empty(),"hover 联调需要独立临时服及随机密码，不能依赖 preview 子测试"):return
	original_size=root.size
	root.size=Vector2i(1280,720)
	ui=load("res://main.tscn").instantiate()
	# This fixture's server permits only team snapshots and explicit drills.
	ui.lineup_read_only=true
	ui.music_settings_path=""
	root.add_child(ui)
	ui.net.address="http://127.0.0.1:%d/v1/"%port
	await process_frame
	soundtrack=ui.music.player
	soundtrack.finished.connect(func():
		finished_tracks+=1
		last_music_time=0.0)
	fill("Username","whysss")
	fill("Password",password)
	await touch("进入俱乐部")
	if failed or not check_home() or not check_grants(ui.team):return
	saved_team=ui.team.duplicate(true)
	saved_remote=await ui.net.send("team")
	if not check(saved_team==saved_remote and not ui.net.token.is_empty(),"初始快照必须来自真实 Go 鉴权接口"):return
	if not check(saved_remote.version_profiles["105"].rating==113 and saved_remote.version_profiles["301"].rating==104,"真实版本评分应为 113/104，不能照抄网页示例评分"):return
	await touch("卡片背包")
	for version in [105,301]:
		await bag_hover(version)
		if failed:return
	await old_messi_and_edges()
	if failed:return
	await lab_hover()
	if failed:return
	await touch("俱乐部")
	await album_hover()
	if failed:return
	await lineup_hover()
	if failed:return
	await ui.refresh()
	if not await unchanged("同步后"):return
	await touch("俱乐部",ui.page)
	await touch("退出登录")
	if not check(not showing(),"退出登录应清理 hover") or not check_login("whysss"):return
	fill("Password",password)
	await touch("进入俱乐部")
	if not check_home() or not check_grants(ui.team) or not await unchanged("再次真实登录后"):return
	root.size=original_size
	await process_frame
	print("PASS: 真实 Go 快照悬浮、原网页卡面及只读资产隔离")
	await finish_flow()

func unchanged(stage:String) -> bool:
	var remote:Dictionary=await ui.net.send("team")
	return check(ui.team==saved_team and remote==saved_remote,"%s本地或远端快照改变"%stage) and check_music()

func showing() -> bool:
	return ui.player_hover.card.visible and ui.player_hover.card.is_visible_in_tree()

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
	await process_frame

func node(scope:Node,key:String) -> Control:
	var found:=scope.find_child(key,true,false) as Control
	check(found!=null and found.is_visible_in_tree(),"缺少真实入口："+key)
	return found

func all_text(scope:Node) -> String:
	var parts:=PackedStringArray()
	for label in scope.find_children("*","Label",true,false):parts.append(label.text)
	return "\n".join(parts)

func check_web(scope:Control,version:int,mini:=false) -> bool:
	if mini:
		var selected_photo:=scope.find_child("PlayerPortrait%d"%version,true,false)
		if not check(selected_photo!=null,"缺少版本对应的 mini 头像 #%d"%version):return false
		scope=selected_photo.get_parent().get_parent()
	var data:Dictionary=saved_remote.version_profiles[str(version)]
	# Read-only lineup has no position penalty; it uses the server's equipped rating.
	if ui.tab==1:
		var actual:Dictionary=ui.R.find(saved_remote.players,"version_id",version)
		data=data.merged({"rating":actual.effective_rating},true)
	var v:Dictionary=ui.R.find(saved_remote.versions,"id",version)
	var rating:=scope.find_child("WebRating",true,false)
	if not check(rating!=null and rating.get_meta("value")==str(int(data.rating)),"评分必须来自真实版本快照 #%d"%version):return false
	if not check(rating.get_child_count()==str(int(data.rating)).length(),"真实卡面不能只有评分 metadata 而缺少数字字模"):return false
	var title:=scope.find_child("WebPlayerName",true,false)
	if not check(title!=null and title.text==(v.name.left(6) if mini else v.name),"姓名串版 #%d"%version):return false
	var bg:=scope.find_child("WebCardBackground",true,false) as TextureRect
	var quality:String=["","green","purple","star","veteran","legend","moment","blue","supreme"][int(v.quality)]
	if not check(bg!=null and bg.texture.resource_path=="res://assets/web_cards/%s_%s.png"%["mini" if mini else "card",quality],"使用网页原模板而非替代面板"):return false
	for i in rating.get_child_count():
		var digit:=rating.get_child(i) as TextureRect
		if not check(digit!=null and digit.texture.resource_path=="res://assets/web_cards/%s%s.png"%["s" if mini else "d",str(int(data.rating))[i]],"能力值使用原数字字模"):return false
	var photo:=scope.find_child("PlayerPortrait%d"%version,true,false) as TextureRect
	if not check(photo!=null,"实际卡面应绘制头像 #%d"%version):return false
	if not check(photo.texture.resource_path=="res://assets/portraits/"+data.portrait_file and data.portrait_file==FACES.get(version,data.portrait_file),"mini/大头像串版 #%d"%version):return false
	if mini:return true
	var birthday:=scope.find_child("WebBirthday",true,false) as Label
	if not check(birthday!=null and birthday.text==data.birthday,"生日应匹配服务端原日期"):return false
	var font:SystemFont=birthday.get_theme_font("font")
	return check(font.font_names.has("SimSun") and font.antialiasing==TextServer.FONT_ANTIALIASING_NONE,"网页像素字体必须是无抗锯齿 SimSun")

func visit(anchor:Control,version:int,_level:=-1,_success:=false):
	if not check(anchor!=null and anchor.is_visible_in_tree() and anchor.has_meta("player_hover"),"真实入口必须注册 hover #%d"%version):return
	await move_to(root.get_visible_rect().end-Vector2(2,2))
	if not check(not showing(),"移出应清理旧信息框"):return
	await move_to(anchor.get_global_rect().get_center())
	await create_timer(0.10).timeout
	if not check(not showing(),"真实鼠标悬浮不能跳过 0.25 秒延时"):return
	await create_timer(0.22).timeout
	await process_frame
	var card:Control=ui.player_hover.card
	if not check(showing() and card.get_meta("version_id")==version,"真实鼠标未显示正确版本："+anchor.name):return
	var web:=card.find_child("WebPlayerCard",true,false) as Control
	if not check(web!=null and web.size.x==185 and web.size.y>=284,"悬浮大卡应至少容纳七行简介"):return
	if not check_web(web,version):return
	var effects:=card.find_child("HoverSkillEffects",true,false)
	# 全局位置换算回局部矩形可能产生亚像素舍入，仍要求原卡尺寸且没有额外子项。
	if not check(effects==null and card.size.distance_to(web.size)<0.001 and card.get_child_count()==1,"悬浮仅显示原生资料卡，不追加详情或留白：%s 尺寸差 %.8f，附加详情 %s，子项 %s"%[anchor.name,card.size.distance_to(web.size),effects,card.get_children()]):return
	if not check(root.get_visible_rect().grow(1).encloses(card.get_global_rect()),"信息框溢出当前 viewport"):return
	if not check(not card.get_global_rect().intersects(ui.music.toggle.get_global_rect()),"信息框挡住音乐开关"):return
	for control in [card]+card.find_children("*","Control",true,false):
		if not check(control.mouse_filter==Control.MOUSE_FILTER_IGNORE and control.tooltip_text.is_empty(),"信息框不能吞输入或叠原生 tooltip"):return
	for label in card.find_children("*","Label",true,false):
		if not check(card.get_global_rect().grow(1).encloses(label.get_global_rect()) and label.size.y+1>=15*label.text.split("\n").size(),"技能文字被截断或越界"):return
	check_music()

func bag_hover(version:int):
	await touch("可用",ui.page)
	var bag:=node(ui.page,"Bag")
	var search:=node(bag,"BagSearch") as LineEdit
	query_bag(search,"梅西" if version==105 else "马尔蒂尼")
	await process_frame
	var card:Dictionary=ui.R.find(saved_team.cards,"version_id",version)
	var entry:=node(bag,"BagCard%d"%card.id)
	await visit(entry,version,9)
	if failed:return
	if not check_web(entry.get_parent(),version,true):return
	await mouse_button(entry.get_global_rect().get_center())
	if not check(ui.selected==card.id and not showing(),"hover 吞掉原选卡点击"):return
	await visit(node(bag,"BagPortraitHover"),version,9)
	if failed:return
	await capture("hover-messi" if version==105 else "hover-maldini")
	if version==105:
		await move_to(root.get_visible_rect().end-Vector2(2,2))
		query_bag(search,"")
		await process_frame
		await capture("portrait-bag")
		query_bag(search,"梅西")
		await process_frame
	var state:=[ui.selected,ui.bag_query,ui.bag_filter,ui.offset]
	await press_node(bag,"SkillPreviewButton")
	var popup:=node(ui.layer,"SkillPreview")
	if failed:return
	if not check(not showing() and popup.source==bag,"前景预览应清理旧 hover 并保留来源"):return
	await move_to(node(bag,"BagCard%d"%card.id).get_global_rect().get_center())
	await create_timer(0.32).timeout
	if not check(not showing(),"不能穿透前景 modal 悬浮背包卡"):return
	var portrait:=node(popup,"PreviewPortrait%d"%version)
	if not check_web(portrait,version):return
	await visit(portrait,version,9)
	if failed:return
	if version==105:await capture("hover-preview")
	await press_node(popup,"PlaySkillButton")
	var view:=node(ui.page,"Practice")
	if failed:return
	view.set_process(false)
	if not check(not showing() and not ui.layer.visible and ui.Practice.has_preview(view.report,version),"显式播放必须请求真实 Go 演练并关闭 hover"):return
	await press_node(view,"PreviewBackButton")
	if not check(ui.page.find_child("Bag",true,false)==bag and ui.layer.find_child("SkillPreview",true,false)==popup and popup.is_visible_in_tree(),"返回必须恢复同一来源节点"):return
	await visit(portrait,version,9)
	await press_node(popup,"ClosePreviewButton")
	if not check(not showing() and [ui.selected,ui.bag_query,ui.bag_filter,ui.offset]==state and search.text==state[1],"播放/关闭丢失选卡、查询、筛选或 offset"):return
	if not await unchanged("背包预览 #%d 后"%version):return
	print("PASS: 真实背包/mini/大卡/技能预览 #",version,"，真实演练返回原节点与查询/筛选/offset")

func old_messi_and_edges():
	var bag:=node(ui.page,"Bag")
	query_bag(node(bag,"BagSearch"),"梅西")
	await process_frame
	var card:Dictionary=ui.R.find(saved_team.cards,"version_id",101)
	var entry:=node(bag,"BagCard%d"%card.id)
	await visit(entry,101,1)
	await mouse_button(entry.get_global_rect().get_center())
	var portrait:=node(bag,"BagPortraitHover")
	await visit(portrait,101,1)
	if failed:return
	var crown:Dictionary=ui.R.find(saved_team.cards,"version_id",105)
	await mouse_button(node(bag,"BagCard%d"%crown.id).get_global_rect().get_center())
	portrait=node(bag,"BagPortraitHover")
	# Move only the existing real portrait to viewport edges, never fabricate team data.
	var position_before:=portrait.position
	var was_top:bool=portrait.is_set_as_top_level()
	portrait.top_level=true
	for dims in [Vector2i(1280,720),Vector2i(720,1280)]:
		root.size=dims
		await process_frame
		await process_frame
		var bounds:=root.get_visible_rect().grow(-12)
		var extent:=portrait.get_global_rect().size
		for point in [bounds.position,Vector2(bounds.end.x-extent.x,ui.music.toggle.get_global_rect().end.y+12),bounds.end-extent,Vector2(bounds.position.x,bounds.end.y-extent.y)]:
			portrait.global_position=point
			await visit(portrait,105,9)
			if failed:return
		if dims==Vector2i(720,1280):await capture("hover-portrait-edge")
		var paused:bool=soundtrack.stream_paused
		await mouse_button(ui.music.toggle.get_global_rect().get_center())
		if not check(soundtrack.stream_paused!=paused and not showing(),"hover 不能吞音乐点击"):return
		await mouse_button(ui.music.toggle.get_global_rect().get_center())
		if not check(soundtrack.stream_paused==paused,"恢复测试前音乐状态"):return
	root.size=Vector2i(1280,720)
	portrait.top_level=was_top
	portrait.position=position_before
	await process_frame
	await process_frame
	await mouse_button(node(bag,"BagCard%d"%card.id).get_global_rect().get_center())
	if not check_music():return
	print("PASS: 旧 #101 普通原脸，真实 #105 长技能横屏/720x1280 四边不溢出、不挡音乐且点击可用")

func lab_hover():
	await touch("前往强化",ui.page)
	var main:=node(ui.page,"LabMainCard")
	var lab=main.get_parent().get_parent().get_parent()
	for key in ["LabMainCard","LabMaterialCard","LabSuccessHover"]:
		await visit(node(ui.page,key),101,2 if key=="LabSuccessHover" else 1,key=="LabSuccessHover")
		if failed:return
	await capture("hover-lab")
	if not check_web(lab.work,101,true):return
	var main_id:int=ui.selected
	var first_material:int=ui.selected_material
	await mouse_button(node(ui.page,"LabMaterialCard").get_global_rect().get_center())
	if not check(lab.choosing_material and not showing(),"副卡 hover 不能吞更换动作"):return
	var replacement:Dictionary=lab.pool.filter(func(c):return c.id!=first_material)[0]
	var material:=node(ui.page,"LabCard%d"%replacement.id)
	await visit(material,101,1)
	await mouse_button(material.get_global_rect().get_center())
	if not check(ui.selected==main_id and ui.selected_material==replacement.id and not lab.choosing_material and not showing(),"手选材料应只改变 UI 选择"):return
	# The real account has three rows. A shorter test viewport exposes its real scroll path.
	var scroll:ScrollContainer=lab.scroll
	var old_height:float=scroll.size.y
	scroll.size.y=160
	await process_frame
	await process_frame
	var entry:=node(ui.page,"LabCard%d"%main_id)
	await visit(entry,101,1)
	await mouse_button(entry.get_global_rect().get_center(),MOUSE_BUTTON_WHEEL_DOWN)
	if not check(not showing() and scroll.scroll_vertical>0,"真实滚轮应清理 hover 且继续滚动列表"):return
	scroll.scroll_vertical=0
	await process_frame
	await visit(entry,101,1)
	scroll.scroll_vertical=200
	await process_frame
	await process_frame
	if not check(not showing(),"裁剪区外的真实卡不能残留 hover"):return
	scroll.size.y=old_height
	scroll.scroll_vertical=0
	await process_frame
	if not await unchanged("只选主副卡及更换材料后"):return
	print("PASS: 真实研究所 #101 主副卡/成功预览/材料 hover、原点击与滚动裁剪，未提交强化")

func album_hover():
	await touch("球员图鉴",ui.page)
	for version in [105,301]:
		var query:="梅西(世界冠军)" if version==105 else "马尔蒂尼"
		await album_search(query)
		var entry:=node(ui.layer,"AlbumCard%d"%version)
		var album=ui.layer.find_child("AlbumSearch",true,false).get_parent().get_parent().get_parent()
		var filter_state:=[album.quality,album.position_filter]
		await visit(entry,version)
		if failed or not check_web(entry.get_parent(),version,true):return
		await mouse_button(entry.get_global_rect().get_center())
		var detail:=node(ui.layer,"AlbumDetail")
		if failed:return
		var portrait:=node(detail,"AlbumPortrait%d"%version)
		if not check(not showing(),"图鉴详情应清理列表 hover") or not check_web(portrait,version):return
		await move_to(entry.get_global_rect().get_center())
		await create_timer(0.32).timeout
		if not check(not showing(),"隐藏图鉴列表不能穿透详情 hover"):return
		await visit(portrait,version)
		if failed:return
		await capture("hover-album" if version==105 else "hover-album-maldini")
		await touch("返回图鉴",ui.layer)
		if not check(not showing() and album.search.text==query and [album.quality,album.position_filter]==filter_state,"返回图鉴应保留原筛选并关闭 hover"):return
		await visit(node(ui.layer,"AlbumCard%d"%version),version)
	await touch("关闭图鉴",ui.layer)
	if not check(not showing(),"关闭图鉴不能残留 hover") or not await unchanged("只读图鉴后"):return
	print("PASS: 真实图鉴 #105/#301 列表 mini、详情大卡与 hover，返回保留筛选")

func lineup_hover():
	await touch("球队阵容",ui.page)
	for index in 11:
		var key:=("Starter" if index<7 else "Bench")+str(index)
		var entry:=node(ui.page,key)
		var version:int=entry.get_meta("player_hover").version.id
		await visit(entry,version,8 if version==201 else -1)
		if failed:return
		await mouse_button(entry.get_global_rect().get_center())
		var player:Dictionary=ui.R.find(saved_team.players,"version_id",version)
		if not check(ui.player_id==player.id and not showing(),"hover 吞掉首发/替补原选人"):return
		await visit(node(ui.page,"LineupPortraitHover"),version,8 if version==201 else -1)
		if failed:return
		var face:=node(ui.page,"LineupFace") as TextureRect
		if not check(face.texture.resource_path=="res://assets/portraits/"+saved_remote.version_profiles[str(version)].portrait_file and ui.page.find_children("WebPlayerMini*","Control",true,false).size()==11,"阵容右侧头像和十一张小卡必须对应正式版本"):return
		if not check_web(ui.page,version,true):return
		if index==0:await capture("hover-lineup")
	if not await unchanged("仅选择全部首发替补后"):return
	print("PASS: 真实 A 版 7 首发/4 替补及全部右侧头像 hover，未换阵、正式头像一致")