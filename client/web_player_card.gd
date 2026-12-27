extends "res://ui.gd"

const SkillFx = preload("res://skill_fx.gd")
const ASSETS = "res://assets/web_cards/"
const QUALITIES = ["green","green","purple","star","veteran","legend","moment","blue","supreme"]
const FLAGS = {"阿根廷":"ar","意大利":"it","中国":"cn","英格兰":"gb-eng","法国":"fr","爱尔兰":"ie","西班牙":"es"}

# Keep the web's fixed character pitch instead of platform-dependent CJK kerning.
# Label.text remains available to accessibility and existing profile readers.
class PixelLabel extends Label:
	var ink:=Color.WHITE
	var edge:=Color("44403d")
	var pitch:=12.0
	func _draw():
		var font:=get_theme_font("font")
		var px:=get_theme_font_size("font_size")
		var pen:=Vector2(0,font.get_ascent(px))
		for ch in text:
			if ch=="\n":
				pen=Vector2(0,pen.y+15)
				continue
			# SimSun's embedded bitmap strikes do not provide a usable outline glyph.
			if edge.a>0:
				for offset in [Vector2(-1,-1),Vector2(0,-1),Vector2(1,-1),Vector2(-1,0),Vector2(1,0),Vector2(-1,1),Vector2(0,1),Vector2(1,1)]:
					draw_string(font,pen+offset,ch,HORIZONTAL_ALIGNMENT_LEFT,-1,px,edge)
			draw_string(font,pen,ch,HORIZONTAL_ALIGNMENT_LEFT,-1,px,ink)
			pen.x+=pitch*0.5 if ch.unicode_at(0)<128 else pitch

# 同屏球员卡共用只读字体，避免每个实例各自加载整套中文字库。
static var pixel_font:SystemFont

func _font() -> Font:
	if OS.has_feature("web"):return get_theme_default_font()
	if pixel_font==null:
		pixel_font=SystemFont.new()
		pixel_font.font_names=PackedStringArray(["SimSun","NSimSun"])
		pixel_font.antialiasing=TextServer.FONT_ANTIALIASING_NONE
		pixel_font.subpixel_positioning=TextServer.SUBPIXEL_POSITIONING_DISABLED
		pixel_font.hinting=TextServer.HINTING_NORMAL
	return pixel_font

static func known(data:Dictionary,key:String) -> String:
	if key=="skill" and data.get("skill_status")=="none":return "无技能"
	var value=data.get(key)
	if value is String and not value.strip_edges().is_empty():return value
	if (value is int or value is float) and is_finite(value):return str(int(value))
	return "暂无资料"

func pixel_text(parent:Control,value:String,x:float,y:float,w:float,px:=12,color:=Color.WHITE,pitch:=12.0,outline:=true) -> PixelLabel:
	var label:=PixelLabel.new()
	label.begin_bulk_theme_override()
	label.clip_text=true
	label.text_overrun_behavior=TextServer.OVERRUN_NO_TRIMMING
	label.ink=color
	label.edge=Color("44403d") if outline else Color.TRANSPARENT
	label.pitch=pitch
	label.add_theme_font_override("font",_font())
	label.add_theme_font_size_override("font_size",px)
	label.add_theme_color_override("font_color",Color.TRANSPARENT)
	label.add_theme_constant_override("line_spacing",15-int(ceil(_font().get_height(px))))
	label.end_bulk_theme_override()
	label.text=value
	place(parent,label,x,y,w,15*value.split("\n").size())
	return label

static func wrap_text(value:String,width:float,first_width:float=-1) -> String:
	var rows:=PackedStringArray()
	var row:=""
	var used:=0.0
	var limit:=width if first_width<0 else first_width
	for ch in value:
		var advance:=6 if ch.unicode_at(0)<128 else 12
		if ch=="\n" or (used+advance>limit and not row.is_empty()):
			rows.append(row)
			row=""
			used=0
			limit=width
		if ch!="\n":
			row+=ch
			used+=advance
	rows.append(row)
	return "\n".join(rows)

# Only local card frames, digits, flags and the arrow: a fixed set, not player data.
static var card_art:Dictionary={}
static func art(file:String) -> Texture2D:
	if not card_art.has(file):
		card_art[file]=load(ASSETS+file) if ResourceLoader.exists(ASSETS+file) else preload("res://card_art.gd").lookup("web_cards/"+file)
	return card_art[file]

