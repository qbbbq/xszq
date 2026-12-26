extends SceneTree

const Motion = preload("res://match_motion.gd")

const Practice = preload("res://practice.gd")
var failures:=0
var view=Practice.new()

func expect(ok:bool,message:String):
	if not ok:
		failures+=1
		printerr("FAIL: ",message)

func event(kind:String,actor:int,target:int,x:int,second:int) -> Dictionary:
	var positions:=[]
	for i in 14:positions.append([50+i*65,300])
	if kind not in ["shot","goal"]:positions[target if kind=="pass" else actor]=[x,300]
	return {"kind":kind,"actor":actor,"target":target,"ball":[x,300],"positions":positions,"score":[0,0],"skill":"","second":second}

func frame(a:Dictionary,b:Dictionary,t:float) -> Dictionary:
	view.report.events=[a,b]
	view.index=0
	view.elapsed=lerpf(a.second,b.second,t)
	view.update_frame()
	return view.pitch.frame

func _initialize():
	view.pitch=Practice.Pitch.new()
	view.action=Label.new()
	view.clock=Label.new()
	view.score=Label.new()
	for node in [view.pitch,view.action,view.clock,view.score]:view.add_child(node)
	var players:=[]
	for i in 14:players.append({"name":"队员%d"%i})
	var start:=event("kickoff",6,6,500,0)
	var end:=event("end",6,6,500,5400)
	view.report={"events":[start,end],"players":players,"clubs":["红","蓝"],"score":[0,0],"shots":[0,0],"saves":[0,0]}
	expect(Practice.playable(view.report),"正常战报")
	check_statuses(start,end)
	for invalid in [null,{}, {"name":"   "},{"name":3}]:
		var broken:Dictionary=view.report.duplicate(true)
		broken.players[13]=invalid
		expect(not Practice.playable(broken),"拒绝无效姓名 %s"%[invalid])
	view.report.events=[event("save",7,6,950,100),event("pass",7,8,800,220)]
	view.elapsed=124.0
	view.update_frame()
	expect(view.action.text.contains("扑救"),"门将倒地抱球时不应解说传球："+view.action.text)
	expect("frame" in view.pitch,"球场应接收可重现的动作状态")
	if "frame" in view.pitch:
		check_outfield(start)
		check_labels()
		check_shot(6,7,1)
		check_shot(13,0,-1)
		check_resets()
		check_skill()
		check_red_black_soul()
		check_dribble_and_save(start,end)
	view.free()
	if failures==0:print("PASS: 姓名、跑动、传接、拦截、双向射门与扑救、复位、技能演出及暂停重播")
	quit(1 if failures else 0)

func check_dribble_and_save(start:Dictionary,last:Dictionary):
	var lock:={"source":6,"target":7,"kind":"confuse_lock","stat":0,"percent":0,"start":0,"end":75}
	var protection:=lock.merged({"kind":"protection","target":6},true)
	var shot:=event("shot",6,7,800,60)
	shot.positions[7]=[900,300]
	var block:=event("intercept",8,6,850,64)
	view.report.events=[start,shot,block,last]
	view.report.statuses=[lock,protection]
	expect(Practice.playable(view.report),"困惑门将由队友封堵，突破者防护中")
	var held:=frame(start,shot,0.9)
	expect(held.poses[7].point==Motion.project(start.positions[7]) and held.poses[7].dive==0,"困惑锁定期间门将原地不动")
	expect(held.totals.is_empty() and not held.recover.has(6),"困惑和防护不扣属性，防护不限制移动")
	view.report.statuses.append(lock.merged({"kind":"stat","stat":1,"percent":-20},true))
	expect(frame(start,last,60.0/5400).totals=={7:{1:-20}},"仅独立属性状态扣减")
	expect(frame(start,last,75.0/5400).statuses.is_empty(),"防护与困惑到期")
	view.report.statuses=[lock.merged({"kind":"confuse","percent":-10},true)]
	expect(not frame(start,shot,0.5).recover.has(7),"旧困惑不限制移动")
	view.report.statuses=[]
	var save:=event("save",7,6,950,64)
	save.skill="铁壁"
	frame(save,last,0)
	expect(not view.action.text.contains("直接扑救"),"普通扑救不标记直接成功")
	save.direct_save=true
	frame(shot,save,0.9)
	expect(not view.action.text.contains("直接扑救"),"不提前揭晓直接扑救")
	frame(save,last,0)
	expect(view.action.text.contains("直接扑救") and view.action.text.contains("铁壁"),"直接扑救保留门将技能")
	block.dribble_skill="幻步"
	block.skill="抢断"
	frame(block,last,0)
	expect(view.action.text.contains("红队  7 号") and view.action.text.contains("幻步") and view.action.text.contains("抢断") and view.pitch.frame.fx.actor==8,"被断后区分双方技能")
	view.report.events=[start,block,last]
	expect(Practice.playable(view.report),"接受前置突破技能")
	block.dribble_skill=42
	expect(not Practice.playable(view.report),"拒绝非字符串突破技能")

