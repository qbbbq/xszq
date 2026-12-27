extends "res://tests/wallet.gd"

func inbox_page(n:=1) -> Dictionary:
	var rows:=[]
	for id in (range(2,12) if n==1 else [1]):
		rows.append({"id":id,"category":["wallet","match","announcement"][id%3],"created_at":1790000000000+id*1000,
			"title":"通知 %d"%id,"body":"正文内容\n".repeat(100) if id==11 else "短文","read":id!=11,"read_at":0})
	return {"page":n,"page_size":10,"total":11,"items":rows,"unread":1}

func settle():
	for i in 5:await process_frame

# 行、重试和关闭按钮可能在松开时被销毁，必须在按下前验证命中对象。
func press(scope:Node,title:String) -> bool:
	var target:=find_button(scope,title)
	if not target or target.disabled:
		check(false,"按钮不存在或不可用："+title)
		return false
	var motion:=InputEventMouseMotion.new()
	motion.position=target.get_global_rect().get_center()
	root.push_input(motion,true)
	await process_frame
	var hovered:=root.gui_get_hovered_control()
	if hovered!=target:
		check(false,"鼠标未命中 %s，实际命中 %s"%[title,hovered])
		return false
	for down in [true,false]:
		var event:=InputEventMouseButton.new()
		event.position=motion.position
		event.button_index=MOUSE_BUTTON_LEFT
		event.pressed=down
		root.push_input(event,true)
		await process_frame
	if title=="关闭收件箱":check(not ui.layer.has_node("Inbox"),"鼠标点击未关闭收件箱")
	return true

func check_reopen(switch_session:bool,slow_list:=false):
	var pending:=Gate.new()
	var updated:=inbox_page()
	updated.items.back().read=true
	updated.unread=0
	net.queue=[{"reply":inbox_page()},{"gate":pending,"reply":{}},{"reply":inbox_page()},{"reply":updated}]
	var page_gate:=Gate.new()
	if slow_list:
		net.queue[2].gate=page_gate
		net.queue.append({"reply":updated})
	await press(ui.page,"邮件")
	await settle()
	await press(ui.layer,"通知 11")
	await press(ui.layer,"关闭收件箱")
	if switch_session:
		ui.login_screen()
		net.token="other"
		ui.team=team_with({"films":1})
		ui.show_tab(0)
	await press(ui.page,"邮件")
	await settle()
	var inbox=ui.layer.get_node("Inbox")
	var badge=ui.page.find_child("HomeUnread",true,false)
	if slow_list:
		pending.finished.emit()
		await settle()
		page_gate.finished.emit()
		await settle()
		check(not inbox.loading and inbox.rows.size()==10 and inbox.rows[0].read and not badge.visible,"重开列表晚于已读返回时须重新拉取，不能恢复未读")
		await press(ui.layer,"关闭收件箱")
		return
	check(not inbox.rows[0].read and badge.visible,"重开列表先返回未读快照")
	await press(ui.layer,"通知 10")
	var count:int=net.requests.size()
	pending.finished.emit()
	await settle()
	if switch_session:
		check(net.requests.size()==count and badge.visible and not inbox.rows[0].read and ui.team.unread_messages==1,"旧账号已读不得刷新新会话同 ID 消息")
	else:
		check(inbox.rows[0].read and not badge.visible and ui.team.unread_messages==0,"重开后旧已读成功须同步消息行与红点")
		check(net.requests.slice(count)==[["messages",{"page":1}]],"已读完成后重新核对服务端未读数")
	check(inbox.selected==1 and ui.layer.find_child("MessageBody",true,false).text=="短文","不改变重开后选中的其他详情")
	await press(ui.layer,"关闭收件箱")

