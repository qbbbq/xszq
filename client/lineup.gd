extends "res://art_board.gd"

const Album = preload("res://album.gd")
const WebCard = preload("res://web_player_card.gd")

const FIELD = preload("res://assets/lineup_hd.png")
const SLOTS = [
	Rect2(315,24,76,67), Rect2(272,94,75,66), Rect2(359,94,75,66),
	Rect2(315,164,75,66), Rect2(268,234,75,66), Rect2(362,234,75,66),
	Rect2(315,308,75,66), Rect2(268,464,93,83), Rect2(376,464,93,83),
	Rect2(484,464,93,83), Rect2(589,464,93,83)
]
const POOLS = {"FW":[0],"MF":[1,2,3],"DF":[4,5],"GK":[6]}
const FILTERS = ["FW","MF","DF","GK",""]
const SHEET = Rect2(538,52,197,333)
const STEEL = Color("696969")
const SILVER = Color("dbdbdb")
const STAT_NAMES = R.STAT_NAMES
const GEAR_NAMES = {"boots":"球鞋", "gloves":"手套"}
const ICONS = {"boots":Vector2(0,185),"gloves":Vector2(465,185),"skill":Vector2(168,185),"card":Vector2(56,185)}
var starters: Array
var bench: Array
var picked: Dictionary
var targets:={}
var source:Button
var origin:Vector2
var ghost:Control
var highlights:Control
var hint_label:Label
var before_drag:String
var fit_by_id:={}
var blocked_click:=false
var reusable:={}
var inactive_skill:ImageTexture

# 访客的选择、列表页和首发编号全部局限在当前画板，不替换本队数据。
var visiting:Dictionary
var manager:Dictionary
var directory:Dictionary
var visit_page:int
var visit_strip:Control

func mount_stadium(host):
	mount(host,759,565)
	scenery(preload("res://assets/city_wide.png"),Color("626777"))
	image(board,FIELD,0,0,759,565)

func render_visit(host,team_view:Dictionary,id:int,managers:Dictionary):
	name="VisitingTeam"
	mount_stadium(host)
	visit_page=app.manager_page
	directory=managers
	show_visitor(team_view,R.find(directory.items,"id",id))

func show_visitor(team_view:Dictionary,item:Dictionary):
	visiting=team_view
	manager=item
	starters=[]
	fit_by_id.clear()
	for member in visiting.players:
		var slot:=int(member.slot.slot_id)
		starters.append(member.merged({"id":slot,"version_id":member.version.id,"skill_active":false}))
		fit_by_id[slot]=int(member.get("fit_percent",100))
	visit_pick(starters[0])

func visit_pick(member:Dictionary):
	app.player_hover.dismiss()
	picked=member
	for child in board.get_children().slice(1):
		if child==visit_strip:continue
		board.remove_child(child)
		child.queue_free()
	# 背景图已烘焙阵型切换、训练等按钮，访客资料覆盖这些区域。
	box(board,0,0,184,386,Color("101b27"),STEEL,5)
	image(board,app.Home.manager_portrait(manager),43,18,98,98)
	center(board,visiting.manager,6,120,172,30,17,Color.WHITE,true)
	center(board,visiting.club,6,151,172,31,18,GOLD,true).name="VisitClub"
	center(board,"阵容分  %d"%visiting.score,5,190,174,31,16,Color.WHITE,true)
	center(board,"阵型",5,236,174,24,14,SILVER)
	center(board,visiting.formation,5,260,174,34,22,GOLD,true).name="FormationName"
	center(board,"点击球员查看资料",5,292,174,30,14,SILVER)
	button(board,"返回",34,333,116,38,app.show_tab.bind(0),false,true,16).name="VisitBack"
	var formation:={"name":visiting.formation,"slots":starters.map(func(p):return p.slot)}
	field_players({"formation":formation,"slots":[1,2,3,4,5,6,7]})
	details()
	if not visit_strip:
		visit_strip=box(board,0,386,759,179,Color("101b27"),STEEL,4)
		draw_directory()

func draw_directory():
	clear(visit_strip)
	center(visit_strip,"其他经理人    ·    %d / %d"%[visit_page,maxi(1,ceili(directory.total/6.0))],0,2,759,31,15,SILVER,true)
	button(visit_strip,"‹",4,76,35,54,change_visit.bind(visit_page-1),false,visit_page>1,24).name="VisitPrev"
	button(visit_strip,"›",720,76,35,54,change_visit.bind(visit_page+1),false,visit_page*6<directory.total,24).name="VisitNext"
	var row:=Control.new()
	place(visit_strip,row,47,39,738,137)
	row.scale=Vector2.ONE*0.9
	for i in directory.items.size():
		var item:Dictionary=directory.items[i]
		var selected:bool=item.id==manager.id
		var tile:Panel=app.Home.manager_tile(self,row,item,i,selected)
		var btn:=hit(Rect2(0,0,108,137),item.manager,change_visit.bind(0,item),tile)
		btn.name="VisitManager%d"%item.id
		btn.tooltip_text=item.manager+" · "+item.club
		btn.set_meta("selected",selected)
		btn.disabled=selected

func change_visit(page:int,item:Dictionary={}):
	if app.busy or not is_inside_tree():return
	var session:String=app.net.token
	app.wait_for_server(true)
	var result:Dictionary
	if page>0:result=await app.net.send("contests/managers",{"page":page})
	else:result=await app.net.send("contests/visit",{"id":int(item.id)})
	if not is_inside_tree() or app.net.token!=session:return
	app.wait_for_server(false)
	if result.has("error"):
		if result.get("status")==401:return app.session_expired(result.error)
		app.toast(result.error,false)
		return
	if page:
		if result.items.is_empty() and page>1:
			change_visit(maxi(1,ceili(result.total/6.0)))
			return
		visit_page=page
		directory=result
	else:show_visitor(result,item)
	draw_directory()

func render(host):
	mount_stadium(host)
	app.tactics.app=app
	redraw_lineup()