func check_statuses(start:Dictionary,last:Dictionary):
	var status:={"source":6,"target":10,"kind":"confuse","stat":0,"percent":0,"start":30,"end":75}
	view.report.statuses=[status]
	expect(Practice.playable(view.report),"合法状态区间")
	var single:=status.merged({"kind":"attribute","stat":14,"percent":12},true)
	view.report.statuses=[single]
	expect(Practice.playable(view.report),"接受手控球加成")
	var sampled:=frame(start,last,30.0/5400)
	expect(sampled.statuses==[single] and sampled.totals.is_empty(),"单项属性不混入五组属性")
	for invalid in [-1,1.5,15]:
		view.report.statuses=[single.merged({"stat":invalid},true)]
		expect(not Practice.playable(view.report),"拒绝越界单项属性")
	for change in [{"end":30},{"kind":"invalid"},{"target":14},{"source":-1},{"stat":5},{"percent":"20"},{"start":0.5}]:
		view.report.statuses=[status.merged(change,true)]
		expect(not Practice.playable(view.report),"拒绝错误状态：%s"%[change])
	view.report.statuses=[status,status.merged({"kind":"stat","stat":2,"percent":-25},true)]
	var active:=frame(start,last,30.0/5400)
	expect(active.has("statuses"),"回放未采样状态")
	if active.has("statuses"):
		expect(active.statuses.size()==2 and active.statuses[0].target==10,"起始秒包含控制与属性")
		expect(frame(start,last,29.0/5400).statuses.is_empty(),"不能提前显示状态")
		expect(frame(start,last,75.0/5400).statuses.is_empty(),"到期秒立即消失")
		expect(frame(start,last,30.0/5400).statuses==active.statuses,"重播可恢复区间")
	var defense:={"source":1,"target":0,"kind":"stat","stat":1,"percent":6,"start":251,"end":1151}
	var chance:={"source":1,"target":7,"kind":"shot_chance","stat":0,"percent":-8,"start":251,"end":551}
	view.report.statuses=[defense,chance]
	expect(Practice.playable(view.report),"红黑之魂战报应接受 shot_chance 状态")
	var at_steal:=frame(start,last,251.0/5400)
	expect(at_steal.statuses==[defense,chance] and not at_steal.totals.has(7),"进攻机会抑制不应扣减对方进攻属性")
	expect(frame(start,last,551.0/5400).statuses==[defense],"第 551 秒仅进攻机会抑制到期")
	expect(frame(start,last,1151.0/5400).statuses.is_empty(),"第 1151 秒防守增益到期")
	var slow:=status.merged({"kind":"stat","stat":1,"percent":-20},true)
	view.report.statuses=[slow,slow.merged({"source":5},true)]
	var stacked:=frame(start,last,40.0/5400)
	expect(stacked.get("totals",{}).get(10,{}).get(1)==-40,"同目标不同来源防守减益应合计")
	view.report.statuses=[status.merged({"kind":"down","target":4,"start":0,"end":48},true)]
	var passed:=event("pass",6,4,460,60)
	var waiting:=frame(start,passed,0.5)
	var standing:=frame(start,passed,0.9)
	var origin:=Practice.Motion.project(start.positions[4])
	expect(waiting.poses[4].get("down",false) and waiting.poses[4].point==origin,"倒地接应人不提前移动")
	expect(not standing.poses[4].get("down",false) and standing.poses[4].point!=origin,"起身后继续接应")
	var run:=event("dribble",4,8,420,60)
	var carrier:=frame(event("pass",6,4,310,0),run,0.5)
	expect(carrier.poses[4].point==origin and carrier.ball==origin,"倒地期间不提前带球")
	view.report.statuses[0].start=2670
	view.report.statuses[0].end=2820
	var half:=frame(event("halftime",6,6,500,2700),event("kickoff",13,13,500,2730),0.4)
	expect(half.poses[4].get("down",false),"跨中场保留计时姿势")
	view.report.erase("statuses")

