extends "res://card_window.gd"

const FRAME = preload("res://assets/lab_panel.png")
const Order = preload("res://exchange_order.gd")
var main:Dictionary
var sub_card:Dictionary
var pool:Array
var choosing_material:=false
var quality_warning:Label
var invalid_reason:=""
const SOURCES=["同版 +1","普通强化卡","至尊强化卡"]
const RESELECT_MATERIAL = -1
const MAX_COST={1:1000,7:2000,2:5000,3:10000,4:20000,5:30000,6:50000,8:80000}

enum Mode { ENHANCE, FUSE, DISMANTLE }

func lab_tabs(active:Mode):
	# 用同一背景的空白部分盖住原图上的五个页签。
	image(board,region_texture(FRAME,Rect2(700,114,250,45)),130,114,540,45)
	for i in Mode.size():
		framed_button(board,["球员强化","球员合成","球员分解"][i],Rect2(136+i*119,120,112,34),app.switch_lab.bind(i),active==i,true,17,ButtonShape.PILL)
	window_link("卡片背包",Rect2(871,120,125,34),app.show_tab.bind(2),18)

func render(host):
	open_window(host,FRAME,"Lab",func(_query):refresh_grid())
	lab_tabs(Mode.ENHANCE)
	var had_main:bool=app.selected>0
	var chosen:=R.find(app.team.cards,"id",app.selected)
	var resume:bool=app.selected_material!=0 and app.get_meta("lab_picking",false)
	select_main(chosen if R.available(chosen) else {},resume)
	if main.is_empty() and had_main:
		center(work,"主卡"+card_reason(chosen)+"，请重新选择",365,255,550,34,18,YELLOW)

func card_reason(card:Dictionary) -> String:
	if card.get("locked",false):return "已锁定"
	if card.get("frozen",false):return "已上架冻结"
	if card.get("player_id")!=null:return "佩戴中"
	if card.get("level",0)>=9:return "已达强化上限"
	return "已失效"

func select_main(card:Dictionary,resume:=false,keep_scroll:=false):
	main=card
	invalid_reason=""
	var id:=int(main.get("id",0))
	if id!=app.selected:
		app.selected_material=0
	app.selected=id
	pool=R.materials(app.team.cards,main)
	# 0 允许初次匹配；失效后跨同步保留重选状态，即使原卡恢复也不自动选中。
	if app.selected_material==0 and not pool.is_empty():
		app.selected_material=int(pool[0].id)
	elif app.selected_material>0 and R.find(pool,"id",app.selected_material).is_empty():
		invalid_reason="副卡"+card_reason(R.find(app.team.cards,"id",app.selected_material))
		app.selected_material=RESELECT_MATERIAL
	set_mode(resume and not pool.is_empty(),keep_scroll)

func choose_source(index:int):
	app.lab_source=index
	set_mode(false)

func set_mode(pick_material:bool,keep_scroll:=false):
	if choosing_material!=pick_material:search.clear()
	choosing_material=pick_material
	# 同步会重建页面。更换时原编号只用于取消，不是可提交的副卡。
	app.set_meta("lab_picking",pick_material)
	sub_card=R.find(pool,"id",app.selected_material) if app.lab_source==0 and not pick_material else {}
	refresh_work()
	refresh_grid(not keep_scroll)

func pick(card:Dictionary):
	if choosing_material:
		invalid_reason=""
		app.selected_material=int(card.id)
		set_mode(false)
	elif card.get("frozen",false):
		app.toast("已上架，请先撤单",false)
	elif not R.available(card):
		app.toast("请先卸下这张卡" if card.player_id!=null else "这张卡已锁定",false)
	else:
		select_main(card,false,true)

func refresh_grid(reset:=true):
	var marks:={}
	if not main.is_empty():marks[int(main.id)]="主卡"
	if app.lab_source==0 and not sub_card.is_empty():marks[int(sub_card.id)]="副卡"
	var cards:Array=pool if choosing_material else app.team.cards
	# 公共卡格以品质为数组下标，不将越界编号交给它渲染。
	var visible_cards:=cards.filter(func(c):return MAX_COST.has(int(app.version(c).get("quality",0))))
	if is_instance_valid(quality_warning):
		grid.remove_child(quality_warning)
		quality_warning.queue_free()
		quality_warning=null
	draw_cards(matching(visible_cards),marks,pick,reset)
	if cards.size()!=visible_cards.size():
		quality_warning=center(grid,"未知品质卡片不可用",0,grid.custom_minimum_size.y,834,28,16,SILVER)
		grid.custom_minimum_size.y+=28

# Catalogue IDs aren't quality ranks: blue is 7, orange is 3.
const BRIDGE:={1:"绿卡",7:"蓝卡",2:"紫卡"}

