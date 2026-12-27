extends Node

# 本地发布资源与公开源码分开。只信任随客户端编译的索引，文件名不由接口拼接。
const GROUP:=&"club_card_art"
const INDEX:="res://card_art_index.json"
const ROOT:="https://football.whysss.cn/packages/"
const FALLBACK=preload("res://assets/portraits/face_default.png")
var manifest:Dictionary
var data:=PackedByteArray()
var waiting:Dictionary={}
var busy:=false
var retry_at:=0

func _ready():
	manifest=JSON.parse_string(FileAccess.get_file_as_string(INDEX))
	add_to_group(GROUP)
	if OS.has_feature("web") or OS.has_feature("android"):
		_start()

func _start():
	if busy or not data.is_empty() or Time.get_ticks_msec()<retry_at:return
	var path:String=manifest.file
	for local in ["res://"+path,"user://"+path]:
		if not FileAccess.file_exists(local):continue
		var f:=FileAccess.open(local,FileAccess.READ)
		if f and f.get_length()==int(manifest.size) and _accept(f.get_buffer(f.get_length())):return
	if not OS.has_feature("web") and not OS.has_feature("android"):return
	busy=true
	var request:=HTTPRequest.new()
	add_child(request)
	request.timeout=35
	request.accept_gzip=false
	request.max_redirects=0
	request.body_size_limit=int(manifest.size)
	if request.request(ROOT+path)==OK:
		var reply:Array=await request.request_completed
		if reply[0]==HTTPRequest.RESULT_SUCCESS and reply[1]==200 and _accept(reply[3]):
			var cache:=FileAccess.open("user://"+path,FileAccess.WRITE)
			if cache:cache.store_buffer(data)
	request.queue_free()
	busy=false
	retry_at=Time.get_ticks_msec()+10000
	if data.is_empty() and not waiting.is_empty():
		get_tree().create_timer(11).timeout.connect(_start,CONNECT_ONE_SHOT)

func _accept(bytes:PackedByteArray) -> bool:
	if bytes.size()!=int(manifest.size):return false
	var hash:=HashingContext.new()
	hash.start(HashingContext.HASH_SHA256)
	hash.update(bytes)
	if hash.finish().hex_encode()!=manifest.sha256:return false
	data=bytes
	for key in waiting:
		var image:=_decode(key)
		if image:waiting[key].set_image(image)
	waiting.clear()
	return true

func _decode(key:String) -> Image:
	var row:Array=manifest.files[key]
	var image:=Image.new()
	if image.load_webp_from_buffer(data.slice(int(row[0]),int(row[0]+row[1])))!=OK:return null
	if image.get_size()!=Vector2i(int(row[2]),int(row[3])):return null
	return image

func texture(key:String) -> Texture2D:
	if not manifest.files.has(key):return null
	if data.is_empty():_start()
	if not data.is_empty():
		var decoded:=_decode(key)
		if decoded:return ImageTexture.create_from_image(decoded)
	if not waiting.has(key):
		var row:Array=manifest.files[key]
		var placeholder:=FALLBACK.get_image() if key.begins_with("portraits/") else Image.create_empty(int(row[2]),int(row[3]),false,Image.FORMAT_RGBA8)
		if key.begins_with("portraits/"):placeholder.resize(int(row[2]),int(row[3]))
		else:placeholder.fill(Color("393d49"))
		waiting[key]=ImageTexture.create_from_image(placeholder)
	return waiting[key]

static func lookup(key:String) -> Texture2D:
	var tree:=Engine.get_main_loop() as SceneTree
	var store:=tree.get_first_node_in_group(GROUP) if tree else null
	return store.texture(key) if store else null