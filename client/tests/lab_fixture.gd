extends RefCounted

# Keep the simulated host separate from the executable SceneTree scripts.
class Offline extends "res://network.gd":
	var team:Dictionary
	var writes:=[]
	func send(path:String,data:Dictionary={},_key:="") -> Dictionary:
		if path=="team":return team.duplicate(true)
		if path!="actions" or data.kind not in ["enhance","card_max"]:
			push_error("Unexpected request: "+path)
			return {"error":"offline","status":400}
		writes.append(data.duplicate())
		print("action ",data)
		for i in 4:await get_tree().process_frame
		if data.kind=="card_max":
			team.wallet.coins-=data.expected_cost
			team.cards[0].growth_level=30
			team.cards[0].experience=29000
			return {"kind":"card_max","card_id":data.card_id}
		var success:bool=writes.size()!=1
		if success:
			team.cards[0].level+=1
			if data.has("material_id"):team.cards.erase(preload("res://roster.gd").find(team.cards,"id",data.material_id))
			else:team.items[data.item-101].available-=1
		else:team.items[2].available-=1
		return {"kind":"enhance","card_id":data.card_id,"level":team.cards[0].level,"success":success,"material_consumed":success,"film_consumed":not success}

class Host extends "res://main.gd":
	func _ready():
		setup()
		add_child(preload("res://card_art.gd").new())
		music=Music.new()
		music.settings_path=""
		add_child(music)
		add_child(net)
		layer=Control.new()
		notice=Control.new()
		overlay=Control.new()
		for node in [layer,notice,overlay]:place(self,node,0,0,1280,720)
		player_hover=PlayerHover.new()
		player_hover.app=self
		add_child(player_hover)

static func find_button(host:Control,title:String) -> Button:
	for b in host.find_children("*","Button",true,false):
		if b.text==title and b.is_visible_in_tree():return b
	return null

static func press_button(tree:SceneTree,host:Control,title:String,verify:Callable):
	var root=tree.root
	await tree.process_frame
	var b:=find_button(host,title)
	verify.call(b!=null,"missing "+title)
	if not b:return
	var pos:=b.get_global_rect().get_center()
	var motion:=InputEventMouseMotion.new()
	motion.position=pos
	root.push_input(motion,true)
	verify.call(root.gui_get_hovered_control()==b,"covered "+title+str(root.gui_get_hovered_control()))
	for down in [true,false]:
		var e:=InputEventMouseButton.new()
		e.button_index=MOUSE_BUTTON_LEFT
		e.pressed=down
		e.position=pos
		root.push_input(e,true)
	await tree.process_frame
