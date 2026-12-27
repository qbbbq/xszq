extends "res://tests/enhance_feedback.gd"

func capture(key:String):
	var folder:=OS.get_environment("CLUB_SHOTS")
	if folder.is_empty() or DisplayServer.get_name()=="headless":return
	await process_frame
	await RenderingServer.frame_post_draw
	check(root.get_texture().get_image().save_png(folder.path_join("growth-"+key+".png"))==OK,"capture")

func run():
	app.net.free()
	app.net=net
	root.add_child(app)
	var card:={"version_id":101,"id":1,"player_id":null,"level":1,"growth_level":5,"experience":4000,"locked":false}
	var attrs:={}
	var base:=[100,108,75,83,56,71,96,87,80,87,90,86,21,25,26]
	var n:=0
	for key in app.R.ATTR_NAMES:
		attrs[key]=base[n]
		n+=1
	net.team={"manager":"测试经理","club":"测试队","wallet":{"vouchers":0,"coins":90000,"films":1},"versions":[{"id":101,"name":"测试前锋","quality":1,"position":"FW","code":"test"}],"players":[],"cards":[card,card.merged({"id":2,"experience":0,"growth_level":1},true)],"items":[],"equipment":[],"enhancement_chances":[10000,8500,7000,6000,5000,4000,3000,2000],"supreme_enhancement_chances":[10000,10000,9000,8000,7000,6000,5000,4000],"version_profiles":{"101":{"base_attributes":attrs}}}
	for id in [101,102,106]:net.team.items.append({"item":id,"available":1,"frozen":0,"locked":false,"name":"测试","usage":"测试"})
	app.team=net.team.duplicate(true)
	app.show_tab(0)
	await click("合成研究所")
	await click("选择卡片 #1")
	for q in [1,7,2,3,4,5,6,8]:
		net.team.versions[0].quality=q
		await app.refresh()
		var low:bool=q in [1,7,2]
		check((app.Lab.tier(q)=="过渡卡")==low,"tier %d"%q)
		for source in [1,2]:check(not app.Lab.training_note(q,source,1,false,{}).is_empty()==low,"item guard")
		check(app.Lab.training_note(q,0,1,false,{}).is_empty(),"low-cost")
		check(not app.Lab.training_note(q,0,1,true,{}).is_empty()==low,"film guard")
		check(not app.Lab.training_note(q,0,5,false,{}).is_empty()==low,"high level guard")
		if low:
			await click("一键升级")
			check(button("仍然升级")!=null and net.writes.is_empty(),"confirm before spend")
			if q==7:await capture("warning")
			await click("取消")
			check(not button("一键升级").disabled and net.writes.is_empty(),"cancel")
		if q==3:await capture("lab")
		if q in [3,7]:
			await click(app.Lab.tier(q)+"  ·  预览")
			var speed=app.layer.find_child("Growth_speed",true,false)
			check(speed!=null and speed.text==("107 → 137" if q==3 else "106 → 132"),"growth speed %d"%q)
			check(net.writes.is_empty(),"preview cannot submit")
			if q==3:await capture("orange")
			await click("返回研究所")
	net.team.versions[0].quality=2
	await app.refresh()
	await click("至尊强化卡")
	await click("开始强化")
	check(button("确认强化")!=null and net.writes.is_empty(),"supreme confirm")
	await click("取消")
	await click("一键升级")
	await click("仍然升级")
	for i in 7:await process_frame
	check(net.writes==[{"kind":"card_max","card_id":1,"expected_level":5,"expected_cost":5000}],"confirmed exactly once")
	app.queue_free()
	await process_frame
	await process_frame
	if not failures:print("PASS: growth tiers, preview, cost guards, cancellation and single submit")
	quit(1 if failures else 0)