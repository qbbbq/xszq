extends "res://tests/stadium_mouse.gd"

class Wire extends "res://network.gd":
	var plan:={"penalty":[81,0],"direct":[0,0],"indirect":81,"left_corner":0,"right_corner":0,"throw_in":0,"corner_plan":""}
	var calls:=[]
	var failure:={}
	func send(path:String,data:Dictionary={},key:="") -> Dictionary:
		calls.append([path,data.duplicate(true),key])
		await get_tree().process_frame
		if failure:return failure
		if data:plan=data.duplicate(true)
		return JSON.parse_string(JSON.stringify(plan))

func _initialize():run.call_deferred()

func select_value(field:String,index:int):
	var choice:OptionButton=node(field)
	choice.select(index)
	choice.item_selected.emit(index)

func run():
	var wire:=Wire.new()
	app=load("res://main.tscn").instantiate()
	app.net.free()
	app.net=wire
	app.music_settings_path=""
	root.add_child(app)
	app.clear(app.page)
	var view:=preload("res://lineup.gd").new()
	view.app=app
	view.bold_font=app.bold_font
	app.page.add_child(view)
	app.team={"players":[{"id":81,"version_id":11,"starter":true},{"id":99,"version_id":12,"starter":false}],"versions":[{"id":11,"name":"首发中锋"},{"id":12,"name":"替补边锋"}]}
	app.tab=1
	wire.token="offline"
	app.tactics.state={"formations":[]}
	app.tactics.current={"formation_id":1,"slots":[81,-9]}
	app.open_tactics()
	await process_frame
	if not require(node("SetPieces")!=null and node("UndoLineup")!=null,"阵型窗口缺少独立主罚入口"):return
	await press("SetPieces")
	await process_frame
	if not require(wire.calls==[["tactics",{},""]] and node("Penalty1").selected==1 and node("Penalty1").item_count==3,"只读取本队实例 %s %s"%[wire.calls,root.gui_get_hovered_control()]):return
	select_value("Penalty2",1)
	if not require(node("SavePieces").disabled,"重复顺位"):return
	select_value("Penalty2",2)
	select_value("Direct1",2)
	select_value("Direct2",1)
	select_value("LeftCorner",1)
	select_value("RightCorner",2)
	select_value("ThrowIn",2)
	select_value("CornerPlan",4)
	await capture("pieces")
	wire.failure={"error":"超时","status":0}
	var save:=node("SavePieces")
	save.pressed.emit()
	save.pressed.emit()
	await process_frame
	if not require(wire.calls.size()==2 and not save.disabled and node("Penalty2").selected==2,"失败保留，防重入"):return
	wire.failure={}
	save.pressed.emit()
	await process_frame
	var expected:={"penalty":[81,99],"direct":[99,81],"indirect":81,"left_corner":81,"right_corner":99,"throw_in":99,"corner_plan":"short"}
	if not require(wire.plan==expected and wire.calls[1]==wire.calls[2] and app.tactics.dirty() and save.disabled,"幂等重试、草稿隔离 %s %s %s"%[wire.plan,wire.calls[1]==wire.calls[2],app.tactics.feedback.text]):return
	select_value("CornerPlan",5)
	wire.token="other"
	save.pressed.emit()
	if not require(wire.calls.size()==3,"旧表单不得用新会话提交"):return
	wire.token="offline"
	wire.failure={"error":"无效球员","status":400}
	save.pressed.emit()
	await process_frame
	if not require(not save.disabled and wire.plan==expected and app.tactics.feedback.text=="无效球员","参数错误不覆盖已保存方案"):return
	wire.failure={"error":"无法读取","status":503}
	app.open_tactics()
	node("SetPieces").pressed.emit()
	await process_frame
	if not require(not node("SavePieces") and app.tactics.feedback.text=="无法读取","读取失败不显示空白可提交表单"):return
	app.open_tactics()
	wire.failure={"error":"过期","status":401}
	node("SetPieces").pressed.emit()
	app.login_screen()
	wire.token="other"
	await process_frame
	if not require(wire.token=="other" and not app.busy and not node("SavePieces"),"换号忽略旧响应"):return
	app.queue_free()
	await process_frame
	print("set pieces OK")
	quit()
