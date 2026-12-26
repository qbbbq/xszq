extends "res://art_board.gd"

const SkillFx = preload("res://skill_fx.gd")
const WebCard = preload("res://web_player_card.gd")
const STATS = ["进攻","防守","组织","身体","守门"]
const SILVER = Color("c8c8c8")
var source:Control
var version_id:int

static func supports(team:Dictionary,id:int) -> bool:
	if id not in [105,301]:return false
	var v:=R.find(team.versions,"id",id)
	var data:=R.profile_for(team.get("version_profiles"),id)
	if not R.has_profile(data) or data.skill_status!="implemented" or data.skill_level!=9:return false
	var crown:=id==105
	var source_id:="梅西(世界冠军)" if crown else "马尔蒂尼"
	if v.get("player_id")!=(10 if crown else 301) or v.get("code")!="web-%d"%id:return false
	if v.get("source_id")!=source_id or data.get("source_id")!=source_id:return false
	var rule:=SkillFx.rule_for(data)
	if crown:return data.skill=="蓝白加冕" and data.get("preview_key")=="crown" and rule.get("id")==SkillFx.CROWN
	return data.skill=="红黑之魂" and data.get("preview_key")=="red_black" and not SkillFx.red_black_description(rule).is_empty()

func render(host,id:int,origin:Control,back_label:="返回背包",instance:Dictionary={}):
	if not supports(host.team,id) or not is_instance_valid(origin) or not origin.is_visible_in_tree():
		queue_free()
		return
	app=host
	app.player_hover.dismiss()
	bold_font=app.bold_font
	source=origin
	version_id=id
	name="SkillPreview"
	clear(app.layer)
	clear(app.notice)
	place(app.layer,self,0,0,1280,720)
	screen_layer(self,Color("000000b8"))
	board=box(self,0,0,780,674,Color("292b2e"),SILVER,10)
	board.name="PreviewProfile"
	var metal:=GradientTexture2D.new()
	metal.fill_to=Vector2.DOWN
	metal.gradient=Gradient.new()
	metal.gradient.offsets=PackedFloat32Array([0,0.46,0.5,1])
	metal.gradient.colors=PackedColorArray([Color("f1f3f5"),Color("b8bdc2"),Color("82888e"),Color("c8cdd1")])
	image(board,metal,5,5,770,49)
	text(board,"技能预览 / 球员资料",24,5,650,49,25,Color("191c20"),true)
	app.dialog_button(board,"关闭预览",416,620,164,42,close).name="ClosePreviewButton"
	var data:=R.profile_for(app.team.get("version_profiles"),id)
	var v:=R.find(app.team.versions,"id",id)
	var photo:=WebCard.new()
	place(board,photo,18,66,185,224)
	photo.render(v,data)
	photo.name="PreviewPortrait%d"%id
	photo.mouse_filter=Control.MOUSE_FILTER_PASS
	app.attach_player_hover(photo,v,instance)
	text(board,"%s  |  %s  |  版本 #%d"%[R.title(v),R.POSITION.get(v.position,"未知"),id],218,69,536,32,18,SILVER)
	text(board,"评分 %d   %s   %s   %s"%[data.rating,R.level_text(data),data.country,data.club],218,112,536,32,18,Color.WHITE)
	text(board,data.get("birthday_note",""),410,148,340,28,16,SILVER)
	if instance.has("level"):text(board,"卡片 +%d"%int(instance.level),218,148,536,28,17,GOLD)
	var panel:=R.card_panel(app.team,instance)
	var stats:Array=panel.get("stats",data.base_stats)
	text(board,"基础属性" if panel.is_empty() else "当前属性",218,177,150,30,20,GOLD,true)
	if panel.is_empty():text(board,"不含装备与强化卡加成",504,177,250,30,17,SILVER)
	for i in STATS.size():
		var stat:=box(board,218+i*109,216,103,74,Color("14171a"),Color("62686e"),5)
		center(stat,STATS[i],0,2,103,30,17,SILVER)
		center(stat,str(int(stats[i])),0,32,103,38,25,Color.WHITE,true)
	var skill:=photo.effects(data,744)
	skill.reparent(board)
	skill.position=Vector2(18,308)
	photo.pixel_text(board,"正式比赛：佩戴同版本 +9 卡激活",24,skill.position.y+skill.size.y+10,728)
	app.dialog_button(board,"播放技能",600,620,162,42,app.start_card_preview.bind(id,self,back_label),true).name="PlaySkillButton"
	text(board,"固定训练队，不消耗卡片或道具；无需招募球员本体。",24,582,728,30,17,SILVER)
	connect_layout()

func connect_layout():
	var viewport:=get_viewport()
	viewport.size_changed.connect(fit_board)
	tree_exiting.connect(func():viewport.size_changed.disconnect(fit_board),CONNECT_ONE_SHOT)
	fit_board()

func close():
	if app.busy:return
	app.player_hover.dismiss()
	get_parent().remove_child(self)
	queue_free()