static func tier(quality:int) -> String:
	if BRIDGE.has(quality):return "过渡卡"
	if quality==3:return "橙卡 · 培养起点"
	if quality in [4,5,6,8]:return "长期培养"
	return ""

static func training_note(quality:int,source:int,level:int,film:bool,material:Dictionary) -> String:
	var trained:bool=source==0 and (material.get("experience",0)>0 or material.get("growth_level",1)>1)
	var warn:bool=BRIDGE.has(quality) and (source!=0 or film or level>=5 or trained)
	if not trained and not warn:return ""
	var lines:=PackedStringArray()
	if warn:lines.append("%s仅作过渡，建议把资源留给橙卡及以上。"%BRIDGE[quality])
	if trained:
		lines.append("副卡 #%d：%s"%[material.id,Order.card_progress(material)])
		lines.append("副卡被消耗后，培养记录将永久丢失。")
	else:lines.append("强化 +%d → +%d，成功消耗%s。"%[level,level+1,SOURCES[source] if source else "同版副卡"])
	lines.append("失败消耗 1 张保护膜，保留材料。" if film else "失败也会消耗材料，不掉级。")
	return "\n".join(lines)

func growth_preview():
	if main.is_empty() or app.busy:return
	var v:Dictionary=app.version(main)
	var q:=int(v.quality)
	var profile:=R.profile_for(app.team.get("version_profiles"),v.id)
	var current:=R.preview_growth(profile,q,main,int(main.level))
	app.player_hover.dismiss()
	app.clear(app.layer)
	var shade:Control=app.screen_layer(app.layer,Color("000000aa"))
	shade.z_index=2 # Above the raised GrowthAdvice button on the underlying board.
	var panel:=box(shade,180,59,920,602,Color("132234"),Color("647e91"),12)
	panel.name="GrowthPreview"
	center(panel,"培养预览   ·   %s   +%d"%[v.name,main.level],20,10,880,46,25,YELLOW,true)
	var advice:="橙卡及以上适合长期培养，优先投入常用主力。"
	if BRIDGE.has(q):advice="%s只适合前期补位，建议将金币、强化卡和保护膜留给橙卡及以上。"%BRIDGE[q]
	center(panel,advice,22,51,876,38,19,Color("ffd599"),true)
	if current.is_empty():
		center(panel,"当前版本缺少完整基础属性，暂时无法计算成长。",30,226,860,80,20,SILVER)
	else:
		growth_controls(panel,profile,q,current)
	app.dialog_button(panel,"返回研究所",355,533,210,48,app.clear.bind(app.layer),true)

# Index 0 is the original level preview. The other nine options hold LV fixed.
# Buttons and cells stay in place on touch; none of these callbacks send actions.
func growth_controls(panel:Control,profile:Dictionary,q:int,current:Dictionary):
	var card:=main.duplicate()
	var choices:Array[Button]=[]
	var cells:={}
	var heading:Label=center(panel,"",24,150,872,42,18,SILVER)
	heading.name="GrowthHeading"
	var note:Label=center(panel,"",24,476,872,40,18,SILVER)
	note.name="GrowthNote"
	for group in 5:
		var y:=201+group*53
		box(panel,24,y,872,49,Color("21394d") if group%2==0 else Color("192e40"),Color.TRANSPARENT,4)
		center(panel,R.STAT_NAMES[group],30,y,82,49,19,YELLOW,true)
		for col in 3:
			var key:String=R.GROUPS[group][col]
			var x:=126+col*255
			text(panel,R.ATTR_NAMES[key],x,y,69,49,17,SILVER)
			var value:Label=center(panel,"",x+64,y,124,49,18,LIGHT,true)
			value.name="Growth_"+key
			var delta:Label=center(panel,"",x+188,y,61,49,18,SILVER,true)
			delta.name="GrowthDelta_"+key
			cells[key]=[value,delta]
	var show_target:=func(target:int):
		var leveling:=target==0
		var preview_card:=card.merged({"growth_level":30,"experience":29000},true) if leveling else card
		var result:=R.preview_growth(profile,q,preview_card,int(card.level) if leveling else target)
		if result.is_empty():return
		for i in choices.size():
			if choices[i].get_meta("chosen",false)!=(i==target):
				style_filter(choices[i],i==target)
				choices[i].set_meta("chosen",i==target)
		var comparison:="LV%d → LV30    |    强化 +%d 不变"%[current.growth_level,card.level] if leveling else "强化 +%d → +%d    |    LV%d 不变"%[card.level,target,current.growth_level]
		heading.text=comparison+"    |    不含装备和羁绊"
		for key in cells:
			var start:int=current.attributes[key]
			var end:int=result.attributes[key]
			var label:Label=cells[key][0]
			var delta:Label=cells[key][1]
			label.text="%d → %d"%[start,end]
			delta.text="%+d"%(end-start) if end!=start else "—"
			delta.add_theme_color_override("font_color",Color("7ce5bf") if end>start else (Color("ffac94") if end<start else SILVER))
		if leveling:
			note.text="已满级，可切换强化档位对比。" if current.growth_level>=30 else "一键升满固定消耗 %d 金币，预览不扣费。"%MAX_COST[q]
		else:
			note.text="每档增加基础属性的 2%，单项取整。仅作对比，不改变卡片或消耗材料。"
	choices.append(app.dialog_button(panel,"LV30 预览",24,96,149,48,show_target.bind(0)))
	center(panel,"强化对比",181,96,107,48,18,YELLOW,true)
	for level in range(1,10):
		choices.append(app.dialog_button(panel,"+%d"%level,292+(level-1)*68,96,60,48,show_target.bind(level)))
	show_target.call(0)