func redraw_lineup():
	selection_border=null
	selection_nodes.clear()
	# Keep the stadium and unchanged mini cards mounted across local edits.
	for entry in targets.values():
		if entry.id:reusable[entry.id]=entry.tile
	var kept:=reusable.values()
	for child in board.get_children().slice(1):
		if child in kept:continue
		board.remove_child(child)
		child.queue_free()
	targets.clear()
	fit_by_id.clear()
	starters=[]
	bench=[]
	var lineup:Dictionary=app.tactics.current if not app.tactics.current.is_empty() else app.team.get("lineup",{})
	if lineup.is_empty():
		starters=app.team.players.filter(func(p):return p.starter)
		bench=app.team.players.filter(func(p):return not p.starter)
	else:
		for id in lineup.slots:
			var player:=R.find(app.team.players,"id",id)
			if not player.is_empty():starters.append(player)
		if not lineup.has("bench"):
			bench=app.team.players.filter(func(p):return not p.starter)
		for id in lineup.get("bench",[]):
			var player:=R.find(app.team.players,"id",id)
			if not player.is_empty():bench.append(player)
	var has_bench:=not bench.is_empty()
	bench=bench.filter(func(p):return app.bench_position=="" or app.version(p).position==app.bench_position)
	app.offset=clampi(app.offset,0,maxi(0,bench.size()-1)/4*4)
	picked=R.find(app.team.players,"id",app.player_id)
	if picked.is_empty() and not starters.is_empty():
		for p in app.team.players:
			if p in starters:
				picked=p
				break
	if picked not in starters and not bench.slice(app.offset,app.offset+4).has(picked) and (starters or bench):
		picked=starters[0] if bench.is_empty() else bench[app.offset]
		app.player_id=int(picked.id)
	field_players(lineup)
	bench_players(has_bench)
	for tile in reusable.values():
		board.remove_child(tile)
		tile.queue_free()
	reusable.clear()
	navigation()
	show_selection()

# Changing focus does not change formation, drag targets, save state or bench pages.
var selection_nodes:Array=[]
var selection_border:Panel

func show_selection():
	var start:=board.get_child_count()
	if not picked.is_empty():details()
	selection_controls()
	selection_nodes=board.get_children().slice(start)

func focus_player(id:int):
	for target in targets:
		if id!=targets[target].id or not id:continue
		var player:=R.find(app.team.players,"id",id)
		if player.is_empty():break
		picked=player
		if not selection_border:
			selection_border=highlight_card(target.get_rect())
			board.move_child(selection_border,1)
		else:
			var rect:Rect2=target.get_rect().grow(2)
			selection_border.position=rect.position
			selection_border.size=rect.size
		for child in selection_nodes:
			board.remove_child(child)
			child.queue_free()
		show_selection()
		return
	redraw_lineup()

func highlight_card(bounds:Rect2) -> Panel:
	var rect:=bounds.grow(2)
	var border:=box(board,rect.position.x,rect.position.y,rect.size.x,rect.size.y,Color.TRANSPARENT,Color("ffea75"),6)
	var style:=border.get_theme_stylebox("panel") as StyleBoxFlat
	style.set_border_width_all(2)
	style.shadow_color=Color("ffd737b0")
	style.shadow_size=5
	return border

func sprite(parent,region:Rect2,dest:Rect2):
	return image(parent,region_texture(LINEUP_ART,region),dest.position.x,dest.position.y,dest.size.x,dest.size.y)

const LANES=["wide_left","left","center","right","wide_right"]
const DEPTHS=["high","mid","low"]
const FIELD_CARD=Vector2(75,67)
const CARD_GAP=6.0

func lane(slot:Dictionary) -> int:
	return LANES.find(slot.place.split("_",true,1)[1])-2

func depth(slot:Dictionary) -> int:
	return DEPTHS.find(slot.place.get_slice("_",0))

func layout(f:Dictionary) -> Dictionary:
	var rows:Array=[]
	for zone in app.Tactics.ZONES:
		var line:Array=f.slots.filter(func(s):return s.zone==zone)
		if line.is_empty():continue
		# 高低站位只在本线内错开。五、六人自定义线拆成两排，避免挤进侧栏。
		if line.size()>4:
			line.sort_custom(func(a,b):return depth(a)<depth(b) if depth(a)!=depth(b) else lane(a)<lane(b))
			rows.append(line.slice(0,3))
			line=line.slice(3)
		rows.append(line)
	var result:={}
	# 固定门将和首发尺寸，纵向余量在各线层次与行间距之间分配。
	var levels:=[]
	var layers:=0
	for row in rows:
		var depths:Array=row.map(depth)
		levels.append([depths.min(),depths.max()])
		layers+=depths.max()-depths.min()
	var gaps:=maxi(1,rows.size()-1)
	var inset:=minf(18,(246-(FIELD_CARD.y+CARD_GAP)*gaps)/maxi(1,layers))
	var step:=minf(94,(246-inset*layers)/gaps)
	var y:=308-step*gaps-inset*layers
	for j in rows.size():
		var row:Array=rows[j]
		row.sort_custom(func(a,b):return lane(a)<lane(b) if lane(a)!=lane(b) else depth(a)<depth(b))
		var stride:=FIELD_CARD.x+CARD_GAP
		var half_span:=maxf((242+(y-56)*0.26-FIELD_CARD.x)/2,stride*(row.size()-1)/2)
		var previous:=-half_span-stride
		for i in row.size():
			var offset:=lane(row[i])*half_span/2
			if row.size()==4:offset=(i-1.5)*stride
			if row.size()==2 and lane(row[0])==lane(row[1]):offset=(i-0.5)*stride
			if row.size()==3 and lane(row[0])==-1 and lane(row[2])==1:offset=lane(row[i])*minf(88,half_span)
			offset=clampf(offset,previous+stride,half_span-(row.size()-1-i)*stride)
			previous=offset
			var pos:=Vector2(353+offset-FIELD_CARD.x/2,y+inset*(depth(row[i])-levels[j][0]))
			result[int(row[i].slot_id)-1]=Rect2(pos.round(),FIELD_CARD)
		y+=step+inset*(levels[j][1]-levels[j][0])
	return result

