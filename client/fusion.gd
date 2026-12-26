extends "res://lab.gd"

const NEXT={1:7,7:2,2:3}
const NAMES={1:"绿卡",7:"蓝卡",2:"紫卡",3:"橙卡"}
const COUNT=5
var groups:Dictionary={1:[],7:[],2:[]}
var quality:=1
var materials:Array=[]
var award:Dictionary={}

func render(host):
	name="Fusion"
	open_window(host,FRAME,"Fusion",func(_query):refresh_grid())
	lab_tabs(Mode.FUSE)
	for card in app.team.cards:
		if not R.available(card):continue
		var q:=int(app.version(card).get("quality",0))
		if groups.has(q):groups[q].append(card)
	for cards in groups.values():cards.sort_custom(func(a,b):return a.id<b.id)
	for q in NEXT:
		if groups[q].size()>=COUNT:
			quality=q
			break
		if groups[quality].is_empty() and not groups[q].is_empty():quality=q
	redraw_fusion()

func show_award(id:int):
	award=R.find(app.team.cards,"id",id)
	if award.is_empty():return
	for q in NEXT:
		if NEXT[q]==int(app.version(award).quality):quality=q
	redraw_fusion()

func choose_quality(q:int):
	if app.busy or q==quality:return
	quality=q
	materials.clear()
	award={}
	search.clear()
	redraw_fusion()

func pick(card:Dictionary):
	if app.busy:return
	if card in materials:materials.erase(card)
	elif materials.size()<COUNT:materials.append(card)
	else:
		app.toast("已放满五张，请先移除一张",false)
		return
	award={}
	redraw_fusion(false)

func fill_slots():
	if app.busy:return
	award={}
	for card in groups[quality]:
		if materials.size()==COUNT:break
		if card not in materials:materials.append(card)
	redraw_fusion(false)

func refresh_grid(reset:=true):
	var marks:={}
	for card in materials:marks[int(card.id)]="已放入"
	draw_cards(matching(groups[quality]),marks,pick,reset)

func redraw_fusion(reset:=true):
	clear(work)
	var target:int=NEXT[quality]
	var i:=0
	for q in NEXT:
		card_action(NAMES[q],Rect2(151+103*i,170,99,42),choose_quality.bind(q),quality==q,true,17)
		i+=1
	text(work,"5 张%s  →  1 张随机%s　·　成功率 100%%"%[NAMES[quality],NAMES[target]],477,171,510,40,18,YELLOW,true)
	box(work,153,216,844,1,Color("555555"))
	for n in COUNT:
		var x:=157+n*106
		image(work,region_texture(PARTS,SLOT),x,231,86,86)
		if n>=materials.size():
			center(work,"+",x,231,86,86,34,SILVER)
			continue
		var card:Dictionary=materials[n]
		var v:Dictionary=app.version(card)
		tile(work,v,int(card.level),x+5,236)
		center(work,"+%d  LV%d"%[card.level,card.get("growth_level",1)],x-7,318,100,26,15,YELLOW)
		var b:=hit(Rect2(x,231,86,86),"移除材料 #%d"%card.id,pick.bind(card),work)
		app.attach_player_hover(b,v,card)
	center(work,"→",670,232,48,84,30,YELLOW,true)
	image(work,region_texture(PARTS,SLOT),721,231,86,86)
	if award.is_empty():
		center(work,"?",721,231,86,86,40,Color(R.COLORS[target]),true)
		center(work,"随机"+NAMES[target],710,318,108,26,16,Color(R.COLORS[target]))
	else:
		var v:Dictionary=app.version(award)
		tile(work,v,1,726,236)
		center(work,"+1  LV1",710,318,108,26,16,YELLOW)
	card_action("自动放入",Rect2(835,224,164,48),fill_slots,false,materials.size()<mini(COUNT,groups[quality].size()))
	card_action("消耗5张合成",Rect2(835,282,164,48),submit_fusion,true,materials.size()==COUNT)
	var hint:="已放入 %d / 5　·　材料永久消耗，新卡为 +1、LV1、经验 0。"%materials.size()
	if not award.is_empty():hint="合成成功　%s  #%d　·　已放入背包"%[app.version(award).name,award.id]
	center(work,hint,153,352,844,40,18,SILVER if award.is_empty() else YELLOW,true)
	center(work,"可用%s %d 张"%[NAMES[quality],groups[quality].size()],735,415,262,36,17,YELLOW)
	refresh_grid(reset)

func submit_fusion():
	if app.busy or materials.size()!=COUNT:return
	app.player_hover.dismiss()
	var ids:=[]
	var states:=[]
	for card in materials:
		ids.append(int(card.id))
		# 重试复用点击时的培养经验和强化等级。
		states.append(int(card.get("experience",0))*10+int(card.level))
	app.submit({"kind":"fuse","card_ids":ids,"card_states":states})