func growth_row(v:Dictionary):
	var growth:=int(main.get("growth_level",1+floori(main.get("experience",0)/1000.0)))
	var cost:=int(MAX_COST.get(int(v.get("quality",0)),0))
	var coins:=int(app.team.get("wallet",{}).get("coins",0))
	var reason:=""
	if app.busy:reason="提交中"
	elif not cost:reason="未知品质"
	elif growth>=30:reason="已满级"
	elif coins<cost:reason="金币不足"
	text(work,"培养  LV%d  →  LV30"%growth,156,172,222,38,19,YELLOW,true)
	text(work,"总价  %s 金币"%(str(cost) if cost else "--"),390,172,178,38,17)
	text(work,"余额  %d"%coins,570,172,185,38,17,SILVER)
	var status:Label=center(work,reason,753,172,100,38,17,Color("ff9d91") if growth<30 else SILVER)
	var upgrade:Button=card_action("一键升级",Rect2(855,169,144,44),Callable(),true,reason.is_empty(),18)
	if reason.is_empty():
		var data:={"kind":"card_max","card_id":main.id,"expected_level":growth,"expected_cost":cost}
		var send:=func():
			if app.busy or not is_instance_valid(upgrade) or not upgrade.is_visible_in_tree() or upgrade.disabled:return
			upgrade.disabled=true
			status.text="提交中"
			app.submit(data)
		var quality:=int(v.quality)
		if BRIDGE.has(quality):
			var desc:="%s只作过渡，建议将金币留给橙卡及以上。\n主卡 #%d：LV%d → LV30\n固定消耗 %d 金币，升级后余额 %d。"%[BRIDGE[quality],main.id,growth,cost,coins-cost]
			bind_press(upgrade,app.dialog.bind("过渡卡培养提醒",desc,"仍然升级",send))
		else:upgrade.pressed.connect(send)
	box(work,153,213,844,1,Color("555555"))

