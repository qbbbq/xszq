extends "res://tests/bag_batch.gd"

func run():
	ui=load("res://main.tscn").instantiate()
	ui.net.free()
	net=OfflineNetwork.new()
	ui.net=net
	ui.music_settings_path=""
	root.add_child(ui)
	await settle()
	var local:=net.address
	var form=ui.login_form
	form.fields.Username.text="coach"
	form.fields.Password.text="placeholder"
	form.picker.item_selected.emit(1)
	await settle()
	check(net.address==net.ONLINE_ADDRESS and ui.login_form.fields.Password.text.is_empty(),"切服应清空密码")
	check(ui.login_form.fields.Username.text=="coach" and ui.login_form.picker.selected==1,"切服后账号和选区状态")
	ui.login_form.picker.item_selected.emit(0)
	await settle()
	check(net.address==local,"未返回本机服")
	if "--profile-bag" in OS.get_cmdline_user_args():await profile_bag()
	await load_bag([card(1),card(2)],false)
	var bag=ui.page.find_child("Bag",true,false)
	var updated:Dictionary=ui.team.duplicate(true)
	updated.cards.remove_at(0)
	net.replies.append({"reply":{"kind":"use","team_snapshot":updated}})
	await press_title("使用球员卡",bag)
	await wait_idle()
	check(requests("actions").size()==1 and requests("team").is_empty(),"应直接用卡且不再请求球队")
	check(is_instance_valid(bag) and ui.team.cards.size()==1 and ui.team.cards.front().id==2,"应保持窗口并更新列表")
	ui.team.items=[{"item":110,"name":"橙卡球员卡包","available":2,"locked":false,"frozen":0},{"item":111,"name":"元老卡球员卡包","available":3,"locked":false,"frozen":0}]
	bag.change_kind("item")
	await settle()
	check(text_exists(bag,"可开 5 包"),"新卡包未计入一键开启")
	await press_title("一键全部打开",bag)
	check(text_exists(ui.layer,"橙卡 ×2，元老 ×3"),"确认数量错误")
	updated=ui.team.duplicate(true)
	updated.items=[]
	net.replies.append({"reply":{"kind":"open_all","rewards":{"101":5},"team_snapshot":updated}})
	await press_title("确认打开",ui.layer)
	await wait_idle()
	var payload:Dictionary=requests("actions").back().data
	check(payload.get("orange_count")==2 and payload.get("veteran_count")==3,"卡包提交数量异常")
	if not failed:print("PASS: server selection, one-request recruit, pack UI")
	ui.queue_free()
	await create_timer(0.2).timeout
	quit(1 if failed else 0)

# Optional local CPU comparison; excludes HTTP, GPU rendering and frame scheduling.
func profile_bag():
	await load_bag(base_cards(),false)
	var samples:=[[],[]]
	for i in 44:
		var bag=ui.page.find_child("Bag",true,false)
		var start:=Time.get_ticks_usec()
		if i%2==0:ui.show_tab(2,0,true)
		else:
			ui.sync_wallet_labels()
			bag.redraw(true)
		if i>=4:samples[i%2].append(Time.get_ticks_usec()-start)
		await process_frame
	for i in 2:
		samples[i].sort()
		print(["full","reuse"][i]," draw us, n=20: p50=",samples[i][9]," p95=",samples[i][18])
