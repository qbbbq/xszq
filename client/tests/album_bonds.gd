extends "res://tests/album_book.gd"

class MockNet extends "res://network.gd":
	var requests:=[]
	var responses:=[]
	var delayed:=false
	func send(path:String,data:Dictionary={},key:="") -> Dictionary:
		requests.append([path,data.duplicate(true),key])
		if delayed:await get_tree().process_frame
		if responses.is_empty():return {"error":"意外请求","status":500}
		return JSON.parse_string(JSON.stringify(responses.pop_front()))

class Host extends Offline:
	func _ready():
		super()
		net=MockNet.new()
		add_child(net)
		net.token="session"
		login_name="one"

var ui:Host
var net:MockNet
var view:Dictionary

func press(title:String):
	var b:=button(title)
	check(b!=null and not b.disabled,"应能点击："+title)
	if b and not b.disabled:b.pressed.emit()

func click(title:String):
	await process_frame
	await process_frame
	var b:=button(title)
	check(b!=null and not b.disabled,"点击目标："+title)
	if not b:return
	var point:=b.get_global_rect().get_center()
	for down in [true,false]:
		var event:=InputEventMouseButton.new()
		event.position=point
		event.button_index=MOUSE_BUTTON_LEFT
		event.pressed=down
		root.push_input(event,true)
		await process_frame

func shows(part:String) -> bool:
	return album.find_children("*","Label",true,false).any(func(l):return l.is_visible_in_tree() and l.text.contains(part))

func open():
	album=Album.new()
	album.render(ui)

func fixture():
	var card:={"id":10,"version_id":103,"level":1,"experience":0,"locked":false,"player_id":null}
	ui.team={"players":[],"items":[],"versions":[],"cards":[card]}
	for id in [103,104,105,106]:
		ui.team.versions.append({"id":id,"name":"球员%d"%id,"quality":4 if id==106 else 3,"code":"base","position":"FW"})
	for changes in [{"id":11},{"id":12,"experience":1200,"level":3},{"id":13,"locked":true},
		{"id":14,"frozen":true},{"id":15,"player_id":1},{"id":16,"version_id":104},{"id":17,"version_id":106}]:
		ui.team.cards.append(card.merged(changes,true))
	var skill:={"kind":"genius","name":"天才领域","target":103,"partner":0,"chance":2500,"percent":15,"duration":30,"cooldown":300,"limit":3}
	var bond:={"key":"msn","enabled":true,"name":"MSN","members":[103,104,105],"tiers":[
		{"count":1,"bonuses":[],"skills":[skill],"rewards":[]},
		{"count":3,"bonuses":[{"scope":"all","stat":"attack","fixed":5,"percent":0}],"skills":null},
		{"count":5,"bonuses":[{"scope":"position","target":"FW","stat":"speed","percent":8}],"skills":[]}]}
	view={"config":{"revision":7,"bonds":[bond,bond.merged({"name":"草稿","enabled":false},true)],"rules":[
		{"key":"title","enabled":true,"name":"球星收藏家","kind":"title","count":3,"quality":0,"rewards":[]},
		{"key":"week","enabled":true,"name":"新年周","kind":"event","start":1798732800,"end":1799337600,"quality":3,"count":5,"rewards":[{"kind":"random_item","amount":1}]}]},
		"progress":{"sequence":8,"counts":{"103":5,"104":3,"105":4},"events":{"week":2},"equipped":[],"titles":["title"],"title":"title"}}

