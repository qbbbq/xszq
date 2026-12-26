extends RefCounted

var app
var energy:=-1
var drinks:=0
var deadline_ms:=0
var retry_ms:=0
var last_second:=-1
var amount:Label
var clock:Label
var modal:Control
var revision:=0
var pending_id:=""
var drinks_before_use:=0
var submitting:=false
var unavailable:=false

func _init(host):
	app=host

func bind_labels(value:Label,recovery:Label):
	amount=value
	clock=recovery
	draw_state()

func draw_state():
	if not is_instance_valid(amount):return
	amount.text="--/20" if energy<0 else "%d/20"%energy
	last_second=-1
	if deadline_ms>0:
		show_time(Time.get_ticks_msec())
	elif energy>=20:
		clock.text="已满" if energy==20 else "超额"
	else:
		clock.text="未开放" if unavailable else "待同步"

func show_time(now:int):
	var left:=maxi(0,ceili((deadline_ms-now)/1000.0))
	if left==last_second:return
	last_second=left
	if is_instance_valid(clock):clock.text="%02d:%02d"%[floori(left/60.0),left%60]

func tick():
	if deadline_ms==0 and retry_ms==0:return
	var now:=Time.get_ticks_msec()
	if deadline_ms>0:show_time(now)
	if app.busy or submitting:return
	if (deadline_ms>0 and now>=deadline_ms) or (retry_ms>0 and now>=retry_ms):refresh()

func valid(reply:Dictionary) -> bool:
	if reply.has("error"):return false
	for key in ["energy","drinks","remaining_seconds"]:
		var n=reply.get(key)
		if not (n is int or n is float) or n<0 or n!=int(n):return false
	return reply.remaining_seconds<=900 and (reply.energy>=20)==(reply.remaining_seconds==0)

func apply_state(reply:Dictionary):
	energy=int(reply.energy)
	drinks=int(reply.drinks)
	deadline_ms=0 if energy>=20 else Time.get_ticks_msec()+int(reply.remaining_seconds)*1000
	retry_ms=0
	unavailable=false
	draw_state()

func refresh():
	if app.net.token.is_empty() or submitting:return
	# 手动同步或开赛后的查询可以取代尚未返回的计时查询。
	revision+=1
	var request:=revision
	deadline_ms=0
	retry_ms=0
	var reply:Dictionary=await app.net.send("stamina")
	if not is_instance_valid(app) or app.stamina!=self or request!=revision:return
	if valid(reply):
		# 体能可能自然恢复或被消耗；用提交前的库存核对，跨断线保留基准。
		if pending_id!="" and reply.drinks<drinks_before_use:
			pending_id=""
			if is_instance_valid(modal) and modal.get_child_count()>0:close()
		apply_state(reply)
		return
	var status:=int(reply.get("status",0))
	energy=-1
	drinks=0
	unavailable=status in [404,405]
	if status==0 or status>=500:retry_ms=Time.get_ticks_msec()+10000
	draw_state()
	if status==401:app.session_expired(reply.error)

func close():
	if is_instance_valid(modal):
		modal.get_parent().remove_child(modal)
		modal.queue_free()
		modal=null

func open(insufficient:=false):
	if app.busy or submitting or is_instance_valid(modal) or app.team.is_empty():return
	modal=Control.new()
	app.place(app.layer,modal,0,0,1280,720)
	if insufficient or energy<0:
		app.wait_for_server(true)
		await refresh()
		if not is_instance_valid(app):return
		app.wait_for_server(false)
		if app.stamina!=self or not is_instance_valid(modal) or not modal.is_inside_tree():return
	var title:="体能不足" if insufficient else "体能饮料"
	if energy<0:
		app.dialog(title,"体能接口未开放，请更新服务端。" if unavailable else "体能同步失败，请稍后重试。","知道了",close,"",Callable(),modal)
	elif pending_id!="":
		retry_dialog()
	elif drinks==0:
		app.dialog(title,"剩余 0 瓶饮料。体能不足 20 点时，每 15 分钟恢复 1 点。","知道了",close,"",Callable(),modal)
	else:
		app.dialog(title,"剩余 %d 瓶饮料。使用 1 瓶增加 5 点体能，可超过 20 点。"%drinks,"使用饮料",drink,"取消",close,modal)

func retry_dialog():
	app.dialog("饮料使用结果未确认","重试只核对本次使用，不会重复扣除饮料。","重试原操作",drink,"稍后再试",defer_drink,modal)

func defer_drink():
	close()
	refresh()

func drink():
	if submitting or app.busy or not is_instance_valid(modal) or app.stamina!=self:return
	if pending_id=="":
		pending_id=Crypto.new().generate_random_bytes(16).hex_encode()
		drinks_before_use=drinks
	submitting=true
	revision+=1
	app.wait_for_server(true)
	var reply:Dictionary=await app.net.send("stamina/drink",{"request_id":pending_id})
	if not is_instance_valid(app) or app.stamina!=self:return
	submitting=false
	app.wait_for_server(false)
	if valid(reply):
		pending_id=""
		apply_state(reply)
		close()
		app.toast("已使用 1 瓶饮料，当前体能 %d/20"%energy)
		return
	var status:=int(reply.get("status",0))
	if status==0 or status>=500:
		retry_dialog()
		return
	pending_id=""
	close()
	if status==401:
		app.session_expired(reply.error)
		return
	app.toast("饮料接口未开放，请更新服务端" if status in [404,405] else "饮料使用失败，正在同步余量",false)
	refresh()
