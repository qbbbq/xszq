extends SceneTree

# Read-only integration check against an isolated server with approved portraits.
const Catalog=preload("res://portrait_catalog.gd")
const Sync=preload("res://portrait_sync.gd")

func _initialize():
	run.call_deferred()

func run():
	var net:=preload("res://network.gd").new()
	root.add_child(net)
	var service:=Sync.new()
	net.add_child(service)
	var login:=await net.send("login",{"username":OS.get_environment("PORTRAIT_TEST_USER"),"password":OS.get_environment("PORTRAIT_TEST_PASSWORD")})
	if not login.has("token"):
		printerr("请设置隔离服账号 PORTRAIT_TEST_USER 与 PORTRAIT_TEST_PASSWORD")
		quit(1)
		return
	net.token=login.token
	var snapshot:=await net.send("team")
	var files:={}
	for profile in snapshot.get("version_profiles",{}).values():
		if Catalog.is_sync(profile.get("portrait_file")):
			files[profile.portrait_file]=Catalog.texture_for(profile)
	var deadline:=Time.get_ticks_msec()+30000
	while (service.active or not service.pending.is_empty()) and Time.get_ticks_msec()<deadline:await process_frame
	if files.is_empty() or service.active or not service.retry_at.is_empty():
		printerr("未取得头像或下载失败")
		quit(1)
		return
	for key in files:
		var credits:=await service.credits(key)
		if credits.is_empty() or files[key].get_width()!=192:
			printerr("头像或署名读取失败：",key)
			quit(1)
			return
	print("PASS: 读取球队快照、同步头像并获取署名 ",files.size())
	quit()
