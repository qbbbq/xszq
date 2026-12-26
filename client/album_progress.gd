extends RefCounted

const R = preload("res://roster.gd")
var star_steps:={3:[],4:[]}
const LIMIT = 100
const QUALITY = {0:"橙卡及元老卡",3:"橙卡",4:"元老卡"}

var team:Dictionary
var revision:int
var progress:Dictionary
var rules:Array
var bonds:Array
var versions:Dictionary
var stock:Dictionary
var distinct:={0:0,3:0,4:0}

static func rows(value) -> Array:
	return value if value is Array else []

func _init(snapshot:Dictionary,view:Dictionary):
	team=snapshot
	revision=int(view.config.revision)
	progress=view.progress.duplicate()
	for key in ["equipped","titles"]:progress[key]=rows(progress.get(key))
	for key in ["counts","events","claimed"]:
		if not progress.get(key) is Dictionary:progress[key]={}
	rules=rows(view.config.get("rules")).filter(func(r):return r.get("enabled",true))
	for rule in rules:
		if rule.kind!="star":continue
		for q in star_steps:
			if rule.quality!=0 and rule.quality!=q:continue
			var step:=int(rule.count)
			if step not in star_steps[q]:star_steps[q].append(step)
	for steps in star_steps.values():steps.sort()
	for v in team.versions:versions[int(v.id)]=v
	for key in progress.counts:
		if progress.counts[key]<=0:continue
		distinct[0]+=1
		var q:=int(versions.get(int(key),{}).get("quality",0))
		if q in [3,4]:distinct[q]+=1
	for c in team.cards:
		if c.get("locked",false) or c.get("frozen",false) or c.get("player_id")!=null:continue
		var id:=int(c.version_id)
		if int(versions.get(id,{}).get("quality",0)) not in [3,4]:continue
		stock.get_or_add(id,[]).append(c)
	for b in rows(view.config.get("bonds")):
		if b.get("enabled",true) and rows(b.get("members")).size() and rows(b.get("tiers")).size():
			bonds.append(bond_state(b))

func count(id:int) -> int:
	return int(progress.counts.get(str(id),0))

func version_name(id:int) -> String:
	return "%s #%d"%[versions.get(id,{}).get("name","球员"),id]

func thresholds(id:int) -> Array:
	return star_steps.get(int(versions[id].quality),[])

func stars(id:int) -> int:
	return thresholds(id).filter(func(n):return count(id)>=n).size()

func goal(id:int) -> int:
	var n:=count(id)
	var next:=0
	for step in thresholds(id):
		if step>n:
			next=step
			break
	if not n:next=1
	for bond in bonds:
		if id not in bond.members:continue
		for tier in bond.tiers:
			if tier.count>n:
				if not next or tier.count<next:next=int(tier.count)
				break
	return next

func recommended(quality:int) -> Dictionary:
	var chosen:={}
	for id in stock:
		if versions[id].quality!=quality:continue
		var remaining:int=stock[id].size()-1
		var target:=goal(id)
		if not target:continue
		# Keep one usable copy and never recommend beyond the last meaningful threshold.
		var steps:=thresholds(id)
		var maximum:=maxi(target,steps.back() if steps else 1)
		for b in bonds:
			if id in b.members:maximum=maxi(maximum,b.tiers.back().count)
		remaining=mini(remaining,maximum-count(id))
		for c in stock[id]:
			if remaining<=0 or chosen.size()>=LIMIT:break
			if c.level!=1 or c.get("experience",0)>0 or c.get("growth_level",1)>1:continue
			chosen[int(c.id)]=c
			remaining-=1
	return chosen

func input(cards:Array) -> Dictionary:
	var payload:=[]
	for c in cards:
		payload.append({"card_id":int(c.id),"version_id":int(c.version_id),"level":int(c.level),"experience":int(c.get("experience",0))})
	return {"revision":revision,"sequence":int(progress.sequence),"cards":payload}

func rewards(items) -> String:
	var parts:=PackedStringArray()
	for r in rows(items):
		match r.kind:
			"random_item":parts.append("随机道具 ×%d"%r.amount)
			"random_card":parts.append("随机%s卡 +%d ×%d"%[R.QUALITY[int(r.quality)],r.level,r.amount])
			_:parts.append(R.reward_text(team,r))
	return "  ·  ".join(parts)

func bond_state(b:Dictionary) -> Dictionary:
	var minimum:=2147483647
	for id in b.members:minimum=mini(minimum,count(id))
	var level:=0
	var skills:=[]
	for tier in b.tiers:
		if minimum<tier.count:break
		level+=1
		skills.append_array(rows(tier.get("skills")))
	var target:=int(b.tiers[level].count) if level<b.tiers.size() else 0
	var missing:=0
	var ready:=target>0
	var available:=false
	for id in b.members:
		var gap:=maxi(0,target-count(id))
		var have:int=stock.get(int(id),[]).size()
		missing+=gap
		if gap>have:ready=false
		if gap>0 and have>0:available=true
	return b.merged({"members":b.members.map(func(id):return int(id)),"level":level,"skills":skills,"target":target,"missing":missing,"ready":ready,"available":available},true)

func bonuses(tier:Dictionary) -> String:
	var parts:=PackedStringArray()
	for bonus in rows(tier.get("bonuses")):
		var scope:="全队"
		match bonus.scope:
			"position":scope=R.POSITION.get(bonus.target,bonus.target)
			"version":scope=version_name(int(bonus.target))
			"country":scope=bonus.target
		var stat:String=R.ATTR_NAMES.get(bonus.stat,bonus.stat)
		var index:=["attack","defense","organization","body","goalkeeping"].find(bonus.stat)
		if index>=0:stat=R.STAT_NAMES[index]
		if bonus.get("fixed",0):stat+=" +%d"%bonus.fixed
		if bonus.get("percent",0):stat+=" +%d%%"%bonus.percent
		parts.append(scope+stat)
	return "  ·  ".join(parts) if not parts.is_empty() else "无新增属性"

func skill_text(skill:Dictionary) -> String:
	var who:=version_name(skill.target)
	if skill.kind=="duo":who+=" 与 "+version_name(skill.partner)+" 同时上阵"
	var effect:String={"genius":"突破增益","king":"射门增益","duo":"联动增益"}.get(skill.kind,"增益")
	return "%s  ·  %s  ·  %s%% 概率%s %d%%，持续 %d 秒，冷却 %d 秒，每场 %d 次"%[skill.name,who,str(skill.chance/100.0),effect,skill.percent,skill.duration,skill.cooldown,skill.limit]

func conflict(keys:Array) -> String:
	if keys.size()>3:return "最多装备 3 组技能，请先卸下一组"
	var personal:={}
	for bond in bonds:
		if bond.key not in keys:continue
		for skill in bond.skills:
			if skill.kind=="duo":continue
			var kinds:Dictionary=personal.get_or_add(int(skill.target),{})
			kinds[skill.kind]=true
			if kinds.size()>2:return version_name(skill.target)+" 最多拥有 2 个额外个人技能"
	return ""

static func beijing(timestamp:int) -> String:
	return Time.get_datetime_string_from_unix_time(timestamp+8*3600,true)

static func event_phase(rule:Dictionary,now:int) -> String:
	if now<rule.start:return "未开始"
	return "进行中" if now<rule.end else "已结束"
