extends SceneTree

const Practice = preload("res://practice.gd")
const Track = preload("res://defense_track.gd")

func _initialize():
	var args := OS.get_cmdline_user_args()
	if args.size() != 1:
		printerr("需要一份 Go 隔离模拟战报")
		quit(1)
		return
	var report = JSON.parse_string(FileAccess.get_file_as_string(args[0]))
	if not report is Dictionary or not Practice.playable(report) or not Practice.timed(report):
		printerr("主战报校验失败")
		quit(2)
		return
	var index := Track.parse(report.get("motion"), report.events)
	if index.is_empty():
		printerr("真实防守轨道校验失败")
		quit(3)
		return
	var roles := {}
	var kinds := {}
	var segments := 0
	var attempts := 0
	for actor in index.segments:
		for seg in index.segments[actor]:
			roles[seg.role] = true
			segments += 1
	for actor in index.attempts:
		for a in index.attempts[actor]:
			kinds[a.kind] = true
			attempts += 1
	if roles.size() != 4 or kinds.size() != 2 or segments != report.motion.segments.size() or attempts != report.motion.attempts.size():
		printerr("轨道解析丢失动作：", roles, kinds, segments, attempts)
		quit(4)
		return
	print("PASS: 真实防守战报，职责段 ", segments, "，尝试 ", attempts)
	quit(0)
