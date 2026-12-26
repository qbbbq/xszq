extends SceneTree

var failures:=0

func expect(ok:bool,message:String):
	if not ok:
		failures+=1
		printerr("FAIL: ",message)

func _initialize():
	_run.call_deferred()

func version(id:int,identity:=10,quality:=5) -> Dictionary:
	return {"id":id,"player_id":identity,"quality":quality,"position":"DF" if id==301 else "FW"}

func _run():
	check_catalog()
	check_faces()
	check_web_assets()
	await check_web_cards()
	await check_rating_inputs()
	await check_tiles()
	if failures==0:print("PASS: portrait keys, defaults, eight templates/bitmap digits, pixel coordinates and mini clipping")
	quit(1 if failures else 0)

func check_catalog():
	var path:="res://portrait_catalog.gd"
	if not ResourceLoader.exists(path):
		expect(false,"Missing standalone PortraitCatalog")
		return
	var catalog=load(path)
	var instance=catalog.new()
	expect(instance is RefCounted and not instance is Node,"Catalog is independent RefCounted")
	expect(not catalog.source_code.contains("res://ui.gd"),"Catalog must not depend on UI")
	var mapping:={101:"114.png",102:"114.png",103:"114.png",104:"114.png",105:"h171_089.png",301:"h171_100.png"}
	for id in mapping:
		var v:={"portrait_file":mapping[id]}
		var before:=v.duplicate(true)
		var texture:Texture2D=catalog.texture_for(v)
		expect(texture!=null,"Selected version has a real portrait "+str(id))
		expect(catalog.texture_for(JSON.parse_string(JSON.stringify(v)))==texture,"Integer-valued JSON floats preserve exact identity "+str(id))
		if texture:
			expect(texture.resource_path=="res://assets/portraits/"+mapping[id],"Exact selected texture "+str(id))
			expect(texture.get_size()==(Vector2(64,64) if id<105 else Vector2(256,256)),"Original image dimensions "+str(id))
		expect(v==before,"resource lookup does not modify profile")
	for key in [null,123,"../web_cards/d1.png","res://assets/portraits/114.png","114.png.import","114.PNG","missing.png","..\\portraits\\114.png"]:
		expect(catalog.texture_for({"portrait_file":key})==null,"reject non-whitelisted key "+str(key))
	for v in [{},version(999),version(201),version(101,20),version(104,20),{"name":"梅西","player_id":10},
		{"id":105.5,"player_id":10},{"id":301.5},{"id":101.5,"player_id":10},{"id":101,"player_id":10.5},
		{"id":null},{"id":true},{"id":"105"},{"id":101,"player_id":"10"}]:
		expect(catalog.texture_for(v)==null,"No identity/name-wide portrait fallthrough "+str(v))

func check_faces():
	var ui=load("res://ui.gd").new()
	for id in [101,102,103,104,105,201,207,301]:
		var texture:Texture2D=ui.face_texture({"id":id,"portrait_file":"face_default.png"})
		expect(texture!=null and texture.resource_path.ends_with("/face_default.png"),"no identity or A fallback "+str(id))
	ui.free()

func check_web_assets():
	var large:=[20,11,18,19,20,18,19,18,18,19]
	var small:=[9,4,10,10,11,11,10,10,9,10]
	for i in 10:
		for prefix in ["d","s"]:
			var texture:Texture2D=load("res://assets/web_cards/%s%d.png"%[prefix,i])
			expect(texture.get_size()==Vector2(large[i],31) if prefix=="d" else texture.get_size()==Vector2(small[i],19),"Original bitmap size "+prefix+str(i))
	for country in ["ar","it","cn","gb-eng","fr","ie","es"]:
		var texture:Texture2D=load("res://assets/web_cards/flag_%s.png"%country)
		# The archived PNG includes padding; the web CSS draws every flag at 16x11.
		expect(texture.get_size()==(Vector2(20,10) if country=="ie" else Vector2(16,12)),"Keep original flag PNG dimensions "+country)