func field_players(lineup:Dictionary):
	if not lineup.is_empty():
		var f:Dictionary=lineup.formation if lineup.has("formation") else app.tactics.formation()
		if visiting.is_empty():
			box(board,77,59,70,29,Color("15191f"),STEEL,4)
			center(board,f.name,77,58,70,30,17 if f.name.length()<=6 else 14,Color.WHITE,true).name="FormationName"
		var rects:=layout(f)
		for slot in f.slots:
			var i:=int(slot.slot_id)-1
			var player:=R.find(starters,"id",lineup.slots[i])
			if not player.is_empty():card(player,i,rects[i],slot)
			else:
				var rect:Rect2=rects[i]
				var empty:=box(board,rect.position.x,rect.position.y,rect.size.x,rect.size.y,Color("18220baf"),GOLD,5)
				center(empty,"待补位",0,0,rect.size.x,rect.size.y,13,GOLD)
				var btn:=hit(rect,"待补位",func():pass)
				btn.name="Vacant%d"%i
				targets[btn]={"id":0,"slot":i,"tile":empty}
		return
	var remaining:=POOLS.duplicate(true)
	var displaced:=[]
	# 先放仍在原位的首发，避免换下一个中场后其余两人错位。
	for player in starters:
		var pos:String=app.version(player).position
		var slot:=int(player.version_id)-201
		if slot in remaining[pos]:
			remaining[pos].erase(slot)
			card(player,slot,SLOTS[slot])
		else:displaced.append(player)
	for player in displaced:
		var slots:Array=remaining[app.version(player).position]
		if not slots.is_empty():
			var index:int=slots.pop_front()
			card(player,index,SLOTS[index])

func player_version(player:Dictionary) -> Dictionary:
	return app.version(player) if visiting.is_empty() else player.version

func player_profile(player:Dictionary) -> Dictionary:
	return R.profile_for(app.team.get("version_profiles"),player.version_id) if visiting.is_empty() else player.profile

func worn_card(player:Dictionary) -> Dictionary:
	if visiting.is_empty():return R.find(app.team.cards,"player_id",player.id)
	var level:=int(player.get("card_level",0))
	return {"level":level,"version_id":player.version_id} if level>0 else {}

func lineup_profile(player:Dictionary,percent:int) -> Dictionary:
	var data:=player_profile(player)
	if data.get("rating")==null:return data
	var level:=int(worn_card(player).get("level",0))
	var rating:int=player.get("effective_rating",app.Tactics.effective(int(data.rating),100+2*level))
	return data.merged({"rating":app.Tactics.effective(rating,percent)},true)

var down_arrow:ImageTexture

func fit_arrow(tile:Control,slot:int,rating:int):
	var arrow:TextureRect=tile.get_node("WebStatusArrow")
	if down_arrow==null:
		var pixels:=arrow.texture.get_image()
		for y in pixels.get_height():
			for x in pixels.get_width():
				var c:=pixels.get_pixel(x,y)
				pixels.set_pixel(x,y,Color(c.g,c.r,c.b,c.a))
		down_arrow=ImageTexture.create_from_image(pixels)
	arrow.texture=down_arrow
	arrow.flip_v=true
	arrow.name="Fit%d"%slot
	arrow.set_meta("rating",rating)

func card(player:Dictionary,slot:int,bounds:Rect2,spot:Dictionary={}):
	var v:=player_version(player)
	var x:=bounds.position.x
	var y:=bounds.position.y
	var w:=bounds.size.x
	var h:=bounds.size.y
	if player.id==(app.player_id if visiting.is_empty() else picked.id):
		selection_border=highlight_card(bounds)
	var data:=player_profile(player)
	var percent:=100
	if not visiting.is_empty():percent=fit_by_id[player.id]
	elif not spot.is_empty() and data.has("rating"):
		if app.tactics.players.has(int(player.id)):percent=app.Tactics.fit(app.tactics.players[int(player.id)].positions,spot)
		fit_by_id[int(player.id)]=percent
	data=lineup_profile(player,percent)
	var tile:Control=reusable.get(int(player.id))
	var reuse:bool=tile!=null and tile.get_meta("percent")==percent and tile.get_meta("rating")==data.get("rating")
	if reuse:
		reusable.erase(int(player.id))
		board.move_child(tile,-1)
		tile.position=Vector2(x,y)
		if percent<100:tile.find_child("Fit*",true,false).name="Fit%d"%slot
	else:
		tile=WebCard.new()
		place(board,tile,x,y,75,67)
		tile.render(v,data,true)
		tile.set_meta("percent",percent)
		tile.set_meta("rating",data.get("rating"))
	if percent<100 and not reuse:
		fit_arrow(tile,slot,data.rating)
	tile.scale=Vector2.ONE*minf(w/75.0,h/67.0)
	var equipped:=worn_card(player)
	if not equipped.is_empty() and not reuse:
		var marker:Label=center(tile,"+%d"%equipped.level,2,0,20,14,11,GOLD,true)
		marker.add_theme_color_override("font_outline_color",Color.BLACK)
		marker.add_theme_constant_override("outline_size",2)
	if not visiting.is_empty():
		var visit_btn:=hit(bounds,v.name,visit_pick.bind(player))
		visit_btn.name="VisitPlayer%d"%player.id
		app.attach_player_hover(visit_btn,v,equipped)
		bind_fit(visit_btn,player)
		return
	var btn:=hit(bounds,v.name,func():
		if not blocked_click:app.pick_player(player.id))
	btn.name=("Starter" if slot<7 else "Bench")+str(slot)
	btn.set_meta("instance_id",int(player.id))
	targets[btn]={"id":int(player.id),"slot":slot,"tile":tile}
	if not app.tactics.current.is_empty():btn.gui_input.connect(begin_drag.bind(btn))
	app.attach_player_hover(btn,v,equipped)
	bind_fit(btn,player)
	if slot>=7 and int(player.id) in app.tactics.confirmed.get("bench",[]):
		var corner:=Rect2(x+w-18,y-7,24,24)
		sprite(board,Rect2(344,457,24,24),corner)
		hit(corner,"退回球员",return_player.bind(player)).name="Return%d"%slot

