extends RefCounted

static func tap(target:Control):
	var tree:=target.get_tree()
	var point:=target.get_viewport().get_final_transform()*target.get_global_rect().get_center()
	for down in [true,false]:
		var event:=InputEventScreenTouch.new()
		event.position=point
		event.pressed=down
		Input.parse_input_event(event)
		await tree.process_frame
	await tree.process_frame