func check_web_cards():
	if not ResourceLoader.exists("res://web_player_card.gd"):
		expect(false,"Web renderer must use original 185x224 / 75x67 templates, not modern photo panels")
		return
	var script=load("res://web_player_card.gd")
	for mini_card in [false,true]:
		for q in range(1,9):
			var card=script.new()
			root.add_child(card)
			var v:=version(105,10,q).merged({"name":"梅西（世界冠军）"})
			card.render(v,{"rating":113,"country":"阿根廷","club":"世界冠军","skill":"蓝白加冕","skill_level":9,"skill_status":"implemented","birthday":"1980.01.01"})
			if mini_card:card.render(v,{"rating":113},true)
			await process_frame
			var kind:="mini" if mini_card else "card"
			var quality:String=["","green","purple","star","veteran","legend","moment","blue","supreme"][q]
			var bg:TextureRect=card.find_child("WebCardBackground",true,false)
			expect(bg!=null and bg.texture.resource_path=="res://assets/web_cards/%s_%s.png"%[kind,quality],"Original template mapping "+kind+str(q))
			expect(card.size==Vector2(75,67) if mini_card else card.size==Vector2(185,224),"Original card dimensions")
			expect(bg.texture.get_size()==card.size,"Template remains at native dimensions")
			var clip:Control=card.find_child("PortraitClip",true,false)
			var photo:TextureRect=card.find_child("PlayerPortrait105",true,false)
			expect(clip.clip_contents and clip.get_rect()==(Rect2(24,2,48,50) if mini_card else Rect2(3,4,72,71)),"Exact web portrait clip")
			expect(photo.position+clip.position==(Vector2(22,2) if mini_card else Vector2(6,6)),"Exact web portrait origin")
			expect(photo.size==(Vector2(50,50) if mini_card else Vector2(68,68)),"Exact web portrait draw size")
			var rating:Control=card.find_child("WebRating",true,false)
			expect(rating.position==(Vector2(2,30) if mini_card else Vector2(115,9)) and rating.get_meta("value")=="113","Rating 113 uses original origin and project data")
			var pen:=0
			for i in 3:
				var digit:TextureRect=rating.get_child(i)
				var value:="113"[i]
				expect(digit.texture.resource_path=="res://assets/web_cards/%s%s.png"%["s" if mini_card else "d",value] and digit.position==Vector2(pen,0),"Original bitmap rating digit and advance")
				pen+=int(digit.texture.get_width())+(1 if mini_card else -3)
			if mini_card:
				expect(card.find_child("WebStatusArrow",true,false).position==Vector2(51,34),"Original mini status arrow")
				expect(card.find_child("WebPlayerName",true,false).text==v.name.left(6),"Mini caps name at six characters; hover retains full name")
				var position_found:=false
				for label in card.find_children("*","Label",true,false):
					if label.position==Vector2(4,13):
						position_found=true
						expect(label.text=="前锋" and label.get_theme_font_size("font_size")==12,"Web mini position is Chinese 前锋 at (4,13), not CF")
				expect(position_found,"Original mini position label exists")
			else:
				expect(card.find_child("WebCountryFlag",true,false).get_rect()==Rect2(75,64,16,11),"Exact web flag CSS rectangle")
				var birthday:Label=card.find_child("WebBirthday",true,false)
				expect(birthday.position==Vector2(94,63) and birthday.text=="1980.01.01","Server birthday at original position")
				var font:SystemFont=birthday.get_theme_font("font")
				expect(font.font_names.has("SimSun") and font.antialiasing==TextServer.FONT_ANTIALIASING_NONE and font.subpixel_positioning==TextServer.SUBPIXEL_POSITIONING_DISABLED,"Pixel SimSun, no AA or subpixel")
				var name_label:Label=card.find_child("WebPlayerName",true,false)
				expect(name_label.position==Vector2(95,45) and name_label.get_theme_font_size("font_size")==14 and name_label.pitch==15,"Web champion name must stay at (95,45), font14, pitch15; no long-name exception")
				expect(name_label.text==v.name and name_label.clip_contents and name_label.size.x==90,"Keep full accessible name while clipping the fixed web name area")
				var expected:={"能力值":Vector2(74,23),"位置:":Vector2(17,91),"前锋":Vector2(48,91),"所属:":Vector2(81,91),"世界冠军":Vector2(112,91),"球星技能:":Vector2(17,116),"蓝白加冕":Vector2(75,116),"需要装备+9球员卡":Vector2(75,131),"球员简介:":Vector2(15,157)}
				for label in card.find_children("*","Label",true,false):
					if expected.has(label.text):
						expect(label.position==expected[label.text],"Original web text coordinate "+label.text)
						expected.erase(label.text)
				expect(expected.is_empty(),"All original web fields rendered")
			card.free()
	var missing=script.new()
	root.add_child(missing)
	missing.render(version(105),{})
	await process_frame
	for label in missing.find_children("*","Label",true,false):
		var width:=0.0
		for ch in label.text:width+=float(label.pitch)*(0.5 if ch.unicode_at(0)<128 else 1.0)
		expect(width<=label.size.x+1,"Missing web profile must not draw past fixed text area: "+label.text)
	missing.free()

