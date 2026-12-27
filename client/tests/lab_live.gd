extends "res://tests/flow.gd"

const Roster = preload("res://roster.gd")
const GREEN = 1
const BLUE = 7

func check_claim(view:Node, task:String, vouchers:int) -> bool:
	if not check(is_instance_valid(view) and ui.layer.get_child_count()==1 and view.get_child_count()==1 and ui.notice.get_child_count()==0,"领取后应原位刷新，无弹窗或提示："+task):return false
	var row:=view.find_child("Task_"+task,true,false)
	if not check(row!=null and row.find_children("*","Button",true,false).any(func(b):return b.text=="已领取" and b.disabled),"任务未标记已领取："+task):return false
	return check(ui.team.wallet.coins==1000 and ui.team.wallet.vouchers==vouchers and has_label(view,"点券  %d"%vouchers),"领取后余额错误："+task)

func claim_quests():
	var entry=ui.page.find_child("HomeQuests",true,false)
	if not check(entry is Button and entry.tooltip_text=="任务中心","缺少主城问号入口"):return
	await touch("任务中心",entry.get_parent())
	var view=ui.layer.get_node_or_null("Quests")
	if not check(view!=null,"未打开任务中心"):return
	var daily=view.find_child("Task_daily_login",true,false)
	if not check(daily!=null and has_label(daily,"每日签到"),"缺少每日签到"):return
	await touch("领取",daily)
	if failed or not check_claim(view,"daily_login",10):return
	await capture("lab-daily")
	await touch("新手引导",view)
	var first=view.find_child("Task_first_login",true,false)
	if not check(first!=null and first.find_children("*","Button",true,false).any(func(b):return b.text=="领取" and not b.disabled),"新手首次登录应仍可领取"):return
	await touch("一键领取",view)
	if failed or not check_claim(view,"first_login",60):return
	if not check(view.find_child("QuestClaimAll",true,false).disabled and not ui.team.quest_ready,"一键领取后仍有可领任务"):return
	await capture("lab-quests")
	await touch("关闭",view)

func _run():
	var port:=test_port(OS.get_environment("CLUB_TEST_PORT"))
	var password:=OS.get_environment("CLUB_TEST_PASSWORD")
	if not check("--live" in OS.get_cmdline_user_args() and port!=0 and not password.is_empty(),"必须使用隔离服务及临时账号"):return
	root.size=Vector2i(1280,720)
	ui=load("res://main.tscn").instantiate()
	ui.music_settings_path=""
	ui.net.address="http://127.0.0.1:%d/v1/"%port
	root.add_child(ui)
	await process_frame
	fill("Username","whysss")
	fill("Password",password)
	await touch("进入俱乐部")
	if failed or not check(ui.tab==0 and not ui.team.is_empty() and ui.team.wallet.coins==1000 and ui.team.wallet.vouchers==0,"临时账号登录或初始余额错误"):return
	await claim_quests()
	if failed:return

	var materials:Array=[]
	var target:=0
	for card in ui.team.cards:
		if not Roster.available(card) or ui.version(card).quality!=GREEN:continue
		materials.append(int(card.id))
		if card.level==9 and card.growth_level==29 and target==0:
			target=int(card.id)
		elif not check(card.level==1,"其余绿卡应为 +1"):return
	if not check(materials.size()==5 and target>0,"应有五张可用绿卡，含一张 +9 LV29"):return
	await touch("合成研究所")
	await touch("选择卡片 #%d"%target)
	if failed or not check(ui.selected==target,"未选中 +9 绿卡"):return
	await capture("lab-growth")
	var count:int=ui.team.cards.size()
	await touch("一键升级")
	await touch("仍然升级")
	var upgraded:=Roster.find(ui.team.cards,"id",target)
	if failed or not check(ui.team.wallet.coins==0 and ui.team.cards.size()==count and upgraded.get("level")==9 and upgraded.growth_level==30 and upgraded.experience==29000,"培养应扣完 1000 金币，升至 LV30，保留 +9 与所有卡片"):return
	await capture("lab-growth-result")

	var before:={}
	for card in ui.team.cards:before[int(card.id)]=card.duplicate(true)
	await touch("球员合成")
	if failed:return
	await touch("选择卡片 #%d"%target)
	await touch("移除材料 #%d"%target)
	await touch("自动放入")
	if failed:return
	await capture("lab-fusion")
	await touch("消耗5张合成")
	if failed:return
	await capture("lab-fusion-result")
	var award:Dictionary={}
	for card in ui.team.cards:
		var id:=int(card.id)
		if not check(id not in materials,"合成素材仍在背包：#%d"%id):return
		if before.has(id):
			if not check(before[id]==card,"非素材卡发生变化：#%d"%id):return
		elif not check(award.is_empty(),"合成新增超过一张卡"):return
		else:award=card
	if not check(ui.team.cards.size()==count-4 and not award.is_empty() and ui.version(award).quality==BLUE and award.level==1 and award.growth_level==1 and award.experience==0 and ui.team.wallet.coins==0,"五张绿卡应合成一张新蓝卡 +1 LV1 经验0"):return
	if not check(ui.page.find_child("Fusion",true,false).award==award,"合成结果未显示新卡"):return
	await touch("球员强化")
	if not check(ui.page.find_child("LabSearch",true,false)!=null and ui.tab==3 and ui.selected==0,"合成消耗主卡后应清空强化选择"):return
	print("PASS: 真实任务领取、绿卡培养与五卡合成")
	await finish_flow()