func check_outfield(start:Dictionary):
	var passed:=event("pass",6,4,330,60)
	var before:=frame(start,passed,0.05)
	expect(before.carrier==6 and before.ball==before.poses[6].point,"传球前球留在脚下")
	var flight:=frame(start,passed,0.5)
	expect(flight.carrier==-1 and flight.focus==6 and flight.receiver==4 and flight.height>0,"传球飞行无持球人，标出传接双方")
	expect(view.action.text.contains("传球"),"飞行解说")
	view.paused=true
	view.advance(10.0)
	expect(view.pitch.frame==flight and view.elapsed==30.0,"暂停冻结动作")
	view.paused=false
	var arrive:=frame(start,passed,0.99)
	expect(arrive.poses[4].get("sprite",-1)==32,"到脚时使用收臂停球帧")
	expect(frame(start,passed,Motion.PASS_RELEASE).poses[6].get("sprite",-1)==25,"传球触球帧")
	expect(arrive.carrier==4 and arrive.ball.is_equal_approx(arrive.poses[4].point),"球到脚才移交持球标记")
	expect(frame(start,passed,0.5)==flight,"重复采样一致")
	var run:=event("dribble",4,9,420,120)
	var step:=frame(passed,run,0.42)
	expect(step.poses[4].get("sprite",-1) in Motion.Runner.RUN_COLUMNS,"跑动使用循环步态")
	expect(step.carrier==4 and step.poses[4].stride!=0 and step.poses[0].stride==0,"跑动与站立区分")
	expect(step.ball.distance_to(step.poses[4].point)<20 and step.height>0,"带球贴近跑动者")
	var steal:=event("intercept",9,4,490,180)
	steal.skill="测试拦截"
	var contest:=frame(run,steal,0.8)
	expect(contest.focus!=9 and contest.receiver==-1 and not view.action.text.contains("拦截") and contest.shown.skill=="","拦截结果不提前显示")
	expect(frame(steal,event("pass",9,10,400,240),0.0).carrier==9,"拦截成功后换人")
	passed.skill="上一脚技能"
	for prior in [passed,start]:
		var actor:int=prior.target
		var stopped:=event("intercept",9,actor,460,prior.second+60)
		var touch:=frame(prior,stopped,0.22)
		expect(touch.poses[actor].kick>0,"被拦截前应有触球动作")
		var loose:=frame(prior,stopped,0.8)
		expect(loose.shown.skill=="" and loose.shown.actor==actor and view.action.text.contains("出球") and loose.receiver==-1,"球权未定时不残留旧目标、技能或提前宣判")

func check_labels():
	var start:=event("kickoff",6,6,500,0)
	var passed:=event("pass",6,4,500,60)
	view.report.players[4].name="长姓名测试队员甲乙丙丁"
	for pos in [[500,0],[500,300],[0,600],[1000,600]]:
		for e in [start,passed]:
			e.positions[4]=pos
			e.positions[6]=pos
			e.positions[13]=[pos[0],mini(600,pos[1]+6)]
		frame(start,passed,0.5)
		var tags:Array=view.pitch.name_tags(ThemeDB.fallback_font)
		expect(view.pitch.has_method("draw_order") and view.pitch.draw_order().find(6)>view.pitch.draw_order().find(13),"重叠时不能让无关球员挡住传球者")
		expect(tags.size()==2 and tags[0].text=="队员6" and tags[1].text.begins_with("接应") and tags[1].text.ends_with("…"),"姓名对应战报，长名省略")
		expect(not tags[0].rect.intersects(tags[1].rect),"两人同位置时姓名错层")
		for tag in tags:
			expect(Rect2(0,74,1280,574).encloses(tag.rect) and not Rect2(360,0,560,164).intersects(tag.rect),"标识不遮挡比分、技能或控制栏")

