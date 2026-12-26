extends RefCounted

const Track = preload("res://defense_track.gd")
const ZOOM := 2.0
const WINDOW := Vector2(640,360)
const LIMIT := Vector2(1280,680)-WINDOW
# Keep the pitch at native resolution between the status panels and transport.
const FULL := Transform2D(0.0,Vector2(0,52))

static func project(wire:Vector2) -> Vector2:
	var v := wire.y/600.0
	return Vector2(640+(wire.x-500)*1.08*(0.884+v*0.2),112+440*v)

static func soft_edge(x:float, span:float) -> float:
	# Soft clamp, with continuous velocity through the start of each margin.
	const R := 40.0
	if x<R:return R*exp((x-R)/R)
	if x>span-R:return span-R*exp((span-R-x)/R)
	return x

static func close_up(track:Track, now:int) -> Transform2D:
	# A short symmetric shutter avoids a frame-rate dependent spring. Bound the
	# lead for short passes and restart cuts; leave room for heads and controls.
	var ground := project(track.ball(now))
	var focus := Vector2.ZERO
	for n in range(-5,6):
		var t := clampi(now+n*95,0,Track.FINAL)
		focus += project(track.ball(t))*(6-absi(n))
	focus=ground+(focus/36.0-ground).limit_length(66)
	var corner := focus-Vector2(320,184)
	var origin := Vector2(soft_edge(corner.x,LIMIT.x),soft_edge(corner.y,LIMIT.y))
	return Transform2D(0.0,Vector2.ONE*ZOOM,0.0,-origin*ZOOM)

static func screen(wire:Vector2, camera:Transform2D) -> Vector2:
	return camera*project(wire)
