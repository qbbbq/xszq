extends SceneTree

const Catalog = preload("res://portrait_catalog.gd")
const Sync = preload("res://portrait_sync.gd")
const Music = preload("res://music.gd")
const Card = preload("res://web_player_card.gd")
var server:=TCPServer.new()
var peer:StreamPeerTCP
var header:=""
var requests:=[]
var png:PackedByteArray
var failures:=0
var refreshed:=false

func check(ok:bool,message:String):
	if not ok:
		failures+=1
		printerr("FAIL: ",message)

func _initialize():
	run.call_deferred()

func _process(_delta:float) -> bool:
	if not peer and server.is_connection_available():peer=server.take_connection()
	if not peer:return false
	peer.poll()
	header+=peer.get_string(peer.get_available_bytes())
	if not header.contains("\r\n\r\n"):return false
	check(not header.to_lower().contains("authorization:"),"public request without credentials")
	requests.append(header.get_slice("\r\n",0))
	var body:=png
	if header.begins_with("GET /v1/portrait-credits/"):
		body=JSON.stringify({"source":"https://example.org/photo","author":"Test Author","license":"CC BY"}).to_utf8_buffer()
	elif header.begins_with("GET /v1/portraits/sync_ffff"):body="invalid".to_utf8_buffer()
	peer.put_data(("HTTP/1.1 200 OK\r\nContent-Length: %d\r\nConnection: close\r\n\r\n"%body.size()).to_utf8_buffer()+body)
	peer.disconnect_from_host()
	peer=null
	header=""
	return false

func run():
	if server.listen(0,"127.0.0.1")!=OK:
		quit(1)
		return
	var key:="sync_ab"+str(Time.get_ticks_usec()).sha256_text().left(62)+".png"
	var profile:={"portrait_file":key}
	check(Catalog.texture_for(profile)==load("res://assets/portraits/face_default.png"),"offline default")
	var app:=preload("res://main.gd").new()
	app.music_settings_path=""
	# 禁用设置文件不会关闭默认播放，在音乐节点就绪前禁用它。
	app.child_entered_tree.connect(func(child):
		if child is Music:child.enabled=false)
	app.net.address="http://127.0.0.1:%d/v1/"%server.get_local_port()
	root.add_child(app)
	app.net.token="never-send"
	var service:=get_first_node_in_group(Catalog.GROUP) as Sync
	for bad in [key+"\n",key+"?x",key.to_upper(),key.replace("ab","Az"),"../"+key,key.substr(1),key.replace("ab","..")]:
		check(Catalog.texture_for({"portrait_file":bad})==null,"unsafe key rejected")
	var image:=Image.create(192,192,false,Image.FORMAT_RGBA8)
	image.fill(Color.RED)
	png=image.save_png_to_buffer()
	check(Sync.decode(Image.create(192,191,false,Image.FORMAT_RGBA8).save_png_to_buffer())==null,"reject wrong dimensions")
	var dir:="user://portraits/"+app.net.address.sha256_text()
	var path:=dir+"/"+key
	DirAccess.make_dir_recursive_absolute(dir)
	var file:=FileAccess.open(path,FileAccess.WRITE)
	file.store_string("broken")
	file.close()
	var version:={"id":7,"name":"Test","position":"GK","quality":1,"code":"base"}
	app.team={"players":[{"id":9,"version_id":7}],"versions":[version],"cards":[],"version_profiles":{"7":profile}}
	var match_view:=preload("res://practice.gd").new()
	match_view.app=app
	match_view.report={"players":[{"id":9,"name":"Test"}]}
	check(match_view.actor_profile(0)==profile,"resolve match instance to version")
	match_view.free()
	var shared:Texture2D
	for mini in [false,true]:
		var card:=Card.new()
		root.add_child(card)
		card.render(version,profile,mini)
		var photo:=card.find_child("PlayerPortrait7",true,false) as TextureRect
		if shared:check(photo.texture==shared,"mini and large share placeholder")
		shared=photo.texture
	check(shared!=null and service.active==1,"single pending request")
	shared.changed.connect(func():refreshed=true)
	var deadline:=Time.get_ticks_msec()+4000
	while service.active and Time.get_ticks_msec()<deadline:await process_frame
	check(shared==Catalog.texture_for(profile) and refreshed,"existing cards refreshed")
	# The dummy renderer does not implement texture replacement readback.
	if DisplayServer.get_name()!="headless":
		check(shared.get_image().get_pixel(0,0)==Color.RED,"uploaded pixels replaced placeholder")
	check(FileAccess.get_file_as_bytes(path)==png,"valid PNG persisted")
	service.textures.clear()
	check(Catalog.texture_for(profile).get_image().get_pixel(0,0)==Color.RED and service.active==0,"disk reuse")
	var album:=preload("res://album.gd").new()
	album.render(app)
	album.detail(version)
	album.find_child("PortraitCredits",true,false).pressed.emit()
	var body:=album.find_children("*","TextEdit",true,false)[0] as TextEdit
	deadline=Time.get_ticks_msec()+4000
	while not body.text.contains("Test Author") and Time.get_ticks_msec()<deadline:await process_frame
	check(body.text.contains("CC BY") and body.text.contains("https://example.org/photo"),"credits dialog")
	check(requests==["GET /v1/portraits/"+key+" HTTP/1.1","GET /v1/portrait-credits/"+key+" HTTP/1.1"],"exact public endpoints")
	var bad_key:="sync_"+"f".repeat(64)+".png"
	var fallback:=service.synced(bad_key)
	deadline=Time.get_ticks_msec()+4000
	while service.active and Time.get_ticks_msec()<deadline:await process_frame
	check(service.synced(bad_key)==fallback and service.active==0 and not FileAccess.file_exists(dir+"/"+bad_key),"bad response not cached; retry throttled")
	DirAccess.remove_absolute(path)
	DirAccess.remove_absolute(dir)
	server.stop()
	if failures==0:print("PASS: portrait sync, cards, match mapping, disk cache, fallback and credits")
	quit(int(failures>0))