func run():
	check(OS.get_environment("CLUB_CHECK")=="1","必须运行在 CLUB_CHECK=1")
	root.size=Vector2i(1280,720)
	ui=Host.new()
	root.add_child(ui)
	net=ui.net
	fixture()
	for n in [7,1,4,2,12]:
		view.config.rules.append({"key":"star_%d"%n,"name":"升星","kind":"star","count":n,"quality":0,"rewards":[]})
	var custom:Dictionary=view.duplicate(true)
	custom.config.rules=[{"kind":"star","count":3,"quality":3},{"kind":"star","count":4,"quality":4}]
	var model:=preload("res://album_progress.gd").new(ui.team,custom)
	check(model.stars(103)==1 and model.thresholds(106)==[4],"按后台配置区分品质和星级门槛")
	ui.team=JSON.parse_string(JSON.stringify(ui.team))
	open()
	check(net.requests.is_empty(),"普通图鉴不请求收藏")
	if not button("橙卡收藏"):
		check(false,"缺少收藏页签")
		await finish()
		return
	net.responses=[view]
	await click("橙卡收藏")
	check(net.requests==[["album",{},""]],"按需请求")
	check(shows("3 星") and shows("已收藏 5 张"),"单卡星级与张数")
	check(not button("选择 #13") and not button("选择 #14") and not button("选择 #15"),"排除锁定、冻结和佩戴卡")
	press("推荐重复卡")
	check(shows("已选 2 张") and button("选择 #12")!=null,"不选唯一、强化及培养卡")
	press("清空选择")
	await click("选择 #12")
	await click("批量入册")
	check(shows("永久消耗 1 张") and shows("不可取回") and shows("1200") and shows("+3"),"确认逐卡列出培养损失")
	await click("取消")
	check(net.requests.size()==1,"取消不扣卡")
	press("批量入册")
	net.responses=[{"error":"断线","status":0}]
	await click("确认入册")
	var body:={"revision":7,"sequence":8,"cards":[{"card_id":12,"version_id":103,"level":3,"experience":1200}]}
	var sent:Array=net.requests.back()
	check(sent[0]=="album/collect" and JSON.stringify(sent[1])==JSON.stringify(body) and sent[2]!="","整型入册协议")
	press("关闭图鉴")
	ui.login_name="two"
	net.token="other"
	open()
	net.responses=[view]
	press("元老收藏")
	check(not button("重试入册") and button("选择 #17")!=null,"切账号不带出未决单")
	press("关闭图鉴")
	ui.login_name="one"
	net.token="new-session"
	open()
	net.responses=[view]
	press("橙卡收藏")
	var snapshot:=ui.team.duplicate(true)
	snapshot.cards.remove_at(2)
	view.progress.sequence=9
	view.progress.counts["103"]=6
	net.responses=[{"cards":body.cards,"sequence":9,"rewards":[{"kind":"vouchers","amount":20}],"unlocked":["跨档奖励"]},snapshot,view]
	press("重试入册")
	check(net.requests.slice(-3)==[sent,["team",{},""],["album",{},""]],"相同键、相同请求体重放并回读")
	check(shows("点券 ×20") and shows("跨档奖励") and ui.team.cards.size()==7,"展示收据并应用快照")
	press("知道了")
	check(album.collection.model.stock.has(104),"回读后的浮点 JSON 编号必须仍能匹配库存："+str(album.collection.model.stock))
	press("球星羁绊")
	check(shows("MSN") and not shows("草稿") and shows("各 3 张") and shows("进攻 +5") and shows("速度 +8%") and shows("天才领域"),"最高档属性、累计技能和下档预览")
	check(shows("还差 2 张") and shows("还差 1 张"),"各成员缺口")
	for choice in ["仅差一张","未激活","可升级"]:
		press(choice)
		check(not shows("MSN"),choice+"不应命中")
	for choice in ["已激活","背包可收藏"]:
		press(choice)
		check(shows("MSN"),choice+"应命中")
	view.progress.equipped=["msn"]
	view.progress.sequence=10
	net.responses=[view,snapshot,view]
	await click("装备技能")
	check(net.requests[-3]==["album/equip",{"revision":7,"sequence":9,"equipped":["msn"],"title":"title"},""],"装备时保留称号")
	press("收藏成就")
	press("称号")
	view.progress.title=""
	view.progress.sequence=11
	net.responses=[view,snapshot,view]
	press("卸下称号")
	check(net.requests[-3]==["album/equip",{"revision":7,"sequence":10,"equipped":["msn"],"title":""},""],"卸下称号保留装备")
	view.progress.title="title"
	view.progress.sequence=12
	net.responses=[view,snapshot,view]
	press("佩戴称号")
	check(net.requests[-3][1].title=="title" and shows("当前称号  ·  球星收藏家"),"佩戴称号后使用最新进度")
	press("限时活动")
	check(shows("北京时间") and shows("2027-01-01 00:00") and shows("2 / 5") and shows("随机道具"),"活动时区、期内新增数与奖励")
	press("普通图鉴")
	check(album.search.visible and not shows("新年周"),"回到普通图鉴")
	press("关闭图鉴")
	open()
	net.responses=[{"config":{"revision":1,"bonds":null,"rules":[]},"progress":{"sequence":0,"counts":{},"events":{},"titles":null,"equipped":null}}]
	press("球星羁绊")
	check(shows("暂无"),"空羁绊")
	press("收藏成就")
	check(shows("暂无"),"空规则")
	press("关闭图鉴")
	check_thresholds()
	await check_recovery()
	await finish()

