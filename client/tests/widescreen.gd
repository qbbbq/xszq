extends SceneTree

# 本地渲染检查，不发起任何网络请求。
var failed:=false
var ui
const SIZES = [Vector2i(1152,648),Vector2i(1440,648),Vector2i(1024,768),Vector2i(1600,450),Vector2i(800,800),Vector2i(1920,1080)]

func expect(ok:bool,detail:String):
	if not ok:
		failed=true
		printerr("FAIL: ",detail)

func _initialize():
	call_deferred("run")

func edges(key:String):
	# 缩放时系统指针可能停在“好友”等按钮上，先移开模拟指针，避免提示框混入基准图。
	var idle:=InputEventMouseMotion.new()
	idle.position=Vector2(2,2)
	root.push_input(idle,true)
	await process_frame
	await RenderingServer.frame_post_draw
	var picture:=root.get_texture().get_image()
	var shots:=OS.get_environment("CLUB_WIDE_SHOTS")
	if not shots.is_empty():expect(picture.save_png(shots.path_join(key+".png"))==OK,"截图写入失败")
	for x in [5,picture.get_width()-6]:
		var colors:={}
		for y in range(0,picture.get_height(),4):colors[picture.get_pixel(x,y)]=true
		expect(colors.size()>20,"%s 侧边 %d 没有画面"%[key,x])
	if key=="home-800x800":
		for y in [15,785]:
			var row:={}
			for x in range(0,800,4):row[picture.get_pixel(x,y)]=true
			expect(row.size()>20,"窄窗口上下露出清屏色：%d"%y)

func hit_at(button:Button,point:Vector2) -> bool:
	var motion:=InputEventMouseMotion.new()
	motion.position=point
	root.push_input(motion,true)
	var ok:=not button.disabled and root.gui_get_hovered_control()==button
	expect(ok,"%s 热区未命中 %s"%[button.text,point])
	return ok

func click_button(button:Button):
	var point:=button.get_global_rect().get_center()
	if not hit_at(button,point):return
	for down in [true,false]:
		var event:=InputEventMouseButton.new()
		event.button_index=MOUSE_BUTTON_LEFT
		event.position=point
		event.pressed=down
		root.push_input(event,true)
	await process_frame

func check_resources():
	var found_hint:=false
	for hint:Label in ui.page.find_children("*","Label",true,false):
		if hint.text!="体育场调整阵容，中心球场选择赛事":continue
		found_hint=true
		var needed:=hint.get_theme_font("font").get_string_size(hint.text,HORIZONTAL_ALIGNMENT_LEFT,-1,hint.get_theme_font_size("font_size"))
		expect(needed.x<=hint.size.x and root.get_visible_rect().encloses(hint.get_global_rect()),"底栏提示越界")
	expect(found_hint,"缺少球场导航提示")
	var found_contests:=false
	for entry:Button in ui.page.find_children("*","Button",true,false):
		if entry.text=="赛事":
			found_contests=true
			hit_at(entry,entry.get_global_rect().get_center())
	expect(found_contests,"缺少底栏赛事入口")
	var slots:Array=ui.page.find_children("ResourceSlot*","Panel",true,false)
	expect(slots.size()==3,"资源槽数量错误")
	if slots.size()!=3:return
	var first:Rect2=slots[0].get_global_rect()
	var gap:float=slots[1].get_global_rect().position.x-first.end.x
	var right:=first.end.x
	for i in slots.size():
		var rect:Rect2=slots[i].get_global_rect()
		var key:String=["HomeCoins","HomeVouchers","HomeStamina"][i]
		expect(slots[i].is_visible_in_tree() and root.get_visible_rect().encloses(rect),key+" 资源槽越界或隐藏")
		expect(is_equal_approx(rect.position.y,first.position.y) and is_equal_approx(rect.size.y,first.size.y),key+" 资源槽未对齐")
		if i>0:expect(gap>0 and absf(rect.position.x-right-gap)<0.1,key+" 资源槽重叠或间距不一致")
		right=rect.end.x
		var label:=ui.page.find_child(key,true,false) as Label
		expect(label!=null and label.is_visible_in_tree(),key+" 数字不可见")
		if not label:continue
		var bounds:=label.get_global_rect()
		expect(rect.grow(0.1).encloses(bounds) and absf(bounds.get_center().y-rect.get_center().y)<0.5,key+" 数字越界或未居中")
		if i==2:
			expect(label.text=="25/20","超额体能显示错误")
			var drink:=ui.page.find_child("HomeDrink",true,false) as Button
			expect(drink!=null and drink.get_global_rect().is_equal_approx(rect),"体能热区错位")
			if drink:hit_at(drink,bounds.get_center())
			continue
		var width:=label.get_theme_font("font").get_string_size(label.text,HORIZONTAL_ALIGNMENT_LEFT,-1,label.get_theme_font_size("font_size")).x
		expect(label.text=="9999999999" and width<=label.size.x,key+" 十位余额不完整")
		var wallet:=ui.page.find_child("HomeWalletCoins" if i==0 else "HomeWalletVouchers",true,false) as Button
		var icon:=ui.page.find_child("HomeCoinIcon" if i==0 else "HomeVoucherIcon",true,false) as TextureRect
		expect(wallet!=null and icon!=null,key+" 缺少钱包热区或图标")
		if not wallet or not icon:continue
		expect(wallet.get_global_rect().is_equal_approx(rect),key+" 钱包热区与资源槽错位")
		hit_at(wallet,icon.get_global_rect().get_center())
		hit_at(wallet,bounds.get_center())
	var icon:=ui.page.find_child("HomeEnvelope",true,false) as TextureRect
	expect(icon!=null,"缺少独立信封")
	if not icon:return
	var mail:=icon.get_global_rect()
	expect(absf(mail.position.x-right-gap)<0.1 and absf(mail.get_center().y-first.get_center().y)<0.1,"信封间距或中心错位")
	var music:Button=ui.music.toggle
	var controls:Array[Button]=[music,ui.page.find_child("HomeDrink",true,false)]
	for b:Button in ui.page.find_children("*","Button",true,false):
		if b.text in ["邮件","设置","同步","退出登录"]:controls.append(b)
		if b.text=="邮件":expect(b.get_global_rect().grow(0.1).encloses(mail),"信封热区错位")
	expect(controls.size()==6,"顶栏按钮缺失")
	for b in controls:
		hit_at(b,b.get_global_rect().get_center())
		for other in controls:
			if b!=other:expect(not b.get_global_rect().intersects(other.get_global_rect()),b.text+" 遮挡 "+other.text)
	var board:Control=slots[0].get_parent()
	var transform:=board.get_global_transform_with_canvas()
	var picture:=root.get_texture().get_image()
	var scale_factor:=float(picture.get_width())/root.get_visible_rect().size.x
	for x in range(340,1140,3):
		var p:=Vector2i((transform*Vector2(x,68))*scale_factor)
		expect(picture.get_pixelv(p).get_luminance()<0.3,"资源下残留白条 %d"%x)

