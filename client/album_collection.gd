extends "res://art_board.gd"

const Progress = preload("res://album_progress.gd")
const WebCard = preload("res://web_player_card.gd")
const SILVER = Color("d6d5d2")
const EDGE = Color("606062")
const DARK = Color("19191b")
const CHAMPAGNE = Color("ffda8c")

var album
var model:Progress
var tab:=0
var busy:=false
var session:String
var account_key:String
var pending:Dictionary
var modal:Control
var selected:Dictionary
var version_id:=0
var filter_index:=0
var left_scroll:=0
var card_list:VBoxContainer
var selection_count:Label
var clear_button:Button
var collect_button:Button
var needs_team:=false

func setup_album(host):
	album=host
	app=host.app
	bold_font=app.bold_font
	session=app.net.token
	account_key=account()
	# Keep the exact confirmed request across closing the book and signing back in.
	if not app.net.has_meta("album_pending"):app.net.set_meta("album_pending",{})
	pending=app.net.get_meta("album_pending")
	board=self

func account() -> String:
	return app.net.address+"#"+("user:"+app.login_name if app.login_name!="" else "session:"+session.sha256_text())

func active() -> bool:
	return is_inside_tree() and app.net.token==session and account_key==account()

func open(index:int,focus_version:int):
	if busy or not active():return
	if index!=tab:
		selected.clear()
		version_id=focus_version
		filter_index=0
		left_scroll=0
	tab=index
	if needs_team or pending.get(account_key,{}).has("receipt"):sync(true)
	elif not model:sync(false)
	else:draw_page()

func action(parent:Control,title:String,x:int,y:int,w:int,callback:Callable,primary:=false) -> Button:
	var b:Button=app.dialog_button(parent,title,x,y,w,34,callback,primary)
	b.add_theme_font_size_override("font_size",16)
	return b

func begin(message:String):
	busy=true
	app.player_hover.dismiss()
	clear(self)
	center(self,message,0,290,1056,54,20,CHAMPAGNE)

func error_page(message:String,retry:Callable,caption:="重新同步"):
	busy=false
	clear(self)
	center(self,message,50,252,956,60,18,SILVER)
	action(self,caption,438,328,180,retry,true)

func invalid_session(reply:Dictionary) -> bool:
	if not active():return true
	if reply.get("status")==401:
		busy=false
		app.session_expired(reply.error)
		return true
	return false

func sync(with_team:bool):
	if busy or not active():return
	begin("正在同步收藏…")
	model=null
	needs_team=with_team
	# Network callbacks survive a closed panel and discard replies from old sessions.
	if with_team:app.net.message_request("team",{},received_team)
	else:app.net.message_request("album",{},received_view)

func received_team(snapshot:Dictionary):
	if invalid_session(snapshot):return
	if not snapshot.get("cards") is Array or not snapshot.get("versions") is Array or not snapshot.get("players") is Array:
		return error_page(snapshot.get("error","球队资料不完整"),sync.bind(true))
	app.team=snapshot
	needs_team=false
	album.team_changed()
	app.net.message_request("album",{},received_view)

func received_view(view:Dictionary):
	if invalid_session(view):return
	var receipt:Dictionary=pending.get(account_key,{}).get("receipt",{})
	if not view.get("config") is Dictionary or not view.config.has("revision") or not view.get("progress") is Dictionary or view.progress.get("sequence",-1)<receipt.get("sequence",0):
		return error_page(view.get("error","收藏进度尚未同步"),sync.bind(false))
	model=Progress.new(app.team,view)
	busy=false
	selected.clear()
	if not receipt.is_empty():pending.erase(account_key)
	draw_page()
	if not receipt.is_empty():show_receipt(receipt)

func collect():
	if busy or not active() or not pending.has(account_key):return
	var intent:Dictionary=pending[account_key]
	if intent.has("receipt"):return
	begin("正在核对入册结果…")
	app.net.quest_request("album/collect",intent.body,intent.key,received_receipt)