func bind_fit(anchor:Control,player:Dictionary):
	var binding:Dictionary=anchor.get_meta("player_hover")
	binding.profile=lineup_profile(player,fit_by_id.get(int(player.id),100))
	if fit_by_id.has(int(player.id)):binding.percent=fit_by_id[int(player.id)]
	if player.has("growth_level"):binding.growth=R.growth(player)
	binding.stats=player.stats
	binding.attributes=player.get("attributes")

func filter_position(pos:String):
	app.bench_position=pos
	app.offset=0
	if picked not in starters and pos!="" and not picked.is_empty() and app.version(picked).position!=pos:app.player_id=0
	app.refresh_lineup_view()

func bench_players(has_bench:bool):
	var strip:=Rect2(148,448,65,111)
	sprite(board,strip,strip)
	for i in FILTERS.size():
		var pos:String=FILTERS[i]
		var title:String=R.POSITION.get(pos,"所有")
		var rect:=Rect2(149,449+i*21.5,61,20)
		if app.bench_position!="" and (pos=="" or app.bench_position==pos):
			var col:=Color.WHITE if pos==app.bench_position else STEEL
			box(board,rect.position.x,rect.position.y,61,20,Color("232323"),col,10)
			center(board,title,149,rect.position.y,61,20,12,col,true)
		hit(rect,title,filter_position.bind(pos))
	for i in mini(4,bench.size()-app.offset):card(bench[app.offset+i],7+i,SLOTS[7+i])
	if not has_bench:
		center(board,"暂无替补球员，点击这里进入背包",263,475,429,55,15,SILVER)
		hit(Rect2(265,459,420,86),"去招募",app.show_tab.bind(2))
	elif bench.is_empty():
		center(board,"该位置暂无替补球员",263,475,429,55,15,SILVER)
	center(board,"%d/%d"%[1+app.offset/4,maxi(1,ceili(bench.size()/4.0))],690,522,42,24,14,Color.WHITE,true)
	if app.offset>0:hit(Rect2(214,477,47,52),"上一页",app.turn.bind(-4))
	if app.offset+4<bench.size():hit(Rect2(691,477,47,46),"下一页",app.turn.bind(4))
	var quote:Dictionary=app.team.get("bench_capacity",{})
	if not quote.is_empty():
		box(board,28,506,100,19,Color("15191fee"),STEEL,9)
		center(board,"%d/%d"%[quote.used,quote.capacity],28,506,100,19,13,GOLD,true).name="BenchCapacity"
	hit(Rect2(35,454,97,95),"扩充位置",confirm_expand.bind(quote)).name="ExpandBench"

func bench_ready() -> bool:
	if app.busy:return false
	if app.tactics.dirty():
		app.toast("阵容尚未保存，请先保存或撤销调整",false)
		return false
	return true

func return_player(player:Dictionary):
	if not visiting.is_empty() or not bench_ready():return
	if int(player.id) not in app.tactics.confirmed.get("bench",[]):return
	app.submit({"kind":"return_player","player_id":player.id,"revision":int(app.tactics.state.revision)})

func confirm_expand(quote:Dictionary):
	if not bench_ready():return
	if quote.is_empty():return app.toast("请同步或更新服务端后扩充席位",false)
	var total:=int(quote.capacity)+int(quote.step)
	if total>quote.maximum:return app.toast("已达到扩充上限，无法再增加 %d 个席位"%quote.step,false)
	var balance:=int(app.team.get("wallet",{}).get("vouchers",0))
	var desc:="替补席容量：%d → %d\n费用：%d 点券    余额：%d 点券"%[quote.capacity,total,quote.price,balance]
	if balance<quote.price:return app.dialog("点券不足",desc,"确定",clear.bind(app.layer),"")
	var action:={"kind":"expand_bench","revision":int(quote.revision),"capacity":int(quote.capacity)}
	app.dialog("扩充替补席",desc,"确认扩充",app.submit.bind(action))

func details():
	var v:=player_version(picked)
	var data:=player_profile(picked)
	sprite(board,SHEET,SHEET)
	image(board,face_texture(data),548,58,62,68).name="LineupFace"
	if not R.has_profile(data):
		text(board,"资料缺失",619,61,106,21,12,SILVER)
		return
	var lines:=["姓名："+v.name,"国籍："+data.country,"俱乐部："+data.club]
	for i in lines.size():
		text(board,lines[i],619,61+i*21.5,106,21,11,Color.WHITE)
	var growth:=int(picked.get("growth_level",1))
	bar(131,growth,30)
	center(board,"LV%d"%growth,696,127,36,21,12,Color.WHITE,true)
	for i in STAT_NAMES.size():
		var y:=155+i*19
		bar(y,picked.stats[i],200)
		var label:Label=center(board,str(int(picked.stats[i])),698,y-5,27,22,13,Color.WHITE,true)
		label.name="Stat%d"%i
	var stat_button:=hit(Rect2(542,55,189,192),"属性明细",stat_popup)
	stat_button.tooltip_text=""
	var portrait_hover:=Control.new()
	place(stat_button,portrait_hover,6,3,62,68)
	portrait_hover.name="LineupPortraitHover"
	portrait_hover.mouse_filter=Control.MOUSE_FILTER_PASS
	var worn:=worn_card(picked)
	app.attach_player_hover(portrait_hover,v,worn)
	bind_fit(portrait_hover,picked)
	var kind:="gloves" if v.position=="GK" else "boots"
	if visiting.is_empty():gear_slot(kind,257)
	elif picked.get("gear_icon","")==kind:
		var gear:=icon(board,kind,545,257)
		gear.mouse_filter=Control.MOUSE_FILTER_PASS
		gear.tooltip_text=picked.gear_name
	else:center(board,GEAR_NAMES[kind],545,257,54,55,12,SILVER)
	center(board,"勋章",545,327,54,55,12,SILVER)
	if visiting.is_empty():hit(Rect2(545,327,54,55),"勋章槽",app.toast.bind("暂未开放"))
	if worn.is_empty():
		center(board,"强化卡",602,257,54,55,12,SILVER)
	else:
		var mini:=WebCard.new()
		place(board,mini,602,260,75,67)
		if visiting.is_empty():mini.render(app.version(worn),R.profile_for(app.team.get("version_profiles"),worn.version_id),true)
		else:mini.render(v,data,true)
		mini.name="WornPlayerCard"
		if visiting.is_empty():mini.set_meta("card_id",worn.id)
		mini.scale=Vector2.ONE*(54.0/mini.size.x)
		mini.get_node("WebStatusArrow").hide()
		var level:Label=center(mini,"+%d"%worn.level,46,29,27,23,14,GOLD,true)
		level.name="WornLevel"
		level.add_theme_color_override("font_outline_color",Color.BLACK)
		level.add_theme_constant_override("outline_size",3)
	if visiting.is_empty():hit(Rect2(602,257,54,55),"强化卡槽",card_popup)
	var lines_used:=0
	for i in STAT_NAMES.size():
		var gain:=int(picked.stats[i]-data.base_stats[i])
		if gain>0 and lines_used<3:
			text(board,"%s  +%d"%[STAT_NAMES[i],gain],660,257+lines_used*16,71,22,11,Color.WHITE)
			lines_used+=1
	if lines_used==0:center(board,"无加成",658,257,72,55,12,SILVER)
	hit(Rect2(658,253,73,62),"加成明细",stat_popup)
	if data.skill_status=="none":
		center(board,"技能",602,327,54,55,12,SILVER).name="EmptySkill"
		return
	var active:bool=data.skill_status=="implemented" and picked.skill_active
	skill_icon(board,602,327,active).name="SkillIcon"
	text(board,WebCard.known(data,"skill"),659,326,73,22,11,Color.WHITE,true)
	var state:="未接入实战" if data.skill_status=="described" else ""
	if data.skill_status=="implemented":state="已激活" if active else "需 +%d 卡"%data.skill_level
	text(board,state,659,345,73,21,11,Color("54ea56") if active else GOLD)
	hit(Rect2(602,325,130,58),"技能详情",skill_popup)

