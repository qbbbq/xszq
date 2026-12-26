extends "res://tests/messages.gd"

class MailNetwork extends OfflineNetwork:
	var keys:Array=[]
	func send(path:String,data:Dictionary={},key:="") -> Dictionary:
		if path=="quests/mail":keys.append(key)
		return await super.send(path,data,key)

func run():
	ui=load("res://main.tscn").instantiate()
	ui.net.free()
	net=MailNetwork.new()
	ui.net=net
	ui.music_settings_path=""
	root.add_child(ui)
	net.token="offline"
	ui.team=team_with({"coins":0})
	ui.show_tab(0,0,true)
	await settle()
	var rewards:=[{"kind":"coins","amount":500},{"kind":"vouchers","amount":2},
		{"kind":"item","id":77,"amount":3},{"kind":"card","id":105,"level":4,"amount":1}]
	var page:={"page":1,"page_size":10,"total":3,"through_id":3,"unread":0,"items":[]}
	for id in [3,2,1]:
		var row:={"id":id,"title":"补发%d"%id,"body":"任务补发","created_at":1790000000000+id,"read":true,"category":"quest"}
		if id==1:row.attachment_claimed=true
		else:row.attachments=rewards
		page.items.append(row)
	net.queue=[{"reply":page}]
	if not await press(ui.page,"邮件"):
		quit(1)
		return
	await settle()
	var inbox=ui.layer.get_node("Inbox")
	check(has_label(inbox,"任务") and has_label(inbox,"待领取") and has_label(inbox,"已领取"),"分类与附件状态")
	check(find_button(inbox,"全部删除").disabled,"未领禁删")
	inbox.start_bulk(true)
	check(not inbox.confirmation and net.requests.size()==1,"删除入口保护")
	await press(inbox,"补发1")
	check(has_label(inbox,"附件已领取") and not find_button(inbox,"领取附件"),"已领无附件")
	await press(inbox,"补发3")
	var detail=inbox.find_child("MessageAttachments",true,false)
	for value in ["金币 ×500","点券 ×2","道具 #77 ×3","球员卡 #105 +4 ×1"]:
		check(detail!=null and detail.text.contains(value),value)
	var gate:=Gate.new()
	net.queue=[{"gate":gate,"reply":{"error":"超时","status":408}}]
	await press(inbox,"领取附件")
	inbox.claim(0)
	check(net.requests.size()==2 and net.requests.back()==["quests/mail",{"id":3}],"单领与防重")
	gate.finished.emit()
	await settle()
	var payout:={"rewards":rewards,"cards":null}
	var state:={"tasks":[]}
	net.queue=[{"reply":payout},{"reply":state},{"reply":{"status":503,"error":"失败"}}]
	await press(inbox,"重试")
	await settle()
	check(net.keys.size()==2 and net.keys[0]!="" and net.keys[0]==net.keys[1],"重试复用幂等键")
	page.items[0].erase("attachments")
	page.items[0].attachment_claimed=true
	var team:=team_with({"coins":500})
	net.queue=[{"reply":state},{"reply":team},{"reply":page}]
	await press(inbox,"重试")
	await settle()
	check(net.requests.slice(-3)==[["quests",{}],["team",{}],["messages",{"page":1}]] and net.keys.size()==2,"刷新不重发领取")
	check(label_text("HomeCoins")=="500" and has_label(inbox,"附件已领取"),"余额与详情同步")
	net.queue=[{"reply":{"error":"超时","status":408}}]
	await press(inbox,"一键领取")
	await settle()
	var batch:=["quests/mail",{"id":0,"through_id":3}]
	check(net.requests.back()==batch and net.keys.back()!=net.keys[0],"全领使用新键和列表上界")
	inbox.through=9
	page.through_id=9
	page.unread=1
	page.items[1].erase("attachments")
	page.items[1].attachment_claimed=true
	net.queue=[{"reply":payout},{"reply":state},{"reply":team},{"reply":page}]
	await press(inbox,"重试")
	await settle()
	check(net.requests.slice(-4)==[batch,["quests",{}],["team",{}],["messages",{"page":1}]] and net.keys.size()==4 and net.keys[2]==net.keys[3],"全领重试冻结上界和幂等键，不另发已读")
	check(ui.team.unread_messages==1,"保留后到未读")
	check(not find_button(inbox,"全部删除").disabled and find_button(inbox,"一键领取").disabled,"全部已领解除保护")
	var multi:=inbox_page()
	multi.through_id=11
	for flag in [true,null,false]:
		if flag!=null:multi.has_claimable=flag
		else:multi.erase("has_claimable")
		net.queue=[{"reply":multi}]
		inbox.load_page(1)
		await settle()
		check(find_button(inbox,"一键领取").disabled==(flag==false),"跨页领取标识及旧回复兼容：%s"%str(flag))
	var count:int=net.requests.size()
	net.queue=[{"reply":{"error":"不应提交","status":408}}]
	inbox.claim(0)
	await settle()
	check(net.requests.size()==count,"无附件时直接调用也不得提交")
	ui.queue_free()
	await settle()
	if not failed:print("PASS: 任务邮件附件、删除保护、单领与全领、幂等重试、余额同步")
	quit(1 if failed else 0)
