extends "res://tests/preview.gd"

const Card = preload("res://web_player_card.gd")
const Portrait = preload("res://portrait_catalog.gd")
const QUALITY = {"supreme":8,"legend":5,"moment":6,"veteran":4,"star":3,"purple":2,"blue":7,"green":1}
const COUNTS = [30,307,99,78,86,86,110,130]
const IDS = {"梅西(世界冠军)":105,"马尔蒂尼":301,"希勒":201,"梅西":103}

# This archive is test input only. Production receives the projected team over HTTP.
static func snapshot() -> Dictionary:
	return JSON.parse_string(FileAccess.get_file_as_string("res://assets/web_players.json"))

static func populate(team:Dictionary) -> Dictionary:
	var special:Dictionary=team.version_profiles
	team.versions=[]
	team.version_profiles={}
	team.cards[2].version_id=201
	for r in snapshot().records:
		var id:int=IDS.get(r.source_id,10000+team.versions.size())
		var p:={"level":null,"skill_rule":{"id":"","trigger":"","bonus":0,"cooldown":0,"effect":"","dedicated":false},"preview_key":"","skill_status":"none" if r.skill.is_empty() else "described"}
		for key in ["rating","source_id","portrait_file","portrait_default","birthday","birthday_note","country","club","bio","base_stats","skill","skill_level","skill_description"]:p[key]=r[key]
		if id in [105,301]:
			p.skill_status="implemented"
			p.preview_key=special[str(id)].preview_key
			p.skill_rule=special[str(id)].skill_rule
		team.versions.append({"id":id,"player_id":10 if id in [103,105] else id,"code":"web-%d"%id,"quality":QUALITY[r.rarity],"name":r.name,"position":r.position,"source_id":r.source_id,"portrait_file":r.portrait_file,"portrait_default":r.portrait_default})
		team.version_profiles[str(id)]=p
	return team

func _run():
	var team:=populate(team_fixture())
	var seen:={}
	var stats:=[0,0,0,0,0,0]
	var counts:=[0,0,0,0,0,0,0,0]
	var archive:=snapshot()
	for i in team.versions.size():
		var v:Dictionary=team.versions[i]
		var p:Dictionary=team.version_profiles[str(v.id)]
		expect(Card.R.has_profile(p),"complete profile "+p.source_id)
		var r:Dictionary=archive.records[i]
		seen[p.source_id]=p
		counts[QUALITY.values().find(v.quality)]+=1
		for j in 6:stats[j]+=int([p.portrait_default,p.source_id!=v.name,p.skill.is_empty(),r.atlas==null,p.birthday_note=="网页疑似占位日期",p.birthday_note=="青训资料日期"][j])
		var photo:=Portrait.texture_for(p)
		expect(photo!=null and photo.resource_path=="res://assets/portraits/"+r.portrait_file,"portrait "+p.source_id)
		if p.skill.is_empty():expect(p.skill_level==null and Card.effect_lines(p)==["无技能"],"no threshold "+p.source_id)
		if p.skill_status=="described":expect(Card.effect_lines(p).has("该技能暂未接入实战"),"described "+p.source_id)
	expect(seen.size()==926 and counts==COUNTS and stats==[475,78,340,106,15,76],"926 unique versions, rarities, faces, IDs, skills, extras and birthdays")
	var differences:Array=archive.audit.skill_definition_differences
	expect(differences.size()==6,"six per-card descriptions")
	for diff in differences:
		var p:Dictionary=seen[diff.source_id]
		expect(p.skill_description.contains(diff.card_resolved.summary) and not p.skill_description.contains(diff.definition.summary),"card-specific text")
	expect(seen["希勒"].skill=="纽卡之子" and seen["希勒"].skill_status=="described","201 skill")
	if failures==0:print("PASS: 926 numeric profiles, eight qualities, portrait assets, skill differences and birthday notes")
	quit(int(failures>0))
