extends "res://lab.gd"

const BATCH_LIMIT=1000
const BATCH_QUALITIES={1:"绿卡",7:"蓝卡",2:"紫卡"}

func render(host):
	name="Dismantle"
	open_window(host,FRAME,name,on_search)
	lab_tabs(Mode.DISMANTLE)
	search.placeholder_text="输入姓名、品质或卡号，例如 梅西 / 传奇 / #12"
	search.text=app.bag_query
	redraw()

func on_search(query:String):
	app.bag_query=query
	filter_by(app.bag_filter)

func filter_by(index:int):
	app.bag_filter=index
	app.offset=0
	app.selected=0
	redraw()

func change_page(delta:int):
	app.offset+=delta*PAGE_SIZE
	app.selected=0
	redraw()

func pick(card:Dictionary):
	if app.busy:return
	app.selected=int(card.id)
	redraw(true)

func quote(card:Dictionary) -> int:
	return int(app.team.get("dismantle_per_level",100))*int(card.level)

func redraw(keep_scroll:=false):
	clear(work)
	for i in FILTERS.size():
		pill(work,FILTERS[i],152+i*107,177,100,filter_by.bind(i),app.bag_filter==i)
	text(work,"锁定、佩戴中和已上架的卡不会分解。",496,174,500,38,17,SILVER)
	box(work,153,218,844,1,Color("555555"))
	var cards:=available_cards()
	if app.bag_filter==1:cards=cards.filter(R.available)
	elif app.bag_filter==2:cards=cards.filter(func(c):return c.locked)
	var visible_cards:=asset_page(matching(cards),"id","张",change_page)
	draw_cards(visible_cards,{app.selected:""},pick,not keep_scroll)
	var card:=R.find(visible_cards,"id",app.selected)
	var ready:bool=not app.busy and not app.bag_batch_busy
	if app.bag_batch_supported:
		card_action("批量分解",Rect2(809,304,180,48),open_batch_dialog,false,ready).name="BagBatchDismantle"
	if card.is_empty():
		center(work,"暂无匹配的球员卡",160,244,590,88,20,SILVER)
		return
	var v:Dictionary=app.version(card)
	var progress:=Order.card_progress(card)
	var value:=quote(card)
	var identity:="%s  %s  +%d  #%d"%[v.name,R.title(v),card.level,card.id]
	image(work,region_texture(PARTS,SLOT),173,246,86,86)
	tile(work,v,int(card.level),178,251)
	text(work,identity,289,230,505,40,20,YELLOW,true)
	text(work,progress,289,271,500,34,17,SILVER)
	text(work,"已锁定，不可分解" if card.locked else "分解可得：%d 金币"%value,289,307,500,36,19,YELLOW,true)
	var desc:="%s\n%s，分解获得 %d 金币。\n卡片及培养记录将永久消失，不可撤销。"%[identity,progress,value]
	var action:Callable=app.submit.bind({"kind":"dismantle","card_id":card.id,"expected_level":int(card.level)})
	card_action("分解",Rect2(809,242,180,48),app.dialog.bind("分解球员卡",desc,"确认分解",action),false,ready and R.available(card))
	center(work,"分解后卡片及培养记录将永久消失，不可撤销。",153,354,844,36,17,Color("ffb398"))

func quality_groups() -> Dictionary:
	var groups:={}
	for q in BATCH_QUALITIES:groups[q]={"entries":[],"locked":0}
	# 品质选择与确认共用打开弹窗时的全包快照，不受列表筛选影响。
	for card in available_cards():
		var v:Dictionary=app.version(card)
		var q:=int(v.get("quality",0))
		if not groups.has(q):continue
		if card.get("locked",false):groups[q].locked+=1
		elif R.available(card):
			groups[q].entries.append({"card_id":int(card.id),"level":int(card.level),"coins":quote(card),"name":str(v.name),"progress":Order.card_progress(card)})
	return groups