func check_shot(striker:int,keeper:int,direction:int):
	var x:=500+direction*250
	var run:=event("dribble",striker,8,x,0)
	var shot:=event("shot",striker,keeper,500+direction*350,60)
	var save:=event("save",keeper,striker,500+direction*450,64)
	var goal:=event("goal",striker,keeper,500+direction*500,64)
	for e in [run,shot,goal,save]:
		e.positions[striker]=[x,300]
		e.positions[keeper]=save.ball
	var wind:=frame(run,shot,0.58)
	var strike:=frame(run,shot,0.74)
	var contact:=frame(run,shot,Motion.SHOT_RELEASE)
	expect(contact.poses[striker].get("sprite",-1)==25 and contact.poses[striker].facing==direction,"双向射门触球帧")
	expect(wind.poses[striker].get("sprite",-1) in range(16,25) and strike.poses[striker].get("sprite",-1) in range(26,32),"后摆和随摆分居触球前后")
	var planted:Vector2=contact.poses[striker].point-Vector2(direction*contact.poses[striker].foot_offset,0)
	for progress in [0.49,0.58,0.74,0.85,0.885]:
		var foot:Dictionary=frame(run,shot,progress).poses[striker]
		expect(foot.point-Vector2(direction*foot.foot_offset,0)==planted,"射门支撑脚滑动：%s，朝向 %s"%[progress,direction])
	expect(wind.poses[striker].kick<0 and wind.carrier==striker and wind.height==0,"蓄力未离脚")
	expect(strike.poses[striker].kick>0 and strike.carrier==-1 and (strike.ball.x-wind.ball.x)*direction>0,"起脚前向射门")
	for outcome in [goal,save]:
		var airborne:=frame(shot,outcome,0.8)
		expect(airborne.shown.kind=="shot" and airborne.carrier==-1 and airborne.receiver==-1,"射门不剧透结果")
	var release:=event("pass",keeper,keeper+1,500+direction*280,184)
	for gap in [450,269]:
		save.ball=[500+direction*gap,300]
		shot.ball=[500+direction*int((250+gap)/2),300]
		for e in [run,shot,save]:e.positions[keeper]=save.ball
		var last:=frame(shot,save,0.999)
		var first:=frame(save,release,0.0)
		var incoming:Vector2=last.ball-Vector2(0,8+last.height)
		var caught:=Practice.Pitch.Runner.gloves(first.poses[keeper])
		expect(incoming.distance_to(caught)<1 and (caught.x-incoming.x)*direction>=0,"双向远近扑救接触点不回跳：%s → %s"%[incoming,caught])
	var held:=frame(save,release,0.2)
	var rising:=frame(save,release,0.31)
	for i in range(21,46):
		var pose:Dictionary=frame(save,release,i/100.0).poses[keeper]
		if pose.hold>0 and pose.kick!=0:
			expect(false,"抱球时不应已蓄力踢球，进度 %d%%"%i)
			break
	var out:=frame(save,release,0.5)
	expect(held.poses[keeper].facing==-direction and held.poses[keeper].dive>0.85 and held.carrier==keeper and held.poses[keeper].hold>0,"双向扑救抱球")
	expect(rising.poses[keeper].dive<held.poses[keeper].dive and rising.poses[keeper].dive>0 and rising.shown.kind=="save","先起身再出球")
	expect(out.poses[keeper].dive==0 and out.carrier==-1 and out.shown.kind=="pass","站稳出球")

func check_resets():
	var kickoff:=event("kickoff",13,13,500,2730)
	for kind in ["goal","halftime"]:
		var pause:=event(kind,6,7,1000,2700)
		var wait:=frame(pause,kickoff,0.6)
		var reset:=frame(pause,kickoff,0.98)
		expect(wait.ball.x>1100 and wait.carrier==-1 and reset.ball.x==640 and reset.carrier==-1,"死球不倒飞或提前持球")
		expect(wait.focus==-1 or kind=="goal","中场无姓名")

