extends "res://ui.gd"

# # 表示节点名，其他目标按原按钮标题定位。只有高亮的真实按钮接收点击。
const STEPS=[
	["#HomeQuests","领取第一份奖励","经理，欢迎来到俱乐部！点亮框里的任务中心。"],
	["#QuestTab_beginner","查看新手任务","点「新手引导」，看看第一项任务的进度。"],
	["#QuestClaimAll","领取奖励","点「一键领取」，收下当前所有可领取的奖励。"],
	["关闭","返回俱乐部","点「关闭」。完成比赛后，记得回来领取新奖励。"],
	["#我的背包","查看开局物品","点背包，看看俱乐部为你准备了哪些物品。"],
	["#BagOrganize","整理球员卡","点「整理」，按品质、强化等级、能力值降序排列。"],
	["道具","检查道具","点「道具」。保护膜和强化材料都可以在这里查看。"],
	["装备","查看装备","点「装备」。球鞋给场上球员，手套给门将。"],
	["球队阵容","进入体育场","点「球队阵容」，看看谁在首发。"],
	["#Starter*","选中一名首发","点亮框里的球员。绿色向下箭头表示站位不合适。"],
	["强化卡槽","检查强化卡槽","点强化卡槽。同版本球员卡可以提高能力值。"],
	["关闭","查看佩戴条件","只有可用的同版本卡才能佩戴。先点「关闭」。"],
	["加成明细","查看球员能力","点加成明细，看看培养、装备和强化卡的贡献。"],
	["关闭","回到阵容","点「关闭」。以后可以拖动球员换位，调整后保存。"],
	["#LineupBack","返回俱乐部","点「返回」，接下来去研究所看看。"],
	["合成研究所","进入研究所","点合成研究所，了解球员卡的养成方式。"],
	["球员合成","查看合成规则","点「球员合成」。五张同品质的绿、蓝或紫卡\n可以合成一张更高品质的卡。"],
	["俱乐部","离开研究所","点右上角关闭按钮。这里只查看，不消耗卡片。"],
	["球员图鉴","查看收藏","点图鉴，查看球员资料和收藏入口。"],
	["关闭图鉴","返回首页","入册会永久消耗卡片，建议先留一张自用。\n点右上角关闭图鉴，准备比赛。"],
	["赛事","打开赛事中心","点「赛事」，找到友谊赛入口。"],
	["#FriendlyMatch","最后一步 · 友谊赛","点「匹配对手」会直接开赛，消耗 1 点体能。\n暂时不想比赛，点「跳过全部」结束引导。"]
]
const OPTIONAL=["#QuestTab_beginner","#QuestClaimAll","#BagOrganize"]
var app
var step:=0
var target:Button
var panel:Panel
var focus_rect:Rect2
var shields:Array[Control]=[]
var pending:=true

func start(host):
	app=host
	bold_font=app.bold_font
	name="ClubGuide"
	app.add_child(self)
	mouse_filter=Control.MOUSE_FILTER_IGNORE
	app.cover_window(self)
	get_viewport().size_changed.connect(layout,CONNECT_DEFERRED)
	for i in 4:
		var shield:=Control.new()
		place(self,shield,0,0,0,0)
		shield.mouse_filter=Control.MOUSE_FILTER_STOP
		shields.append(shield)
	advance()

func _process(_delta:float):
	if app.team.is_empty():
		finish()
		return
	if app.busy or app.overlay.get_child_count()>0:
		hide()
		return
	if pending or not is_instance_valid(target) or not target.is_visible_in_tree() or target.disabled:
		advance()
	else:show()

func find_target(key:String) -> Button:
	var scope:Control=app.layer if app.layer.get_child_count() else app.page
	for b in scope.find_children("*","Button",true,false):
		if not b.is_visible_in_tree() or b.disabled:continue
		if key.begins_with("#"):
			if str(b.name).match(key.substr(1)):return b
		elif b.text==key:return b
	return null

