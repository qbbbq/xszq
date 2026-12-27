extends Node

var token := ""
# 只在进程内保留。重新登录后由 GET 确认服务地址和账号，再取回未决请求。
var draw_intents:Dictionary
const DEFAULT_PORT := "18080"
const ONLINE_ADDRESS := "https://football.whysss.cn/v1/"
var address := ""

var catalog:Dictionary={}
var servers:Dictionary={}

func server_list() -> Dictionary:
	if servers.is_empty():
		if OS.has_feature("football_usb_trial"):
			servers["USB 试玩（临时服）"]=address
			return servers
		if address!=ONLINE_ADDRESS and "--local-trial" in OS.get_cmdline_user_args():
			servers["临时试玩（退出清档）"]=address
			return servers
		if address!=ONLINE_ADDRESS:servers["本机体验服"]=address
		servers["正式服"]=ONLINE_ADDRESS
		var extra=ProjectSettings.get_setting("football/servers",{})
		if extra is Dictionary:
			for label in extra:
				var url:=str(extra[label])
				if url.begins_with("https://") and url.ends_with("/v1/") and not servers.has(label) and not servers.values().has(url):servers[label]=url
	return servers

func _enter_tree() -> void:
	# Preserve an explicit endpoint supplied by an isolated test before mounting.
	if not address.is_empty():return
	if OS.has_feature("football_usb_trial"):
		address="http://127.0.0.1:18080/v1/"
		return
	if OS.has_feature("football_online") or OS.has_feature("web"):
		address=ONLINE_ADDRESS
		return
	# 启动器与客户端读取同一端口变量，默认使用不易被占用的本机端口。
	var port := OS.get_environment("CLUB_PORT")
	if not _valid_port(port):
		port = DEFAULT_PORT
	address="http://127.0.0.1:%s/v1/" % port

func _valid_port(value: String) -> bool:
	if not value.is_valid_int():
		return false
	var number := value.to_int()
	return number >= 1 and number <= 65535 and str(number) == value

func send(path: String, data: Dictionary = {}, key := "") -> Dictionary:
	var req := HTTPRequest.new()
	add_child(req)
	# Web Fetch 已经解压响应，但仍可能保留 Content-Encoding。不要让 Godot 再解压一次。
	if OS.has_feature("web"):req.accept_gzip=false
	req.timeout = 8
	req.max_redirects = 0
	var headers := PackedStringArray(["Content-Type: application/json"])
	if token != "": headers.append("Authorization: Bearer " + token)
	if key != "": headers.append("Idempotency-Key: " + key)
	var method := HTTPClient.METHOD_GET if path in ["skill-animations","team","draw","quests","stamina","friendly/reward","cards/dismantle-batch/receipt"] or (path in ["lineup","tactics"] and data.is_empty()) else HTTPClient.METHOD_POST
	var base:=address
	var session:=token
	var cached:=catalog
	var url := address + path
	if path in ["team","actions","contests/start"]:
		url+="?snapshot=1"
		if cached.get("session")==session and cached.get("base")==base:url+="&catalog="+str(cached.tag).uri_encode()
	if path in ["wallet","nations","nations/history","nations/replay","exchange/rules","exchange/listings","exchange/shop","exchange/mine","exchange/history"]:
		method = HTTPClient.METHOD_GET
		var parts := PackedStringArray()
		var fields:Array=["currency", "type", "page", "page_size"] if path=="wallet" else data.keys()
		for field in fields:
			if data.has(field):
				parts.append("%s=%s" % [field, str(data[field]).uri_encode()])
		if not parts.is_empty(): url += "?" + "&".join(parts)
	var err := req.request(url, headers, method, "" if method==HTTPClient.METHOD_GET else JSON.stringify(data))
	if err != OK:
		req.queue_free()
		return {"error":"无法发起连接，请检查网络。", "status":0}
	var reply: Array = await req.request_completed
	req.queue_free()
	var result:=decode_reply(path,reply)
	if path in ["team","actions","contests/start"] and token==session and address==base:
		var state:Dictionary=result if path=="team" else result.get("team_snapshot",{})
		if state.has("reuse_catalog"):
			if state.reuse_catalog!=cached.get("tag") or not cached.has("versions"):
				if path=="contests/start":
					result.erase("team_snapshot")
					return result
				return {"error":"球员资料已过期，请重新加载。","status":0}
			state.erase("reuse_catalog")
			state.versions=cached.versions
			state.version_profiles=cached.profiles
		elif state.has("catalog_tag") and state.has("versions") and state.has("version_profiles"):
			catalog={"tag":state.catalog_tag,"versions":state.versions,"profiles":state.version_profiles,"session":session,"base":base}
			state.erase("catalog_tag")
	return result

# 等待响应的协程随网络节点存活，关窗或换账号后不再回调旧页面。
func quest_request(path:String,data:Dictionary,key:String,callback:Callable):
	var session:=token
	var reply:=await send(path,data,key)
	if session==token and callback.is_valid() and callback.get_object().is_inside_tree():callback.call(reply)

func message_request(path:String,data:Dictionary,callback:Callable):
	var session:=token
	var reply:=await send(path,data)
	if token==session and callback.is_valid() and callback.get_object().is_inside_tree():
		callback.call(reply)

func decode_reply(path:String,reply:Array) -> Dictionary:
	if reply[0] != HTTPRequest.RESULT_SUCCESS:
		return {"error":"连接失败，请检查网络或稍后重试。" if address.begins_with("https://") else "连接失败，请检查本机服务是否已启动。", "status":0}
	if path in ["messages/read","messages/read-all","messages/delete-all"] and reply[1]==204 and reply[3].is_empty():return {}
	var json:=JSON.new()
	if json.parse(reply[3].get_string_from_utf8())!=OK or not json.data is Dictionary:
		return {"error":"服务器返回异常，请重试。", "status":reply[1] if reply[1]>=400 else 0}
	var parsed:Dictionary=json.data
	if reply[1] not in [200,201]:
		return {"error":parsed.get("error","请求失败"), "status":reply[1]}
	return parsed