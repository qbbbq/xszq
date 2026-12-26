extends RefCounted

const HALF := 2700000
const FINAL := 5400000
const ROLES := ["press", "lane", "cover", "recover_run"]

static func whole(value: Variant, limit: int) -> bool:
	return (value is float or value is int) and value >= 0 and value <= limit and int(value) == value

static func runner(value: Variant) -> bool:
	return whole(value, 13) and int(value) % 7 != 0

static func valid_segment(seg: Dictionary, actor: int) -> bool:
	if seg.get("role") not in ROLES:
		return false
	if seg.has("target") and (not whole(seg.target, 13) or int(seg.target) / 7 == actor / 7):
		return false
	if not whole(seg.get("start_ms"), FINAL) or not whole(seg.get("end_ms"), FINAL):
		return false
	if seg.end_ms <= seg.start_ms or (seg.start_ms < HALF and seg.end_ms > HALF):
		return false
	if not seg.get("points", []) is Array:
		return false
	# The closing point may be used for interpolation even though the role has expired.
	var last := int(seg.start_ms) - 1
	for pt in seg.get("points", []):
		if not pt is Array or pt.size() != 3:
			return false
		if not whole(pt[0], int(seg.end_ms)) or pt[0] <= last or not whole(pt[1], 1000) or not whole(pt[2], 600):
			return false
		last = int(pt[0])
	return true

static func valid_attempt(row: Dictionary, events: Array) -> bool:
	if row.get("kind") not in ["reach", "late"] or not whole(row.get("ms"), FINAL - 1):
		return false
	if not row.has("event_index"):
		return true
	if not whole(row.event_index, events.size() - 1):
		return false
	var event: Dictionary = events[int(row.event_index)]
	if event.get("ms", 0) != row.ms:
		return false
	# A beaten defender is the target of a dribble, not its actor.
	return (event.kind == "intercept" and event.actor == row.actor) or (event.kind == "dribble" and event.target == row.actor)

# Only for validated timed reports. An empty index means play the base report unchanged.
static func parse(data: Variant, events: Array) -> Dictionary:
	if not data is Dictionary or not whole(data.get("version"), 1) or data.version != 1:
		return {}
	if not data.get("segments", []) is Array or not data.get("attempts", []) is Array:
		return {}
	var segments := {}
	var attempts := {}
	for seg in data.get("segments", []):
		if not seg is Dictionary or not runner(seg.get("actor")):
			return {}
		var i := int(seg.actor)
		if not valid_segment(seg, i):
			return {}
		if not segments.has(i):
			segments[i] = []
		if not segments[i].is_empty() and segments[i][-1].end_ms > seg.start_ms:
			return {}
		segments[i].append(seg)
	for row in data.get("attempts", []):
		if not row is Dictionary or not runner(row.get("actor")) or not valid_attempt(row, events):
			return {}
		var i := int(row.actor)
		if not attempts.has(i):
			attempts[i] = []
		if not attempts[i].is_empty() and attempts[i][-1].ms >= row.ms:
			return {}
		attempts[i].append(row)
	if segments.is_empty() and attempts.is_empty():
		return {}
	return {"segments":segments, "attempts":attempts}

# Only built for a validated report with a usable optional track. Keep original
# row numbers: the last row is a position key, not a replacement event list.
const METRES := Vector2(0.06, 1.0/15)
var times := PackedInt32Array()
var last := PackedInt32Array()
var play := PackedInt32Array()
var balls := PackedVector2Array()
var paths: Array[Path] = []
var roles: Dictionary
var attempts: Dictionary

