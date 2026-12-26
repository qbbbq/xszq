extends SceneTree

# godot --headless --path client --script ../tools/friendly_assets.gd
func _initialize():
	var source:=ProjectSettings.globalize_path("res://").path_join("../.superpowers/brainstorm/friendly-1222/content/")
	for key in ["amber","platinum","slate","silhouette","check","pack-green","pack-blue","pack-purple","pack-star","pack-veteran"]:
		var asset:Resource
		if key in ["amber","platinum"]:
			asset=AudioStreamWAV.load_from_file(source+key+".wav")
		else:
			var img:=Image.load_from_file(source+key+".png")
			if img:asset=ImageTexture.create_from_image(img)
		if not asset or ResourceSaver.save(asset,"res://assets/friendly_"+key+".res",ResourceSaver.FLAG_COMPRESS)!=OK:
			quit(1)
			return
		print(key," ",asset.get_length() if asset is AudioStreamWAV else asset.get_size())
	quit()
