extends "res://tests/nations.gd"

# Keep shared playback dependencies alive until this test entry point exits.
const Playback=preload("res://practice.gd")

var team:={"manager":"测试","club":"测试队","wallet":{"coins":0,"vouchers":100},"versions":[]}
var opponents:={"items":[
	{"id":8,"club":"南城","manager":"小川","score":450,"formation":"2-3-1"},
	{"id":19,"club":"北城","manager":"小林","score":480,"formation":"3-2-1"}
],"total":2}

func run():
	ui.net.free()
	ui.net=net
	root.add_child(ui)
	net.token="offline"
	ui.team=team.duplicate(true)
	for home in [true,false]:
		await challenge(home)
	ui.queue_free()
	await create_timer(0.1).timeout
	if not failures:print("PASS: 首页和赛事指定对手直接挑战、额度、失败重试、防连点与自动跳过")
	quit(1 if failures else 0)

func challenge(home:bool):
	var target:=19 if home else 8
	ui.manager_page=1 if home else 0
	net.replies=[opponents]
	net.calls.clear()
	ui.show_tab(0,0,true)
	if not home:
		ui.open_contests()
		press("玩家挑战赛")
	await settle()
	check(net.calls.size()==1 and net.calls[0][0]==("contests/managers" if home else "contests/opponents"),"未选对手不能自动挑选或开赛")
	var source:=ui.page.find_child("ManagerAvatar19",true,false) if home else ui.layer.find_child("Opponent0",true,false)
	check(source!=null,"未找到指定对手")
	if not source:return
	var ticket:={"id":72,"opponent":target,"kind":"challenge","quota":{"target":1,"daily":1}}
	var preview:=["contests/preview",{"kind":"challenge","opponent":target},""]
	var start:=["contests/start",{"id":72},""]
	for step in ["target","daily","wrong_opponent","empty","preview","start","success"]:
		if home and not ui.page.find_child("ChallengeManager",true,false):source.pressed.emit()
		var action:=ui.page.find_child("ChallengeManager",true,false) if home else source
		check(action!=null and action.text=="挑战","指定目标后按钮应为挑战")
		if not action:return
		ui.clear(ui.notice)
		net.calls.clear()
		net.replies=[ticket.duplicate(true)]
		var expected:=[preview]
		match step:
			"target","daily":net.replies[0].quota[step]=0
			"wrong_opponent":net.replies[0].opponent=target+1
			"empty":net.replies=[{}]
			"preview":net.replies=[{"status":0,"error":"预览超时"}]
			"start":
				net.replies.append({"status":409,"error":"开赛被拒绝"})
				expected.append(start)
			"success":
				ui.auto_skip_matches=true
				net.replies.append_array([report(),{"status":0,"error":"同步超时"} if home else team])
				expected.append_array([start,["team",{},""]])
		action.pressed.emit()
		action.pressed.emit()
		check(ui.busy and (not home or not ui.layer.has_node("Contests")),"等待预览时锁定且首页不闪赛事大厅")
		if home and step=="success":
			for i in 5:await process_frame
			check(ui.busy and has_label("赛后同步未完成") and not ui.page.has_node("Practice"),"赛后同步失败时留在首页")
			net.replies=[team]
			press("重新同步")
			expected.append(["team",{},""])
		await settle()
		check(net.calls==expected,"指定对手连点只提交一次，沿用预览编号："+step+str(net.calls))
		if step=="success":
			check(ui.page.has_node("Practice") and has_label("全场结束"),"直接开赛并自动跳过结算")
		else:
			check(is_instance_valid(source) and source.is_visible_in_tree() and not ui.page.has_node("Practice") and (not home or ui.layer.get_child_count()==0),"失败保留原页面和对手："+step)
			check(ui.notice.get_child_count()>0 and not find_button("返回列表"),"原地提示，不打开对阵页："+step)
			if failures:return
