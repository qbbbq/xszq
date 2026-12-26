extends "res://art_board.gd"

const Wallet = preload("res://wallet.gd")
const TYPES={"announcement":"公告","wallet":"钱包","match":"比赛","exchange":"交易","shop":"商城","quest":"任务"}
const SILVER=Color("c5c8cd")
const EDGE=Color("55585e")
var home
var list:Panel
var detail:Panel
var rows:Array=[]
var current:=1
var pages:=1
var selected:=-1
var detail_item:Dictionary={}
var loading:=false
var submitting:=false
var through:=0
var total:=0
var has_claimable:=false
var retry_bounds:={}
var warning:=""
var confirmation:Control
var actions:Control
var feedback:Control
var session:String
var claiming:=false

func render(city):
	home=city
	app=home.app
	session=app.net.token
	bold_font=app.bold_font
	name="Inbox"
	place(app.layer,self,0,0,1280,720)
	var shade:=screen_layer(self,Color("05070bb0"))
	board=box(shade,134,48,1012,624,Color("242528"),SILVER,10)
	box(board,5,5,1002,54,Color("151619"),EDGE,6)
	text(board,"收件箱",26,5,300,54,24,LIGHT,true)
	feedback=Control.new()
	place(board,feedback,180,13,650,38)
	button(board,"关闭收件箱",854,13,136,38,clear.bind(app.layer),false,true,16)
	list=box(board,16,72,394,536,Color("141518"),EDGE,6)
	detail=box(board,422,72,574,536,Color("191a1d"),EDGE,6)
	actions=Control.new()
	place(board,actions,434,558,550,38)
	load_page(1)

func active(reply:Dictionary) -> bool:
	if not is_instance_valid(home) or not home.is_inside_tree():return false
	if session!=app.net.token:return false
	if reply.get("status")==401:
		app.session_expired(reply.error)
		return false
	return true

func load_page(n:int,after_bulk:=false):
	if loading:return
	if not after_bulk:detail_item={}
	loading=true
	through=0
	has_claimable=false
	draw_actions()
	selected=-1
	rows=[]
	clear(list)
	clear(detail)
	center(list,"正在加载…",0,235,394,44,18,SILVER)
	home.message_epoch+=1
	var callback:=apply_page.bind(n,home.message_epoch,after_bulk)
	if after_bulk:callback=home.bulk_page_result.bind(home.message_epoch,callback)
	app.net.message_request("messages",{"page":n},callback)

func apply_page(reply:Dictionary,n:int,epoch:int,after_bulk:bool):
	if not active(reply):return
	loading=false
	if epoch!=home.message_epoch:
		load_page(n,after_bulk)
		return
	clear(list)
	if reply.has("error") or not reply.get("items") is Array or int(reply.get("page",0))!=n or int(reply.get("page_size",0))!=10 or not reply.has_all(["total","unread"]):
		center(list,"消息加载失败",0,205,394,44,18,SILVER)
		button(list,"重试",132,264,130,40,load_page.bind(n,after_bulk))
		return
	current=n
	total=int(reply.total)
	through=int(reply.get("through_id",0))
	pages=maxi(1,ceili(float(total)/10))
	rows=reply.items
	rows.sort_custom(func(a,b):return a.created_at>b.created_at if a.created_at!=b.created_at else a.id>b.id)
	home.set_unread(int(reply.unread))
	# 新消息可能将原选中项挤到下一页，只恢复同一编号的行高亮。
	if not detail_item.is_empty():
		for i in rows.size():
			if int(rows[i].id)==int(detail_item.id):
				selected=i
				detail_item=rows[i]
				break
	has_claimable=reply.get("has_claimable",rows.any(pending) or pending(detail_item) or total>rows.size())
	draw_list()
	if not detail_item.is_empty():draw_detail(detail_item)
	else:center(detail,"暂无消息" if rows.is_empty() else "选择左侧消息查看详情",0,238,574,60,19,SILVER)

func pending(item:Dictionary) -> bool:
	return not item.get("attachment_claimed",false) and item.get("attachments") is Array and not item.attachments.is_empty()

