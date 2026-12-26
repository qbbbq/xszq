extends "res://practice.gd"

# Only this offline host offers real-duration excerpts. The full-match option
# always goes through the regular Practice display-time mapping.
const TITLES := ["贴身逼抢","斜插截传","封路未及","身后补位","全场"]
const NAVY := Color("101f34f5")
const MINT := Color("70f3d1")
var clips := []
var selected := 0
var buttons: Array[Button] = []
var pause_button:Button
var speed_button:Button
var hints_button:Button
var slider:HSlider
var timer:Label
var match_label:Label
var time_label:Label
var hud:Control
var traits:Panel
var trait_text:Label
var scoreboard:Panel

func visibility(i:int, at:int, role:String) -> float:
	# Prefer uninterrupted examples where the runner isn't hidden behind a
	# teammate. Never move a player, the ball or the camera to clear a shot.
	var rating:=0.0
	for delta in [-800,-320,-80,0,150,480]:
		var ms:=maxi(0,at+delta)
		elapsed=ms/1000.0
		update_frame()
		var f:Dictionary=pitch.frame
		var p:Dictionary=f.poses[i]
		if not Rect2(30,78,1220,530).has_point(p.anchor):return -INF
		if p.role==role:rating+=1
		for j in 14:
			if i==j or f.out.has(j):continue
			var other:Dictionary=f.poses[j]
			var gap:Vector2=(p.anchor-other.anchor)*Vector2(1,0.62)
			if delta==0 and p.action=="late" and gap.length()<=30:return -INF
			rating-=maxf(0.0,45-gap.length())*(0.6 if delta==0 else 0.18)
		if delta==0 and role=="lane" and p.action=="late":
			rating+=minf(10,f.ball.distance_to(p.anchor)/8.0)
			if (f.ball_center-p.anchor+Vector2(0,43)).length()<30:rating-=8
	return rating

func find_clips() -> bool:
	var track:=actions.track
	var best := [-INF,-INF,-INF,-INF]
	clips.resize(4)
	# Choose from this report, not a list of staged actors, paths or timecodes.
	for a in report.motion.get("attempts",[]):
		var at:=int(a.ms)
		var i:=int(a.actor)
		var kind:=2
		if a.kind!="late":
			if not a.has("event_index"):continue
			var e:Dictionary=report.events[int(a.event_index)]
			if e.kind!="intercept" or e.get("detail") not in ["tackle","pass"]:continue
			kind=0 if e.detail=="tackle" else 1
		var start:=maxi(0,at-3300)
		var rating:=0.0
		var matched:=false
		for seg in track.roles.get(i,[]):
			if seg.role!=("press" if kind==0 else "lane"):continue
			if seg.start_ms<at and seg.end_ms>=at-1200:
				matched=true
				rating+=minf(at-seg.start_ms,seg.end_ms-seg.start_ms)*0.003
		for ms in range(start,at,120):
			var p:=track.sample(i,ms)
			rating+=minf(0.75,p.past.length())
			if p.wire.distance_to(track.ball(ms))>260:rating-=0.45
		if not matched:continue
		rating+=visibility(i,at,"press" if kind==0 else "lane")
		if rating<=best[kind]:continue
		best[kind]=rating
		clips[kind]={"start":start,"at":at,"end":mini(5399999,at+1700),"actor":i}
	for s in report.motion.get("segments",[]):
		if s.role!="cover" or s.end_ms-s.start_ms<800:continue
		var i:=int(s.actor)
		var start:=int(s.start_ms)
		var end:=mini(int(s.end_ms),start+3600)
		var score_run:=0.0
		for ms in range(start,end,150):
			var p:=track.sample(i,ms)
			var gap:Vector2=(p.wire-track.ball(ms)).abs()
			if gap.x<225 and gap.y<135:score_run+=p.future.length()
			else:score_run-=0.65
		if score_run+6<=best[3]:continue
		score_run+=visibility(i,(start+end)/2,"cover")
		if score_run<=best[3]:continue
		best[3]=score_run
		clips[3]={"start":maxi(0,start-400),"at":(start+end)/2,"end":mini(5399999,end+1200),"actor":i}
	clips.append({"start":0,"at":0,"end":5400000})
	return not clips.has(null)

