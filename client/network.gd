extends Node

var token := ""
# 只在进程内保留。重新登录后由 GET 确认服务地址和账号，再取回未决请求。
var draw_intents:Dictionary
const DEFAULT_PORT := "18080"
const ONLINE_ADDRESS := "https://football.whysss.cn/v1/"
var address := ""

func _init() -> void:
	if OS.has_feature("football_online"):
		address = ONLINE_ADDRESS
		return
	# 启动器与客户端读取同一端口变量，默认使用不易被占用的本机端口。
	var port := OS.get_environment("CLUB_PORT")
	if not _valid_port(port):
		port = DEFAULT_PORT
	address = "http://127.0.0.1:%s/v1/" % port

static func _valid_port(value: String) -> bool:
	if not value.is_valid_int():
		return false
	var number := value.to_int()
	return number >= 1 and number <= 65535 and str(number) == value

func send(path: String, data: Dictionary = {}, key := "") -> Dictionary:
	var req := HTTPRequest.new()
	add_child(req)
	req.timeout = 8
	req.max_redirects = 0
	var headers := PackedStringArray(["Content-Type: application/json"])
	if token != "": headers.append("Authorization: Bearer " + token)
	if key != "": headers.append("Idempotency-Key: " + key)
	var method := HTTPClient.METHOD_GET if path in ["team","draw","quests","stamina","friendly/reward","cards/dismantle-batch/receipt"] or (path in ["lineup","tactics"] and data.is_empty()) else HTTPClient.METHOD_POST
	var url := address + path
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
	return decode_reply(path,reply)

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
		return {"error":"连接失败，请检查网络或稍后重试。" if address == ONLINE_ADDRESS else "连接失败，请检查本机服务是否已启动。", "status":0}
	if path in ["messages/read","messages/read-all","messages/delete-all"] and reply[1]==204 and reply[3].is_empty():return {}
	var json:=JSON.new()
	if json.parse(reply[3].get_string_from_utf8())!=OK or not json.data is Dictionary:
		return {"error":"服务器返回异常，请重试。", "status":reply[1] if reply[1]>=400 else 0}
	var parsed:Dictionary=json.data
	if reply[1] not in [200,201]:
		return {"error":parsed.get("error","请求失败"), "status":reply[1]}
	return parsed