func check_stadium(stadium:Button):
	await click_button(stadium)
	var contests=ui.layer.find_child("Contests",true,false)
	expect(contests!=null,"中心球场未打开赛事选择")
	if not contests:return
	var panel:Rect2=contests.panel.get_global_rect()
	expect(root.get_visible_rect().encloses(panel),"赛事选择弹窗超出窗口")
	expect(contests.find_children("*","Button",true,false).size()==9,"只能有八项及关闭")
	if failed:return
	contests.apply_daily({"played":499,"limit":500,"reset_in":600,"pending":false})
	await process_frame
	var titles:=["友谊赛","联赛","国家挑战赛","荣耀殿堂","工资帽挑战","擂台赛","杯赛","天梯赛"]
	var english:=["EXHIBITION","LEAGUE","NATIONAL CHALLENGE","HALL OF FAME","SALARY CAP","ARENA","CUP MATCH","LADDER"]
	var seen:Array[Rect2]=[]
	for i in 8:
		var card:Control=contests.panel.get_node("Arena%d"%i)
		var rect:=card.get_global_rect()
		expect(panel.encloses(rect) and card.position==Vector2(18+i%4*285,70+floori(i/4.0)*308),"赛事卡越界或错序")
		for old in seen:expect(not old.intersects(rect),"卡片重叠")
		seen.append(rect)
		expect(card.get_node("Title").text==titles[i] and card.get_node("English").text==english[i],"名称错位")
		var icon:TextureRect=card.get_node("Icon")
		expect(icon.texture!=null and icon.modulate==Color.WHITE and icon.stretch_mode==TextureRect.STRETCH_KEEP_ASPECT_CENTERED,"彩色等比图标")
		for child:Control in card.get_children():
			expect(rect.encloses(child.get_global_rect()),"子控件越界 "+str(child.name))
			if child is Label:
				var font:Font=child.get_theme_font("font")
				var px:int=child.get_theme_font_size("font_size")
				expect(font.get_string_size(child.text,HORIZONTAL_ALIGNMENT_LEFT,-1,px).x<=child.size.x,"文字截断 "+child.text)
		var action:Button=card.get_node("Action")
		expect(action.disabled==(i>=3),"开放状态")
		if i>=3:expect(action.text=="暂未开放" and action.pressed.get_connections().is_empty(),"禁用项不能连接回调")
		else:
			for ratio in [0.1,0.5,0.9]:hit_at(action,action.global_position+action.size*Vector2(ratio,0.5))
	await click_button(contests.panel.get_node("CloseArena"))
	expect(ui.layer.get_child_count()==0 and ui.tab==0,"赛事选择未关闭")

