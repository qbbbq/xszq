extends SceneTree

class Offline extends "res://network.gd":
	var calls:=[]
	var replies:=[]
	func send(path:String,data:Dictionary={},key:="") -> Dictionary:
		if path=="contests/friendly-daily":return {"played":0,"limit":500,"reset_in":600,"pending":false}
		calls.append([path,data.duplicate(),key])
		await get_tree().process_frame
		if replies.is_empty():return {"error":"未预期请求："+path,"status":500}
		return JSON.parse_string(JSON.stringify(replies.pop_front()))

var ui:=preload("res://main.gd").new()
var net:=Offline.new()
var failures:=0

func _initialize():
	run.call_deferred()

func check(ok:bool,message:String):
	if not ok:
		failures+=1
		printerr("FAIL: ",message)

func find_button(caption:String) -> Button:
	for scope in [ui.overlay,ui.layer,ui.page]:
		for b in scope.find_children("*","Button",true,false):
			if b.is_visible_in_tree() and b.text==caption:return b
	return null

func press(caption:String):
	var b:=find_button(caption)
	check(b!=null and not b.disabled,"找不到可用按钮："+caption)
	if b and not b.disabled:b.pressed.emit()

func has_label(value:String) -> bool:
	for label in ui.find_children("*","Label",true,false):
		if label.is_visible_in_tree() and value in label.text:return true
	return false

func settle():
	for i in 7:await process_frame
	check(not ui.busy and net.replies.is_empty(),"请求未完成："+str(net.calls.back()))

func fixture() -> Dictionary:
	var season:={"id":7,"name":"测试杯","flag":"JP","end":90000000,"levels":[],"free":1,"limit":1,"price":35,"ranks":[{"from":1,"to":3,"rewards":null}]}
	var state:={"season":season,"teams":[],"now":1000,"cleared":0,"remaining":1,"bought":0}
	for n in 5:
		season.levels.append({"first":[{"kind":"vouchers","amount":10}],"repeat":null,"enhance":n+1,"skill":n+1,"percent":n*10,"fixed":n})
		var team:={"country":"日本","rating":500+n,"formation":"2-3-1B","players":[]}
		for pos in ["GK","DF","DF","MF","MF","MF","FW"]:
			var id:int=team.players.size()+1
			team.players.append({"id":id,"name":"球员%d"%id,"position":pos,"quality":2,"stats":[80+n,70,60,50,40],"skill":"测试技能"})
		state.teams.append(team)
	return state

func report() -> Dictionary:
	var data:={"players":[],"clubs":["测试队","日本"],"score":[0,0],"shots":[0,0],"saves":[0,0],"events":[]}
	var positions:=[]
	for i in 14:
		data.players.append({"name":"测试"})
		positions.append([500,300])
	for step in [[0,"kickoff"],[5400,"end"]]:
		data.events.append({"second":step[0],"kind":step[1],"actor":6,"target":6,"skill":"","positions":positions,"score":[0,0],"ball":[500,300]})
	return data

