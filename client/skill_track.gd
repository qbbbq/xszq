extends RefCounted

const Plan=preload("res://skill_plan.gd")
const Film=preload("res://skill_film.gd")
var cues:Array=[]
var next:=0
var film:Film
var roster:Array=[]

func bind(view:Control):
	film=Film.new()
	film.live=true
	view.add_child(film)

# Never infer a version from a club instance ID, display name or skill name.
static func version_of(p:Dictionary,i:int,club:Array,nation:bool) -> int:
	if Plan.number(p.get("version_id"),1,Plan.MAX_ID):return int(p.version_id)
	# publicRosterReport strips version_id. The compiled rule retains a canonical,
	# version-specific key even on the opposing team and archived replays.
	var rule=p.get("skill_rule")
	if rule is Dictionary and rule.get("id") is String:
		var key:String=rule.id
		if key=="blue_white_crown":return 105
		if key=="red_black_soul":return 301
		for prefix in ["version_","custom_"]:
			if not key.begins_with(prefix):continue
			var suffix:=key.trim_prefix(prefix)
			if suffix.length()<=16 and suffix.is_valid_int() and str(suffix.to_int())==suffix and Plan.number(suffix.to_int(),1,Plan.MAX_ID):return suffix.to_int()
	if not Plan.number(p.get("id"),1,Plan.MAX_ID):return 0
	if nation and i>=7:return int(p.id)
	if i<7:
		for owned in club:
			if owned.get("id")==p.id and Plan.number(owned.get("version_id"),1,Plan.MAX_ID):return int(owned.version_id)
	return 0

func prepare(items,report:Dictionary,club:Array,nation:bool,now:int):
	cues.clear()
	roster=report.get("players",[])
	next=0
	if film:film.hide()
	if not items is Array:return
	var plans:={}
	for p in items:
		if Plan.length_ms(p):plans[int(p.skill_id)]=p
	if plans.is_empty():return
	var roles:=[]
	for i in report.players.size():
		var player:Dictionary=report.players[i]
		var plan:Dictionary=plans.get(version_of(player,i,club,nation),{})
		# An archived report can predate a rename. Compare both the frozen
		# roster (when available) and the actual cast; marks have no cast name.
		if player.has("skill") and player.skill!=plan.get("name"):plan={}
		roles.append(plan)
	for i in report.events.size():
		var e:Dictionary=report.events[i]
		var actor:=int(e.actor)
		if e.get("skill","")=="" or roles[actor].get("name")!=e.skill:continue
		# dribble_skill on an intercept belongs to the defeated attacker.
		# Only the defender's actual cast can produce a cut-in here.
		var action:String="pass" if e.kind=="pass_start" else e.kind
		if roles[actor].get("trigger")!=action:continue
		if e.kind in ["pass_start","shot"] and not resolved_success(report.events,i):continue
		append_cue(roles,int(e.get("ms",e.second*1000)),action,actor,int(e.target))
	var marks:Array=report.get("marks",[])
	var times:Array=report.get("mark_ms",[])
	for j in marks.size():
		var m:Dictionary=marks[j]
		if report.players[int(m.actor)].get("skill","")=="":continue
		append_cue(roles,int(times[j] if j<times.size() else m.second*1000),"mark",int(m.actor),int(m.target))
	# Match the server's contact exactly. A repeated result or cue is ambiguous;
	# never guess from odds, generic incidents, names or nearest timestamps.
	var outcomes:={}
	var results=report.get("contact_results",[])
	if results is Array:
		for row in results:
			if not row is Dictionary or not Plan.number(row.get("actor"),0,13) or not Plan.number(row.get("target"),0,13) or not Plan.number(row.get("ms"),0,5400000):continue
			var key:=Vector3i(row.actor,row.target,row.ms)
			if key.x/7==key.y/7:continue
			outcomes[key]=row.kind if not outcomes.has(key) and row.get("kind") in Plan.OUTCOMES else ""
	var counts:={}
	for cue in cues:
		var key:=Vector3i(cue.actor,cue.target,cue.at)
		counts[key]=counts.get(key,0)+1
	for cue in cues:
		var key:=Vector3i(cue.actor,cue.target,cue.at)
		if counts[key]==1 and cue.plan.has("outcomes") and cue.valid_target:
			cue.outcome=outcomes.get(key,"")
			if cue.outcome=="exit" and cue.plan.scenes.any(func(part):return part.kind=="sweep"):cue.outcome=""
	cues.sort_custom(func(a,b):return a.at<b.at)
	reset(now)

# A launch is not a result. Keep native playback for failed or unfinished
# actions so the winner's interception/save and the real landing remain visible.
static func resolved_success(events:Array,index:int) -> bool:
	var launch:Dictionary=events[index]
	for j in range(index+1,events.size()):
		var result:Dictionary=events[j]
		if result.kind in ["bond","inertia","collision"]:continue
		if result.actor!=launch.actor:return false
		if launch.kind=="shot":return result.kind=="goal"
		return result.kind=="pass" and result.target==launch.target
	return false

func append_cue(roles:Array,at:int,trigger:String,actor:int,other:int):
	if actor<0 or actor>=roles.size() or roles[actor].get("trigger")!=trigger:return
	var valid:=other!=actor and other>=0 and other<14
	if (not valid or actor/7==other/7) and roles[actor].scenes.any(func(part):return part.kind=="sweep"):return
	if not valid:other=8 if actor<7 else 6
	cues.append({"at":at,"actor":actor,"target":other,"plan":roles[actor],"valid_target":valid,"outcome":""})

func reset(now:int):
	film.hide()
	next=0
	while next<cues.size() and cues[next].at<now:next+=1

# Presentation follows the match; never suspend, seek or write to the match itself.
# Busy cut-ins discard overlaps rather than queuing stale events over the score screen.
func tick(now:int,delta:float):
	if film.visible:film.seek(film.cursor+delta*1000)
	while next<cues.size() and cues[next].at<=now:
		var cue:Dictionary=cues[next]
		next+=1
		if not film.visible:film.start(cue.plan,cue.actor,cue.target,cue.outcome,roster)