func run():
	ui=load("res://main.tscn").instantiate()
	ui.music_settings_path=""
	root.add_child(ui)
	if "--arena-only" in OS.get_cmdline_user_args():
		ui.team={"manager":"测试","club":"测试队","wallet":{},"cards":[],"players":[]}
		ui.show_tab(0)
		var stadium:Button
		for b in ui.page.find_children("*","Button",true,false):
			if b.text=="中心球场":stadium=b
		expect(stadium!=null,"缺少中心球场")
		for dims in SIZES:
			if failed:break
			root.size=dims
			await process_frame
			await check_stadium(stadium)
		ui.queue_free()
		await process_frame
		if not failed:print("PASS: 六尺寸赛事布局与热区")
		quit(int(failed))
		return
	for dims in SIZES:
		root.size=dims
		await process_frame
		await edges("login-%dx%d"%[dims.x,dims.y])
	ui.team={"manager":"画面测试","club":"绿茵俱乐部","wallet":{"coins":9999999999,"vouchers":9999999999,"films":10},"cards":[],"players":[]}
	ui.team.unread_messages=2
	ui.show_tab(0)
	ui.stamina.apply_state({"energy":25,"drinks":2,"remaining_seconds":0})
	var buildings:={}
	for b in ui.page.find_children("*","Button",true,false):
		if b.text in ["中心球场","游戏交易所","合成研究所","体育场","荣誉殿堂","俱乐部会所"]:
			for style in ["normal","hover","pressed","hover_pressed","focus"]:
				var skin:StyleBox=b.get_theme_stylebox(style)
				expect(skin is StyleBoxEmpty or (skin is StyleBoxFlat and skin.bg_color.a==0 and skin.border_color.a==0),b.text+" 有可见的 "+style+" 热区")
			buildings[b.text]=b
	expect(buildings.size()==6,"缺少建筑按钮")
	var album=ui.page.find_child("AlbumIcon",true,false)
	expect(album is TextureRect,"缺少首页球员图鉴图标")
	var best:=0
	for image in ui.page.find_children("*","TextureRect",true,false):
		if image.texture and image.texture.resource_path.ends_with("city_wide.png"):best=image.texture.get_width()
	expect(best>=1920 and best<=4096,"城市图源应在 1920 到 4096 之间：%d"%best)
	for dims in SIZES:
		root.size=dims
		await process_frame
		await process_frame
		await edges("home-%dx%d"%[dims.x,dims.y])
		print("测试窗口：",dims," 逻辑画布：",root.get_visible_rect().size)
		var before:=root.get_texture().get_image().get_data()
		for building:Button in buildings.values():
			var center:=building.get_global_rect().get_center()
			if building.text=="中心球场":expect(absf(center.x-root.get_visible_rect().size.x/2)<50,"球场热区未居中")
			var motion:=InputEventMouseMotion.new()
			motion.position=center
			root.push_input(motion,true)
			expect(root.gui_get_hovered_control()==building,building.text+" 被遮挡："+str(root.gui_get_hovered_control()))
			if dims==SIZES[0]:
				await RenderingServer.frame_post_draw
				expect(root.get_texture().get_image().get_data()==before,building.text+" 悬停改变画面")
				var click:=InputEventMouseButton.new()
				click.position=center
				click.button_index=MOUSE_BUTTON_LEFT
				click.pressed=true
				root.push_input(click,true)
				await RenderingServer.frame_post_draw
				expect(root.get_texture().get_image().get_data()==before,building.text+" 按下改变画面")
				# 移出按钮再松开，不触发跳转或向演示服务发请求。
				motion.position=Vector2(2,2)
				root.push_input(motion,true)
				click.position=motion.position
				click.pressed=false
				root.push_input(click,true)
		var motion:=InputEventMouseMotion.new()
		if album is TextureRect:
			var center:Vector2=album.get_global_rect().get_center()
			for offset in [0,1]:
				motion.position=center-Vector2(offset*album.get_global_rect().size.x,0)
				root.push_input(motion,true)
				var hovered:=root.gui_get_hovered_control()
				var title:="礼包" if offset else "球员图鉴"
				expect(hovered is Button and hovered.text==title,"首页底栏点击错位："+title)
		check_resources()
		if buildings.has("中心球场"):await check_stadium(buildings["中心球场"])
		motion.position=Vector2(24,root.get_visible_rect().size.y/2)
		root.push_input(motion,true)
		ui.wait_for_server(true)
		await process_frame
		root.push_input(motion,true)
		expect(ui.overlay.is_ancestor_of(root.gui_get_hovered_control()),"窗口边缘的遮罩未拦截点击")
		ui.wait_for_server(false)
	ui.queue_free()
	await create_timer(0.15).timeout
	if not failed:print("PASS: 六尺寸登录与主城边缘、建筑、三槽对齐、十位余额、钱包和体能热区及赛事选择")
	quit(1 if failed else 0)