func render(version:Dictionary,profile:Dictionary,mini:=false,hover:=false):
	clear(self)
	name="WebPlayerMini" if mini else "WebPlayerCard"
	size=Vector2(75,67) if mini else Vector2(185,224)
	mouse_filter=Control.MOUSE_FILTER_IGNORE
	texture_filter=CanvasItem.TEXTURE_FILTER_NEAREST
	var id=version.get("id")
	var current:bool=not version.has("source") and (id is int or id is float) and is_finite(id) and id==int(id)
	if not current:profile={}
	var quality:String=QUALITIES[clampi(int(version.get("quality",1)),1,8)]
	var bg:TextureRect=image(self,art(("mini_" if mini else "card_")+quality+".png"),0,0,size.x,size.y)
	bg.name="WebCardBackground"
	var rows:=PackedStringArray()
	if not mini:
		var bio:=known(profile,"bio").replace("\r\n","\n").replace("\r","\n")
		rows=wrap_text(bio,156,96).split("\n")
	var bio_lines:=3
	if hover and not mini:
		# 只延展简介底纹，保留头像、分隔线和底角的原始像素。
		bio_lines=maxi(7,rows.size())
		var extra_height:=(bio_lines-3)*15
		size.y+=extra_height
		image(self,region_texture(bg.texture,Rect2(0,155,185,58)),0,155,185,58+extra_height)
		image(self,region_texture(bg.texture,Rect2(0,213,185,11)),0,213+extra_height,185,11)
	var clip:=Control.new()
	clip.name="PortraitClip"
	clip.clip_contents=true
	var crop:=Rect2(24,2,48,50) if mini else Rect2(3,4,72,71)
	place(self,clip,crop.position.x,crop.position.y,crop.size.x,crop.size.y)
	var portrait:=face_texture(profile)
	var photo:TextureRect=image(clip,portrait,-2 if mini else 3,0 if mini else 2,50 if mini else 68,50 if mini else 68)
	photo.name="PlayerPortrait%d"%int(id) if current else "PlayerPortraitUnknown"
	photo.stretch_mode=TextureRect.STRETCH_KEEP_ASPECT_COVERED
	# Original portraits are smooth images; templates and bitmap digits stay pixel exact.
	photo.texture_filter=CanvasItem.TEXTURE_FILTER_LINEAR
	var value=profile.get("rating")
	var valid_score:bool=(value is int or value is float) and is_finite(value) and value>=1 and value<=999 and value==int(value)
	var score:=str(int(value)) if valid_score else "暂无资料"
	var rating:=Control.new()
	rating.name="WebRating"
	rating.set_meta("value",score)
	place(self,rating,(2 if score.length()>=3 else 4) if mini else 115,30 if mini else 9,68,19 if mini else 31)
	if valid_score:
		var pen:=0
		for digit in score:
			var texture:Texture2D=art(("s" if mini else "d")+digit+".png")
			var glyph:TextureRect=image(rating,texture,pen,0,texture.get_width(),texture.get_height())
			glyph.set_meta("digit",digit)
			pen+=texture.get_width()+(1 if mini else -3)
	else:pixel_text(rating,"暂无",0,0,50,12)
	var title:=known(version,"name")
	if mini:
		pixel_text(self,R.POSITION.get(version.get("position"),"暂无"),4,13,24)
		var arrow:TextureRect=image(self,art("arrow_red_up.png"),51,34,13,15)
		arrow.size=arrow.texture.get_size()
		arrow.name="WebStatusArrow"
		var short_name:=title.left(6)
		var width:=0
		for ch in short_name:width+=6 if ch.unicode_at(0)<128 else 12
		var caption:=pixel_text(self,short_name,40-width/2.0,53,width,12,Color.WHITE)
		caption.name="WebPlayerName"
		caption.edge=Color.BLACK
		return
	pixel_text(self,"能力值",74,23,40)
	var name_label:=pixel_text(self,title,95,45,90,14,Color("666666"),15,false)
	name_label.name="WebPlayerName"
	name_label.clip_contents=true
	var flag:String=FLAGS.get(profile.get("country",""),"")
	if not flag.is_empty():image(self,art("flag_"+flag+".png"),75,64,16,11).name="WebCountryFlag"
	pixel_text(self,known(profile,"birthday"),94,63,90,12,Color("666666"),12,false).name="WebBirthday"
	pixel_text(self,"位置:",17,91,31)
	pixel_text(self,R.POSITION.get(version.get("position"),"暂无"),48,91,33)
	pixel_text(self,"所属:",81,91,31)
	pixel_text(self,known(profile,"club").left(6),112,91,72)
	pixel_text(self,"球星技能:",17,116,58)
	pixel_text(self,known(profile,"skill"),75,116,108).clip_contents=true
	var threshold:=known(profile,"skill_level")
	if profile.get("skill_status")!="none":pixel_text(self,"需要装备+%s球员卡"%threshold if threshold.is_valid_int() else "门槛暂无资料",75,131,110)
	pixel_text(self,"球员简介:",15,157,60)
	for i in mini(rows.size(),bio_lines):pixel_text(self,rows[i],75 if i==0 else 15,157+i*15,96 if i==0 else 156)

static func effect_lines(profile:Dictionary) -> Array:
	if profile.get("live_description","")!="":return ["实战："+profile.live_description]
	match profile.get("skill_status"):
		"none":return ["无技能"]
		"described":
			var description:String=profile.get("skill_description","")
			return [description,"该技能暂未接入实战"] if description else ["该技能暂未接入实战"]
		"implemented":pass
		_:return ["技能效果：暂无资料"]
	var rule:=SkillFx.rule_for(profile)
	if rule.get("id")==SkillFx.CROWN:return SkillFx.crown_description(rule,profile.get("skill_level"))
	if rule.get("id")==SkillFx.RED_BLACK:return SkillFx.red_black_description(rule)
	if rule.is_empty():return ["技能效果：暂无资料"]
	return [("专属配置" if rule.dedicated else "位置通用")+"：%s判定 +%d。"%[SkillFx.ACTIONS[rule.trigger],rule.bonus],
		"试用规则：冷却 %s；技能就绪时自动加强本次%s。"%[SkillFx.duration(rule.cooldown),SkillFx.ACTIONS[rule.trigger]]]

func effects(profile:Dictionary,width:=185.0) -> Panel:
	var description:=effect_lines(profile)
	if description.is_empty():description=["技能效果：暂无资料"]
	var lines:=wrap_text("\n".join(description),width-14)
	var panel:=box(self,0,0,width,25+lines.split("\n").size()*15,Color(0,0,0,0.88),Color("8a8a8a"),4)
	panel.name="WebSkillEffects"
	pixel_text(panel,known(profile,"skill"),7,5,width-14,12,Color("ffcc00")).clip_contents=true
	pixel_text(panel,lines,7,20,width-14)
	return panel
