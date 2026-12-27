extends "res://tests/defense_motion.gd"

var settlements:=0

func run():
	app=Host.new()
	root.add_child(app)
	var data:=sample_report()
	data.players[7].attributes={"reaction":240}
	var copy:=data.duplicate(true)
	view.on_friendly_end=func():settlements+=1
	view.render(app,data)
	view.finish()
	if not require(view.clips.size()==1 and settlements==1,"只选扑救、排除封堵"):return
	var clip:Dictionary=view.clips[0]
	if not require(clip.slow<0.64 and clip.start<clip.kick and clip.stop>clip.impact,"反应属性与时钟"):return
	view.play_clip(0)
	var start:=view.elapsed
	view.toggle_pause()
	view.advance(0.5)
	if not require(start==view.elapsed,"暂停集锦"):return
	view.toggle_pause()
	var seen:=false
	for i in 2000:
		view.advance(0.016)
		if view.index==12:seen=true
		if view.clip_index<0:break
	if not require(seen and view.elapsed==5400 and settlements==1 and data==copy,"扑救回放不重复结算、不修改战报"):return
	view.play_clip(0)
	view.finish()
	view.replay()
	if not require(view.elapsed==0 and view.clip_index==-1 and settlements==1,"退出并整场重播"):return
	var shot:=event(1000,"shot",4,7,550,{"speed":105})
	var goal:=event(1500,"goal",4,7,1000)
	var events:=[event(0,"kickoff",4,4,500),shot,goal,event(6000,"kickoff",11,11,500)]
	var times:=PackedFloat64Array([0,15,22,60])
	var sample:={"events":events,"players":data.players}
	if not require(Practice.Reel.build(sample,times)[0].label=="世界波","远射距离和球速"):return
	goal.kind="rewind"
	if not require(Practice.Reel.build(sample,times).is_empty(),"越位无效进球不入选"):return
	goal.kind="goal"
	shot.ball=[850,300]
	if not require(Practice.Reel.build(sample,times)[0].label=="单刀破门","近距离无防守"):return
	shot.positions[8]=[860,290]
	shot.positions[9]=[870,295]
	if not require(Practice.Reel.build(sample,times)[0].label=="门前混战","门前防守人数"):return
	shot.rebound=true
	if not require(Practice.Reel.build(sample,times)[0].label=="补射破门","补射标签"):return
	print("PASS: 精彩集锦")
	quit()