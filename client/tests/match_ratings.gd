extends "res://tests/defense_motion.gd"

var settlements:=0

func run():
	var data:=sample_report()
	var pass_ok:=event(200,"pass",3,4,500)
	var shot:=event(400,"shot",4,7,850)
	var goal:=event(600,"goal",4,7,1000)
	var sample:={"players":data.players,"events":[event(0,"pass_start",3,4,200),pass_ok,event(300,"dribble",4,10,600),event(350,"inertia",10,10,600),shot,goal]}
	var result:=Practice.Ratings.build(sample)
	if not require(result.rows[3].passes==1 and result.rows[3].assists==1 and result.rows[4].goals==1 and result.winners==[4],"完成传球和助攻"):return
	for kind in ["intercept","loose","rewind","foul","halftime","save","kickoff","shot"]:
		sample.events=[pass_ok,event(300,kind,9,4,500),shot,goal]
		if not require(Practice.Ratings.build(sample).rows[3].assists==0,"断开助攻 "+kind):return
	shot.rebound=true
	sample.events=[pass_ok,shot,goal]
	if not require(Practice.Ratings.build(sample).rows[3].assists==0,"补射无助攻"):return
	sample.events=[event(0,"kickoff",4,4,500)]
	if not require(Practice.Ratings.build(sample).winners.is_empty(),"无贡献不强选"):return
	sample.events=[event(300,"save",7,4,900),event(400,"save",0,11,90)]
	if not require(Practice.Ratings.build(sample).winners==[0,7],"同分并列"):return
	sample.incidents=[{"kind":"yellow","player":7},{"kind":"second_yellow","player":7}]
	result=Practice.Ratings.build(sample)
	if not require(result.winners==[0] and result.rows[7].red==1 and result.rows[7].yellow==1,"两黄转红"):return
	for i in 14:data.players[i].position=["GK","DF","DF","MF","MF","FW","FW"][i%7]
	var busy:Dictionary=result.rows[5].duplicate()
	busy.role="MF"
	busy.cuts=71
	busy.passes=45
	busy.dribbles=6
	Practice.Ratings.grade(busy)
	if not require(busy.rating<8.5,"高频抢截不应独占评分"):return
	busy.role="DF"
	var old:int=busy.points
	Practice.Ratings.grade(busy)
	if not require(busy.points>old,"后卫防守贡献"):return
	var copy:=data.duplicate(true)
	app=Host.new()
	root.add_child(app)
	view.on_friendly_end=func():settlements+=1
	view.render(app,data)
	view.finish()
	if not require(node("MatchRatings")!=null and view.analysis_data.rows[8].blocks==1 and view.analysis_data.rows[8].cuts==2,"封堵与抢截不重记"):return
	await capture("score")
	node("MatchRatings").pressed.emit()
	if not require(node("Rating0")!=null and node("Rating6")!=null,"主队七人"):return
	node("TeamStats1").pressed.emit()
	if not require(node("Rating7")!=null and node("Rating13")!=null,"客队七人"):return
	await capture("ratings")
	node("BackToScore").pressed.emit()
	view.play_clip(0)
	view.finish()
	view.replay()
	view.finish()
	if not require(data==copy and settlements==1 and node("MatchMVP")!=null,"复看不写战报或结算"):return
	var args:=OS.get_cmdline_user_args()
	if not args.is_empty():
		var real:Dictionary=JSON.parse_string(FileAccess.get_file_as_string(args[0]))
		if not require(Practice.playable(real),"引擎战报格式"):return
		view.free()
		view=Practice.new()
		view.render(app,real)
		view.finish()
		print(view.mvp_text())
		await capture("engine-score")
		for side in 2:
			var totals:=[0,0,0,0]
			for slot in 7:
				var r:Dictionary=view.analysis_data.rows[side*7+slot]
				totals[0]+=r.goals
				totals[1]+=r.shots
				totals[2]+=r.saves
				totals[3]+=r.assists
			print(real.clubs[side]," goals/shots/saves/assists ",totals)
			if not require(totals[0]==real.score[side] and totals[1]==real.shots[side] and totals[2]==real.saves[side] and totals[3]<=totals[0],"双方战报汇总对账"):return
			view.show_ratings(side)
			await capture("engine-team%d"%side)
	print("PASS: 14 ratings, assists, cards, joint MVP, panel and single settlement")
	quit()