func check_bulk(empty_page:Dictionary):
	var first:=inbox_page()
	first.through_id=11
	var last:=inbox_page(2)
	last.through_id=11
	var fresh:=last.duplicate(true)
	fresh.through_id=12
	fresh.total=12
	fresh.items.append(first.items.front())
	var pending:=Gate.new()
	net.queue=[{"reply":first},{"reply":last},{"gate":pending,"reply":{}},{"reply":fresh}]
	await press(ui.page,"邮件")
	await settle()
	var inbox=ui.layer.get_node("Inbox")
	await press(inbox,"下一页")
	await settle()
	await press(inbox,"通知 1")
	var start:int=net.requests.size()
	if not await press(inbox,"全部已读"):
		await press(inbox,"关闭收件箱")
		return
	check(find_button(inbox,"全部已读").name=="MessageReadAll" and find_button(inbox,"全部删除").disabled,"提交期间禁止重复操作")
	find_button(inbox,"全部已读").pressed.emit()
	pending.finished.emit()
	await settle()
	check(net.requests.slice(start)==[["messages/read-all",{"through_id":11}],["messages",{"page":2}]],"跨页已读仅提交一次并回读原页")
	check(inbox.selected==1 and inbox.rows[inbox.selected].id==1 and inbox.find_child("MessageBody",true,false)!=null and ui.team.unread_messages==1,"按编号恢复详情并保留新增未读")
	start=net.requests.size()
	await press(inbox,"全部删除")
	check(has_label(inbox,"确定删除全部消息吗？删除后将无法恢复。") and find_button(inbox,"全部删除").name=="MessageDeleteAll","删除须确认")
	for title in ["全部删除","全部已读","上一页","通知 1"]:
		var target:=find_button(inbox,title)
		check(target.disabled,"确认期间禁用"+title)
		target.pressed.emit()
	check(find_button(inbox,"取消").name=="MessageDeleteCancel" and find_button(inbox,"确定").name=="MessageDeleteConfirm","确认框按钮")
	await press(inbox,"取消")
	check(net.requests.size()==start and inbox.selected==1 and not find_button(inbox,"确定"),"取消不提交且无重复确认框")
	var newer:=first.duplicate(true)
	newer.through_id=13
	var survivor:=newer.duplicate(true)
	survivor.items=[survivor.items.back()]
	survivor.items[0].id=13
	survivor.total=1
	net.queue=[{"reply":{"error":"断线","status":0}},{"reply":newer},{"reply":{}},{"reply":survivor}]
	await press(inbox,"全部删除")
	await press(inbox,"确定")
	await settle()
	check(ui.team.unread_messages==1 and inbox.selected==-1 and has_label(inbox,"删除结果未确认，请重试"),"断线回查不假报成功")
	await press(inbox,"全部删除")
	await press(inbox,"确定")
	await settle()
	check(net.requests.slice(start)==[["messages/delete-all",{"through_id":12}],["messages",{"page":1}],["messages/delete-all",{"through_id":12}],["messages",{"page":1}]],"删除重试不扩大范围")
	check(inbox.rows.size()==1 and inbox.rows[0].id==13 and ui.page.find_child("HomeUnread",true,false).visible,"删除成功后保留新消息和红点")
	var read_page:=survivor.duplicate(true)
	read_page.unread=0
	read_page.items[0].read=true
	net.queue=[{"reply":{}},{"reply":read_page},{"reply":{}},{"reply":empty_page}]
	await press(inbox,"全部已读")
	await settle()
	check(find_button(inbox,"全部已读").disabled and not find_button(inbox,"全部删除").disabled,"全已读仍可删除")
	await press(inbox,"全部删除")
	await press(inbox,"关闭")
	check(net.queue.size()==2,"关闭确认不提交")
	await press(inbox,"全部删除")
	await press(inbox,"确定")
	await settle()
	check(net.requests[-2]==["messages/delete-all",{"through_id":13}],"新操作使用最新范围")
	check(has_label(inbox,"暂无消息") and find_button(inbox,"全部删除").disabled and find_button(inbox,"全部已读").disabled,"清空后禁用")
	await press(inbox,"关闭收件箱")
	for reopen in [false,true]:
		pending=Gate.new()
		net.queue=[{"reply":first},{"gate":pending,"reply":{}},{"reply":newer if reopen else empty_page}]
		await press(ui.page,"邮件")
		await settle()
		await press(ui.layer,"全部已读")
		await press(ui.layer,"关闭收件箱")
		if reopen:await press(ui.page,"邮件")
		await settle()
		pending.finished.emit()
		await settle()
		check(net.queue.is_empty() and ui.team.unread_messages==int(reopen),"关窗只查红点，重开后忽略旧结果")
		if reopen:await press(ui.layer,"关闭收件箱")

