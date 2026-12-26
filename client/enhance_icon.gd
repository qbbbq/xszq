extends TextureRect

const ICONS = [
	preload("res://assets/items/101.png"),preload("res://assets/items/102.png"),preload("res://assets/items/103.png"),
	preload("res://assets/items/104.png"),preload("res://assets/items/105.png"),preload("res://assets/items/106.png"),
	preload("res://assets/items/107.png"),preload("res://assets/items/108.png"),preload("res://assets/items/109.png")
]

var item:int:
	set(value):
		item=value
		expand_mode=EXPAND_IGNORE_SIZE
		texture=ICONS[value-101] if value>=101 and value<=109 else null
