extends SceneTree

const Practice = preload("res://practice.gd")
const Motion = preload("res://match_motion.gd")

func _initialize():
	if preload("res://web_player_card.gd").effect_lines({"live_description":"冷却 50 分钟","skill_status":"described"})!=["实战：冷却 50 分钟"]:
		printerr("未显示实战冷却")
		quit(1)
		return
	var players:=[]
	var positions:=[]
	for i in 14:
		players.append({"name":"测试"})
		positions.append([500,300])
	var events:=[]
	for step in [[0,"kickoff",6,6],[60,"shot",6,7],[64,"intercept",8,6],[5400,"end",8,8]]:
		events.append({"second":step[0],"kind":step[1],"actor":step[2],"target":step[3],"skill":"","positions":positions,"score":[0,0],"ball":[500,300]})
	var incidents:=[{"second":60,"kind":"exit","player":7},{"second":60,"kind":"yellow","player":6}]
	var statuses:=[{"source":6,"target":8,"stat":1,"percent":-20,"kind":"injury","start":60,"end":120}]
	var data:={"players":players,"clubs":["红","蓝"],"events":events,"score":[0,0],"saves":[0,0],"shots":[1,0],"incidents":incidents,"statuses":statuses}
	if not Practice.playable(data):
		printerr("合法伤退封堵战报未通过验证")
		quit(1)
		return
	var retry:=data.duplicate(true)
	var transfer:=data.duplicate(true)
	transfer.transfers=[{"source":6,"start":60,"end":120,"stat":0,"points":[1,1,1,1,1,1,1,0,-2,-1,-1,-1,-1,-1]}]
	if not Practice.playable(transfer):
		quit(1)
		return
	transfer.transfers[0].points[8]=2
	if Practice.playable(transfer):
		printerr("掠夺点数方向错误未拒绝")
		quit(1)
		return
	var frozen:=data.duplicate(true)
	frozen.statuses.append({"source":6,"target":8,"stat":0,"percent":0,"kind":"freeze","start":65,"end":120})
	if not Practice.playable(frozen) or not Motion.sample(events[2],events[3],70,frozen.statuses,incidents).recover.has(8):
		printerr("静止状态未正确载入回放")
		quit(1)
		return
	retry.players[5]={"name":"登贝莱","active":true,"skill_rule":{"rebound":{"miss":true,"save":true,"block":false,"chance":1800,"cooldown":3000}}}
	retry.events[2].merge({"kind":"miss","actor":6,"target":7,"ball":[1000,460]},true)
	retry.events.insert(3,events[1].merged({"second":65,"actor":5,"rebound":true},true))
	retry.events.insert(4,events[2].merged({"second":69,"target":5},true))
	retry.shots=[2,0]
	if not Practice.playable(retry):
		printerr("合法补射回放被拒绝")
		quit(1)
		return
	retry.players[5].skill_rule.rebound.block=true
	retry.events.insert(5,retry.events[3].merged({"second":70},true))
	retry.events.insert(6,retry.events[4].merged({"second":74},true))
	if Practice.playable(retry):
		printerr("允许连锁补射")
		quit(1)
		return
	for outcome in ["domain","rewind"]:
		var report:=data.duplicate(true)
		report.events[2].kind=outcome
		if outcome=="rewind":report.events[2].skill="时光倒流"
		if not Practice.playable(report):
			printerr("无法播放防守方接管球权：",outcome)
			quit(1)
			return
		report.events[2].score=[1,0]
		if Practice.playable(report):
			quit(1)
			return
	for second in [65,30,65]:
		var index:=2 if second>=64 else 0
		var frame:=Motion.sample(events[index],events[index+1],second,statuses,incidents)
		if frame.out.has(7)!=(second>=60) or frame.yellow.has(6)!=(second>=60):
			quit(1)
			return
	incidents[0].player=14
	quit(1 if Practice.playable(data) else 0)
