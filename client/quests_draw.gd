extends "res://ui.gd"

const QUALITY=["未知","绿卡","紫卡","橙卡","元老","传奇","时刻","不错","至尊"]
const AMBER=preload("res://assets/friendly_amber.res")
var chime:AudioStreamPlayer
var host

func _process(_delta:float):
	if chime and chime.playing and not host.music.enabled:chime.stop()

func play_amber():
	if chime or not host.music or not host.music.enabled:return
	chime=AudioStreamPlayer.new()
	chime.stream=AMBER
	chime.volume_db=linear_to_db(0.68)
	add_child(chime)
	chime.play()

static func probabilities(config:Dictionary) -> String:
	var parts:=PackedStringArray()
	if config.get("weights") is Array:
		for i in mini(config.weights.size(),8):
			if config.weights[i]>0:parts.append("%s %d%%"%[QUALITY[i+1],config.weights[i]])
	return "普通抽取  ·  "+"    ".join(parts) if not parts.is_empty() else "概率暂不可用"

static func guarantee(config:Dictionary) -> String:
	var quality:String=QUALITY[clampi(int(config.get("quality",0)),0,8)]
	var count:=int(config.get("guarantees",0))
	match config.get("mode"):
		"independent":return "随机位置独立保底 %d 张%s"%[count,quality]
		"tail":return "末次补足 %d 张%s"%[count,quality]
		"fixed":
			var slots:=PackedStringArray()
			for pos in config.positions:slots.append(str(int(pos)))
			return "第 %s 抽保底%s"%["、".join(slots),quality]
	return "无保底"

func render(quests,parent:Control,fresh:Array,enabled:bool):
	host=quests.app
	bold_font=quests.bold_font
	place(parent,self,0,0,866,544)
	var state:Dictionary=quests.state
	var config:Dictionary=state.draw
	var remaining:=int(state.remaining)
	var total:int=state.cards.size()
	var heading:="免费抽卡  ·  剩余 %d 抽"%remaining
	if not config.get("enabled",false):heading="免费抽卡暂未开放"
	elif not enabled:heading="已完成抽卡" if total else "领取全部新手任务奖励后解锁"
	text(self,heading,18,8,568,40,20,GOLD,true)
	text(self,"累计获得 %d 张  ·  已放入背包"%total,584,8,270,40,16,MUTED)
	var odds:=text(self,probabilities(config),18,48,830,32,16,LIGHT)
	odds.name="DrawOdds"
	odds.mouse_filter=Control.MOUSE_FILTER_PASS
	var rules:="每轮 %d 抽  ·  %s  ·  %s  ·  卡片 +%d"%[config.get("count",0),guarantee(config),"允许重复" if config.get("repeat",false) else "不重复",config.get("level",1)]
	text(self,rules,18,80,830,30,16,GOLD).mouse_filter=Control.MOUSE_FILTER_PASS
	var area:=ScrollContainer.new()
	place(self,area,18,122,834,344)
	area.mouse_filter=Control.MOUSE_FILTER_STOP
	var grid:=GridContainer.new()
	grid.columns=5
	grid.add_theme_constant_override("h_separation",10)
	grid.add_theme_constant_override("v_separation",10)
	area.add_child(grid)
	if total==0:
		for i in mini(5,int(config.get("count",0))):
			var back:=card_back(grid)
			back.custom_minimum_size=Vector2(154,208)
			center(back,"?",0,34,154,130,62,GOLD,true)
			center(back,"第 %d 抽"%(i+1),0,158,154,32,17,MUTED)
	# 新抽结果置顶；累计记录含重复版本，不能按版本 ID 去重。
	var first:=maxi(0,total-fresh.size())
	for i in fresh.size():add_card(grid,quests.app.team,fresh[i],first+i+1,i)
	for i in range(first-1,-1,-1):add_card(grid,quests.app.team,state.cards[i],i+1,-1)
	button(self,"免费抽 1 次",212,482,198,46,quests.submit.bind("draw",{"count":1,"offset":total}),false,enabled,18).name="DrawOne"
	button(self,"全部抽取 (%d)"%remaining,434,482,222,46,quests.submit.bind("draw",{"count":remaining,"offset":total}),true,enabled and remaining>1,18).name="DrawAll"

func card_back(parent:Control) -> Panel:
	var back:=box(parent,0,0,154,164,Color("272a31"),Color("b49965"),9)
	box(back,6,6,142,152,Color("181a20"),Color("65573e"),7)
	return back

func add_card(grid:Control,team:Dictionary,card:Dictionary,number:int,index:int):
	var slot:=Control.new()
	grid.add_child(slot)
	slot.custom_minimum_size=Vector2(154,164)
	var quality:=clampi(int(card.quality),0,8)
	var color:=Color(R.COLORS[quality])
	var face:=box(slot,0,0,154,164,Color("202126").lerp(color,0.14),color,9)
	face.name="QuestCard%d"%number
	face.get_theme_stylebox("panel").set_border_width_all(3 if quality==3 else 1)
	var id:=int(card.id)
	var version:=R.find(team.get("versions",[]),"id",id)
	var profile:=R.profile_for(team.get("version_profiles"),id)
	var portrait:=face_texture(profile)
	text(face,str(version.get("position","")),8,30,34,23,13,LIGHT,true)
	text(face,str(profile.get("rating","")),8,55,40,26,16,color,true)
	if portrait:image(face,portrait,40,29,74,79).stretch_mode=TextureRect.STRETCH_KEEP_ASPECT_CENTERED
	else:center(face,"#%d"%id,4,30,146,76,24,color,true)
	center(face,"第 %d 抽"%number,4,2,146,26,14,MUTED)
	center(face,version.get("name","球员卡"),6,105,142,27,16,LIGHT,true)
	center(face,"%s  +%d"%[QUALITY[quality],card.level],4,131,146,26,16,color,true)
	slot.tooltip_text="%s  #%d  +%d"%[version.get("name","球员卡"),id,card.level]
	if index<0:return
	var back:=card_back(slot)
	center(back,"?",0,0,154,164,50,GOLD,true)
	back.pivot_offset=Vector2(77,82)
	face.pivot_offset=back.pivot_offset
	face.scale.x=0
	var flip:=slot.create_tween()
	flip.tween_interval(mini(index,9)*0.12)
	flip.tween_property(back,"scale:x",0.0,0.16)
	flip.tween_callback(back.queue_free)
	flip.tween_property(face,"scale:x",1.0,0.22).set_trans(Tween.TRANS_BACK).set_ease(Tween.EASE_OUT)
	if quality==3:
		flip.tween_callback(play_amber)
		flip.tween_property(face,"modulate",Color(1.8,1.5,1.1),0.12)
		flip.tween_property(face,"modulate",Color.WHITE,0.36)
