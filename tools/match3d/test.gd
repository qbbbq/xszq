extends SceneTree

const Probe = preload("res://probe.gd")

func _initialize() -> void:
	call_deferred("run")

func run() -> void:
	var args := OS.get_cmdline_user_args()
	if args.size() != 1:
		quit(2)
		return
	var empty := Node3D.new()
	var rejected: bool = not Probe.inspect(empty).ok
	empty.free()
	var scene = Probe.load_model(args[0])
	if scene == null:
		quit(1)
		return
	root.add_child(scene)
	var player: AnimationPlayer = scene.find_children("*", "AnimationPlayer", true, false)[0]
	var clips := player.get_animation_library("")
	player.remove_animation_library("")
	var no_animation: bool = not Probe.inspect(scene).ok
	var translation := Animation.new()
	var track := translation.add_track(Animation.TYPE_POSITION_3D)
	translation.track_set_path(track,NodePath("."))
	translation.position_track_insert_key(track,0,Vector3.ZERO)
	translation.position_track_insert_key(track,1,Vector3.RIGHT)
	var root_motion := AnimationLibrary.new()
	root_motion.add_animation("translation",translation)
	player.add_animation_library("",root_motion)
	var root_only: bool = not Probe.inspect(scene).ok
	player.remove_animation_library("")
	player.add_animation_library("", clips)
	var result: Dictionary = Probe.inspect(scene)
	print(JSON.stringify({"empty_rejected":rejected,"static_rejected":no_animation,"root_only_rejected":root_only,"sample":result}))
	scene.free()
	quit(0 if rejected and no_animation and root_only and result.ok else 1)