func bar(y:int,value:float,limit_value:float):
	box(board,590,y,106,13,Color("1c1c1c"),STEEL,7)
	var amount:=clampf(value/limit_value,0,1)*104
	if amount>0:
		box(board,591,y+1,amount,11,Color("adadad"),Color("cbcbcb"),6)
		box(board,592,y+2,maxf(1,amount-2),4,Color("ffffff53"),Color.TRANSPARENT,4)

func icon(parent,kind:String,x:int,y:int) -> TextureRect:
	return sprite(parent,Rect2(ICONS[kind],Vector2(54,55)),Rect2(x,y,54,55))

func skill_icon(parent:Control,x:int,y:int,active:bool) -> TextureRect:
	if active:return icon(parent,"skill",x,y)
	if not inactive_skill:
		var pixels:=LINEUP_ART.get_image().get_region(Rect2i(ICONS.skill,Vector2i(54,55)))
		pixels.adjust_bcs(0.8,1.0,0.0)
		inactive_skill=ImageTexture.create_from_image(pixels)
	return image(parent,inactive_skill,x,y,54,55)

func gear_slot(kind:String,y:int):
	var items:Array=app.team.equipment.filter(func(g):return g.kind==kind and not g.get("frozen",false) and not g.get("locked",false))
	var worn:=R.find(items,"player_id",picked.id)
	if worn.is_empty():
		center(board,GEAR_NAMES[kind],545,y,54,55,12,SILVER)
	else:icon(board,kind,545,y)
	hit(Rect2(545,y,54,55),GEAR_NAMES[kind]+"槽",gear_popup.bind(kind,items,worn))

func popup(title:String,height:int) -> Panel:
	app.player_hover.dismiss()
	clear(app.layer)
	clear(app.notice)
	var shade:=screen_layer(app.layer,Color("0000009c"))
	var p:=box(shade,347,(720-height)*0.5,586,height,Color("212121"),Color("969696"),13)
	box(p,4,4,578,48,Color("373737"),Color.TRANSPARENT,8)
	box(p,9,52,568,1,Color("727272"))
	text(p,title,22,3,463,48,22,Color.WHITE,true)
	framed_button(p,"关闭",Rect2(490,9,80,37),clear.bind(app.layer),false,true,16,ButtonShape.PILL)
	return p

func stat_popup():
	var v:=player_version(picked)
	var data:=lineup_profile(picked,fit_by_id.get(int(picked.id),100))
	var attrs:=R.attributes(picked.get("attributes"),picked.stats)
	var p:=popup(v.name+"   ·   属性明细",676 if attrs and visiting.is_empty() else 417)
	if not R.has_profile(data):return
	var level:=R.growth(picked) if visiting.is_empty() else "LV%d"%picked.get("growth_level",1)
	text(p,"%s   /   %s   /   能力 %d   /   %s"%[R.title(v),R.POSITION[v.position],data.rating,level],24,61,536,39,18,GOLD,true)
	if not visiting.is_empty():
		if attrs:attribute_grid(p,Rect2(20,123,546,256),picked.stats,attrs)
		else:center(p,"暂无细分属性",20,130,546,40,18,SILVER)
		return
	if attrs:
		attribute_rows(p,data,attrs)
		return
	for i in 6:
		center(p,["属性","基础","成长","装备","强化卡","合计"][i],20+i*91,110,91,37,17,SILVER)
	var growth:Array=picked.get("growth_bonus",[0,0,0,0,0])
	for row in 5:
		var y:=151+row*45
		box(p,18,y,550,42,Color("333333") if row%2==0 else Color("2a2a2a"),Color.TRANSPARENT,4)
		var values:=[STAT_NAMES[row],"%d"%data.base_stats[row],"+%d"%growth[row],"+%d"%picked.gear_bonus[row],"+%d"%picked.card_bonus[row],"%d"%picked.stats[row]]
		for col in 6:center(p,values[col],20+col*91,y,91,42,19,GOLD if col==5 else Color.WHITE,col==5)
	center(p,"装备一栏仅计算球鞋或手套加成",18,376,550,30,16,SILVER)

