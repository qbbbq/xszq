extends RefCounted

# Read only the frozen report. No live squad, rarity, RNG or settlement calls.
const ROLES:={"GK":"门将","DF":"后卫","MF":"中场","FW":"前锋"}

static func build(report:Dictionary) -> Dictionary:
	var rows:=[]
	for i in 14:
		var player:Dictionary=report.players[i]
		var role:=str(player.get("position","")) if i%7!=0 else "GK"
		rows.append({"id":i,"role":role,"goals":0,"assists":0,"shots":0,"passes":0,"dribbles":0,
			"cuts":0,"blocks":0,"saves":0,"fouls":0,"yellow":0,"red":0,"conceded":0})
	var passer:=-1
	var receiver:=-1
	var shooter:=-1
	for e in report.events:
		var a:=int(e.actor)
		var b:=int(e.target)
		var r:Dictionary=rows[a]
		match e.kind:
			"bond","collision","inertia":continue
			"pass":
				passer=-1
				shooter=-1
				if a!=b and a/7==b/7:
					r.passes+=1
					passer=a
					receiver=b
				continue
			"dribble":
				r.dribbles+=1
				if a==receiver and shooter<0:continue
			"shot":
				r.shots+=1
				if a!=receiver or shooter>=0 or e.get("rebound",false):passer=-1
				shooter=a
				continue
			"goal":
				r.goals+=1
				if passer>=0 and shooter==a and receiver==a:rows[passer].assists+=1
				if b%7==0 and a/7!=b/7:rows[b].conceded+=1
			"save":r.saves+=1
			"intercept":
				if e.get("detail","")=="block":r.blocks+=1
				else:r.cuts+=1
			"foul":r.fouls+=1
		# Broken possession, restart or resolved attempt cancels the assist chain.
		passer=-1
		receiver=-1
		shooter=-1
	for e in report.get("incidents",[]):
		var r:Dictionary=rows[int(e.player)]
		if e.kind=="yellow":r.yellow+=1
		elif e.kind in ["red","second_yellow"]:r.red=1
	var winners:=[]
	var best:=0
	for r in rows:
		grade(r)
		if r.points<=0:continue
		if r.points>best:
			best=r.points
			winners.clear()
		if r.points==best:winners.append(r.id)
	return {"rows":rows,"winners":winners}

static func grade(r:Dictionary):
	# Diminishing returns keep high-volume matches comparable. Shots alone earn nothing.
	var attack:=1.12*sqrt(float(r.goals))+0.77*sqrt(float(r.assists))
	var build_up:=minf(0.85,(0.14 if r.role=="MF" else 0.10)*sqrt(float(r.passes)))
	build_up+=minf(0.7,(0.19 if r.role=="FW" else 0.15)*sqrt(float(r.dribbles)))
	# Frequent midfield turnovers should not swamp decisive goals or stops.
	var volume:=sqrt(float(r.cuts))
	var defending:=(1.95 if r.role=="DF" else 1.40)*volume/(volume+3.5)
	defending+=minf(1.1,0.42*sqrt(float(r.blocks)))
	var keeping:=(0.78 if r.role=="GK" else 0.5)*sqrt(float(r.saves))-minf(1.5,0.22*r.conceded)
	var discipline:float=minf(0.6,0.1*r.fouls)+0.25*r.yellow+1.25*r.red
	r.points=roundi(1000*(attack+build_up+defending+keeping-discipline))
	r.rating=clampi(60+roundi(r.points/100.0),10,100)/10.0

static func highlights(r:Dictionary) -> String:
	var parts:=PackedStringArray()
	for pair in [["goals","进球"],["assists","助攻"],["saves","扑救"],["blocks","封堵"],["cuts","抢截"],["dribbles","过人"],["passes","传成"]]:
		if r[pair[0]]>0:parts.append("%d %s"%[r[pair[0]],pair[1]])
		if parts.size()==3:break
	return "   ·   ".join(parts)