func received_receipt(reply:Dictionary):
	if invalid_session(reply):return
	var intent:Dictionary=pending[account_key]
	busy=false
	if reply.has("error") or reply.get("sequence")!=intent.body.sequence+1 or not reply.get("cards") is Array:
		if int(reply.get("status",0)) in [400,403,409,422]:
			pending.erase(account_key)
			model=null
			needs_team=true
			return error_page(reply.error+"，请同步后重新选择。",sync.bind(true))
		return uncertain()
	intent.receipt=reply
	sync(true)

func uncertain():
	var body:Dictionary=pending[account_key].body
	clear(self)
	center(self,"上次 %d 张入册结果未确认，请按原单重试，不会重复扣卡。"%body.cards.size(),30,91,996,45,19,CHAMPAGNE,true)
	center(self,"若原单尚未完成，重试会永久消耗以下卡片，不可取回。",30,139,996,36,16,SILVER)
	card_summary(paper(self,Rect2(175,199,706,290)),body.cards)
	action(self,"重试入册",438,521,180,collect,true)

func equip(keys:Array,title:String):
	if busy or not active():return
	var data:={"revision":model.revision,"sequence":int(model.progress.sequence),"equipped":keys,"title":title}
	begin("正在保存装备与称号…")
	app.net.message_request("album/equip",data,received_equip)

func received_equip(reply:Dictionary):
	if invalid_session(reply):return
	busy=false
	if reply.has("error") or not reply.get("progress") is Dictionary:
		model=null
		needs_team=true
		return error_page(reply.get("error","保存结果待核对"),sync.bind(true))
	sync(true)

func draw_page():
	app.player_hover.dismiss()
	clear(self)
	if pending.has(account_key):return uncertain()
	text(self,"永久收藏  %d 种"%model.distinct[0],710,8,190,36,17,CHAMPAGNE,true)
	action(self,"同步",913,9,96,sync.bind(true))
	if tab in [1,2]:collection_page(tab+2)
	elif tab==3:bond_page()
	else:achievement_page()

func filters(labels:Array):
	var x:=20
	for i in labels.size():
		var w:int=maxi(84,labels[i].length()*17+32)
		var b:=action(self,labels[i],x,65,w,change_filter.bind(i))
		if i==filter_index:style_filter(b,true)
		x+=w+8

func change_filter(index:int):
	filter_index=index
	left_scroll=0
	version_id=0
	draw_page()

func paper(parent:Control,rect:Rect2,offset:=0) -> VBoxContainer:
	var frame:=box(parent,rect.position.x,rect.position.y,rect.size.x,rect.size.y,DARK,EDGE,7)
	var scroll:=ScrollContainer.new()
	place(frame,scroll,7,7,rect.size.x-14,rect.size.y-14)
	scroll.mouse_filter=Control.MOUSE_FILTER_STOP
	scroll.horizontal_scroll_mode=ScrollContainer.SCROLL_MODE_DISABLED
	var list:=VBoxContainer.new()
	list.add_theme_constant_override("separation",5)
	list.size_flags_horizontal=Control.SIZE_EXPAND_FILL
	scroll.add_child(list)
	if offset>0:scroll.set_deferred("scroll_vertical",offset)
	return list

func row(list:VBoxContainer,height:int,chosen:=false) -> Panel:
	var p:=box(list,0,0,0,height,Color("39332a") if chosen else Color("29292b"),Color("c49e5d") if chosen else Color("424246"),5)
	p.custom_minimum_size.y=height
	return p

func line(list:VBoxContainer,value:String,tint:=SILVER,px:=16):
	var label:=text(list,value,0,0,0,0,px,tint)
	label.autowrap_mode=TextServer.AUTOWRAP_WORD_SMART
	label.add_theme_constant_override("line_spacing",4)
	label.custom_minimum_size.y=27

