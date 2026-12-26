extends "res://tests/wallet_live.gd"

const TITLE="周末友谊赛邀请"

# 与 flow.gd 的 touch 一致，避免窗口的真实鼠标移动插入按下与松开之间。
func click_control(control:Control):
	if not check(control!=null and control.is_visible_in_tree(),"收件箱控件不可见"):return
	var point:=control.get_global_rect().get_center()
	var motion:=InputEventMouseMotion.new()
	motion.position=point
	root.push_input(motion,true)
	var target=ui.page.find_child("HomeEnvelopeButton",true,false) if control.name=="HomeEnvelope" else control
	if not check(target!=null and root.gui_get_hovered_control()==target,"收件箱热区不匹配：%s，实际 %s"%[control.name,root.gui_get_hovered_control()]):return
	for down in [true,false]:
		var event:=InputEventMouseButton.new()
		event.position=point
		event.button_index=MOUSE_BUTTON_LEFT
		event.pressed=down
		root.push_input(event,true)
	await process_frame
	await process_frame

const BODY="各位经理人：\n\n本周六晚八点，欢迎相约绿茵场！在主城的经理人列表中选择对手，发起一场友谊赛，试试你的新阵容。\n\n赛前别忘了检查首发和体能。比赛结束后，记得翻牌领取奖励。\n\n祝大家周末比赛愉快！"

func inbox_ready(expected:=2) -> bool:
	for i in 600:
		await process_frame
		var inbox=ui.layer.get_node_or_null("Inbox")
		if inbox and not inbox.loading:
			return check(inbox.rows.size()==expected,"当前页应有 %d 封消息"%expected)
	var pending=ui.layer.get_node_or_null("Inbox")
	return check(false,"收件箱等待超时，预期 %d 行，当前 %s，鼠标 %s"%[expected,str([pending.current,pending.total,pending.loading,pending.submitting]) if pending else "未打开",root.gui_get_hovered_control()])

func open_mail() -> bool:
	await click_control(ui.page.find_child("HomeEnvelope",true,false))
	return await inbox_ready()

func _run():
	port=test_port(OS.get_environment("CLUB_TEST_PORT"))
	var password:=OS.get_environment("CLUB_TEST_PASSWORD")
	admin_password=OS.get_environment("CLUB_ADMIN_PASSWORD")
	if not check("--live" in OS.get_cmdline_user_args() and port!=0 and not password.is_empty() and not admin_password.is_empty(),"需要临时服务和测试账号"):return
	if not check(DisplayServer.get_name()!="headless","消息联调需要图形窗口"):return
	if not await admin_login() or not await admin_find_owner():return
	if not await adjust("coins","grant",1200,"俱乐部训练补贴","training"):return
	var reply:=await admin_call(HTTPClient.METHOD_POST,"/announcements",{"title":TITLE,"body":BODY},"weekend",admin_token)
	if not check(reply.status==201 and reply.data.get("sent")==2,"公告应送达两位经理人"):return

	ui=load("res://main.tscn").instantiate()
	ui.music_settings_path=""
	ui.net.address="http://127.0.0.1:%d/v1/"%port
	root.add_child(ui)
	await process_frame
	soundtrack=ui.music.player
	fill("Username","whysss")
	fill("Password",password)
	await touch("进入俱乐部")
	if failed or not check_home():return
	var dot=ui.page.find_child("HomeUnread",true,false)
	if not check(dot and dot.is_visible_in_tree() and ui.team.unread_messages==2 and ui.team.wallet.coins==base_coins+1200,"主城红点或余额异常"):return
	await capture("messages-home")
	if not await open_mail():return
	var inbox=ui.layer.get_node("Inbox")
	if not check(not inbox.rows[0].read and not inbox.rows[1].read and inbox.rows[0].title==TITLE and inbox.rows[1].category=="wallet","打开不得自动阅读，最新公告应在首行"):return
	await click_control(inbox.find_child("MessageRow0",true,false))
	if not await inbox_ready():return
	var body=inbox.find_child("MessageBody",true,false)
	if not check(body and body.text==BODY and inbox.rows[0].read and not inbox.rows[1].read and dot.visible and ui.team.unread_messages==1,"公告详情或已读同步异常"):return
	await capture("messages-inbox")
	await click_control(inbox.find_child("MessageRow1",true,false))
	if not await inbox_ready():return
	body=inbox.find_child("MessageBody",true,false)
	if not check(body and body.text.contains("俱乐部训练补贴：金币+1200") and inbox.rows[1].read and not dot.visible and ui.team.unread_messages==0,"钱包通知或消除红点异常"):return
	await touch("关闭收件箱")
	if not check(not ui.layer.has_node("Inbox"),"未关闭收件箱"):return
	if not await open_mail():return
	inbox=ui.layer.get_node("Inbox")
	if not check(inbox.rows[0].read and inbox.rows[1].read and not dot.visible and ui.team.unread_messages==0,"重开后已读状态丢失"):return
	await touch("关闭收件箱")
	for i in 10:
		reply=await admin_call(HTTPClient.METHOD_POST,"/announcements",{"title":"联赛日程通知 %d"%(i+1),"body":"请查看本周联赛安排。"},"schedule-%d"%i,admin_token)
		if not check(reply.status==201,"分页公告发送失败"):return
	await click_control(ui.page.find_child("HomeEnvelope",true,false))
	if not await inbox_ready(10):return
	inbox=ui.layer.get_node("Inbox")
	await touch("下一页",ui.layer)
	if not await inbox_ready():return
	await click_control(inbox.find_child("MessageRow0",true,false))
	if not check(inbox.current==2 and inbox.total==12 and ui.team.unread_messages==10,"跨页未读统计错误"):return
	await capture("messages-bulk")
	await click_control(inbox.find_child("MessageReadAll",true,false))
	if not await inbox_ready():return
	if not check(inbox.current==2 and inbox.find_child("MessageBody",true,false).text==BODY and not dot.visible and inbox.find_child("MessageReadAll",true,false).disabled,"跨页已读未保留详情或未清除红点"):return
	await click_control(inbox.find_child("MessageDeleteAll",true,false))
	await capture("messages-confirm")
	await click_control(inbox.find_child("MessageDeleteCancel",true,false))
	if not check(inbox.total==12 and not inbox.loading,"取消删除应保留列表"):return
	await click_control(inbox.find_child("MessageDeleteAll",true,false))
	reply=await admin_call(HTTPClient.METHOD_POST,"/announcements",{"title":"临时赛程调整","body":"确认期间送达"},"late-match",admin_token)
	if not check(reply.status==201,"新消息发送失败"):return
	await click_control(inbox.find_child("MessageDeleteConfirm",true,false))
	if not await inbox_ready(1):return
	if not check(inbox.current==1 and inbox.total==1 and inbox.rows[0].title=="临时赛程调整" and dot.visible and ui.team.unread_messages==1,"误删新消息或红点错误"):return
	await click_control(inbox.find_child("MessageDeleteAll",true,false))
	await click_control(inbox.find_child("MessageDeleteConfirm",true,false))
	if not await inbox_ready(0):return
	if not check(not dot.visible and inbox.total==0 and inbox.find_child("MessageDeleteAll",true,false).disabled and inbox.find_child("MessageReadAll",true,false).disabled and has_label(inbox,"暂无消息"),"清空后的提示与按钮异常"):return
	await capture("messages-empty")
	print("PASS: live inbox")
	await finish_flow()
