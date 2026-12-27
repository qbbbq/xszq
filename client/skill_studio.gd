extends Control

const Plan=preload("res://skill_plan.gd")
const Film=preload("res://skill_film.gd")
var film:=Film.new()
var browser
var last_packet:=""
var seq:=0
var playing:=false
var speed:=1.0

static func requested() -> bool:
	if not OS.has_feature("web"):return false
	var window=JavaScriptBridge.get_interface("window")
	return window!=null and "skill_studio=1" in str(window.location.search).trim_prefix("?").split("&")

func _ready():
	mouse_filter=MOUSE_FILTER_IGNORE
	add_child(film)
	if OS.has_feature("web"):
		browser=JavaScriptBridge.get_interface("window")
		browser.__skillStudioTime=0
		browser.__skillStudioReady=true

func apply_packet(raw:String) -> bool:
	if raw.length()>32768:return false
	var packet=JSON.parse_string(raw)
	if not packet is Dictionary or not Plan.number(packet.get("seq"),1,Plan.MAX_ID) or packet.seq==seq:return false
	if not packet.get("playing") is bool or packet.get("speed") not in [1.0,0.5] or not Plan.number(packet.get("seek_ms"),0,10000):return false
	if not Plan.length_ms(packet.get("plan")):return false
	seq=int(packet.seq)
	if film.plan!=packet.plan:
		var actor:=7 if packet.plan.trigger=="save" else (8 if packet.plan.trigger in ["intercept","mark"] else 6)
		film.start(packet.plan,actor,6 if actor>=7 else (3 if packet.plan.trigger=="pass" else 7))
	film.seek(packet.seek_ms)
	speed=packet.speed
	playing=packet.playing and film.cursor<film.duration
	return true

func _process(delta:float):
	if browser!=null:
		var raw=browser.__skillStudio
		if raw is String and raw!=last_packet:
			last_packet=raw
			if apply_packet(raw):delta=0
	if playing:
		film.seek(film.cursor+delta*1000*speed)
		playing=film.cursor<film.duration
	if browser!=null:browser.__skillStudioTime=roundi(film.cursor)