func attribute_rows(p:Panel,data:Dictionary,attrs:Dictionary):
	var titles:=["属性","基础","成长","装备","强化卡","合计"]
	var totals:=[data.base_stats,picked.get("growth_bonus",[]),picked.get("gear_bonus",[]),picked.get("card_bonus",[]),picked.stats]
	var sources:=[R.attributes(picked.get("base_attributes",data.get("base_attributes"))),R.attributes(picked.get("growth_attributes")),
		R.attributes(picked.get("gear_attributes")),R.attributes(picked.get("card_attributes")),attrs]
	var groups:Array=picked.get("bond_sources",[])
	if not groups.is_empty():
		titles.insert(5,"羁绊")
		totals.insert(4,picked.get("bond_bonus",[]))
		sources.insert(4,R.attributes(picked.get("bond_attributes")))
	var total_column:=sources.size()-1
	# 只展示已保存阵容对应的槽位快照，不能套到本地调阵草稿上。
	var saved:Dictionary=app.team.get("lineup",{})
	var slot:int=app.Tactics.ids(saved.get("slots",[])).find(int(picked.id))+1
	if slot>0 and saved.get("valid",true) and (app.tactics.current.is_empty() or not app.tactics.dirty()):
		var snapshot:=R.find(saved.get("slot_attributes",[]),"slot_id",slot)
		var final:=R.attributes(snapshot.get("final_attributes"))
		if final:
			titles.append("上阵")
			totals.append(snapshot.get("final_stats",[]))
			sources.append(final)
	var width:=550.0/titles.size()
	for col in titles.size():center(p,titles[col],18+col*width,100,width,32,16,SILVER)
	var delta:Array=picked.get("rounding_delta",[])
	var differences:=PackedStringArray()
	for i in 5:
		if delta.size()==5 and delta[i]!=0:differences.append("%s%+d"%[STAT_NAMES[i],delta[i]])
		var y:=134+i*100
		box(p,18,y,550,26,Color("414142"),Color.TRANSPARENT,4)
		for row in 4:
			var key:String="" if row==0 else R.GROUPS[i][row-1]
			var top:=y+row*24
			center(p,STAT_NAMES[i] if row==0 else R.ATTR_NAMES[key],18,top,width,26,15,GOLD if row==0 else SILVER,row==0)
			for c in sources.size():
				var n=sources[c].get(key) if row else (totals[c][i] if totals[c].size()==5 else null)
				var value:="-" if n==null else ("%+d" if c>0 and c<total_column else "%d")%n
				center(p,value,18+(c+1)*width,top,width,26,15,GOLD if c==total_column else Color.WHITE,row==0)
	var note:="综合舍入差："+("无" if differences.is_empty() else "  ".join(differences))
	if "上阵" in titles:note+="    上阵含适应性与本方阵型"
	if not groups.is_empty():
		var label:Label=center(p,"羁绊来源："+"、".join(groups),18,632,550,20,14,GOLD,true)
		label.name="BondSources"
		label.tooltip_text=label.text
		label.mouse_filter=Control.MOUSE_FILTER_PASS
	center(p,note,12,651 if groups else 636,562,21,14,SILVER)

func gear_popup(kind:String,items:Array,worn:Dictionary):
	var caption:String=GEAR_NAMES[kind]
	var gear:=worn if not worn.is_empty() else R.find(items,"player_id",null)
	var attrs:=R.attributes(gear.get("attributes"),gear.get("bonus",[]))
	var p:=popup(app.version(picked).name+"   ·   "+caption,420 if attrs else 268)
	if gear.is_empty():
		var msg:="背包中没有可用的"+caption
		if not items.is_empty():
			var owner:=R.find(app.team.players,"id",items[0].player_id)
			msg="%s 已佩戴，请先从该球员身上卸下。"%app.version(owner).name
		center(p,msg,16,106,554,64,20,SILVER)
		return
	icon(p,kind,28,91)
	text(p,"%s +%d"%[gear.name,gear.get("level",0)],108,73,454,39,23,GOLD,true)
	var parts:=PackedStringArray()
	for i in 5:
		if gear.bonus[i]>0:parts.append("%s +%d"%[STAT_NAMES[i],gear.bonus[i]])
	text(p,"   ".join(parts),108,120,470,40,17,Color.WHITE)
	var remove:=not worn.is_empty()
	var a:={"kind":"remove_gear" if remove else "wear_gear","player_id":picked.id,"gear_id":gear.id}
	if attrs:
		var base:=R.attributes(gear.get("base_attributes"))
		center(p,"基础 → 强化后加成" if base else "装备加成",18,158,550,30,15,SILVER)
		attribute_grid(p,Rect2(18,194,550,133),gear.bonus,attrs,base)
	button(p,("卸下" if remove else "穿戴")+caption,162,345 if attrs else 193,262,52,app.submit.bind(a),true)

func card_popup():
	var v:Dictionary=app.version(picked)
	var worn:=R.find(app.team.cards,"player_id",picked.id)
	var p:=popup(v.name+"   ·   强化卡",295)
	if not worn.is_empty():
		center(p,"%s  %s  +%d"%[v.name,R.title(v),worn.level],16,78,554,43,24,GOLD,true)
		center(p,"卸下后卡片回到背包，属性和技能状态将同步更新。",12,130,562,40,18,SILVER)
		button(p,"卸下强化卡",152,212,282,55,app.submit.bind({"kind":"unequip","player_id":picked.id,"card_id":worn.id}),true)
		return
	var choices:Array=app.team.cards.filter(func(c):return R.available(c) and c.version_id==v.id)
	if choices.is_empty():
		center(p,"没有未锁定、未佩戴的同版本球员卡。",16,100,554,57,20,SILVER)
		button(p,"查看背包",152,212,282,55,app.show_tab.bind(2),true)
		return
	choices.sort_custom(func(a,b):return a.level>b.level)
	var best:Dictionary=choices[0]
	center(p,"推荐最高等级   ·   %s   +%d   #%d"%[R.title(v),best.level,best.id],16,73,554,49,22,GOLD,true)
	center(p,"可佩戴 %d 张，选择其他卡片请前往背包。"%choices.size(),16,130,554,40,18,SILVER)
	button(p,"查看背包",32,211,244,54,app.show_tab.bind(2))
	button(p,"佩戴 +%d"%best.level,305,211,244,54,app.submit.bind({"kind":"equip","player_id":picked.id,"card_id":best.id}),true)