func draw_actions():
	clear(actions)
	clear(feedback)
	var enabled:=not loading and through>0 and total>0
	var protected_mail:=rows.any(pending) or pending(detail_item)
	center(feedback,warning if warning!="" else ("未领取附件前不可全部删除" if protected_mail else ""),0,0,650,38,16,GOLD)
	button(actions,"一键领取",136,0,130,38,claim.bind(0),true,not loading and has_claimable,16).name="MessageClaimAll"
	button(actions,"全部已读",278,0,130,38,start_bulk.bind(false),true,enabled and int(app.team.get("unread_messages",0))>0,16).name="MessageReadAll"
	button(actions,"全部删除",420,0,130,38,start_bulk.bind(true),false,enabled and not protected_mail,16).name="MessageDeleteAll"
	var single:=detail.find_child("MessageClaim",true,false) as Button
	if single:single.disabled=loading

func start_bulk(remove:bool):
	if loading or through<=0 or total<=0:return
	if remove and (rows.any(pending) or pending(detail_item)):return
	if not remove and int(app.team.get("unread_messages",0))<=0:return
	var bound:=mini(through,retry_bounds.get(remove,through))
	loading=true
	draw_list()
	if not remove:
		submit_bulk(false,bound)
		return
	confirmation=screen_layer(self,Color("05070bb0"))
	var panel:=box(confirmation,396,268,488,184,Color("242528"),SILVER,10)
	center(panel,"确定删除全部消息吗？删除后将无法恢复。",12,34,464,48,20,LIGHT,true)
	if pages>1:center(panel,"未领取的附件受保护，请先领取。",12,75,464,28,15,GOLD)
	button(panel,"关闭",410,6,70,30,close_confirmation,false,true,15)
	button(panel,"取消",96,108,136,42,close_confirmation,false,true,18).name="MessageDeleteCancel"
	button(panel,"确定",256,108,136,42,close_confirmation.bind(bound),true,true,18).name="MessageDeleteConfirm"

func close_confirmation(bound:=0):
	if not confirmation:return
	confirmation.queue_free()
	confirmation=null
	if bound>0:
		submit_bulk(true,bound)
	else:
		loading=false
		draw_list()

func submit_bulk(remove:bool,bound:int):
	submitting=true
	home.bulk_messages(remove,bound,apply_bulk.bind(remove,bound))

func apply_bulk(reply:Dictionary,remove:bool,bound:int):
	if not active(reply):return
	submitting=false
	loading=false
	warning=""
	if reply.has("error"):
		retry_bounds[remove]=bound
		warning="删除结果未确认，请重试" if remove else "已读结果未确认，请重试"
		if remove and int(reply.get("status",0)) in [400,409,422]:warning=str(reply.error)
		if not home.needs_bulk_refresh(reply):
			draw_list()
			return
	else:
		retry_bounds.erase(remove)
	if remove:detail_item={}
	load_page(1 if remove else current,true)

func draw_list():
	draw_actions()
	clear(list)
	for i in rows.size():
		var item:Dictionary=rows[i]
		var y:=8+i*47
		var row:=box(list,8,y,378,44,Color("383a3f") if selected==i else Color("222327"),SILVER if selected==i else Color("34363a"),4)
		if not item.read:box(row,9,17,10,10,Color("f14949"),Color.TRANSPARENT,5)
		text(row,TYPES.get(item.category,"通知"),26,0,47,44,16,SILVER)
		var badge:="待领取" if pending(item) else ("已领取" if item.get("attachment_claimed",false) else "")
		text(row,item.title,76,0,169 if badge!="" else 229,44,17,LIGHT if not item.read else SILVER,not item.read)
		if badge!="":center(row,badge,247,0,62,44,16,GOLD if pending(item) else SILVER)
		text(row,Wallet.format_time(int(item.created_at)).substr(5,5),316,0,60,44,15,SILVER)
		var target:=hit(row.get_rect(),item.title,select.bind(i),list)
		target.name="MessageRow%d"%i
		target.disabled=loading
	button(list,"上一页",12,486,106,38,load_page.bind(current-1),false,current>1 and not loading,16)
	center(list,"%d / %d"%[current,pages],119,486,156,38,17,SILVER)
	button(list,"下一页",276,486,106,38,load_page.bind(current+1),false,current<pages and not loading,16)

func select(index:int):
	if loading:return
	selected=index
	var item:Dictionary=rows[index]
	loading=not item.read
	draw_list()
	draw_detail(item)
	if loading:home.mark_read(int(item.id),apply_read)