func check_skill():
	var run:=event("dribble",6,10,700,20)
	var shot:=event("shot",6,7,820,80)
	var save:=event("save",7,6,940,84)
	var after:=event("pass",7,8,800,200)
	var player:Dictionary=view.report.players[6]
	player.skill_rule={"id":"test","trigger":"shot","effect":"heavy_cavalry","dedicated":true,"bonus":20,"cooldown":300}
	var plain:=frame(run,shot,0.9)
	expect(plain.has("fx"),"缺少技能演出采样")
	if not plain.has("fx"):return
	expect(plain.fx.is_empty(),"配置不能代替实际发动记录")
	shot.skill="测试专属射门"
	var charge:=frame(run,shot,0.58)
	expect(charge.fx.get("stage")=="charge" and charge.fx.get("effect")=="heavy_cavalry" and charge.carrier==6,"按规则预热，不依赖姓名或技能中文名")
	var flight:=frame(run,shot,0.9)
	expect(flight.ball==plain.ball and flight.fx.get("stage")=="flight" and flight.fx.actor==6,"技能不修改球路和赛果")
	expect(frame(shot,save,0.8).fx.get("stage")=="flight" and frame(save,after,0.0).fx.is_empty(),"射门演出延续至扑救前")
	expect(frame(run,shot,0.9)==flight,"技能重播应一致")
	for invalid in [null,{}, {"effect":7}]:
		player.skill_rule=invalid
		expect(frame(run,shot,0.9).fx.get("effect")=="basic","不可信规则回退基础光效")
	player.erase("skill_rule")
	expect(frame(run,shot,0.9).fx.get("effect")=="basic","兼容旧版战报")
	shot.skill=""
	var passed:=event("pass",4,6,700,20)
	var stolen:=event("intercept",9,4,690,20)
	for e in [passed,run,stolen,save]:
		e.skill="动作测试"
		var owner:Dictionary=view.report.players[e.actor]
		owner.skill_rule={"id":"test","trigger":e.kind,"effect":e.kind,"bonus":20,"cooldown":300,"dedicated":false}
		var state:=frame(e,after if e==save else shot,0.05)
		expect(state.fx.get("effect")==e.kind and state.fx.actor==e.actor,"动作技能应由真实发动者显示："+e.kind)
		owner.skill_rule.effect="heavy_cavalry"
		expect(frame(e,shot if e!=save else after,0.05).fx.get("effect")=="basic","非射门不能显示射门专属光效")
		owner.skill_rule.effect=e.kind
		owner.skill_rule.erase("id")
		expect(frame(e,shot if e!=save else after,0.05).fx.get("effect")=="basic","缺失规则标识回退")
	expect(frame(passed,shot,0.59).fx.is_empty() and not view.action.text.contains("动作测试"),"普通射门蓄力不保留旧传球技能")

func check_red_black_soul():
	var run:=event("dribble",10,1,420,191)
	var steal:=event("intercept",1,10,380,251)
	var after:=event("pass",1,3,480,311)
	var player:Dictionary=view.report.players[1]
	var rule:={"id":"red_black_soul","trigger":"intercept","effect":"red_black_soul","dedicated":true,"bonus":0,"direct_chance":35,"cooldown":900}
	player.skill_rule=rule
	player.skill="红黑之魂"
	player.active=true
	expect(frame(steal,after,0.0).fx.is_empty() and not view.action.text.contains(player.skill),"普通拦截不能仅凭激活配置显示红黑之魂")
	steal.skill=player.skill
	var before:=frame(run,steal,0.999)
	expect(before.fx.is_empty() and before.shown.skill=="" and not view.action.text.contains(player.skill),"拦截前不能预告红黑之魂")
	var fx:Dictionary=frame(steal,after,0.0).fx
	var invalid_player:={"skill_rule":null}
	expect(Practice.SkillFx.rule_for(invalid_player).is_empty(),"空规则应安全降级")
	expect(fx.get("effect")=="red_black_soul" and fx.get("actor")==1 and fx.get("name")==steal.skill,"第 251 秒技能拦截应显示 red_black_soul，实际：%s"%fx.get("effect"))
	for change in [{"trigger":"shot"},{"dedicated":false},{"effect":"heavy_cavalry"},{"id":""},{"direct_chance":101}]:
		player.skill_rule=rule.merged(change,true)
		expect(frame(steal,after,0.0).fx.get("effect")=="basic","红黑之魂错误规则应回退 basic：%s"%[change])
