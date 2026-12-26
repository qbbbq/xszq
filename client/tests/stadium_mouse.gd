extends SceneTree

var app

func node(key:String) -> Control:
	return app.find_child(key,true,false)

func capture(key:String):
	var folder:=OS.get_environment("CLUB_SHOTS")
	if folder.is_empty() or DisplayServer.get_name()=="headless":return
	await process_frame
	await RenderingServer.frame_post_draw
	if root.get_texture().get_image().save_png(folder.path_join("club-stadium-"+key+".png"))!=OK:
		push_error("截图失败："+key)

func move(point:Vector2,held:=false):
	var motion:=InputEventMouseMotion.new()
	motion.position=point
	if held:motion.button_mask=MOUSE_BUTTON_MASK_LEFT
	root.push_input(motion,true)
	await process_frame

func mouse(point:Vector2,down:bool):
	var event:=InputEventMouseButton.new()
	event.position=point
	event.button_index=MOUSE_BUTTON_LEFT
	event.pressed=down
	root.push_input(event,true)
	await process_frame
	while app.busy:await process_frame

func press(key:String):
	var button:=node(key)
	if not button:
		for b in app.find_children("*","Button",true,false):
			if b.text==key and b.is_visible_in_tree():
				button=b
				break
	if not require(button!=null,"缺少按钮："+key):return
	var point:=button.get_global_rect().get_center()
	await move(point)
	await mouse(point,true)
	await mouse(point,false)

func drag(source:String,target:String,shot:="",cancel:=false):
	var start:=node(source).get_global_rect().get_center()
	var end:=node(target).get_global_rect().get_center() if target!="" else Vector2(30,30)
	await move(start)
	await mouse(start,true)
	await move(start.lerp(end,0.5),true)
	if shot!="":await capture(shot)
	await move(end,true)
	if cancel:
		var esc:=InputEventKey.new()
		esc.keycode=KEY_ESCAPE
		esc.pressed=true
		root.push_input(esc,true)
	await mouse(end,false)

func require(ok:bool,reason:String) -> bool:
	if not ok:
		push_error(reason)
		quit(1)
	return ok
