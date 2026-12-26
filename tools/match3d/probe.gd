extends SceneTree

# 仅供独立项目检查来源可信的本地 GLB，不会启动正式客户端。
func _initialize() -> void:
	call_deferred("run")

func run() -> void:
	var args := OS.get_cmdline_user_args()
	if args.size() != 1:
		print("请提供一个本地 GLB 路径")
		quit(2)
		return
	var model := load_model(args[0])
	if model == null:
		print("无法加载 GLB：", args[0])
		quit(1)
		return
	root.add_child(model)
	var result := inspect(model)
	print(JSON.stringify(result))
	model.free()
	quit(0 if result.ok else 1)

static func load_model(path:String) -> Node:
	if path.get_extension().to_lower() != "glb" or not FileAccess.file_exists(path):
		return null
	var doc := GLTFDocument.new()
	var state := GLTFState.new()
	if doc.append_from_file(path,state) != OK:
		return null
	return doc.generate_scene(state)

static func inspect(scene:Node) -> Dictionary:
	var rigs := {}
	var skins := 0
	var bones := 0
	for mesh:MeshInstance3D in scene.find_children("*","MeshInstance3D",true,false):
		if mesh.mesh == null or mesh.skin == null or mesh.skin.get_bind_count() == 0:
			continue
		var rig := mesh.get_node_or_null(mesh.skeleton) as Skeleton3D
		if rig == null or rig.get_bone_count() == 0:
			continue
		var mapped := {}
		for i in mesh.skin.get_bind_count():
			var bone := mesh.skin.get_bind_bone(i)
			if bone < 0:
				bone = rig.find_bone(mesh.skin.get_bind_name(i))
			if bone >= 0 and bone < rig.get_bone_count() and rig.get_bone_parent(bone) >= 0:
				mapped[bone] = true
		if mapped.is_empty():
			continue
		if not rigs.has(rig):
			rigs[rig] = {}
			bones += rig.get_bone_count()
		rigs[rig].merge(mapped)
		skins += 1
	var clips := []
	for player:AnimationPlayer in scene.find_children("*","AnimationPlayer",true,false):
		for name in player.get_animation_list():
			if name == "RESET":
				continue
			var length := player.get_animation(name).length
			if length <= 0 or rigs.is_empty():
				continue
			player.play(name,0)
			var start := {}
			var moving_bones := 0
			for step in 16:
				player.seek(length * step / 16.0,true)
				for rig:Skeleton3D in rigs:
					if step == 0:
						start[rig] = {}
					for index:int in rigs[rig]:
						if step > 0 and not start[rig].has(index):
							continue
						var pose := rig.get_bone_pose(index)
						if step == 0:
							start[rig][index] = pose
						elif not pose.is_equal_approx(start[rig][index]):
							start[rig].erase(index)
							moving_bones += 1
			player.stop()
			if moving_bones > 0:
				clips.append({"name":name,"seconds":length,"moving_bones":moving_bones})
	return {"ok":not clips.is_empty(),"bones":bones,"skins":skins,"clips":clips}