func check_bulk_refresh(empty_page:Dictionary):
	var first:=inbox_page()
	first.total=20
	first.through_id=20
	var second:=first.duplicate(true)
	second.page=2
	for item in first.items:
		item.id+=9
		item.created_at+=9000
		item.title="通知 %d"%item.id
	for item in second.items:
		item.id-=1
		item.created_at-=1000
		item.title="通知 %d"%item.id
		item.read=true
	second.items.front().body="原详情"
	var shifted:=second.duplicate(true)
	shifted.items.pop_front()
	shifted.items.append(first.items.front())
	shifted.total=21
	shifted.through_id=21
	net.queue=[{"reply":first},{"reply":second},{"reply":{}},{"reply":shifted}]
	await press(ui.page,"邮件")
	await settle()
	var inbox=ui.layer.get_node("Inbox")
	await press(inbox,"下一页")
	await settle()
	await press(inbox,"通知 1")
	var start:int=net.requests.size()
	await press(inbox,"全部已读")
	await settle()
	var body=inbox.find_child("MessageBody",true,false)
	check(inbox.current==2 and inbox.pages==3 and inbox.selected==-1 and body and body.text=="原详情","新增消息挤走末行后留在第二页并保留原详情，不选错行")
	check(net.requests.slice(start)==[["messages/read-all",{"through_id":20}],["messages",{"page":2}]],"详情跨页不追加请求")
	await press(inbox,"关闭收件箱")
	for reopen in [false,true]:
		var gate:=Gate.new()
		net.queue=[{"reply":first},{"reply":{}},{"gate":gate,"reply":empty_page}]
		await press(ui.page,"邮件")
		await settle()
		start=net.requests.size()
		await press(ui.layer,"全部删除")
		await press(ui.layer,"确定")
		await settle()
		check(net.queue.is_empty(),"关窗前已开始回读")
		await press(ui.layer,"关闭收件箱")
		if reopen:
			net.queue=[{"reply":first}]
			await press(ui.page,"邮件")
			await settle()
		gate.finished.emit()
		await settle()
		check(ui.team.unread_messages==int(reopen) and ui.page.find_child("HomeUnread",true,false).visible==reopen,"回读期间关窗刷新红点，重开后忽略旧回读")
		check(net.requests.size()==start+2+int(reopen),"关窗不重复回读")
		if reopen:await press(ui.layer,"关闭收件箱")
	var newer:=first.duplicate(true)
	newer.through_id=21
	newer.unread=2
	for status in [502,504]:
		net.queue=[{"reply":first},{"reply":{"error":"网关异常","status":status}},{"reply":newer}]
		await press(ui.page,"邮件")
		await settle()
		start=net.requests.size()
		await press(ui.layer,"全部已读")
		await settle()
		check(ui.team.unread_messages==2 and net.requests.size()==start+2,"%d 须先回读"%status)
		net.queue=[{"reply":{}},{"reply":newer}]
		await press(ui.layer,"全部已读")
		await settle()
		check(net.requests[-2]==["messages/read-all",{"through_id":20}],"%d 重试保持原上界"%status)
		await press(ui.layer,"关闭收件箱")