func collection_page(q:int):
	filters(["全部版本","背包可收藏","已收藏"])
	text(self,"%s已收藏 %d 种    ·    同版本每张计 1 次，强化不增加张数"%[Progress.QUALITY[q],model.distinct[q]],480,64,550,36,16,SILVER,false,HORIZONTAL_ALIGNMENT_RIGHT)
	var list:=paper(self,Rect2(17,111,486,469),left_scroll)
	var options:=[]
	for v in album.catalog:
		if v.quality!=q:continue
		var id:=int(v.id)
		if filter_index==1 and not model.stock.has(id):continue
		if filter_index==2 and model.count(id)==0:continue
		options.append(id)
	if version_id not in options:
		version_id=0
		for id in options:
			if not version_id:version_id=id
			if model.stock.has(id):
				version_id=id
				break
	if options.is_empty():line(list,"暂无符合条件的版本")
	elif left_scroll==0 and options.find(version_id)>4:
		list.get_parent().set_deferred("scroll_vertical",options.find(version_id)*79)
	for id in options:
		var v:Dictionary=model.versions[id]
		var p:=row(list,74,id==version_id)
		var face:=WebCard.new()
		place(p,face,6,4,75,67)
		face.render(v,R.profile_for(app.team.get("version_profiles"),id),true)
		text(p,model.version_name(id),92,5,255,30,17,LIGHT,true)
		text(p,"%d 星"%model.stars(id),353,5,78,30,17,CHAMPAGNE,true)
		var goal:=model.goal(id)
		var next:="目标 %d 张"%goal if goal else "已满档"
		text(p,"已收藏 %d 张    %s    可用 %d 张"%[model.count(id),next,model.stock.get(id,[]).size()],92,37,350,28,15,SILVER)
		hit(Rect2(0,0,434,74),"选择版本 #%d"%id,pick_version.bind(id,list.get_parent()),p)
	card_list=paper(self,Rect2(516,111,523,469))
	if version_id:
		action(self,"球员资料",20,597,110,album.detail.bind(model.versions[version_id]))
	selection_count=text(self,"",153,596,284,36,17,CHAMPAGNE,true)
	action(self,"推荐重复卡",517,597,160,recommend.bind(q))
	clear_button=action(self,"清空选择",688,597,150,reset_cards)
	collect_button=action(self,"批量入册",849,597,187,confirm_cards,true)
	show_cards()

func show_cards():
	selection_count.text="已选 %d 张 / %d"%[selected.size(),Progress.LIMIT]
	clear_button.disabled=selected.is_empty()
	collect_button.disabled=selected.is_empty()
	if not version_id:return
	clear(card_list)
	line(card_list,"  "+model.version_name(version_id)+"   ·   选择入册卡片",CHAMPAGNE,18)
	var stock:Array=model.stock.get(version_id,[])
	if stock.is_empty():line(card_list,"  暂无可入册卡片")
	for c in stock:
		var chosen:=selected.has(int(c.id))
		var p:=row(card_list,51,chosen)
		var xp:=int(c.get("experience",0))
		text(p,"强化 +%d    培养 LV%d    经验 %d"%[c.level,c.get("growth_level",1+xp/1000),xp],12,5,285,41,16,CHAMPAGNE if xp or c.level>1 else SILVER)
		var label:=("取消 #" if chosen else "选择 #")+str(int(c.id))
		action(p,label,297,8,178,toggle_card.bind(c),chosen).disabled=not chosen and selected.size()>=Progress.LIMIT
	line(card_list,"  锁定、佩戴或交易冻结中的卡片不能入册。")
	line(card_list,"  推荐只选未培养的重复 +1 卡，至少保留一张可用卡。")

func pick_version(id:int,scroll:ScrollContainer):
	left_scroll=scroll.scroll_vertical
	version_id=id
	draw_page()

func toggle_card(card:Dictionary):
	var id:=int(card.id)
	if not selected.erase(id) and selected.size()<Progress.LIMIT:selected[id]=card
	show_cards()

func recommend(q:int):
	selected=model.recommended(q)
	if selected.is_empty():app.toast("没有可推荐的重复卡",false)
	show_cards()

func reset_cards():
	selected.clear()
	show_cards()

func popup_panel(title:String) -> Panel:
	app.player_hover.dismiss()
	modal=screen_layer(album,Color("000000a8"))
	var panel:=box(modal,311,125,658,470,Color("242427"),SILVER,10)
	album.header(panel,title,658)
	return panel

