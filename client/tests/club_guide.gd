extends "res://tests/stadium_mouse.gd"

var ui=preload("res://main.tscn").instantiate()
var failed:=false

func _initialize():
	app=ui
	run.call_deferred()

func tap(button:Button):
	var point:=button.get_global_rect().get_center()
	await move(point)
	await mouse(point,true)
	await mouse(point,false)

func check(ok:bool,message:String):
	if not ok:
		failed=true
		printerr("FAIL: ",message)

func settle():
	for i in 300:
		await process_frame
		var guide=ui.get_node_or_null("ClubGuide")
		if not ui.busy and not ui.guide_pending and (not guide or (guide.visible and not guide.pending)):return
	check(false,"引导等待超时")

func run():
	var url:=OS.get_environment("GUIDE_TEST_URL")
	if not url.begins_with("http://127.0.0.1:") or OS.get_environment("CLUB_CHECK")!="1":
		quit(1)
		return
	ui.net.address=url
	ui.guide_on_registration=true
	root.add_child(ui)
	var empty:=OS.get_environment("GUIDE_EMPTY")=="1"
	var login:={"username":"guideuser","password":"example-password"}
	await ui.sign_in(login.merged({"manager":"新手经理","club":"新手球队"}))
	await settle()
	check(ui.has_node("ClubGuide"),"注册后自动启动")
	if not ui.has_node("ClubGuide"):
		printerr(ui.tab," ",ui.team.is_empty()," ",ui.guide_pending," ",ui.layer.get_children()," ",ui.friendly_unsettled)
		quit(1)
		return
	var guide=ui.get_node("ClubGuide")
	var seen:=[]
	for i in 22:
		if empty and i==5:continue
		if not ui.has_node("ClubGuide") or not is_instance_valid(guide.target):
			check(false,"引导提前结束，已操作："+str(seen))
			break
		root.size=[Vector2i(1280,720),Vector2i(720,1280),Vector2i(1600,720)][i%3]
		await process_frame
		await process_frame
		check(guide.step==i,"步骤不符：%d / %d"%[guide.step,i])
		if failed:break
		var rect:Rect2=guide.panel.get_global_rect()
		check(root.get_visible_rect().grow(1).encloses(rect) and not rect.intersects(guide.target.get_global_rect()),"提示框遮挡目标 %d"%i)
		seen.append(guide.target.text)
		if i==21:
			await tap(guide.panel.get_node("GuideSkip"))
		else:await tap(guide.target)
		await settle()
	check(not ui.has_node("ClubGuide"),"跳过要结束整套流程")
	check(ui.bag_sorted!=empty,"仅有球员卡时整理")
	print("引导实操：",seen)
	ui.show_tab(0,0,true)
	await process_frame
	ui.open_game_settings()
	ui.layer.find_child("ReplayGuide",true,false).pressed.emit()
	await settle()
	if ui.has_node("ClubGuide"):
		guide=ui.get_node("ClubGuide")
		await tap(guide.target)
		await settle()
		await tap(guide.panel.get_node("GuideSkip"))
		await settle()
		check(ui.layer.has_node("Quests") and not ui.has_node("ClubGuide"),"中途跳过不关闭当前功能")
	else:check(false,"设置重看失败")
	ui.login_screen()
	await ui.sign_in(login)
	await settle()
	check(not ui.team.is_empty() and not ui.has_node("ClubGuide"),"重登不重复弹出")
	await preload("res://tests/scene_cleanup.gd").close(self,ui)
	if not failed:print("PASS: guide live")
	quit(1 if failed else 0)
