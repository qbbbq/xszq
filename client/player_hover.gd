extends "res://ui.gd"

const WebCard = preload("res://web_player_card.gd")
const DELAY = 0.25
const WIDTH = 185.0
var app
var card:Control
var target:WeakRef
var elapsed:=0.0
var suppressed:=false
var dragging:=false
var pointer:=Vector2.ZERO

func _ready():
	name="PlayerHover"
	# Art boards have different scales and origins. This overlay uses viewport units only.
	top_level=true
	position=Vector2.ZERO
	mouse_filter=Control.MOUSE_FILTER_IGNORE
	z_index=100
	bold_font=app.bold_font
	card=Control.new()
	place(self,card,0,0,WIDTH,224)
	card.name="PlayerHoverCard"
	card.hide()

func bind_target(anchor:Control,version:Dictionary,instance:Dictionary={}):
	anchor.set_meta("player_hover",{"version":version.duplicate(true),"instance":instance.duplicate(true),"lab_main":anchor.name=="LabMainCard"})
	anchor.tooltip_text=""
	for child in anchor.find_children("*","Control",true,false):child.tooltip_text=""
	if target and target.get_ref()==anchor:dismiss()

func dismiss():
	_reset()
	# A click, page change or scroll must not reopen a stationary tooltip.
	suppressed=true

func _reset():
	if card:card.hide()
	target=null
	elapsed=0

func _input(event:InputEvent):
	if event is InputEventMouseMotion:
		if event.device==InputEvent.DEVICE_ID_EMULATION:
			dismiss()
			return
		pointer=event.position
		suppressed=false
	elif event is InputEventMouseButton and event.pressed:dismiss()
	elif event is InputEventScreenTouch or event is InputEventScreenDrag:dismiss()

func _process(delta:float):
	if suppressed or dragging:
		_reset()
		return
	var anchor:=_hovered_target()
	if anchor==null:
		_reset()
		return
	if target==null or target.get_ref()!=anchor:
		_reset()
		target=weakref(anchor)
	else:elapsed+=delta
	if elapsed<DELAY:return
	if not card.visible:
		_build(anchor.get_meta("player_hover"))
		card.show()
	_fit(anchor)

func _hovered_target() -> Control:
	if app.busy:return null
	var hit:=get_viewport().gui_get_hovered_control()
	var anchor:Control=hit
	while anchor and not anchor.has_meta("player_hover"):
		anchor=anchor.get_parent_control()
	if anchor==null or not app.is_ancestor_of(anchor):return null
	if anchor.get_viewport()!=get_viewport():return null
	# A modal can be added without any mouse movement, leaving the cached GUI hit stale.
	for modal in [app.layer,app.overlay]:
		if modal.is_visible_in_tree() and modal.get_child_count()>0 and not modal.is_ancestor_of(anchor):return null
	var node:Node=anchor
	while node and node!=get_viewport():
		if node.is_queued_for_deletion():return null
		if node is Control:
			if not node.is_visible_in_tree():return null
			if (node==anchor or node.clip_contents) and not node.get_global_rect().has_point(pointer):return null
		node=node.get_parent()
	# GUI hover is cached until input moves. Verify frontmost controls after layout/modal changes.
	var front:=_pick_control(app)
	if front==null or (front!=anchor and not anchor.is_ancestor_of(front)):return null
	return anchor

func _pick_control(node:Node) -> Control:
	if node.is_queued_for_deletion():return null
	if node is CanvasItem and not node.is_visible_in_tree():return null
	if node is Control and node.clip_contents and not node.get_global_rect().has_point(pointer):return null
	var front:Control
	for i in range(node.get_child_count()-1,-1,-1):
		var picked:=_pick_control(node.get_child(i))
		if picked and (front==null or _gui_root(picked).is_greater_than(_gui_root(front))):front=picked
	if front:return front
	if node is Control and node.mouse_filter!=Control.MOUSE_FILTER_IGNORE and node.get_global_rect().has_point(pointer):return node
	return null

func _gui_root(control:Control) -> Control:
	# Top-level Controls are separate GUI roots, above ordinary children of an earlier root.
	while not control.is_set_as_top_level() and control.get_parent_control():control=control.get_parent_control()
	return control

func _build(binding:Dictionary):
	clear(card)
	var v:Dictionary=binding.version
	if card.has_meta("version_id"):card.remove_meta("version_id")
	var id=v.get("id")
	var data:Dictionary=binding.profile if binding.has("profile") else R.profile_for(app.team.get("version_profiles"),id)
	if not v.has("source") and (id is int or id is float) and is_finite(id) and id==int(id):
		card.set_meta("version_id",int(id))
	else:data={}
	var web:=WebCard.new()
	card.add_child(web)
	web.render(v,data,false,true)
	card.size=web.size

func _fit(anchor:Control):
	var bounds:=get_viewport_rect().grow(-10)
	var ratio:=minf(1,minf(bounds.size.x/card.size.x,bounds.size.y/card.size.y))
	card.scale=Vector2.ONE*ratio
	var extent:=card.size*ratio
	var rect:=anchor.get_global_rect()
	var music_rect:Rect2=app.music.toggle.get_global_rect().grow(8)
	var options:=[Vector2(rect.end.x+12,rect.position.y),Vector2(rect.position.x-extent.x-12,rect.position.y),
		Vector2(rect.end.x+12,rect.end.y-extent.y),Vector2(rect.position.x-extent.x-12,rect.end.y-extent.y),
		Vector2(rect.position.x,rect.end.y+12),Vector2(rect.position.x,rect.position.y-extent.y-12)]
	var best:=bounds.position
	var best_score:=INF
	for option in options:
		var point:=Vector2(clampf(option.x,bounds.position.x,bounds.end.x-extent.x),clampf(option.y,bounds.position.y,bounds.end.y-extent.y))
		var candidate:=Rect2(point,extent)
		if candidate.intersects(music_rect):
			point.y=music_rect.end.y+1
			if point.y+extent.y>bounds.end.y:point.y=music_rect.position.y-extent.y-1
			point.y=clampf(point.y,bounds.position.y,bounds.end.y-extent.y)
			candidate.position=point
		var score:=candidate.intersection(rect).get_area()+candidate.intersection(music_rect).get_area()*1000+point.distance_to(option)*0.01
		if score<best_score:
			best=point
			best_score=score
	card.position=best