func dismiss():
	modal.hide()
	modal.queue_free()
	modal=null

func card_summary(list:VBoxContainer,cards:Array):
	for c in cards:
		line(list,"%s    卡 #%d    强化 +%d    经验 %d"%[model.version_name(c.version_id),c.card_id,c.level,c.experience])

func confirm_cards():
	if busy or selected.is_empty() or modal or not active():return
	var body:=model.input(selected.values())
	var panel:=popup_panel("确认入册")
	center(panel,"永久消耗 %d 张卡片，不可取回"%selected.size(),12,59,634,38,21,Color("ffb28a"),true)
	center(panel,"强化和培养经验将全部失去，每张只计一次。",12,98,634,31,16,SILVER)
	card_summary(paper(panel,Rect2(20,140,618,252)),body.cards)
	action(panel,"取消",139,412,172,dismiss)
	action(panel,"确认入册",344,412,172,func():
		if busy or not modal or not active() or pending.has(account_key):return
		dismiss()
		pending[account_key]={"body":body,"key":Crypto.new().generate_random_bytes(16).hex_encode()}
		collect(),true)

func show_receipt(receipt:Dictionary):
	var panel:=popup_panel("入册成功")
	center(panel,"永久收藏 +%d 张  ·  奖励已自动到账"%receipt.cards.size(),12,59,634,42,20,CHAMPAGNE,true)
	var list:=paper(panel,Rect2(20,115,618,277))
	var rewards:=model.rewards(receipt.get("rewards"))
	line(list,rewards if rewards!="" else "本次没有新增奖励",CHAMPAGNE,18)
	for title in Progress.rows(receipt.get("unlocked")):line(list,"达成  ·  "+title)
	action(panel,"知道了",235,412,188,dismiss,true)

func bond_page():
	filters(["全部","已激活","可升级","未激活","仅差一张","背包可收藏"])
	var keys:Array=model.progress.equipped
	text(self,"技能槽  %d / 3"%keys.size(),857,64,172,36,17,CHAMPAGNE,true,HORIZONTAL_ALIGNMENT_RIGHT)
	var list:=paper(self,Rect2(17,111,1022,476),left_scroll)
	for b in model.bonds:
		if not [true,b.level>0,b.ready,b.level==0,b.missing==1,b.available][filter_index]:continue
		var equipped:bool=b.key in keys
		var head:=row(list,52,equipped)
		text(head,b.name,14,4,315,44,19,CHAMPAGNE,true)
		var status:="未激活" if not b.level else "已激活  ·  第 %d 档"%b.level
		if b.ready:status+="    可升级"
		elif not b.target:status+="    满档"
		text(head,status,340,4,362,44,16,LIGHT)
		if equipped or not b.skills.is_empty():
			var next:=keys.duplicate()
			if equipped:next.erase(b.key)
			else:next.append(b.key)
			var problem:="" if equipped else model.conflict(next)
			var slot:=action(head,"卸下技能" if equipped else "装备技能",810,9,164,change_skills.bind(next,list.get_parent()),not equipped)
			slot.disabled=not problem.is_empty()
			if problem!="":line(list,"  "+problem,Color("ffb28a"))
		else:text(head,"暂无可装备技能",810,4,164,44,15,SILVER)
		for raw_id in b.members:
			var id:=int(raw_id)
			var n:=model.count(id)
			var gap:="还差 %d 张"%(b.target-n) if n<b.target else "已达标"
			var member:=row(list,44)
			text(member,model.version_name(id),14,2,330,40,16,LIGHT)
			text(member,"已收藏 %d 张     %s     可用 %d 张"%[n,gap,model.stock.get(id,[]).size()],340,2,442,40,16,SILVER)
			if int(model.versions.get(id,{}).get("quality",0)) in [3,4]:
				action(member,"去收藏",810,5,164,go_collect.bind(id))
		if b.level>0:
			var current:Dictionary=b.tiers[b.level-1]
			line(list,"  当前  ·  各 %d 张    %s"%[current.count,model.bonuses(current)],CHAMPAGNE)
			for skill in b.skills:line(list,"  已解锁  ·  "+model.skill_text(skill))
		if b.target:
			var next:Dictionary=b.tiers[b.level]
			line(list,"  下档  ·  各 %d 张    %s"%[next.count,model.bonuses(next)])
			for skill in Progress.rows(next.get("skills")):line(list,"  新技能  ·  "+model.skill_text(skill))
			var rewards:=model.rewards(next.get("rewards"))
			if rewards!="":line(list,"  下档奖励  ·  "+rewards)
	if not list.get_child_count():line(list,"  暂无符合条件的羁绊")
	center(self,"属性自动生效，不占技能槽。每人最多 2 个额外个人技能，联动技能不占个人名额。",20,596,1016,37,16,SILVER)