func check_thresholds():
	var data:=view.duplicate(true)
	var team:=ui.team.duplicate(true)
	var progress=Album.Collection.Progress
	var rule:Dictionary=data.config.rules[1]
	check(progress.event_phase(rule,rule.start-1)=="未开始" and progress.event_phase(rule,rule.start)=="进行中" and progress.event_phase(rule,rule.end)=="已结束","活动区间左闭右开")
	data.progress.counts={"103":12,"104":5,"105":4}
	var state=progress.new(team,data)
	check(state.stars(103)==5 and state.recommended(3).is_empty(),"满星满档不推荐")
	check(state.bonds[0].missing==1 and not state.bonds[0].ready,"仅差一张，库存不够")
	team.cards.append({"id":77,"version_id":105,"level":1})
	data.config.bonds[0].tiers.append({"count":200,"skills":[],"bonuses":[]})
	for id in range(100,205):team.cards.append({"id":id,"version_id":103,"level":1})
	state=progress.new(team,JSON.parse_string(JSON.stringify(data)))
	check(state.bonds[0].ready and state.goal(103)==200 and state.recommended(3).size()==100,"补足下一档，五星后按羁绊目标推荐且最多 100 张")
	check(state.conflict(["a","b","c","d"])!="","不能装备第四组")
	var skills:Array=state.bonds[0].skills
	for kind in ["genius","king","duo"]:skills.append({"kind":kind,"target":103})
	check(state.conflict(["msn"])=="","同技能去重，联动不占个人槽")
	skills.append({"kind":"test","target":103})
	check(state.conflict(["msn"])!="","拒绝第三个额外个人技能")

func check_recovery():
	open()
	net.responses=[view]
	press("橙卡收藏")
	press("选择 #10")
	press("选择版本 #104")
	press("选择 #16")
	press("批量入册")
	check(shows("永久消耗 2 张") and shows("卡 #10") and shows("卡 #16"),"跨版本批量一次确认")
	net.responses=[{"error":"版本冲突","status":409}]
	press("确认入册")
	check(shows("版本冲突") and not button("重试入册"),"确定冲突要求重新选择")
	net.responses=[ui.team,view]
	press("重新同步")
	check(shows("已选 0 张"),"冲突回读后清空旧选择")
	press("选择 #16")
	press("批量入册")
	var count:=net.requests.size()
	view.progress.sequence+=1
	net.responses=[{"sequence":view.progress.sequence,"cards":[{"card_id":16,"version_id":104,"level":1,"experience":0}],"rewards":null,"unlocked":[]},{"error":"同步断线","status":0}]
	var confirm:=button("确认入册")
	net.delayed=true
	confirm.pressed.emit()
	confirm.pressed.emit()
	check(net.requests.size()==count+1,"等待收据时不能重复发送")
	await process_frame
	await process_frame
	await process_frame
	net.delayed=false
	check(shows("同步断线"),"收据已确认但快照失败")
	var snapshot:=ui.team.duplicate(true)
	snapshot.cards=snapshot.cards.filter(func(c):return c.id!=16)
	net.responses=[snapshot,view]
	press("重新同步")
	check(net.requests.slice(count).map(func(r):return r[0])==["album/collect","team","team","album"] and shows("本次没有新增奖励"),"只重试快照并展示空奖励收据")
	press("知道了")
	press("关闭图鉴")
	open()
	net.responses=[view]
	net.delayed=true
	press("球星羁绊")
	ui.login_name="another"
	net.token="another"
	open()
	await process_frame
	await process_frame
	check(not shows("MSN") and album.search.visible,"过期响应不覆盖新会话")

func finish():
	ui.queue_free()
	await process_frame
	if not failed:print("PASS: 永久收藏、同键恢复、羁绊装备、称号和活动")
	quit(1 if failed else 0)
