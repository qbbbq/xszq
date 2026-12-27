extends RefCounted

const KINDS:=["focus","wreath","lightning","impact","aura","shockwave","wolf","fire","wind"]
const TRIGGERS:=["shot","pass","save","intercept","dribble","mark"]
const MAX_ID:=9007199254740991

static func number(n,lo:int,hi:int) -> bool:
	return (n is int or n is float) and n>=lo and n<=hi and int(n)==n

static func label(s,limit:int) -> bool:
	if not s is String or s.length()>limit:return false
	for i in s.length():
		if s.unicode_at(i)<32:return false
	return true

# A closed vocabulary of data only. Never load paths, expressions or callbacks from the plan.
static func length_ms(p) -> int:
	if not p is Dictionary or not number(p.get("version"),1,1) or not number(p.get("skill_id"),1,MAX_ID):return 0
	if not label(p.get("name"),64) or p.name.strip_edges().is_empty() or p.get("trigger") not in TRIGGERS:return 0
	if not p.get("scenes") is Array or p.scenes.size()<3 or p.scenes.size()>8:return 0
	var total:=0
	for i in p.scenes.size():
		var s=p.scenes[i]
		if not s is Dictionary or not number(s.get("ms"),300,2500) or not number(s.get("power"),1,5):return 0
		var allowed:=["approach"] if i==0 else (["return"] if i==p.scenes.size()-1 else KINDS)
		if s.get("kind") not in allowed or not label(s.get("text"),24):return 0
		if not s.get("color") is String or s.color.length()!=7 or not s.color.begins_with("#") or not Color.html_is_valid(s.color):return 0
		total+=int(s.ms)
	return total if total<=10000 else 0
