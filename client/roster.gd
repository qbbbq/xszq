extends RefCounted

const QUALITY_ORDER = [8,5,6,4,3,2,7,1]
const QUALITY = ["", "绿色", "优秀", "球星", "元老", "传奇", "时刻", "不错", "至尊"]
const COLORS = ["ffffff", "54ca92", "ae80ed", "ff9248", "d09b7a", "ffcf61", "ff5466", "79b5ff", "ffdb80"]
const POSITION = {"GK":"门将", "DF":"后卫", "MF":"中场", "FW":"前锋"}
const STAT_NAMES=["进攻","防守","组织","身体","守门"]
const GROUPS=[["speed","shooting","free_kick"],["aggression","interference","tackling"],
	["ball_control","passing","awareness"],["control","stamina","strength"],["reaction","positioning","handling"]]
const ATTR_NAMES={"speed":"速度","shooting":"射门","free_kick":"任意球","aggression":"侵略性","interference":"干扰","tackling":"抢断",
	"ball_control":"控球","passing":"传球","awareness":"意识","control":"控制","stamina":"体能","strength":"力量",
	"reaction":"反应","positioning":"位置感","handling":"手控球"}

# 旧成交记录可能带着空的十五项结构，不能用今天的版本补全。
static func attributes(raw:Variant,stats:Array=[]) -> Dictionary:
	if not raw is Dictionary:return {}
	var result:={}
	var nonzero:=false
	for key in ATTR_NAMES:
		var n=raw.get(key)
		if not (n is int or n is float) or not is_finite(n) or n!=int(n):return {}
		result[key]=int(n)
		if n!=0:nonzero=true
	if not nonzero and stats.any(func(n):return n!=0):return {}
	return result

static func attribute_text(stats:Array,values:Dictionary) -> String:
	var lines:=PackedStringArray()
	for i in 5:
		var parts:=PackedStringArray()
		if stats.size()==5:parts.append("%s %d"%[STAT_NAMES[i],stats[i]])
		if not values.is_empty():
			for key in GROUPS[i]:parts.append("%s%d"%[ATTR_NAMES[key],values[key]])
		if not parts.is_empty():lines.append("  ".join(parts))
	return "\n".join(lines)

static func profile_for(profiles:Variant,id:Variant) -> Dictionary:
	if not profiles is Dictionary or not (id is int or id is float) or not is_finite(id) or id<=0 or id!=int(id):return {}
	var data=profiles.get(str(int(id)))
	return data if data is Dictionary else {}

static func level_text(data:Dictionary) -> String:
	return "等级未知" if data.get("level")==null else "LV%d"%data.level

static func growth(player:Dictionary) -> String:
	var level:=int(player.get("growth_level",1))
	return "LV30 满级" if level>=30 else "LV%d  %d/1000"%[level,int(player.get("experience",0))%1000]

# Local enhancement and recruitment previews only. Never rebuild a frozen trade.
@warning_ignore("integer_division")
static func preview_growth(profile:Dictionary,quality:int,card:Dictionary,enhance:int) -> Dictionary:
	var values:=attributes(profile.get("base_attributes"),profile.get("base_stats",[]))
	if values.is_empty():return {}
	var factor:=int(profile.get("growth_factor",{7:105,2:110,3:120,4:120}.get(quality,100)))
	var level:=int(card.get("growth_level",1+int(card.get("experience",0))/1000))
	var stats:=[]
	var growth:={}
	var bonus:=[]
	var delta:=[]
	for group in GROUPS:
		var total:=0
		var initial:=0
		for key in group:
			var base:=int(values[key])
			initial+=base
			growth[key]=(base*(level-1)*factor+5000)/10000
			values[key]=base+growth[key]+(base*enhance*2+50)/100
			total+=int(values[key])
		stats.append((total+1)/3)
		var mean:=(initial+1)/3
		bonus.append((mean*(level-1)*factor+5000)/10000)
		delta.append(stats.back()-mean-bonus.back()-(mean*enhance*2+50)/100)
	return {"attributes":values,"stats":stats,"growth_attributes":growth,"growth_bonus":bonus,
		"rounding_delta":delta,"growth_level":level,"experience":card.get("experience",0)}

static func card_panel(team:Dictionary,card:Dictionary) -> Dictionary:
	if card.get("player_id") and card.get("kind")!="card":
		var player:=find(team.get("players",[]),"id",card.player_id)
		if player.get("version_id")==card.get("version_id"):return player
	return card.get("growth_panel",{})

static func usable(stack:Dictionary) -> int:
	return 0 if stack.get("locked",false) else int(stack.get("available",0))

static func stock(team:Dictionary,item:int) -> int:
	return usable(find(team.get("items",[]),"item",item))

static func has_profile(data:Dictionary) -> bool:
	if not data.get("base_stats") is Array or data.base_stats.size()!=5:return false
	if not data.has_all(["level","skill_level"]) or data.get("skill_status") not in ["none","described","implemented"]:return false
	for key in ["country","club","skill"]:
		if not data.get(key) is String:return false
	var values:Array=data.base_stats+[data.get("rating")]
	if data.level!=null:values.append(data.level)
	if data.skill_status=="none":
		if data.skill!="" or data.skill_level!=null:return false
	else:
		if data.skill.strip_edges().is_empty():return false
		values.append(data.skill_level)
	for value in values:
		if not (value is int or value is float) or not is_finite(value) or value!=int(value) or value<0 or value>9999:return false
	if data.level!=null and (data.level<1 or data.level>999):return false
	return data.rating>0 and data.rating<=999 and (data.skill_level==null or (data.skill_level>=1 and data.skill_level<=9))

static func collected_versions(players:Array, cards:Array) -> Dictionary:
	var held:={}
	# 图鉴只看当前持有，不受锁定、佩戴或是否首发影响。
	for items in [players,cards]:
		for item in items:held[int(item.version_id)]=true
	return held

static func available(card: Dictionary) -> bool:
	return not card.is_empty() and not card.locked and card.player_id == null and not card.get("frozen", false)

static func materials(cards: Array, main: Dictionary) -> Array:
	if not available(main) or main.level >= 9: return []
	return cards.filter(func(c): return available(c) and c.id != main.id and c.version_id == main.version_id and c.level == 1)

static func reward_text(team:Dictionary,reward:Dictionary) -> String:
	var title:String={"coins":"金币","vouchers":"点券"}.get(reward.kind,"奖励")
	var id:=int(reward.get("id",0))
	if reward.kind=="item":title=find(team.get("items",[]),"item",id).get("name","道具 #%d"%id)
	if reward.kind=="card":title="%s #%d +%d"%[find(team.get("versions",[]),"id",id).get("name","球员卡"),id,reward.level]
	return "%s ×%d"%[title,reward.amount]

static func find(items: Array, key: String, value) -> Dictionary:
	for item in items:
		if item[key] == value: return item
	return {}

static func title(v: Dictionary) -> String:
	var code = str(v.code).trim_prefix("legend-") if v.code.begins_with("legend-") else ""
	return QUALITY[int(v.quality)] + (" · " + code if code else "")

# Godot 的 JSON.parse_string 将数字解析为浮点数，Go 的实例 ID 必须是整数。
static func action_payload(action: Dictionary) -> Dictionary:
	var payload := action.duplicate()
	for field in ["card_id","player_id","material_id","starter_id","gear_id","item","expected_level","version_id","nice_count","legend_count","orange_count","veteran_count","revision","capacity"]:
		if payload.has(field):payload[field]=int(payload[field])
	return payload