func open_batch_dialog():
	if app.busy or app.bag_batch_busy or not app.bag_batch_supported:return
	if app.guard_draft(open_batch_dialog):return
	app.player_hover.dismiss()
	app.clear(app.layer)
	app.clear(app.notice)
	var shade:Control=app.screen_layer(app.layer,Color("00000094"))
	var panel:=box(shade,330,152,620,416,Color("303131"),Color("c9c9c9"),9)
	panel.name="BagBatchQuality"
	panel.get_theme_stylebox("panel").set_border_width_all(2)
	box(panel,3,3,614,42,Color("1b1b1b"),Color.TRANSPARENT,6)
	center(panel,"批量分解 · 选择品质",16,3,588,42,20,LIGHT,true)
	center(panel,"按整个背包统计，不受搜索、筛选或分页影响。",16,49,588,34,17,YELLOW)
	var groups:=quality_groups()
	var y:=90
	for q in BATCH_QUALITIES:
		var all:Array=groups[q].entries
		all.sort_custom(func(a,b):return a.card_id<b.card_id)
		var entries:=all.slice(0,BATCH_LIMIT)
		var coins:=0
		for entry in entries:coins+=int(entry.coins)
		box(panel,22,y,576,68,Color("202121"),Color("656565"),6)
		var action:=framed_button(panel,BATCH_QUALITIES[q],Rect2(34,y+12,118,44),open_batch_confirm.bind(BATCH_QUALITIES[q],entries,coins),false,not entries.is_empty(),18,ButtonShape.PILL,Vector2(2,2))
		action.name="BagBatchQuality%d"%q
		var limited:=all.size()>BATCH_LIMIT
		var line:="可分解 %d 张　预计 %d 金币　锁定 %d 张"%[all.size(),coins,groups[q].locked]
		center(panel,line,156,y+(4 if limited else 17),436,34,16,LIGHT).name="BagBatchSummary%d"%q
		if limited:center(panel,"按卡号顺序，本次 %d 张，剩余 %d 张（仅估算本次）"%[BATCH_LIMIT,all.size()-BATCH_LIMIT],156,y+34,436,28,14,YELLOW)
		y+=76
	center(panel,"锁定、佩戴中和已上架的卡不会分解。",16,315,588,34,16,SILVER)
	app.dialog_button(panel,"取消",234,358,152,40,app.clear.bind(app.layer)).name="BagBatchQualityCancel"

func open_batch_confirm(quality:String,entries:Array,coins:int):
	if entries.is_empty() or app.busy or app.bag_batch_busy:return
	app.clear(app.layer)
	var shade:Control=app.screen_layer(app.layer,Color("00000094"))
	var panel:=box(shade,330,211,620,298,Color("303131"),Color("c9c9c9"),9)
	panel.name="BagBatchConfirm"
	panel.get_theme_stylebox("panel").set_border_width_all(2)
	box(panel,3,3,614,42,Color("1b1b1b"),Color.TRANSPARENT,6)
	center(panel,"批量分解",16,3,588,42,20,LIGHT,true).name="BagBatchConfirmTitle"
	var summary:Label=app.center(panel,"将批量分解 %d 张%s，卡片及培养记录将永久消失。\n预计获得 %d 金币（按当前强化等级估算）。\n实际以服务端结果为准；操作不可撤销。"%[entries.size(),quality,coins],28,54,564,108,18,Color("f3e6bd"))
	summary.name="BagBatchConfirmSummary"
	summary.autowrap_mode=TextServer.AUTOWRAP_WORD_SMART
	summary.clip_text=false
	var toggle:=framed_button(panel,"查看所选卡片",Rect2(32,168,180,34),Callable(),false,true,16,ButtonShape.PILL,Vector2(2,2))
	toggle.name="BagBatchConfirmToggle"
	toggle.tooltip_text=toggle.text
	var details:=ScrollContainer.new()
	place(panel,details,32,212,556,250)
	details.name="BagBatchConfirmDetails"
	details.mouse_filter=Control.MOUSE_FILTER_STOP
	details.horizontal_scroll_mode=ScrollContainer.SCROLL_MODE_DISABLED
	details.visible=false
	var list:=Label.new()
	list.name="BagBatchConfirmList"
	list.add_theme_font_size_override("font_size",14)
	list.add_theme_color_override("font_color",LIGHT)
	details.add_child(list)
	var cancel:Button=app.dialog_button(panel,"取消",140,244,153,40,app.clear.bind(app.layer))
	cancel.name="BagBatchConfirmCancel"
	var submit:Button=app.dialog_button(panel,"确认分解",327,244,153,40,confirm_batch.bind(entries),true)
	submit.name="BagBatchConfirmSubmit"
	toggle.pressed.connect(func():
		if list.text.is_empty():
			var lines:=PackedStringArray()
			for entry in entries:
				lines.append("#%d  %s  +%d  ·  %s  ·  %d 金币"%[entry.card_id,entry.name,entry.level,entry.progress,entry.coins])
			list.text="\n".join(lines)
			list.custom_minimum_size=Vector2(532,maxi(32,entries.size()*22))
		details.visible=not details.visible
		panel.position.y=90 if details.visible else 211
		panel.size.y=540 if details.visible else 298
		cancel.position.y=panel.size.y-54
		submit.position.y=cancel.position.y
		toggle.text="收起所选卡片" if details.visible else "查看所选卡片"
		toggle.tooltip_text=toggle.text)

func confirm_batch(entries:Array):
	if app.busy or app.bag_batch_busy:return
	var items:=entries.map(func(entry):return {"card_id":entry.card_id,"expected_level":entry.level})
	app.submit_bag_batch(items,"")
