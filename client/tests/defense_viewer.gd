extends SceneTree

const Host = preload("res://tests/defense_host.gd")
const Screen = preload("res://tests/defense_screen.gd")

func _initialize():start.call_deferred()

func start():
	var args:=OS.get_cmdline_user_args()
	if args.size()!=1 or not FileAccess.file_exists(args[0]):
		printerr("需要一份本地模拟战报")
		quit(1)
		return
	var data=JSON.parse_string(FileAccess.get_file_as_string(args[0]))
	var host:=Host.new()
	root.title="绿茵传奇  ·  海风球场  |  防守回放"
	root.add_child(host)
	var view:=Screen.new()
	if not data is Dictionary or not view.boot(host,data):
		printerr("无法从战报还原四类防守片段")
		view.free()
		quit(2)
		return
	print("海风球场：",view.clips)