func skill_popup():
	var data:=player_profile(picked)
	if not R.has_profile(data) or data.skill_status=="none":return app.toast("暂无技能",false)
	var p:=popup(player_version(picked).name+"   ·   技能详情",408 if visiting.is_empty() else 350)
	var active:bool=data.skill_status=="implemented" and picked.skill_active
	skill_icon(p,34,80,active)
	text(p,WebCard.known(data,"skill"),112,71,270,48,24,GOLD,true)
	if data.skill_status=="implemented":
		text(p,"已激活" if active else "未激活",422,71,132,48,19,Color("76de76") if active else SILVER,true)
		text(p,"激活条件：佩戴同版本 +%d 或以上的强化卡"%data.skill_level,112,117,456,38,18,Color.WHITE)
	elif data.skill_status=="described":text(p,"该技能暂未接入实战",112,117,456,38,18,GOLD)
	var scroll:=ScrollContainer.new()
	place(p,scroll,24,162,538,168)
	scroll.mouse_filter=Control.MOUSE_FILTER_STOP
	scroll.horizontal_scroll_mode=ScrollContainer.SCROLL_MODE_DISABLED
	var body:=Label.new()
	body.size_flags_horizontal=Control.SIZE_EXPAND_FILL
	body.autowrap_mode=TextServer.AUTOWRAP_WORD_SMART
	body.add_theme_font_size_override("font_size",17)
	body.text="\n".join(WebCard.effect_lines(data)) if data.skill_status=="implemented" else data.get("skill_description","")
	scroll.add_child(body)
	if not visiting.is_empty():return
	text(p,"独立训练队，非当前球员技能",28,345,365,42,17,SILVER)
	app.dialog_button(p,"技能演练",403,344,158,44,drill_popup,true)

func drill_popup():
	var p:=popup("技能演练   ·   测试规则",474)
	center(p,"固定训练队对战，不使用你的阵容，不消耗道具。",12,59,562,42,18,GOLD,true)
	var entries:=[
		["集结号","己方进攻 +25%（6 分钟），对方外场困惑 3 分钟"],
		["震荡传球","对方外场眩晕 2 分钟，己方组织 +30% 至丢球"],
		["冲锋","自身进攻 +40% 至丢球，对位球员倒地 145 秒"],
		["压迫","对方全队防守 −20%（3 分 30 秒）"]]
	for i in entries.size():
		var row:=box(p,17,108+i*47,552,45,Color("303030") if i%2==0 else Color("292929"),Color.TRANSPARENT,3)
		center(row,entries[i][0],0,2,99,40,17,GOLD,true)
		text(row,entries[i][1],102,2,448,40,17,Color.WHITE)
	center(p,"困惑：组织减半。眩晕：不能拦截或发动技能。",8,304,570,32,17,SILVER)
	center(p,"倒地：另禁跑位、射门和突破，可传球脱困。",8,335,570,32,17,SILVER)
	center(p,"时长按比赛时钟计算，外场不含门将。",8,366,570,32,16,SILVER)
	app.dialog_button(p,"开始演练",197,406,192,48,app.start_practice.bind(true),true)

func begin_drag(event:InputEvent,btn:Button):
	if event is InputEventMouseButton and event.button_index==MOUSE_BUTTON_LEFT and event.pressed and not app.busy:
		source=btn
		origin=btn.position+event.position
		blocked_click=false

func legal(target:Button) -> bool:
	if not target or target==source:return false
	var a:Dictionary=targets[source]
	var b:Dictionary=targets[target]
	return not app.tactics.current.is_empty() and not app.tactics.swapped(a.id,b.id,b.slot).is_empty()

func lift():
	blocked_click=true
	app.player_hover.dismiss()
	app.player_hover.dragging=true
	highlights=Control.new()
	place(board,highlights,0,0,759,565)
	for btn in targets:
		if btn==source:continue
		var valid:=legal(btn)
		var r:Rect2=btn.get_rect().grow(2)
		var mark:=box(highlights,r.position.x,r.position.y,r.size.x,r.size.y,Color.TRANSPARENT if valid else Color("08080899"),Color("ffe298") if valid else Color.TRANSPARENT,6)
		if valid:mark.get_theme_stylebox("panel").set_border_width_all(2)
	var tile:Control=targets[source].tile
	ghost=tile.duplicate()
	ghost.name="DraggingCard"
	highlights.add_child(ghost)
	tile.modulate.a=0.4
	before_drag=hint_label.text
	hint_label.text="拖到金框换位，Esc 取消"

func drop(target:Button):
	var valid:=legal(target)
	var a:int=targets[source].id
	if not valid and ghost.position.distance_to(source.position)>5:
		ghost.reparent(board,false)
		ghost.name="ReturningCard"
		var bounce:=ghost.create_tween()
		bounce.tween_property(ghost,"position",source.position,0.16).set_trans(Tween.TRANS_BACK).set_ease(Tween.EASE_OUT)
		bounce.parallel().tween_property(ghost,"modulate:a",0.0,0.06).set_delay(0.10)
		bounce.tween_callback(ghost.queue_free)
	targets[source].tile.modulate.a=1
	source=null
	highlights.queue_free()
	ghost=null
	app.player_hover.dragging=false
	app.player_hover.dismiss()
	if not valid:
		hint_label.text=before_drag
		if target and targets[target].id!=a:app.toast(app.tactics.swap_error,false)
		return
	app.tactics.swap(a,targets[target].id,targets[target].slot)

func _input(event:InputEvent):
	if not source:return
	if event is InputEventKey and event.pressed and event.keycode==KEY_ESCAPE:
		if ghost:drop(null)
		else:
			blocked_click=true
			source=null
		get_viewport().set_input_as_handled()
	elif event is InputEventMouseMotion:
		var point:Vector2=board.get_global_transform_with_canvas().affine_inverse()*event.position
		if not ghost and point.distance_to(origin)>5:lift()
		if ghost:ghost.position=point-origin+source.position
	elif event is InputEventMouseButton and not event.pressed and event.button_index==MOUSE_BUTTON_LEFT:
		if not ghost:
			source=null
			return
		var point:Vector2=board.get_global_transform_with_canvas().affine_inverse()*event.position
		for btn in targets:
			if btn.get_rect().has_point(point):
				drop(btn if btn!=source else null)
				return
		drop(null)