func run():
	ui.net.free()
	ui.net=net
	root.add_child(ui)
	net.token="offline"
	var team:={"manager":"测试","club":"测试队","wallet":{"coins":0,"vouchers":100},"versions":[]}
	ui.team=team.duplicate(true)
	ui.show_tab(0,0,true)
	ui.open_contests(true)
	net.replies=[{"season":null,"now":1}]
	press("选择关卡")
	await settle()
	check(has_label("敬请期待") and not find_button("开始挑战"),"未开放状态")
	net.replies=[{"board":null,"records":null}]
	press("排行榜")
	await settle()
	check(net.calls.back()==["nations/history",{"season":0},""] and has_label("暂无记录"),"无活动查询最近期")
	press("返回赛事")
	ui.open_contests()
	var state:=fixture()
	net.replies=[state]
	press("国家挑战赛")
	await settle()
	var window:=ui.layer.find_child("Nations",true,false)
	check(has_label("距离结束") and has_label("点券 ×10") and has_label("重复奖励   无"),"倒计时和奖励")
	press("传奇 · 锁定")
	check(has_label("实力 504") and find_button("请先通关上一难度").disabled,"锁定可预览不可开赛")
	var faces:=window.find_children("*","TextureRect",true,false)
	check(faces.size()==7 and faces[0].texture.resource_path.ends_with("face_default.png"),"七张静态头像")
	faces[0].get_parent().pressed.emit()
	check(has_label("进攻  84") and has_label("测试技能"),"显示所选档快照")
	press("返回")
	press("普通")
	press("排名奖励")
	press("返回")
	press("购买 1 次 · 35 点券")
	check(has_label("北京时间零点"),"购买失效提示")
	press("取消")
	check(net.calls.size()==3,"取消不提交")
	press("购买 1 次 · 35 点券")
	net.replies=[{"status":0,"error":"断线"}]
	press("确认购买")
	window.submit(0)
	await settle()
	var buy:Array=net.calls.back()
	check(net.calls.size()==4 and buy[0]=="nations/buy" and buy[1]=={"season":7,"difficulty":0} and buy[2]!="","防连点和购买请求")
	net.replies=[{"report":null,"rewards":null,"mailed":false},{"status":503,"error":"余额读取失败"}]
	press("重试原操作")
	for i in 4:await process_frame
	check(net.calls[-2]==buy and net.calls[-1][0]=="team","原键重试")
	state.remaining=2
	state.bought=1
	team.wallet.vouchers=65
	net.replies=[team,state]
	press("重新同步")
	await settle()
	check(net.calls[-2][0]=="team" and net.calls[-1][0]=="nations" and find_button("购买 1 次 · 35 点券").disabled,"确认后只读同步和限购")
	check(ui.page.find_child("HomeVouchers",true,false).text=="65" and has_label("剩余 2 次"),"购买刷新主城余额和次数")
	team.wallet.vouchers=75
	ui.auto_skip_matches=true
	net.replies=[{"status":503,"error":"开赛响应丢失"}]
	press("开始挑战")
	await settle()
	var play:Array=net.calls.back()
	check(play[0]=="nations/play" and play[1]=={"season":7,"difficulty":1} and play[2] not in ["",buy[2]],"开赛独立请求号")
	net.replies=[{"report":report(),"rewards":state.season.levels[0].first,"mailed":true},team]
	press("重试原操作")
	await settle()
	check(net.calls[-2]==play and net.calls.back()==["team",{},""],"开赛重试保持期数、难度和幂等键，成功后只读球队")
	check(ui.team.wallet.vouchers==75 and has_label("已发邮件") and ui.page.find_child("Practice",true,false)!=null,"复用比赛并同步奖励")
	check(has_label("全场结束") and find_button("重播")!=null,"自动跳过国家赛并显示结算")
	press("重播")
	check(not has_label("全场结束") and find_button("跳过")!=null,"主动重播不跳过")
	state.remaining=0
	state.cleared=1
	net.replies=[state]
	press("返回国家赛")
	await settle()
	check(find_button("普通 · 已通关")!=null and find_button("困难")!=null and find_button("今日次数已用完").disabled,"通关解锁和次数耗尽")
	var row:={"id":45,"time":1000,"difficulty":5,"club":"球队","score":[3,1],"mailed":false,"rewards":null}
	net.replies=[{"board":[row],"records":[row]}]
	press("排行榜")
	await settle()
	check(net.calls.back()==["nations/history",{"season":7},""] and has_label("净胜球  2") and has_label("08:00:01") and not find_button("回放"),"本期公开榜和北京时间")
	press("个人记录")
	net.replies=[report()]
	press("回放")
	await settle()
	check(not has_label("全场结束") and find_button("跳过")!=null,"自动跳过不影响国家赛历史回放")
	press("返回国家赛")
	check(net.calls.back()==["nations/replay",{"id":45},""] and find_button("回放")!=null,"历史回放不消耗次数")
	window.panel.find_children("*","LineEdit",true,false)[0].text="4"
	net.replies=[{"board":[],"records":[]}]
	press("按期数查询")
	await settle()
	check(net.calls.back()==["nations/history",{"season":4},""] and has_label("第4期"),"指定往期独立查询")
	state.now=57540000
	net.replies=[state]
	press("返回挑战")
	await settle()
	check(window.deadline==57600000,"按北京时间零点重置")
	state.now=57600001
	state.remaining=1
	state.bought=0
	net.replies=[state]
	window.received-=61000
	await settle()
	check(window.deadline==90000000 and has_label("剩余 1 次"),"跨日重新读取次数，下一边界为本期结束")
	net.replies=[{"season":null,"now":90000000}]
	window.received-=32400000
	await settle()
	check(has_label("敬请期待"),"到期自动撤下挑战")
	check(preload("res://wallet.gd").SOURCE_LABELS.get("nation")=="国家挑战赛","钱包来源")
	ui.queue_free()
	await process_frame
	if failures==0:print("PASS: 国家挑战赛入口、预览、购买重试、开赛、余额、排行记录与回放")
	quit(1 if failures else 0)
