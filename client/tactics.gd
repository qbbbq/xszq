extends RefCounted

const R=preload("res://roster.gd")
const LINES={"CF":0,"LW":0,"RW":0,"CM":1,"WM":1,"CAM":1,"CDM":1,"CB":2,"LB":2,"RB":2,"CWP":2}
const ZONES=["front","midfield","back","goalkeeper"]
var app
var state:Dictionary={}
var players:Dictionary={}
var confirmed:Dictionary={}
var current:Dictionary={}
var undo:Dictionary={}
var message:=""
var snapshot_changed:=false

static func fit(positions:Array,slot:Dictionary) -> int:
	for code in positions:
		if code in slot.allowed_positions:return 100
	if "GK" in positions or slot.zone=="goalkeeper":return 0
	var best:=0
	for code in positions:
		if LINES.has(code):best=maxi(best,100-15*absi(LINES[code]-ZONES.find(slot.zone)))
	return best

static func effective(value:int,percent:int) -> int:
	return roundi(value*percent/100.0)

static func ids(values:Array) -> Array:
	return values.map(func(id):return int(id))

func formation() -> Dictionary:
	return R.find(state.formations,"id",current.formation_id)

func incomplete() -> bool:
	return not current.is_empty() and current.slots.has(0)

func dirty() -> bool:
	return current!=confirmed

func can_save() -> bool:
	return dirty() and not incomplete() and valid(current)

func score() -> int:
	var total:=0
	for slot in formation().slots:
		var id:int=current.slots[int(slot.slot_id)-1]
		if id:total+=effective(players[id].rating,fit(players[id].positions,slot))
	return total

func matches(snapshot:Dictionary,reply:Dictionary,line:Dictionary) -> bool:
	var roster:={}
	for p in snapshot.players:
		if int(p.id)<=0:return false
		roster[int(p.id)]=true
	if roster.size()!=reply.players.size():return false
	for p in reply.players:
		if not roster.has(int(p.id)):return false
	for id in line.slots+line.bench:
		if id and not roster.erase(id):return false
	if not roster.is_empty():return false
	# Invalid saves may be reseated by the editor; vacancies are intentional.
	var saved:Dictionary=snapshot.get("lineup",{})
	if saved.get("valid",false):
		return saved.formation.id==line.formation_id and ids(saved.slots)==line.slots and (not saved.has("bench") or ids(saved.bench)==line.bench)
	if saved.is_empty() and not line.slots.has(0):
		for p in snapshot.players:
			if p.starter!=(int(p.id) in line.slots):return false
	return true

var session_ended:=false

func load_editor(snapshot:Dictionary={}) -> bool:
	if not state.is_empty():return true
	app.wait_for_server(true)
	var reply:Dictionary=await app.net.send("lineup")
	app.wait_for_server(false)
	if reply.has("error"):
		if reply.status==401:
			session_ended=true
			app.session_expired(reply.error)
		else:app.toast(reply.error,false)
		return false
	if not reply.get("formations") is Array or reply.formations.is_empty():
		app.toast("当前没有启用的阵型",false)
		return false
	if not reply.get("bench") is Array:
		app.toast("服务端尚未支持替补排序，请更新服务端后再布阵",false)
		return false
	var line:={"formation_id":int(reply.formation_id),"slots":ids(reply.slots),"bench":ids(reply.bench)}
	snapshot_changed=not matches(app.team if snapshot.is_empty() else snapshot,reply,line)
	if snapshot_changed:return false
	state=reply
	for p in state.players:players[int(p.id)]=p
	confirmed=line
	current=confirmed
	return true

var swap_error:=""

func valid(next:Dictionary) -> bool:
	swap_error="阵容已变化，请重新打开阵容"
	var f:=R.find(state.formations,"id",next.formation_id)
	if f.is_empty() or next.slots.size()!=7:return false
	var seen:={}
	var identities:={}
	for slot in f.slots:
		var id:int=next.slots[int(slot.slot_id)-1]
		if not id:continue
		if not players.has(id):return false
		var p:Dictionary=players[id]
		if not fit(p.positions,slot):
			swap_error="门将只能放在门将位" if "GK" in p.positions else ("门将位只能放门将" if slot.zone=="goalkeeper" else "该球员无法胜任此位置")
			return false
		if identities.has(p.identity):
			swap_error="%s和%s属于同一球员，不能同时首发"%[identities[p.identity],p.get("name","该球员")]
			return false
		identities[p.identity]=p.get("name","首发球员")
		seen[id]=true
	for id in next.bench:
		if id<=0 or not players.has(id) or seen.has(id):return false
		seen[id]=true
	return seen.size()==players.size()

