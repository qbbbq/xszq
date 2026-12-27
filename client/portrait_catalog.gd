extends RefCounted

const ROOT = "res://assets/portraits/"
const GROUP := &"portrait_catalog"
const RECENT_CACHE := &"club_recent_portraits"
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
		# Reading hundreds of individual import remaps stalls the first open in
		# a source checkout. List exact imported filenames in one directory read.
		if OS.has_feature("editor"):
			for entry in DirAccess.get_files_at(ROOT):
				if entry.ends_with(".png.import"):
					var file:=entry.trim_suffix(".import")
					files[file]=ROOT+file
		else:
			for file in ResourceLoader.list_directory(ROOT):
				if file.ends_with(".png"):files[file]=ROOT+file
		if tree:tree.set_meta(FILE_CACHE,files)
	var key=profile.get("portrait_file")
	# 原目录中未绑定照片的版本用稳定的原创插画，不借用其他球员的照片。
	if key is String and key=="face_default.png" and (OS.has_feature("web") or OS.has_feature("android")):
		var source=str(profile.get("source_id",""))
		if source!="" and tree:
			var faces:Dictionary=tree.get_meta(&"club_illustrations",{})
			if not faces.has(source):
				if faces.size()>=48:faces.erase(faces.keys()[0])
				faces[source]=preload("res://assets/portraits/bot_avatar.gd").texture(source.hash())
				tree.set_meta(&"club_illustrations",faces)
			if faces[source]:return faces[source]
	if is_sync(key):
		var service:=tree.get_first_node_in_group(GROUP) if tree else null
		if service:return service.synced(key)
		key="face_default.png"
	if not key is String:return null
	# Keep the most recent two pages, never retaining per-account synced portraits.
	if not tree:return load(files[key]) as Texture2D if files.has(key) else null
	var recent:Dictionary=tree.get_meta(RECENT_CACHE,{})
	var texture:Texture2D=recent.get(key)
	if texture:recent.erase(key)
	else:
		texture=load(files[key]) as Texture2D if files.has(key) else preload("res://card_art.gd").lookup("portraits/"+key)
		if not texture:return null
		if recent.size()>=36:recent.erase(recent.keys()[0])
	recent[key]=texture
	if not tree.has_meta(RECENT_CACHE):tree.set_meta(RECENT_CACHE,recent)
	return texture