func change_skills(keys:Array,scroll:ScrollContainer):
	if model.conflict(keys)!="":return
	left_scroll=scroll.scroll_vertical
	equip(keys,model.progress.get("title",""))

func go_collect(id:int):
	album.switch_tab(int(model.versions[id].quality)-2,id)

func achievement_page():
	filters(["收藏里程碑","首藏与升星","称号","限时活动"])
	var progress:=model.progress
	var title:String=progress.get("title","")
	var title_name:String=R.find(model.rules,"key",title).get("name","未佩戴")
	text(self,"当前称号  ·  "+title_name,566,65,460,34,17,CHAMPAGNE,true,HORIZONTAL_ALIGNMENT_RIGHT)
	var list:=paper(self,Rect2(17,111,1022,476),left_scroll)
	var kinds:Array=[["milestone"],["first","star"],["title"],["event"]][filter_index]
	var now:=int(Time.get_unix_time_from_system())
	for rule in model.rules:
		if rule.kind not in kinds:continue
		var quality:=int(rule.quality)
		var scope:String=Progress.QUALITY[quality]
		var n:int=model.distinct[quality]
		var status:="%s  ·  %d / %d 种"%[scope,n,rule.count]
		var achieved:bool=progress.claimed.get("rule:"+rule.key,false)
		match rule.kind:
			"event":
				n=int(progress.events.get(rule.key,0))
				status="%s  ·  %s  ·  新增 %d / %d 张"%[Progress.event_phase(rule,now),scope,n,rule.count]
			"title":achieved=rule.key in progress.titles
			"first","star":
				status="%s  ·  每版本累计 %d 张"%[scope,rule.count]
		var head:=row(list,54,achieved)
		text(head,rule.name,14,4,306,46,18,CHAMPAGNE,true)
		text(head,status,326,4,470,46,16,LIGHT)
		if rule.kind=="title" and achieved:
			var wearing:bool=title==rule.key
			action(head,"卸下称号" if wearing else "佩戴称号",807,10,166,change_title.bind("" if wearing else rule.key,list.get_parent()),not wearing)
		elif rule.kind in ["milestone","title","event"]:
			center(head,"已达成" if achieved else "未达成",807,4,166,46,16,CHAMPAGNE if achieved else SILVER)
		if rule.kind=="event":line(list,"  北京时间  %s  至  %s（不含结束时刻）"%[Progress.beijing(rule.start),Progress.beijing(rule.end)])
		var rewards:=model.rewards(rule.get("rewards"))
		if rewards!="":line(list,"  奖励  ·  "+rewards)
	if not list.get_child_count():line(list,"  暂无已开放的规则")
	var hint:String=["同一版本只计一次，跨档奖励自动到账。","同版本累计入册，按下方各档张数升星，满星后仍可为羁绊入册。","称号仅供展示，不增加战力。","仅统计活动期间新增的收藏，活动结束后永久收藏保留。以服务器结算时间为准。"][filter_index]
	center(self,hint,20,596,1016,37,16,SILVER)

func change_title(title:String,scroll:ScrollContainer):
	left_scroll=scroll.scroll_vertical
	equip(model.progress.equipped,title)