func check_rating_inputs():
	var script=load("res://web_player_card.gd")
	var wire=JSON.parse_string('{"rating":113}')
	expect(wire.rating is float,"Rating fixture exercises actual JSON float decoding")
	var cases:Array=[]
	for value in [1,1.0,99,99.0,100,113,wire.rating,999,999.0]:
		cases.append({"value":value,"score":str(int(value))})
	for value in [null,true,false,0,-1,-1.0,1000,1000.0,113.5,NAN,INF,-INF,1e30,"113","+113","-1","0","1e2"," 113 ","",[],{}]:
		cases.append({"value":value,"score":"暂无资料"})
	for mini_card in [false,true]:
		for sample in cases:
			var card=script.new()
			root.add_child(card)
			card.render(version(105),{"rating":sample.value},mini_card)
			await process_frame
			var rating:Control=card.find_child("WebRating",true,false)
			var context:="%s rating %s"%["mini" if mini_card else "big",var_to_str(sample.value)]
			expect(rating!=null and rating.get_meta("value","")==sample.score,"Only finite numeric integer ratings 1..999 are accepted: "+context)
			if sample.score=="暂无资料":
				var fallback:Label=rating.get_child(0) as Label if rating.get_child_count()==1 else null
				expect(fallback!=null and fallback.text=="暂无" and rating.find_children("*","TextureRect",true,false).is_empty(),"Invalid rating safely renders 暂无 without any digit texture: "+context)
			else:
				expect(rating.get_child_count()==sample.score.length(),"Valid rating uses bitmap digits: "+context)
				for i in rating.get_child_count():
					var digit:=rating.get_child(i) as TextureRect
					expect(digit!=null and digit.texture.resource_path=="res://assets/web_cards/%s%s.png"%["s" if mini_card else "d",sample.score[i]],"Exact bitmap digit for valid input: "+context)
			card.free()

func check_tiles():
	var cards=load("res://card_window.gd").new()
	root.add_child(cards)
	cards.setup()
	cards.app={"team":{"version_profiles":{"101":{"portrait_file":"114.png"},"105":{"portrait_file":"h171_089.png"},"301":{"portrait_file":"h171_100.png"}}}}
	for scale in [1.0,1.55]:
		for id in [101,105,301]:
			var scope:=Control.new()
			cards.place(cards,scope,30,40,76,76)
			scope.scale=Vector2.ONE*scale
			cards.tile(scope,version(id,301 if id==301 else 10),9,0,0)
			await process_frame
			var photo:=scope.find_child("PlayerPortrait%d"%id,true,false) as TextureRect
			expect(photo!=null,"Shared tile exposes stable portrait node "+str(id))
			if photo:
				expect(photo.texture==cards.face_texture(cards.app.team.version_profiles[str(id)]),"Tile uses actual face texture")
				expect(photo.size==Vector2(50,50),"Mini draws original 50x50 portrait")
				expect(photo.stretch_mode==TextureRect.STRETCH_KEEP_ASPECT_COVERED,"Photo preserves aspect and fills portrait area")
				expect(photo.mouse_filter==Control.MOUSE_FILTER_IGNORE,"Photo does not steal future hitbutton input")
				expect(photo.get_parent().clip_contents and photo.get_parent().get_rect()==Rect2(24,2,48,50),"Mini uses original 48x50 clipping window")
				expect(photo.get_global_rect().size.is_equal_approx(photo.size*scale),"Main card automatically scales photo")
			var mini_card:=scope.find_child("WebPlayerMini",true,false)
			expect(mini_card!=null and mini_card.size==Vector2(75,67),"Shared tile uses web mini instead of modern photo split")
			for label in scope.find_children("*","Label",true,false):
				expect(not label.text.begins_with("+"),"Enhancement belongs in external state line, not over the mini face")
				if label.position==Vector2(4,13):expect(label.text==cards.R.POSITION[version(id).position],"Mini position uses Chinese for both forward and defender, not modern position codes")
			scope.free()
	var repeated:=Control.new()
	cards.add_child(repeated)
	for x in [0,80,160]:cards.tile(repeated,version(105),9,x,0)
	expect(repeated.find_children("PlayerPortrait105","TextureRect",true,false).size()==3,"Repeated same-version tiles keep stable portrait names, including all lab slots")
	cards.free()