func _notification(what:int):
	if what==NOTIFICATION_WM_WINDOW_FOCUS_OUT and ghost:drop(null)
	if what==NOTIFICATION_EXIT_TREE and ghost:app.player_hover.dragging=false

func formation_popup():
	var p:=popup("阵型设置",654)
	p.name="Tactics"
	for b in p.find_children("*","Button",true,false):b.name="CloseFormations"
	var t=app.tactics
	var scroll:=ScrollContainer.new()
	place(p,scroll,14,63,558,524)
	scroll.mouse_filter=Control.MOUSE_FILTER_STOP
	scroll.horizontal_scroll_mode=ScrollContainer.SCROLL_MODE_DISABLED
	var grid:=Control.new()
	scroll.add_child(grid)
	grid.custom_minimum_size=Vector2(536,132*ceili(t.state.formations.size()/3.0))
	var zones:={"front":"前场","midfield":"中场","back":"后场","goalkeeper":"门将","all":"全队"}
	var stats:={"attack":"进攻","defense":"防守","organization":"组织","physical":"体能","keeping":"守门"}
	for i in t.state.formations.size():
		var f:Dictionary=t.state.formations[i]
		var selected:bool=f.id==t.current.formation_id
		var frame:=box(grid,2+i%3*179,2+i/3*132,172,124,Color("343331") if selected else Color("151515"),GOLD if selected else STEEL,6)
		if selected:frame.get_theme_stylebox("panel").set_border_width_all(2)
		var pitch:=box(frame,9,10,65,103,Color("24402c"),Color("889a83"),3)
		box(pitch,1,51,63,1,Color("81997c"))
		for rect in layout(f).values():
			var point:Vector2=rect.get_center()
			box(pitch,29+(point.x-353)*0.205,point.y*0.265,7,7,GOLD if selected else Color.WHITE,Color("302b21"),4)
		center(frame,f.name,76,5,92,27,17,GOLD,true)
		var rules:=PackedStringArray()
		for b in f.bonuses:rules.append("%s%s+%d%%"%[zones[b.scope],stats[b.stat],b.percent])
		for c in f.counters:
			var opponent:=R.find(t.state.formations,"id",c.target_formation_id)
			if opponent:rules.append("克制 "+opponent.name+"\n%s%s-%d%%"%[zones[c.scope],stats[c.stat],c.percent])
		var desc:="\n".join(rules) if rules else "暂无加成或克制"
		center(frame,desc,76,30,92,86,11,SILVER).autowrap_mode=TextServer.AUTOWRAP_WORD_SMART
		var choice:=hit(Rect2(0,0,172,124),f.name,t.choose.bind(0,i),frame)
		choice.name="FormationChoice%d"%i
		choice.tooltip_text=desc
	button(p,"撤销上一步",79,598,202,42,t.revert,true,not t.undo.is_empty(),17).name="UndoLineup"
	button(p,"主罚与角球",305,598,202,42,t.open_pieces.bind(self),true,true,17).name="SetPieces"

func selection_controls():
	var hint:="点属性查明细，点槽位换装"
	if not picked.is_empty() and picked not in starters:hint="已选替补："+app.version(picked).name
	var t=app.tactics
	if t.message!="":hint=t.message
	if t.dirty():hint="未保存" if t.message=="" else t.message+" · 未保存"
	if t.incomplete():hint="阵容不完整，请补位"
	if not t.current.is_empty():hint="评分 %d · %s"%[t.score(),hint]
	hint_label=text(board,hint,29,414,226,21,11,GOLD if t.dirty() else Color.WHITE)
	hint_label.name="LineupHint"
	if picked in starters or picked.is_empty() or t.incomplete():
		var recommend:=framed_button(board,"推荐阵容",Rect2(441,365,90,23),app.open_tactics.bind(true),true,true,14,ButtonShape.RECOMMEND)
		recommend.name="Recommend"
		recommend.tooltip_text=recommend.text
	else:
		# 换人按钮底部与强化、背包热区重叠 5 像素，禁用时也要挡住点击。
		var pos:String=app.version(picked).position
		var choices:=starters.filter(func(s):return app.version(s).position==pos)
		framed_button(board,"选择换下的首发",Rect2(410,363,121,31),app.choose_target.bind(choices,picked,true),true,not choices.is_empty(),13,ButtonShape.SWAP)

func navigation():
	var t=app.tactics
	var controls_x:=254 if not t.current.is_empty() else 430
	button(board,"撤销调整",controls_x,22,86,31,t.reset,false,t.dirty(),14).name="ResetLineup"
	button(board,"保存阵容",controls_x+92,20,106,35,app.save_lineup,true,t.can_save(),16).name="SaveLineup"
	Album.navigation_icon(self,Rect2(620,389,35,35))
	hit(Rect2(26,368,113,36),"返回",app.show_tab.bind(0)).name="LineupBack"
	hit(Rect2(281,389,42,39),"俱乐部",app.show_tab.bind(0))
	hit(Rect2(323,389,40,39),"同步阵容",app.refresh)
	hit(Rect2(463,389,37,39),"球员强化",app.show_tab.bind(3))
	hit(Rect2(504,389,38,39),"卡片背包",app.show_tab.bind(2))
	hit(Rect2(43,57,30,32),"上一阵型",app.tactics.choose.bind(-1)).name="FormationPrev"
	hit(Rect2(152,57,30,32),"下一阵型",app.tactics.choose.bind(1)).name="FormationNext"
	hit(Rect2(0,93,159,36),"阵型设置",app.open_tactics.bind(false)).name="FormationSettings"
	if not picked.is_empty():hit(Rect2(0,130,157,36),"技能设置",skill_popup)
	hit(Rect2(684,386,74,64),"比赛",app.start_practice).tooltip_text="7 对 7 练习赛"
	for entry in [[0,170,157,115,"天赋及训练"],[104,286,80,80,"教练"]]:
		hit(Rect2(entry[0],entry[1],entry[2],entry[3]),entry[4],app.toast.bind(entry[4]+"暂未开放"))
