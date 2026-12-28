extends RefCounted

const KINDS:=["focus","wreath","lightning","impact","aura","shockwave","wolf","fire","wind","sweep"]
const TRIGGERS:=["shot","pass","save","intercept","dribble","mark"]
const MAX_ID:=9007199254740991

static func number(n,lo:int,hi:int) -> bool:
	return (n is int or n is float) and n>=lo and n<=hi and int(n)==n

static func label(s,limit:int) -> bool:
	if not s is String or s.length()>limit:return false
	for i in s.length():
		var cp:int=s.unicode_at(i)
		if cp<32 or (cp>=127 and cp<=159):return false
	return true

const OUTCOMES:=["down","injury","exit"]

static func valid_style(s) -> bool:
	return s is Dictionary and number(s.get("power"),1,5) and label(s.get("text"),24) and s.get("color") is String and s.color.length()==7 and s.color.begins_with("#") and Color.html_is_valid(s.color)

static func valid_outcomes(tails) -> bool:
	if not tails is Dictionary or tails.size()!=3:return false
	for k in OUTCOMES:
		var s=tails.get(k)
		if not valid_style(s) or s.size()!=4 or not number(s.get("ms"),1000,7000):return false
	return true

# A closed vocabulary of data only. Never load paths, expressions or callbacks from the plan.
static func length_ms(p) -> int:
	if not p is Dictionary or not number(p.get("version"),1,1) or not number(p.get("skill_id"),1,MAX_ID):return 0
	if not label(p.get("name"),64) or p.name.strip_edges().is_empty() or p.get("trigger") not in TRIGGERS:return 0
	if not p.get("scenes") is Array or p.scenes.size()<3 or p.scenes.size()>8:return 0
	if p.has("outcomes") and not valid_outcomes(p.outcomes):return 0
	var total:=0
	var sweep:=false
	var wreath:=false
	for i in p.scenes.size():
		var s=p.scenes[i]
		if not valid_style(s) or not number(s.get("ms"),300,2500):return 0
		var allowed:=["approach"] if i==0 else (["return"] if i==p.scenes.size()-1 else KINDS)
		if s.get("kind") not in allowed:return 0
		if s.kind=="sweep":
			if sweep or p.trigger!="intercept":return 0
			sweep=true
		if s.kind=="wreath":wreath=true
		if sweep and wreath:return 0
		total+=int(s.ms)
	return total if total<=10000 else 0
