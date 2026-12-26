extends RefCounted

const LOCKS = ["freeze","confuse_lock"]
const Roster = preload("res://roster.gd")
const KINDS = ["stat","attribute","injury","stun","freeze","confuse","down","shot_chance","confuse_lock","protection"]
const BONDS = {"genius":"控球速度","king":"羁绊射门","duo":"联动进攻"}
const INCIDENTS = {"yellow":"黄牌","red":"红牌罚下","second_yellow":"两黄转红","exit":"受伤离场"}
const STATS = ["进攻","防守","组织","身体","守门"]
const LABELS = {"stun":"眩晕","freeze":"静止","confuse":"困惑","confuse_lock":"困惑","down":"倒地","protection":"防护中"}
const SYMBOLS = {"stun":"★","confuse":"?","down":"×","up":"↑","debuff":"↓","protection":"护"}
const COLORS = {"stun":Color("ffdc35"),"confuse":Color("e9a2ff"),"down":Color("ff9367"),"up":Color("93ff89"),"debuff":Color("ff7466"),"protection":Color("66eaff")}
const DARK = Color("16191ef5")

# Absorb conversion noise at whole milliseconds without rounding up a partial tick.
static func clock_ms(second:float) -> int:
	return floori(second*1000.0+0.000001)

static func remaining_seconds(end:float,second:float) -> int:
	return (maxi(0,clock_ms(end)-clock_ms(second))+999)/1000

static func instant(times:Array,i:int,row:Dictionary) -> int:
	return int(times[i]) if i<times.size() else int(row.second)*1000

static func span(times:Array,i:int,row:Dictionary) -> Array:
	return times[i] if i<times.size() else [int(row.start)*1000,int(row.end)*1000]

# Keep the original status objects intact and filter their timestamps in lockstep.
static func sample(intervals:Array,second:float,previous:float,incidents:Array=[],timing:Dictionary={}) -> Dictionary:
	var state:={"statuses":[],"status_ms":[],"totals":{},"recover":{},"down":{},"out":{},"yellow":{},"notices":[]}
	for i in incidents.size():
		var event:Dictionary=incidents[i]
		var at:=instant(timing.get("incident_ms",[]),i,event)/1000.0
		if second<at:continue
		var player:=int(event.player)
		if event.kind=="yellow":state.yellow[player]=true
		else:
			state.out[player]=true
			state.yellow.erase(player)
		if second-at<55:
			state.notices.append("%s%d号 %s"%["红" if player<7 else "蓝",player%7+1,INCIDENTS[event.kind]])
	for i in intervals.size():
		var s:Dictionary=intervals[i]
		var times:=span(timing.get("status_ms",[]),i,s)
		if second<times[0]/1000.0:continue
		var end:float=times[1]/1000.0
		var id:=int(s.target)
		if state.out.has(id):continue
		if (s.kind=="down" or s.kind in LOCKS) and end>previous:
			state.recover[id]=maxf(end,state.recover.get(id,0))
		if second>=end:continue
		if s.kind=="down":state.down[id]=true
		state.statuses.append(s)
		state.status_ms.append(times)
		if s.kind in ["stat","injury"]:
			var stat:=int(s.stat)
			if not state.totals.has(id):state.totals[id]={}
			state.totals[id][stat]=state.totals[id].get(stat,0)+int(s.percent)
	return state

static func append_transfers(frame:Dictionary,rows:Array,second:float,transfer_ms:Array=[]):
	for j in rows.size():
		var row:Dictionary=rows[j]
		var times:=span(transfer_ms,j,row)
		if second<times[0]/1000.0 or second>=times[1]/1000.0:continue
		for i in 14:
			if not row.points[i] or frame.out.has(i):continue
			frame.statuses.append({"source":row.source,"target":i,"kind":"transfer","stat":row.stat,"points":row.points[i]})
			frame.status_ms.append(times)

static func timer_end(status:Dictionary,player:Dictionary,times:Array=[]) -> float:
	if status.kind=="transfer" or BONDS.has(status.kind):return 0
	var rule=player.get("skill_rule")
	if not rule is Dictionary or not rule.get("id") is String:return 0
	if rule.id=="red_black_soul":return times[1]/1000.0 if times else status.end
	# 战报旧区间可能被未来刷新截断，不能拿它预告下一次发动。
	if rule.id=="blue_white_crown" and status.kind=="stat" and status.stat==0 and status.percent==4:
		return minf(5400,(times[0]/1000.0 if times else status.start)+900)
	return 0

