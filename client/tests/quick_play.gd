extends "res://tests/nations.gd"

func run():
	ui.net.free()
	ui.net=net
	ui.game_settings_path="user://quick-play-test-%s.cfg"%Time.get_ticks_usec()
	root.add_child(ui)
	net.token="offline"
	var team:={"manager":"测试","club":"测试队","wallet":{"coins":0,"vouchers":100},"versions":[]}
	ui.team=team.duplicate(true)
	ui.show_tab(0,0,true)
	check(not ui.auto_skip_matches,"默认播放")
	for dims in [Vector2i(1280,720),Vector2i(720,1280),Vector2i(1280,1000)]:
		root.size=dims
		await process_frame
		var button:=find_button("设置")
		check(button!=null,"主界面设置入口")
		if not button:continue
		for other in [ui.music.toggle,find_button("邮件"),find_button("同步"),find_button("退出登录")]:
			check(not button.get_global_rect().intersects(other.get_global_rect()),"设置与其他按钮不重叠")
	press("设置")
	press("自动跳过比赛")
	check(ui.auto_skip_matches,"点击即生效")
	press("完成")
	ui.auto_skip_matches=false
	ui.load_game_settings()
	check(ui.auto_skip_matches,"重读本地设置")
	DirAccess.remove_absolute(ProjectSettings.globalize_path(ui.game_settings_path))
	ui.open_contests()
	var lobby=ui.layer.get_node("Contests")
	net.replies=[{"items":[{"club":"南城","manager":"小川","avatar_seed":245,"is_bot":true,"id":8,"score":450,"formation":"2-3-1"}],"total":1}]
	await lobby.opponents(1)
	check(has_label("小川") and not has_label("电脑玩家"),"列表显示昵称，不贴类型标签")
	net.replies=[report(),team]
	await lobby.play(1,"challenge",false)
	check(has_label("全场结束") and find_button("重播")!=null,"挑战赛自动结算")
	ui.show_tab(0,0,true)
	ui.open_contests()
	net.replies=[report()]
	await ui.layer.get_node("Contests").play(1,"challenge",true)
	check(not has_label("全场结束") and find_button("跳过")!=null,"历史回放按正常速度播放")
	ui.queue_free()
	# 等待场景销毁后音频混合线程释放播放资源。
	await create_timer(0.25).timeout
	if not failures:print("PASS: 主城设置、保存、挑战赛跳过与历史回放")
	quit(1 if failures else 0)