class Path:
	var ms := PackedInt32Array()
	var points := PackedVector2Array()
	var tangents := PackedVector2Array()
	var metres := PackedFloat64Array()
	var starts := PackedInt32Array()
	var carrying := {}

	func bake(keys: Dictionary):
		var sorted := keys.keys()
		sorted.sort()
		var total := 0.0
		for t in sorted:
			var p: Vector2 = keys[t]
			if not points.is_empty():total += ((p-points[-1])*METRES).length()
			points.append(p)
			ms.append(t)
			metres.append(total)
		# Component-wise harmonic slopes stop at direction changes and plateaus.
		for j in points.size():
			var slope := Vector2.ZERO
			if j>0 and j+1<ms.size():
				var a := (points[j]-points[j-1])/(ms[j]-ms[j-1])
				var b := (points[j+1]-points[j])/(ms[j+1]-ms[j])
				for axis in 2:
					if a[axis]*b[axis]>0:slope[axis]=2*a[axis]*b[axis]/(a[axis]+b[axis])
			tangents.append(slope)

	func point(j:int, now:int) -> Vector2:
		if now<=ms[j] or j+1==ms.size():return points[j]
		var span := ms[j+1]-ms[j]
		var t := (now-ms[j])/float(span)
		var a := points[j]
		var b := points[j+1]
		# The ball is linear between two wire samples. Preserve identical
		# progress on a possession leg, including the real pickup offset.
		if carrying.has(ms[j]):return a.lerp(b,t)
		var bend := (tangents[j]*(1-t)-tangents[j+1]*t)*(span*t*(1-t))
		return (a.lerp(b,t*t*(3-2*t))+bend).clamp(a.min(b),a.max(b))

	func at(now:int) -> Vector2:
		return point(maxi(0,ms.bsearch(now,false)-1),now)

	func distance_at(now:int) -> float:
		var j:=maxi(0,ms.bsearch(now,false)-1)
		return metres[j]+((point(j,now)-points[j])*METRES).length()

func build(events:Array, parsed:Dictionary):
	roles=parsed.segments
	attempts=parsed.attempts
	for n in events.size():
		var t := int(events[n].get("ms",0))
		if times.is_empty() or times[-1]!=t:
			times.append(t)
			last.append(n)
			play.append(n)
		else:last[-1]=n
		if events[n].kind not in ["inertia","collision","bond"]:play[-1]=n
	for n in last:
		var pos:Array=events[n].ball
		balls.append(Vector2(pos[0],pos[1]))
	for i in 14:
		var path := Path.new()
		var keys := {}
		for seg in roles.get(i,[]):
			path.starts.append(seg.start_ms)
			for pt in seg.get("points",[]):keys[int(pt[0])]=Vector2(pt[1],pt[2])
		for j in times.size():
			var pos:Array=events[last[j]].positions[i]
			keys[times[j]]=Vector2(pos[0],pos[1])
		path.bake(keys)
		paths.append(path)
	for j in times.size()-1:
		var e:Dictionary=events[play[j]]
		if e.kind not in ["kickoff","pass","dribble","intercept","save","recover","throw_in","direct_free_kick","indirect_free_kick","corner","goal_kick","penalty"]:continue
		if e.kind=="save" and e.get("detail")=="spill":continue
		var i:=int(e.target if e.kind=="pass" else e.actor)
		var path:=paths[i]
		var k:=path.ms.bsearch(times[j])
		if path.ms[k+1]!=times[j+1]:continue
		if ((path.points[k]-balls[j])*METRES).length()>1.55:continue
		if ((path.points[k+1]-balls[j+1])*METRES).length()>1.55:continue
		path.carrying[times[j]]=true

func ball(now:int) -> Vector2:
	var j := maxi(0,times.bsearch(now,false)-1)
	if j+1==times.size() or now<=times[j]:return balls[j]
	return balls[j].lerp(balls[j+1],(now-times[j])/float(times[j+1]-times[j]))

func sample(i:int, now:int) -> Dictionary:
	var path := paths[i]
	var j := path.ms.bsearch(now,false)-1
	var p := path.point(j,now)
	var past := (p-path.at(now-140))*METRES
	var future := (path.at(now+140)-p)*METRES
	var index := path.starts.bsearch(now,false)-1
	var seg:Dictionary=roles[i][index] if index>=0 else {}
	if now>=seg.get("end_ms",0):seg={}
	return {"wire":p, "distance":path.metres[j]+((p-path.points[j])*METRES).length(),
		"past":past, "future":future, "role":seg.get("role",""), "target":int(seg.get("target",-1))}