func advance():
	if not is_inside_tree():return
	if app.busy or app.overlay.get_child_count():return
	while step<STEPS.size():
		var key:String=STEPS[step][0]
		target=find_target(key)
		if target:break
		if key in OPTIONAL:
			step+=1
			continue
		# 未开放、同步出错或弹窗被替换时让出输入，不拦截重试或返回。
		if key=="#FriendlyMatch" and app.layer.has_node("Contests"):
			var lobby=app.layer.get_node("Contests")
			if lobby.reading:
				hide()
				pending=true
				return
		finish()
		return
	if step>=STEPS.size():
		finish()
		return
	pending=false
	show()
	app.player_hover.dismiss()
	target.pressed.connect(acted,CONNECT_ONE_SHOT)
	if is_instance_valid(panel):panel.queue_free()
	panel=box(self,0,0,458,154,Color("20232afa"),GOLD,10)
	panel.name="GuidePanel"
	text(panel,"新手引导   %d / %d"%[step+1,STEPS.size()],20,8,220,30,16,GOLD,true)
	button(panel,"跳过全部",328,7,112,34,finish,false,true,16).name="GuideSkip"
	box(panel,20,45,418,3,Color("515863"),Color.TRANSPARENT,1)
	box(panel,20,45,418.0*(step+1)/STEPS.size(),3,GOLD,Color.TRANSPARENT,1)
	text(panel,STEPS[step][1],20,52,420,36,22,LIGHT,true).tooltip_text=""
	text(panel,STEPS[step][2],20,87,420,56,16,Color("e2e6ee")).tooltip_text=""
	layout()

func acted():
	if not is_inside_tree() or pending:return
	step+=1
	pending=true
	hide()
	# 原按钮可能同步重绘页面，也可能等待服务端；不能在 pressed 内直接重建遮罩。
	if step==STEPS.size():queue_free()

func layout():
	if not is_inside_tree() or not is_instance_valid(target) or not is_instance_valid(panel):return
	var hole:=target.get_global_rect().intersection(get_global_rect())
	hole.position-=global_position
	var rects:=[Rect2(0,0,size.x,hole.position.y),Rect2(0,hole.end.y,size.x,size.y-hole.end.y),
		Rect2(0,hole.position.y,hole.position.x,hole.size.y),Rect2(hole.end.x,hole.position.y,size.x-hole.end.x,hole.size.y)]
	for i in shields.size():
		shields[i].position=rects[i].position
		shields[i].size=rects[i].size
	focus_rect=hole.grow(4)
	var right:=focus_rect.get_center().x<size.x/2
	var space:=size.x-focus_rect.end.x if right else focus_rect.position.x
	var side:=space>=panel.size.x+32
	var scale_factor:=minf(1.0,(size.x-24)/panel.size.x)
	if not side:scale_factor=minf(scale_factor,(maxf(focus_rect.position.y,size.y-focus_rect.end.y)-24)/panel.size.y)
	panel.scale=Vector2.ONE*scale_factor
	var extent:=panel.size*scale_factor
	var point:=focus_rect.get_center()-extent/2
	if side:point.x=focus_rect.end.x+16 if right else focus_rect.position.x-extent.x-16
	else:point.y=focus_rect.end.y+12 if focus_rect.get_center().y<size.y/2 else focus_rect.position.y-extent.y-12
	panel.position=point.clamp(Vector2(12,12),size-extent-Vector2(12,12))
	queue_redraw()

func _draw():
	for shield in shields:draw_rect(shield.get_rect(),Color("060911b0"))
	draw_rect(focus_rect.grow(2),Color("ffb82b66"),false,6)
	draw_rect(focus_rect,GOLD,false,2)

func finish():
	if is_instance_valid(target) and target.pressed.is_connected(acted):target.pressed.disconnect(acted)
	hide()
	queue_free()