# Resolve players by instance, never by filtered bench index.
func swapped(a:int,b:int,vacancy:=-1) -> Dictionary:
	swap_error="请选择其他位置"
	var next:=current.duplicate(true)
	var left:Array=next.slots if a in next.slots else next.bench
	var right:Array=next.slots if b in next.slots else next.bench
	var i:=left.find(a)
	var j:=right.find(b) if b else vacancy
	if i<0 or j<0 or j>=right.size() or right[j]!=b or a==b:return {}
	right[j]=a
	if b==0 and a in current.bench:left.remove_at(i)
	else:left[i]=b
	return next if valid(next) else {}

func swap(a:int,b:int,vacancy:=-1):
	if app.busy:return
	app.clear(app.layer)
	if current.is_empty():return
	var next:=swapped(a,b,vacancy)
	if next.is_empty():
		redraw(swap_error)
		return
	apply_change(next)

# Descending masks let each identity contribute at most one instance. Fill as
# many slots as possible first, then maximize rounded effective ratings.
func arrange(target:Dictionary,pool:Array) -> Array:
	var groups:={}
	for id in pool:
		if not id:continue
		var identity=players[id].identity
		if not groups.has(identity):groups[identity]=[]
		groups[identity].append(id)
	var scores:={0:0}
	var layouts:={0:[0,0,0,0,0,0,0]}
	var best:=0
	for group in groups.values():
		var options:=[]
		for id in group:
			var p:Dictionary=players[id]
			for spot in target.slots:
				var percent:=fit(p.positions,spot)
				if percent:options.append([id,int(spot.slot_id)-1,effective(p.rating,percent)])
		for mask in range(126,-1,-1):
			if not scores.has(mask):continue
			for option in options:
				var next:int=mask | (1<<option[1])
				if next==mask:continue
				var value:int=scores[mask]+option[2]
				if value<=scores.get(next,-1):continue
				scores[next]=value
				layouts[next]=layouts[mask].duplicate()
				layouts[next][option[1]]=option[0]
				var missing:int=layouts[next].count(0)
				if missing<layouts[best].count(0) or (missing==layouts[best].count(0) and value>scores[best]):best=next
	return layouts[best]

func choose(step:int,index:=-1):
	if app.busy or current.is_empty():return
	app.clear(app.layer)
	var recommend:=step==0 and index<0
	if index<0:index=wrapi(state.formations.find(formation())+step,0,state.formations.size())
	var id:=int(state.formations[index].id)
	if not recommend and id==current.formation_id:
		redraw("")
		return
	var slots:=arrange(state.formations[index],players.keys() if recommend else current.slots)
	var bench:Array=[]
	for player in current.bench+current.slots:
		if player>0 and player not in slots:bench.append(player)
	apply_change({"formation_id":id,"slots":slots,"bench":bench})

func apply_change(next:Dictionary):
	if next==current or not valid(next):return
	undo=current
	current=next
	redraw("")

func redraw(hint:String):
	message=hint
	app.player_hover.dismiss()
	app.clear(app.layer)
	app.clear(app.notice)
	app.page.get_child(0).redraw_lineup()

func revert():
	if app.busy or undo.is_empty():return
	current=undo
	undo={}
	redraw("")

func reset():
	if app.busy:return
	current=confirmed
	undo={}
	redraw("")

const CORNERS={"auto":"自动","near":"近点","far":"远点","center":"中路","short":"短角球","edge":"禁区边缘"}
const DUTIES={"Penalty1":"点球 · 第一顺位","Penalty2":"点球 · 第二顺位","Direct1":"直接任意球 · 第一顺位","Direct2":"直接任意球 · 第二顺位","Indirect":"间接任意球","ThrowIn":"界外球","LeftCorner":"左侧角球","RightCorner":"右侧角球","CornerPlan":"角球战术"}
var pieces_panel:Panel
var choices:Array[OptionButton]=[]
var saved_plan:Dictionary
var saving:=false
var save_key:=""
var save_button:Button
var feedback:Label

func active_panel(panel,session:String) -> bool:
	return is_instance_valid(app) and app.tactics==self and app.net.token==session and is_instance_valid(panel) and panel==pieces_panel and panel.is_inside_tree()

