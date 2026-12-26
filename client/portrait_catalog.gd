extends RefCounted

const ROOT = "res://assets/portraits/"
const GROUP := &"portrait_catalog"
const FILE_CACHE := &"club_portrait_files"

static func is_sync(key:Variant) -> bool:
	if not key is String or key.length()!=73 or not key.begins_with("sync_") or not key.ends_with(".png"):return false
	for i in range(5,69):
		if not key[i] in "0123456789abcdef":return false
	return true

static func texture_for(profile:Dictionary) -> Texture2D:
	# Build paths from packaged resources, never from server-provided paths.
	var tree:=Engine.get_main_loop() as SceneTree
	var files:Dictionary=tree.get_meta(FILE_CACHE,{}) if tree else {}
	if files.is_empty():
		for file in ResourceLoader.list_directory(ROOT):
			if file.ends_with(".png"):files[file]=ROOT+file
		if tree:tree.set_meta(FILE_CACHE,files)
	var key=profile.get("portrait_file")
	if is_sync(key):
		var service:=tree.get_first_node_in_group(GROUP) if tree else null
		if service:return service.synced(key)
		key="face_default.png"
	return load(files[key]) as Texture2D if key is String and files.has(key) else null
