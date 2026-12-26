extends "res://ui.gd"

# Offline host for Practice: no Main, network singleton, club data or settlement.
func _ready():
	setup()

func dialog_button(parent, title, x, y, w, h, action, primary := false):
	return framed_button(parent, title, Rect2(x,y,w,h), action, primary, true, 18, ButtonShape.DIALOG)

func show_tab(_tab: int):
	get_tree().quit()