func open_pieces(view):
	if app.busy or app.tactics!=self or saving:return
	# Keep this RefCounted alive through await even if login_screen replaces it.
	var editor=self
	var session:String=app.net.token
	var panel:Panel=view.popup("主罚与角球",650)
	pieces_panel=panel
	choices.clear()
	save_key=""
	feedback=app.center(panel,"正在读取战术…",16,521,554,44,16,app.GOLD)
	var reply:Dictionary=await app.net.send("tactics")
	if not editor.active_panel(panel,session):return
	if reply.get("status")==401:return app.session_expired(reply.error)
	var options:={0:"自动选择"}
	for player in app.team.players:
		options[int(player.id)]="%s  %s  #%d"%["首发" if player.starter else "替补",app.version(player).name,player.id]
	var values:=[]
	if reply.get("penalty") is Array and reply.penalty.size()==2 and reply.get("direct") is Array and reply.direct.size()==2:
		values=reply.penalty+reply.direct+[reply.get("indirect"),reply.get("throw_in"),reply.get("left_corner"),reply.get("right_corner")]
	var plan=reply.get("corner_plan")
	if plan=="":plan="auto"
	if values.is_empty() or not CORNERS.has(plan) or not values.all(func(id):return (id is int or id is float) and int(id)==id and options.has(int(id))):
		feedback.text=reply.get("error","主罚方案异常，请同步阵容后重试")
		app.button(panel,"重新读取",188,580,210,44,open_pieces.bind(view),true)
		return
	values.append(plan)
	for i in DUTIES.size():
		var field:String=DUTIES.keys()[i]
		var x:=24+i%2*276
		var y:=65+i/2*90
		app.text(panel,DUTIES[field],x,y,260,32,16,app.GOLD,true)
		var menu:=OptionButton.new()
		menu.name=field
		menu.fit_to_longest_item=false
		menu.clip_text=true
		menu.add_theme_font_size_override("font_size",16)
		menu.get_popup().add_theme_font_size_override("font_size",16)
		var items:Dictionary=CORNERS if field=="CornerPlan" else options
		for key in items:
			menu.add_item(items[key])
			menu.set_item_metadata(menu.item_count-1,key)
			if key==values[i]:menu.select(menu.item_count-1)
		app.place(panel,menu,x,y+34,258,41)
		menu.mouse_filter=Control.MOUSE_FILTER_STOP
		menu.item_selected.connect(pieces_changed)
		choices.append(menu)
	app.text(panel,"左右按本队进攻方向区分。\n主罚人不可用时顺延或自动选择。",300,434,265,68,15,app.MUTED)
	saved_plan=pieces_body()
	save_button=app.button(panel,"保存战术",188,580,210,44,save_pieces.bind(panel,session),true)
	save_button.name="SavePieces"
	pieces_changed()

func pieces_body() -> Dictionary:
	var v:=choices.map(func(menu):return menu.get_selected_metadata())
	return {"penalty":[v[0],v[1]],"direct":[v[2],v[3]],"indirect":v[4],"throw_in":v[5],"left_corner":v[6],"right_corner":v[7],"corner_plan":v[8]}

func pieces_changed(_index:=-1):
	var body:=pieces_body()
	var repeated:bool=[body.penalty,body.direct].any(func(pair):return pair[0]!=0 and pair[0]==pair[1])
	save_button.disabled=repeated or body==saved_plan
	feedback.text="同一职责的两位主罚人不能重复" if repeated else "战术独立保存，不提交阵容调整"
	save_key=""

static func matches_plan(reply:Dictionary,body:Dictionary) -> bool:
	# JSON numbers arrive as floats; nested Array equality distinguishes them from ints.
	for key in body:
		var value=reply.get(key)
		if key in ["direct","penalty"]:
			if not value is Array or value.size()!=2 or value[0]!=body[key][0] or value[1]!=body[key][1]:return false
		elif value!=body[key]:return false
	return not reply.has("error")

func save_pieces(panel:Panel,session:String):
	if saving or not active_panel(panel,session) or save_button.disabled:return
	var editor=self
	var body:=pieces_body()
	if save_key.is_empty():save_key=Crypto.new().generate_random_bytes(16).hex_encode()
	saving=true
	save_button.disabled=true
	for menu in choices:menu.disabled=true
	feedback.text="正在保存…"
	var reply:Dictionary=await app.net.send("tactics",body,save_key)
	saving=false
	if not editor.active_panel(panel,session):return
	for menu in choices:menu.disabled=false
	if not matches_plan(reply,body):
		save_button.disabled=false
		feedback.text=reply.get("error","未确认保存结果，请重试或重新打开核对")
		if reply.get("status")==401:app.session_expired(reply.error)
		return
	saved_plan=body
	feedback.text="战术已保存"
