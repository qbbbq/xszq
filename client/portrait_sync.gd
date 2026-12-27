extends Node

const Catalog = preload("res://portrait_catalog.gd")
const LIMIT := 512 * 1024
var textures := {}
var pending := {}
var retry_at := {}
var active := 0

func _ready():
	add_to_group(Catalog.GROUP)

static func decode(data:PackedByteArray) -> Image:
	# Check IHDR before allocating the decoded image, including for disk hits.
	if data.size()<45 or data.size()>LIMIT or data.slice(0,24).hex_encode()!="89504e470d0a1a0a0000000d49484452000000c0000000c0":return null
	var image:=Image.new()
	if image.load_png_from_buffer(data)!=OK or image.get_size()!=Vector2i(192,192):return null
	return image

func synced(key:String) -> Texture2D:
	if not Catalog.is_sync(key):return null
	var base:String=get_parent().address
	var path:="user://portraits/"+base.sha256_text()+"/"+key
	var texture:ImageTexture=textures.get(path)
	if not texture:
		var image:Image
		if FileAccess.file_exists(path):
			var file:=FileAccess.open(path,FileAccess.READ)
			if file and file.get_length()<=LIMIT:image=decode(file.get_buffer(file.get_length()))
		if image:
			texture=ImageTexture.create_from_image(image)
			textures[path]=texture
			return texture
		var fallback:=preload("res://assets/portraits/face_default.png").get_image()
		fallback.resize(192,192)
		texture=ImageTexture.create_from_image(fallback)
		textures[path]=texture
	elif not retry_at.has(path) or Time.get_ticks_msec()<retry_at[path]:return texture
	retry_at.erase(path)
	pending[path]=base+"portraits/"+key
	pump()
	return texture

func pump():
	while active<4 and not pending.is_empty():
		var path:String=pending.keys()[0]
		var url:String=pending[path]
		pending.erase(path)
		active+=1
		download(path,url)

func download(path:String,url:String):
	var data:=await fetch(url,LIMIT)
	var image:=decode(data)
	if image:
		# All cards and cropped AtlasTextures keep the same resource.
		textures[path].set_image(image)
		if DirAccess.make_dir_recursive_absolute(path.get_base_dir())==OK:
			var file:=FileAccess.open(path,FileAccess.WRITE)
			if file:file.store_buffer(data)
	else:retry_at[path]=Time.get_ticks_msec()+30000
	active-=1
	pump.call_deferred()

func fetch(url:String,limit:int) -> PackedByteArray:
	var req:=HTTPRequest.new()
	add_child(req)
	# Web Fetch 已经解压响应，但仍可能保留 Content-Encoding。不要让 Godot 再解压一次。
	if OS.has_feature("web"):req.accept_gzip=false
	req.timeout=8
	req.max_redirects=0
	req.body_size_limit=limit
	var data:=PackedByteArray()
	if req.request(url)==OK:
		var reply:Array=await req.request_completed
		if reply[0]==HTTPRequest.RESULT_SUCCESS and reply[1]==200:data=reply[3]
	req.queue_free()
	return data

func credits(key:String) -> Dictionary:
	if not Catalog.is_sync(key):return {}
	var data:=await fetch(get_parent().address+"portrait-credits/"+key,16384)
	var json:=JSON.new()
	if json.parse(data.get_string_from_utf8())!=OK or not json.data is Dictionary:return {}
	for field in ["source","author","license"]:
		if not json.data.get(field) is String:return {}
	return json.data
