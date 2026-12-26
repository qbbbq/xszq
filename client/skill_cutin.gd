extends Control

# A cut-in owns presentation time only. The caller keeps the match clock at
# contact until the overlay is gone. No odds, player changes or callbacks here.
var scene:Control
var duration:=0.0
var fade_in:=0.0
var fade_out:=0.0

func configure(clip:Control, length:float, enter:float, leave:float):
	assert(length>0 and enter>0 and leave>0 and enter+leave<length)
	if scene:scene.free()
	scene=clip
	duration=length
	fade_in=enter
	fade_out=leave
	mouse_filter=MOUSE_FILTER_IGNORE
	add_child(scene)
	scene.mouse_filter=MOUSE_FILTER_IGNORE
	seek(0.0)

func seek(seconds:float) -> float:
	var t:=clampf(seconds,0,duration)
	visible=t>0 and t<duration
	modulate.a=smoothstep(0,fade_in,t)*(1.0-smoothstep(duration-fade_out,duration,t))
	if visible:scene.sample(t)
	return maxf(0.0,seconds-duration)
