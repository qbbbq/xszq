extends SceneTree

const SAMPLE := "res://tests/fixtures/defense_motion_v1.json"

func _initialize():
	var reader = load("res://defense_track.gd")
	if reader == null:
		quit(1)
		return
	var data: Dictionary = JSON.parse_string(FileAccess.get_file_as_string(SAMPLE))
	var original := data.duplicate(true)
	var events := [{"kind":"dribble", "ms":600, "actor":0, "target":8}]
	var index: Dictionary = reader.parse(data, events)
	if index.is_empty() or index.segments[8].size() != 2 or index.attempts[8][0].event_index != 0 or index.segments[8][0].target != 0:
		printerr("未保留同人相邻动作或显式零值")
		quit(2)
		return
	var unknown := data.duplicate(true)
	unknown.version = 2
	var boundary := data.duplicate(true)
	boundary.segments[2].end_ms = 2700000
	if reader.parse(boundary, events).is_empty():
		printerr("允许补位段恰好在中场结束")
		quit(6)
		return
	boundary.segments[2].end_ms += 1
	var invalid := [null, {}, [], unknown, boundary, {"version":1,"attempts":{}}, {"version":1,"segments":[null]}]
	for patch in [{"actor":14}, {"actor":7}, {"target":9}, {"target":1.5}, {"role":"shot"}, {"end_ms":0},
			{"end_ms":700}, {"points":[[200,500,0],[199,500,0]]}, {"points":[[0,1001,0]]},
			{"points":[[0,1,601]]}, {"points":[[601,1,2]]}, {"points":[[0,1]]}, {"points":[[0,1,2,3]]}]:
		var bad := data.duplicate(true)
		bad.segments[0].merge(patch, true)
		invalid.append(bad)
	for patch in [{"actor":9}, {"actor":0}, {"event_index":1}, {"event_index":-1}, {"ms":599}, {"kind":"success"}]:
		var bad := data.duplicate(true)
		bad.attempts[0].merge(patch, true)
		invalid.append(bad)
	for bad in invalid:
		if not reader.parse(bad, events).is_empty():
			printerr("无效轨道未回退：", bad)
			quit(3)
			return
	var tackle := {"kind":"intercept", "detail":"tackle", "ms":600, "actor":8, "target":0}
	var simultaneous := [{"kind":"bond", "ms":600, "actor":0, "target":0}, tackle]
	var linked := data.duplicate(true)
	linked.attempts[0].event_index = 1
	if reader.parse(linked, simultaneous).is_empty() or not reader.parse(data, simultaneous).is_empty():
		printerr("同毫秒关联必须按数组序号而非时间查找")
		quit(4)
		return
	if data != original or not reader.parse(data, []).is_empty():
		quit(5)
		return
	print("PASS: 防守轨道契约")
	quit(0)