func run():
	ui=load("res://main.tscn").instantiate()
	ui.music_settings_path=""
	ui.net.free()
	net=OfflineNetwork.new()
	ui.net=net
	root.add_child(ui)
	var music=ui.music.player
	var empty:=[HTTPRequest.RESULT_SUCCESS,204,[],PackedByteArray()]
	for path in ["messages/read","messages/read-all","messages/delete-all"]:
		check(net.decode_reply(path,empty)=={},path+" 应接受 204")
	check(net.decode_reply("messages",empty).has("error"),"列表不允许 204")
	var team:=team_with({"films":1})
	team.unread_messages=1
	net.queue=[{"reply":{"token":"offline"}},{"reply":team},{"reply":{"energy":20,"remaining_seconds":0,"drinks":1}},
		{"reply":{"items":[],"total":0}},{"reply":{"state":"idle","vouchers":0}}]
	await ui.sign_in({"username":"offline","password":"offline"})
	await settle()
	check(ui.page.find_child("HomeUnread",true,false).visible,"登录红点")
	ui.manager_page=0
	net.requests.clear()
	net.queue=[{"reply":team},{"reply":{"energy":20,"remaining_seconds":0,"drinks":1}}]
	await ui.refresh()
	var dot=ui.page.find_child("HomeUnread",true,false)
	check(dot.visible and net.requests==[["team",{}],["stamina",{}]],"同步直接使用球队未读数")
	var empty_page:={"items":[],"page":1,"page_size":10,"total":0,"unread":0}
	net.queue=[{"reply":{"error":"断线","status":0}},{"reply":inbox_page()}]
	await click_point(ui.page.find_child("HomeEnvelope",true,false).get_global_rect().get_center())
	await settle()
	if not await press(ui.layer,"重试"):
		await finish()
		return
	await settle()
	check(net.requests.slice(2)==[["messages",{"page":1}],["messages",{"page":1}]],"打开和重试不自动阅读")
	var rows=ui.layer.find_children("MessageRow*","Button",true,false)
	check(rows.size()==10 and rows[0].tooltip_text=="通知 11" and not ui.layer.find_child("MessageBody",true,false),"最新在前且初始不展开")
	check(find_button(ui.layer,"上一页").disabled,"首页边界")
	for title in ["全部已读","全部删除"]:
		check(find_button(ui.layer,title)!=null and find_button(ui.layer,title).disabled,"旧服禁用"+title)
	var delayed:=Gate.new()
	net.queue=[{"reply":{"error":"失败","status":500}},{"reply":{}},{"gate":delayed,"reply":inbox_page()}]
	await press(ui.layer,"通知 11")
	await settle()
	var body=ui.layer.find_child("MessageBody",true,false)
	check(body is RichTextLabel and body.get_v_scroll_bar().max_value>body.size.y and dot.visible,"长文可滚，失败不消红点")
	await press(ui.layer,"重试已读")
	await settle()
	check(net.requests.slice(4,6)==[["messages/read",{"id":11}],["messages/read",{"id":11}]] and not dot.visible,"点选后提交并刷新红点")
	var shots:=OS.get_environment("CLUB_WIDE_SHOTS")
	if shots!="":
		await RenderingServer.frame_post_draw
		check(root.get_texture().get_image().save_png(shots.path_join("inbox.png"))==OK,"收件箱截图")
	var last:=inbox_page(2)
	last.unread=0
	net.queue=[{"reply":last}]
	await press(ui.layer,"下一页")
	await settle()
	delayed.finished.emit()
	await settle()
	check(not dot.visible,"翻页后迟到的未读回查不得覆盖新页")
	check(net.requests.back()==["messages",{"page":2}] and find_button(ui.layer,"下一页").disabled and has_label(ui.layer,"通知 1"),"末页边界")
	var gate:=Gate.new()
	net.queue=[{"gate":gate,"reply":{"status":401,"error":"旧请求"}},{"reply":empty_page}]
	await press(ui.layer,"上一页")
	check(net.requests.back()==["messages",{"page":1}] and ui.layer.get_node("Inbox").loading,"鼠标点击上一页请求首页")
	await press(ui.layer,"关闭收件箱")
	await press(ui.page,"邮件")
	gate.finished.emit()
	await settle()
	check(has_label(ui.layer,"暂无消息") and net.token=="offline","关闭重开后旧请求不干扰空态")
	await press(ui.layer,"关闭收件箱")
	net.queue=[{"reply":inbox_page()}]
	ui.show_tab(0)
	await settle()
	check(ui.page.find_child("HomeUnread",true,false).visible,"回城读取最新未读数")
	var pending:=Gate.new()
	net.queue=[{"reply":inbox_page()},{"gate":pending,"reply":{}},{"reply":empty_page}]
	await press(ui.page,"邮件")
	await settle()
	await press(ui.layer,"通知 11")
	await press(ui.layer,"关闭收件箱")
	pending.finished.emit()
	await settle()
	check(ui.layer.get_child_count()==0 and not ui.page.find_child("HomeUnread",true,false).visible,"关窗后已读成功只刷新主城红点")
	await check_reopen(false)
	await check_reopen(false,true)
	await check_reopen(true)
	await check_bulk(empty_page)
	await check_bulk_refresh(empty_page)
	net.queue=[{"reply":{"status":401,"error":"已过期"}}]
	await press(ui.page,"邮件")
	await settle()
	check(net.token=="" and ui.team.is_empty() and music==ui.music.player,"401 返回登录且音乐不重建")
	await finish()

func finish():
	await preload("res://tests/scene_cleanup.gd").close(self,ui)
	if not failed:print("PASS: 单条及跨页批量操作、确认防重、限界重试、关窗迟到响应、红点与音乐")
	quit(1 if failed else 0)
