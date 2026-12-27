extends SceneTree

func _initialize():
	var t=preload("res://tactics.gd").new()
	var slots:=[]
	for i in range(1,8):
		var pos:="GK" if i==1 else "CB"
		slots.append({"slot_id":i,"zone":"goalkeeper" if i==1 else "back","allowed_positions":[pos]})
		t.players[i]={"name":"埃尔顿" if i==1 else "后卫","identity":i,"positions":[pos]}
	t.state={"formations":[{"id":1,"slots":slots}]}
	t.current={"formation_id":1,"slots":[1,2,3,4,5,6,7],"bench":[8]}
	t.players[8]={"name":"连川普","identity":1,"positions":["CDM","CB","LB"]}
	if not t.swapped(8,2).is_empty() or "埃尔顿" not in t.swap_error or "连川普" not in t.swap_error:quit(1);return
	t.players[8].identity=2601002
	if t.swapped(8,2).is_empty():quit(1);return
	if not t.swapped(8,1).is_empty() or "门将" not in t.swap_error:quit(1);return
	print("PASS: 连川普与埃尔顿同时上阵，门将与身份冲突提示独立")
	quit()
