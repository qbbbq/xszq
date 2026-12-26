extends "res://tests/attribute_replay.gd"

class Offline extends "res://main.gd":
	func _ready():
		net.free()
		setup()

func run():
	add(0,"kickoff",4,4,500,300)
	add(1234,"bond",4,4,620,300,{"detail":"genius","skill":"天才领域","until_ms":31234})
	add(1234,"bond",4,6,620,300,{"detail":"duo","skill":"双骄时代","until_ms":1890})
	add(1234,"intercept",8,4,620,300,{"skill":"铲断","dribble_skill":"强突","detail":"tackle"})
	add(2200,"recover",6,6,800,300)
	add(3500,"bond",6,6,800,300,{"detail":"king","skill":"王者之心改","until_ms":33500})
	add(3500,"bond",6,4,800,300,{"detail":"duo","skill":"双骄时代","until_ms":63500})
	add(3500,"shot",6,7,800,300,{"skill":"重炮","speed":115})
	add(4100,"save",7,6,952,300,{"detail":"held"})
	add(5399800,"bond",12,12,120,300,{"detail":"king","skill":"王者之心","until_ms":5400000})
	add(5399800,"shot",12,0,120,300)
	add(5400000,"end",0,0,500,300)
	var report:={"rules":"attributes-v1","events":events,"clubs":["红队","蓝队"],"players":[],
		"score":[0,0],"shots":[1,1],"saves":[0,1],"statuses":[],"status_ms":[]}
	for i in 14:report.players.append({"name":"队员%d"%i,"active":false})
	report.players[6]={"name":"前锋","active":true,"skill":"重炮","skill_rule":{
		"id":"heavy_cavalry","effect":"heavy_cavalry","trigger":"shot","dedicated":true,"bonus":10,"cooldown":300}}
	for e in events:
		if e.kind!="bond":continue
		report.statuses.append({"source":e.actor,"target":e.target,"kind":e.detail,"stat":0,
			"percent":30 if e.detail=="king" else 15,"start":e.second,"end":e.until_ms/1000})
		report.status_ms.append([e.ms,e.until_ms])
	var wire:Dictionary=JSON.parse_string(JSON.stringify(report))
	var original:=wire.duplicate(true)
	if not require(Practice.playable(wire),"羁绊战报不依赖原生技能激活、版本或私有配置"):return
	for patch in [{"skill":" "},{"detail":"unknown"},{"until_ms":1233},{"until_ms":5400001},{"target":6}]:
		var bad:=wire.duplicate(true)
		bad.events[1].merge(patch,true)
		if not require(not Practice.playable(bad),"拒绝无效个人羁绊 %s"%[patch]):return
	for target in [4,8]:
		var bad:=wire.duplicate(true)
		bad.events[2].target=target
		if not require(not Practice.playable(bad),"联动只能指向另一名队友"):return
	for patch in [{"kind":"unknown"},{"percent":0},{"target":8}]:
		var bad:=wire.duplicate(true)
		bad.statuses[1].merge(patch,true)
		if not require(not Practice.playable(bad),"拒绝无效联动状态 %s"%[patch]):return
	var dedicated:=wire.duplicate(true)
	dedicated.players[6].skill_rule.id=Practice.SkillFx.RED_BLACK
	if not require(Practice.dedicated_status_count(dedicated)==0,"羁绊不计入原生专属状态"):return
	if not require(Practice.Status.timer_end(dedicated.statuses[2],dedicated.players[6])==0,"羁绊不套用红黑之魂计时"):return
	var bond_frame:=Motion.sample_timed(wire,5,3.5)
	if not require(Practice.SkillFx.sample(bond_frame,wire.events[5],wire.events[6],wire.players).is_empty(),"独立羁绊帧不能回退到原生特效"):return
	app=Offline.new()
	root.add_child(app)
	view.render(app,wire)
	view.set_process(false)
	if not require(at(1233).statuses.is_empty() and view.pitch.frame.notices.is_empty(),"不预告羁绊"):return
	var frame:=at(1234)
	var notices:=" ".join(frame.notices)
	if not require(frame.carrier==8 and frame.fx.name=="铲断" and "强突" in view.action.text,"保留拦截和被断的原生技能"):return
	if not require("天才领域" in notices and "双骄时代" in notices and "7号" in notices,"被断也要显示个人及联动目标"):return
	await process_frame
	if not require(at(1889).statuses.size()==2 and at(1890).statuses.size()==1,"联动按毫秒提前结束"):return
	frame=at(3300)
	if not require(frame.fx.get("stage")=="charge" and frame.fx.name=="重炮" and frame.notices.is_empty(),"同帧羁绊不遮挡原生蓄力、不提前显示"):return
	frame=at(3500)
	if not require(frame.fx.effect=="heavy_cavalry" and frame.fx.stage=="flight" and frame.shown.kind=="shot" and frame.carrier==-1,"保留原生射门特效和球路"):return
	if not require("王者之心改" in view.action.text and "双骄时代" in view.action.text and "重炮" in view.action.text,"战报技能名同帧展示"):return
	await process_frame
	frame=at(5399800)
	if not require(frame.fx.is_empty() and not frame.has("cast") and "王者之心" in view.action.text and "射门" in view.action.text,"无原生技能时不能冒充原生发动"):return
	view.finish()
	if not require(view.pitch.frame.statuses.is_empty() and view.pitch.frame.notices.is_empty(),"终场无残留"):return
	view.replay()
	if not require(" ".join(at(1234).notices)==notices,"重播恢复同帧文字"):return
	if not require(wire==original,"回放不修改战报"):return
	print("album bond replay OK")
	quit()
