extends SceneTree

class MockNet extends "res://network.gd":
	var calls:=[]
	func send(path:String,data:Dictionary={},key:="") -> Dictionary:
		calls.append([path,data.duplicate(true),key])
		await get_tree().process_frame
		return {"status":0,"error":"超时"}

func _initialize():run.call_deferred()

func button(parent:Node,title:String) -> Button:
	for b in parent.find_children("*","Button",true,false):
		if b.text==title:return b
	return null

func run():
	create_timer(8).timeout.connect(func():printerr("lab fusion timeout");quit(1))
	var ui=preload("res://main.gd").new()
	ui.net.free()
	var net:=MockNet.new()
	ui.net=net
	ui.music_settings_path=""
	root.add_child(ui)
	ui.team={"cards":[],"versions":[{"id":1,"quality":1,"name":"测试","code":"test","position":"GK"}]}
	for i in range(1,6):
		ui.team.cards.append({"id":i,"version_id":1,"level":i,"experience":100*i,"locked":false,"player_id":null})
	var fusion:=preload("res://fusion.gd").new()
	fusion.render(ui)
	var action:=button(fusion,"消耗5张合成")
	if not action or not action.disabled:
		printerr("缺少消耗提示或材料不足仍可合成")
		quit(1)
		return
	fusion.fill_slots()
	action=button(fusion,"消耗5张合成")
	action.pressed.emit()
	action.pressed.emit()
	# Card-window input is deferred until the touch release finishes.
	await process_frame
	var payload:={"kind":"fuse","card_ids":[1,2,3,4,5],"card_states":[1001,2002,3003,4004,5005]}
	if net.calls.size()!=1 or net.calls[0][0]!="actions" or net.calls[0][1]!=payload or net.calls[0][2]=="":
		printerr("合成必须直接提交一次材料快照：",net.calls)
		quit(1)
		return
	await process_frame
	ui.team.cards[0].experience=999
	button(ui.layer,"重试原操作").pressed.emit()
	if net.calls.size()!=2 or net.calls[0]!=net.calls[1]:
		printerr("重试未复用原材料状态和请求键")
		quit(1)
		return
	await process_frame
	await preload("res://tests/scene_cleanup.gd").close(self,ui)
	print("lab fusion PASS")
	quit()