func refresh_work():
	app.player_hover.dismiss()
	clear(work)
	image(work,region_texture(PARTS,SLOT),228,226,86,86)
	if main.is_empty():
		center(work,"强化的球员卡",181,312,180,28,18,SILVER)
		text(work,"请从下方选择一张球员卡强化或培养至 LV30",365,214,550,34,18)
		text(work,"绿、蓝、紫卡用来过渡，建议从橙卡开始长期培养。",365,297,598,36,18,YELLOW)
		return
	var v:Dictionary=app.version(main)
	growth_row(v)
	if not MAX_COST.has(int(v.get("quality",0))):return
	var tier_label:=tier(int(v.quality))
	var advice:=framed_button(work,tier_label+"  ·  预览",Rect2(501,120,206,34),growth_preview,false,true,16,ButtonShape.PILL)
	advice.name="GrowthAdvice"
	advice.z_index=1 # The board covers the original baked-in tabs above work.
	var level:=int(main.level)
	tile(work,v,level,233,231)
	center(work,"主卡  #%d"%main.id,177,311,188,22,16)
	center(work,Order.card_progress(main),180,333,160,22,14,SILVER)
	var main_button:=hit(Rect2(223,221,96,96),"移除主卡",select_main.bind({}),work)
	main_button.name="LabMainCard"
	app.attach_player_hover(main_button,v,main)
	if level>=9:
		text(work,"%s   %s   +9"%[v.name,R.title(v)],390,241,590,40,22,YELLOW,true)
		text(work,"已达强化上限 +9",390,286,540,32,19)
		text(work,"培养等级与强化等级独立，升级不消耗强化材料。",390,320,590,32,17,SILVER)
		return
	center(work,"+",318,231,45,76,32,YELLOW,true)
	image(work,region_texture(PARTS,SLOT),368,226,86,86)
	var source:int=app.lab_source
	var item:=100+source
	var stack:=R.find(app.team.get("items",[]),"item",item)
	var count:=pool.size() if source==0 else R.usable(stack)
	var reason:=""
	if choosing_material:reason="请从下方选择副卡或取消更换"
	elif source==0 and sub_card.is_empty():
		reason=invalid_reason+"，请重选" if invalid_reason else ("请重选同版 +1" if count else "缺少同版 +1 卡")
	elif source!=0 and count<=0:
		reason=SOURCES[source]+("已锁定" if stack.get("locked",false) else "不足")
	if reason:
		var hint:="请选择副卡" if choosing_material else ("请重选同版 +1" if source==0 and count else reason)
		center(work,hint,321,314,180,30,16,Color("ff9d91"))
	elif source!=0:
		item_icon(work,item,373,231,76)
		center(work,SOURCES[source],332,314,158,30,17,YELLOW)
	elif not sub_card.is_empty():
		tile(work,v,1,373,231)
		center(work,"副卡  #%d"%sub_card.id,339,311,144,22,16)
		center(work,Order.card_progress(sub_card),340,333,160,22,14,YELLOW)
		var material_button:=hit(Rect2(363,221,96,96),"更换副卡",set_mode.bind(not choosing_material),work)
		material_button.name="LabMaterialCard"
		app.attach_player_hover(material_button,v,sub_card)
	center(work,"→",459,231,58,76,32,YELLOW,true)
	image(work,region_texture(PARTS,SLOT),520,226,86,86)
	tile(work,v,level+1,525,231)
	var preview_hover:=Control.new()
	place(work,preview_hover,525,231,76,76)
	preview_hover.name="LabSuccessHover"
	preview_hover.mouse_filter=Control.MOUSE_FILTER_PASS
	var profile:=R.profile_for(app.team.get("version_profiles"),v.id)
	app.attach_player_hover(preview_hover,v,{"level":level+1,"preview":true,
		"growth_panel":R.preview_growth(profile,int(v.quality),main,level+1)})
	center(work,"成功预览 +%d"%(level+1),496,314,134,30,17,YELLOW)
	center(work,"%s   %s    +%d → +%d"%[v.name,R.title(v),level,level+1],158,355,484,32,19,YELLOW,true)
	box(work,642,221,1,165,Color("626262"))
	text(work,"强化成功率",671,214,120,36,18)
	var chances:Array=app.team.supreme_enhancement_chances if source==2 else app.team.enhancement_chances
	var chance:=str(chances[level-1]/100.0).trim_suffix(".0")+"%"
	text(work,chance,802,211,175,40,24,YELLOW,true,HORIZONTAL_ALIGNMENT_RIGHT)
	for i in SOURCES.size():
		framed_button(work,SOURCES[i],Rect2(660+i*110,249,105,33),choose_source.bind(i),source==i,true,16,ButtonShape.PILL)
	var stock:="可用 %d 张"%count
	if source!=0:stock+="  冻结 %d 张"%int(stack.get("frozen",0))
	if choosing_material or (source==0 and invalid_reason and count>0):stock=reason+"  ·  "+stock
	center(work,stock,730,415,271,36,13 if stock.length()>16 else 16,Color("ff9d91") if reason else YELLOW)
	var films:=R.stock(app.team,106)
	if films==0:app.use_film=false
	box(work,672,289,22,22,Color("141414"),SILVER,3)
	if app.use_film:center(work,"✓",670,284,28,30,21,YELLOW,true)
	text(work,"使用保护膜    × %d"%films,705,282,264,34,18,YELLOW if app.use_film else SILVER)
	if films>0:hit(Rect2(666,283,314,33),"使用保护膜",toggle_film,work)
	text(work,"失败不掉级，消耗一张膜并保留材料" if app.use_film else "失败不掉级，但会消耗一张材料",671,315,325,28,16,SILVER)
	var enabled:bool=reason.is_empty() and not app.busy
	var action:=Callable()
	if enabled:
		var data:={"kind":"enhance","card_id":main.id,"expected_level":level,"film":app.use_film}
		if source==0:data.material_id=sub_card.id
		else:data.item=item
		action=app.submit.bind(data)
		var desc:=training_note(int(v.quality),source,level,app.use_film,sub_card)
		if not desc.is_empty():action=app.dialog.bind("确认强化",desc,"确认强化",action)
	card_action("开始强化",Rect2(740,351,176,46),action,true,enabled,19,Vector2(5,4))
	if source==0 and not pool.is_empty():
		framed_button(work,"取消更换副卡" if choosing_material else "选择同版材料",Rect2(717,120,141,34),set_mode.bind(not choosing_material),false,true,16,ButtonShape.PILL)

func toggle_film():
	app.use_film=not app.use_film
	refresh_work()