static func paint(canvas:Control,frame:Dictionary,font:Font):
	if frame.statuses.is_empty():return
	var groups:=[{},{}]
	var icons:={}
	for index in frame.statuses.size():
		var s:Dictionary=frame.statuses[index]
		var id:=int(s.target)
		var kind:String=s.kind
		var text:String=LABELS.get(kind,"")
		if BONDS.has(kind):
			text="%s %+d%%"%[BONDS[kind],s.percent]
			kind="up"
		if kind=="transfer":
			kind="up" if s.points>0 else "debuff"
			text="掠夺 %s %+d点"%[STATS[int(s.stat)],s.points]
		if kind=="freeze":kind="stun"
		if kind=="confuse" and s.percent<0:text="困惑 防守/组织 %d%%"%s.percent
		if kind=="confuse_lock":kind="confuse"
		if kind=="injury":
			text="受伤 %s %+d%%"%[STATS[int(s.stat)],s.percent]
			kind="debuff"
		if kind=="shot_chance":
			text="进攻机会 %d%%"%s.percent
			kind="debuff"
		if kind=="attribute":
			var attr:=int(s.stat)
			var key:String=Roster.GROUPS[attr/3][attr%3]
			text="%s %+d%%"%[Roster.ATTR_NAMES[key],s.percent]
			kind="up" if s.percent>0 else "debuff"
		if kind=="stat":
			var net:=maxi(-100,frame.totals[id][int(s.stat)])
			if net==0:continue
			kind="up" if net>0 else "debuff"
			text="%s %+d%%"%[STATS[int(s.stat)],net]
		if not icons.has(id):icons[id]=[]
		if not icons[id].has(kind):icons[id].append(kind)
		var team:Dictionary=groups[id/7]
		var end:=timer_end(s,canvas.players[int(s.source)],frame.status_ms[index])
		if not team.has(text):team[text]={"kind":kind,"players":{},"end":end}
		# 控球效果的结束时间会泄露下次丢球，只给专属定时效果倒计时。
		if team[text].end!=end:team[text].end=0
		team[text].players[id]=true
	for id in icons:
		var p:Vector2=frame.poses[id].point
		var direction:=1 if p.x<1180 else -1
		for j in icons[id].size():
			var k:String=icons[id][j]
			var mid:=p+Vector2(direction*(23+20*(j%3)),-41+20*(j/3))
			canvas.draw_circle(mid,10,DARK,true,-1,true)
			canvas.draw_arc(mid,9,0,TAU,20,COLORS[k],1.5,true)
			canvas.draw_string(font,mid+Vector2(-10,6),SYMBOLS[k],HORIZONTAL_ALIGNMENT_CENTER,20,16,COLORS[k])
	for side in 2:
		var team:Dictionary=groups[side]
		if team.is_empty():continue
		var x:=12 if side==0 else 1000
		var rows:=mini(4,team.size())
		# 右侧为常驻音乐开关留出位置，宽屏时仍沿用原状态栏宽度。
		var compact:=side==1 and canvas.get_viewport_rect().size.x<1400
		if compact:x=992
		var width:=218 if compact else 268
		var rect:=Rect2(x,13,width,32+rows*24)
		canvas.draw_rect(rect,DARK)
		canvas.draw_rect(rect,Color("989a9e"),false,1)
		var tint:=Color("ff8880") if side==0 else Color("80ccff")
		canvas.draw_rect(Rect2(x,13,4,rect.size.y),tint)
		canvas.draw_string(font,Vector2(x+15,35),"红队状态" if side==0 else "蓝队状态",HORIZONTAL_ALIGNMENT_LEFT,210,16,tint)
		var row:=0
		for text in team:
			var item:Dictionary=team[text]
			var count:int=item.players.size()
			var who:="%d 人"%count if count>1 else "%d 号"%(int(item.players.keys()[0])%7+1)
			var remaining:=remaining_seconds(item.end,frame.second)
			var line:="%s %s"%[SYMBOLS[item.kind],text]
			var timer:="%02d:%02d"%[remaining/60,remaining%60] if remaining>0 else ""
			if row==3 and team.size()>4:
				line="另有 %d 项状态"%(team.size()-row)
				who=""
				timer=""
			var y:=59+row*24
			var right:=x+width-9
			var who_x:=right-40 if timer.is_empty() else right-90
			canvas.draw_string(font,Vector2(x+9,y),line,HORIZONTAL_ALIGNMENT_LEFT,who_x-x-9,14 if compact else 16,COLORS[item.kind])
			canvas.draw_string(font,Vector2(who_x,y),who,HORIZONTAL_ALIGNMENT_RIGHT,40,14 if compact else 15,Color.WHITE)
			canvas.draw_string(font,Vector2(right-49,y),timer,HORIZONTAL_ALIGNMENT_RIGHT,49,14 if compact else 15,Color("ffe3a1"))
			row+=1
			if row==rows:break