func boot(host, data:Dictionary) -> bool:
	render(host,data)
	if not actions:return false
	actions.close_up=true
	if not find_clips():
		actions.close_up=false
		return false
	for child in get_children():
		if child!=pitch:child.hide()
	pitch.hints=false
	hud=Control.new()
	place(self,hud,0,0,1280,720)
	hud.draw.connect(focus_pointer)
	var bar:=box(hud,20,18,376,42,NAVY,Color.TRANSPARENT,3)
	scoreboard=bar
	box(bar,0,0,6,42,Color("ff664b"))
	center(bar,report.clubs[0],6,0,78,42,20,LIGHT,true)
	box(bar,84,0,96,42,Color("fff0c6"))
	match_label=center(bar,"",84,0,96,42,23,NAVY,true)
	center(bar,report.clubs[1],180,0,78,42,20,LIGHT,true)
	box(bar,258,0,6,42,Color("508aff"))
	time_label=center(bar,"",264,0,112,42,18,GOLD,true)
	traits=box(hud,365,567,550,40,NAVY,Color.TRANSPARENT,5)
	traits.name="Traits"
	trait_text=center(traits,"",0,0,550,40,17,LIGHT,true)
	box(hud,0,632,1280,88,NAVY)
	slider=HSlider.new()
	place(hud,slider,20,621,1240,23)
	slider.mouse_filter=Control.MOUSE_FILTER_STOP
	slider.focus_mode=Control.FOCUS_NONE
	slider.step=1
	for state in ["slider","grabber_area","grabber_area_highlight"]:
		var line:=skin(Color("40566e") if state=="slider" else MINT,Color.TRANSPARENT,2)
		line.set_content_margin_all(3)
		slider.add_theme_stylebox_override(state,line)
	slider.value_changed.connect(seek)
	for k in TITLES.size():buttons.append(chip(TITLES[k],18+k*113,106,choose.bind(k)))
	timer=center(hud,"",586,653,173,46,16,Color("bed5e7"),true)
	pause_button=chip("暂停",769,100,pause)
	speed_button=chip("1×",878,90,change_speed)
	chip("重播",977,100,restart)
	hints_button=chip("显示提示",1086,171,toggle_hints)
	speed=1.0
	choose(0)
	return true

func chip(title:String, x:int, w:int, handler:Callable) -> Button:
	var b:=button(hud,title,x,654,w,44,handler,false,true,17)
	decorate(b,false)
	return b

func decorate(b:Button, active:bool):
	for state in ["normal","hover","pressed","hover_pressed"]:
		var col:=MINT if active else Color("213750")
		b.add_theme_stylebox_override(state,skin(col if state=="normal" else col.lightened(0.15),Color.TRANSPARENT,6))
		b.add_theme_color_override("font_color" if state=="normal" else "font_"+state+"_color",NAVY if active else LIGHT)

func choose(k:int):
	selected=k
	for j in buttons.size():decorate(buttons[j],j==selected)
	var clip:Dictionary=clips[k]
	actions.close_up=clip.has("actor")
	if clip.has("actor"):
		var i:int=clip.actor
		var stats:Dictionary=report.players[i].get("attributes",{})
		var values:=[]
		for key in ["aggression","tackling","awareness","speed"]:
			var v=stats.get(key)
			values.append(str(int(v)) if v is float or v is int else "—")
		trait_text.text="%s  %d 号    侵略性 %s    抢断 %s    意识 %s    速度 %s"%([report.clubs[i/7],i%7+1]+values)
		trait_text.add_theme_color_override("font_color",TEAM_COLORS[i/7].lightened(0.3))
	slider.min_value=0
	slider.max_value=clip.end-clip.start
	restart()

func restart():
	var rate:=speed
	replay()
	speed=rate
	elapsed=clips[selected].start/1000.0
	update_frame()
	sync_hud()

func seek(offset:float):
	if summary.get_child_count()>0:clear(summary)
	paused=true
	elapsed=(clips[selected].start+clampf(offset,0,slider.max_value))/1000.0
	update_frame()
	sync_hud()

func pause():
	if Status.clock_ms(elapsed)>=clips[selected].end:restart()
	else:toggle_pause()
	sync_hud()

func change_speed():
	cycle_speed()
	sync_hud()

func toggle_hints():
	pitch.hints=not pitch.hints
	pitch.queue_redraw()
	sync_hud()

func sync_hud():
	var ms:=Status.clock_ms(elapsed)
	var offset:int=ms-clips[selected].start
	slider.set_value_no_signal(offset)
	match_label.text=score.text
	scoreboard.position.x=452 if pitch.hints else 20
	traits.visible=pitch.hints and selected!=4
	if traits.visible:
		var p:Dictionary=pitch.frame.poses[clips[selected].actor]
		traits.position.y=84 if p.point.y>540 else 567
	time_label.text="%02d : %02d"%[ms/60000,(ms/1000)%60]
	timer.text="%.2f / %.2f 秒"%[offset/1000.0,slider.max_value/1000.0] if selected!=4 else "全场 · 压缩时间"
	pause_button.text="继续" if paused else "暂停"
	speed_button.text=String.num(speed).trim_suffix(".0")+"×"
	hints_button.text="隐藏提示" if pitch.hints else "显示提示"
	hud.queue_redraw()

func focus_pointer():
	if not traits.visible:return
	var i:int=clips[selected].actor
	if pitch.frame.out.has(i):return
	var p:Dictionary=pitch.frame.poses[i]
	var pos:Vector2=p.anchor-Vector2(0,35*p.size)
	hud.draw_colored_polygon(PackedVector2Array([pos,pos+Vector2(-9,-11),pos+Vector2(9,-11)]),MINT)

func _process(delta:float):
	if paused or not hud:return
	advance(delta,selected!=4)
	if Status.clock_ms(elapsed)>=clips[selected].end:
		if selected==4:paused=true
		else:choose((selected+1)%4)
	sync_hud()

func _unhandled_key_input(e:InputEvent):
	if not e.is_pressed() or not e is InputEventKey:return
	match e.keycode:
		KEY_SPACE:pause()
		KEY_LEFT:seek(slider.value-250)
		KEY_RIGHT:seek(slider.value+250)
		KEY_R:restart()
		KEY_H:toggle_hints()
		KEY_ESCAPE:get_tree().quit()