func draw_detail(item:Dictionary):
	detail_item=item
	clear(detail)
	text(detail,item.title,24,14,526,40,22,LIGHT,true)
	text(detail,TYPES.get(item.category,"通知")+"   /   "+Wallet.format_time(int(item.created_at)),24,54,360,32,16,SILVER)
	box(detail,24,96,526,1,EDGE)
	var body:=RichTextLabel.new()
	body.name="MessageBody"
	body.text=item.body
	body.add_theme_font_size_override("normal_font_size",19)
	body.add_theme_constant_override("line_separation",6)
	var available:=pending(item)
	place(detail,body,24,116,532,238 if available else 354)
	body.mouse_filter=Control.MOUSE_FILTER_STOP
	if available:
		var lines:=PackedStringArray()
		for reward in item.attachments:
			var id:=int(reward.get("id",0))
			var title:String={"coins":"金币","vouchers":"点券"}.get(reward.kind,"奖励")
			if reward.kind=="item":title=R.find(app.team.get("items",[]),"item",id).get("name","道具 #%d"%id)
			if reward.kind=="card":title="%s #%d +%d"%[R.find(app.team.get("versions",[]),"id",id).get("name","球员卡"),id,reward.level]
			lines.append("%s ×%d"%[title,reward.amount])
		var rewards:=RichTextLabel.new()
		rewards.name="MessageAttachments"
		rewards.text="附件："+"    ".join(lines)
		rewards.add_theme_color_override("default_color",GOLD)
		place(detail,rewards,24,366,532,102)
		rewards.mouse_filter=Control.MOUSE_FILTER_STOP
		button(detail,"领取附件",20,486,126,38,claim.bind(int(item.id)),true,not loading,16).name="MessageClaim"
	elif item.get("attachment_claimed",false):center(detail,"附件已领取",20,486,126,38,16,SILVER)

func _exit_tree():
	if claiming and app.is_inside_tree():app.wait_for_server(false)

func claim(id:int):
	if loading or app.busy or not active({}):return
	if id!=0 and (not pending(detail_item) or int(detail_item.id)!=id):return
	if id==0 and not has_claimable:return
	loading=true
	warning=""
	draw_list()
	request_claim(id,Crypto.new().generate_random_bytes(16).hex_encode(),through if id==0 else 0)

func request_claim(id:int,key:String,bound:int):
	if claiming or not active({}):return
	claiming=true
	app.wait_for_server(true)
	var body:={"id":id}
	if id==0:body["through_id"]=bound
	app.net.quest_request("quests/mail",body,key,claimed.bind(id,key,bound))

func claimed(reply:Dictionary,id:int,key:String,bound:int):
	if not active(reply):return
	var status:=int(reply.get("status",0))
	if reply.has("error") or not reply.get("rewards") is Array:
		if status in [0,408] or status>=500:
			claim_retry("领取结果未确认",request_claim.bind(id,key,bound))
			return
		warning=str(reply.error)
	else:
		warning="附件领取成功" if not reply.rewards.is_empty() else "暂无可领取附件"
		if pending(detail_item):
			detail_item.erase("attachments")
			detail_item.attachment_claimed=true
	sync_claim()

func sync_claim():
	if not active({}):return
	claiming=true
	app.wait_for_server(true)
	app.net.quest_request("quests",{},"",claim_state)

func claim_state(reply:Dictionary):
	if not active(reply):return
	if reply.has("error") or not reply.has("tasks"):return claim_retry("任务刷新失败",sync_claim)
	app.net.quest_request("team",{},"",claim_team)

func claim_team(reply:Dictionary):
	if not active(reply):return
	if reply.has("error") or not reply.has_all(["manager","club"]):return claim_retry("球队刷新失败",sync_claim)
	app.team=reply
	app.sync_wallet_labels()
	if reply.has("unread_messages"):home.set_unread(int(reply.unread_messages))
	claiming=false
	app.wait_for_server(false)
	loading=false
	load_page(current,true)

func claim_retry(reason:String,retry:Callable):
	claiming=false
	app.wait_for_server(false)
	clear(feedback)
	center(feedback,reason,0,0,440,38,16,GOLD)
	button(feedback,"重试",452,0,120,38,retry,true,true,16)

func confirm_read(id:int) -> bool:
	for item in rows:
		if int(item.id)==id and not item.read:
			item.read=true
			if not loading:draw_list()
			return true
	return false

func apply_read(reply:Dictionary):
	if not active(reply):return
	loading=false
	if reply.has("error") and not rows[selected].read:
		button(detail,"重试已读",418,50,132,36,select.bind(selected),false,true,16)
	draw_list()
