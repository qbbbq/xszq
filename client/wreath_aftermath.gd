extends RefCounted

const Art = preload("res://match_art.gd")
const SHEET = preload("res://assets/wreath_aftermath.png")
const SIZE := 1.25
const BOB := [0, 1, 1, 0, -1, -1]


static func paint(canvas:Control, victim:int, origin:Vector2, hit:float, outcome:int, roll_seconds:float) -> void:
	if hit < 0 or (outcome == 0 and hit >= 5.7):
		return
	if outcome == 0:
		_procession(canvas, victim, origin, hit)
	else:
		var rise := roll_seconds if outcome == 1 else 0.4
		var elapsed := hit - rise
		if hit >= rise + 0.4:
			Art.shadow(canvas, origin, Vector2(11, 5), Color("081d354f"))
			Art.player(canvas, victim, {"anchor":origin, "action":"wait",
				"cell":int((elapsed - 0.4) * 9) % 12, "size":SIZE, "facing":1.0})
			return
		var at := origin
		var frame := 8
		if elapsed >= 0.0:
			frame = 17 + mini(10, int(elapsed * 27.5))
		elif outcome == 1:
			# Whole half-turns return to the same supine pose for any roll duration.
			var phase := PI * maxi(1, roundi(rise / 0.54)) * hit / rise
			var turn := sin(phase)
			frame += roundi(8 * turn)
			at += Vector2(5 * turn, -7 * turn) * SIZE
			_pain(canvas, at, phase, hit)
		var width := lerpf(19, 11, smoothstep(0.06, 0.31, elapsed))
		Art.shadow(canvas, at, Vector2(width, 5), Color("081d355c"))
		_player(canvas, victim, at, frame)
	if hit < 0.3:
		_impact(canvas, origin, hit / 0.3)
	canvas.draw_set_transform(Vector2.ZERO)


static func _player(canvas:Control, victim:int, at:Vector2, frame:int) -> void:
	canvas.draw_set_transform(at.round(), 0, Vector2.ONE * SIZE)
	canvas.draw_texture_rect_region(SHEET, Rect2(-24, -34, 48, 40), Rect2(frame * 48, victim * 40, 48, 40))


static func _wood(canvas:Control, at:Vector2, tile:int) -> void:
	canvas.draw_set_transform(at.round(), 0, Vector2.ONE * SIZE)
	canvas.draw_texture_rect_region(SHEET, Rect2(-32, -45, 64, 48), Rect2(tile * 64, 656, 64, 48))


static func _procession(canvas:Control, victim:int, origin:Vector2, t:float) -> void:
	# Work in sprite pixels. Approach around the player's right, never over him.
	var approach := 1.0 - smoothstep(0.85, 1.5, t)
	var depart := maxf(0, (t - 4.02) / 1.68)
	var ground := origin + SIZE * Vector2(94 * approach,
		-6 + 326 * pow(maxf(0, 1 - t / 1.18), 1.35) + 342 * pow(depart, 1.22))
	var lower := smoothstep(1.5, 1.75, t)
	var enter := smoothstep(1.75, 2.1, t)
	var scoop := smoothstep(2.1, 2.52, t)
	var tuck := smoothstep(2.52, 2.79, t)
	var reach := smoothstep(2.81, 3.12, t)
	var lid := roundi(16 * smoothstep(3.13, 3.55, t))
	var grip := smoothstep(3.55, 3.76, t)
	var lift := smoothstep(3.76, 4.04, t)
	var stride := posmod(roundi((t - 1.5) * 33 if t < 1.5 else depart * 48), 12)
	var height := roundi(10 * (1 - lower + lift)) - int(BOB[stride % 6])
	var coffin := ground - Vector2(0, height * SIZE)

	# Each bearer is mirrored about the box. The glove is always nine pixels
	# in from the sole; use its height to drive the passenger and the lid.
	var spread := 36 - 10.5 * enter + 6.5 * reach + 4 * grip
	var feet := 9 * enter - 6 * scoop - 3 * tuck - 10 * reach + 10 * lid / 16.0
	var hand := 6 + height + roundi(18 * scoop - 11 * tuck + 17 * reach)
	if t >= 3.13:
		hand = roundi(feet + 21 + roundf(19 * cos(lid * PI / 24))) - roundi(6 * grip) + height
	var pose := 6 + clampi(hand, 6, 30)
	if t < 1.5 or t >= 4.04:
		pose = stride
	elif t >= 1.75 and t < 2.1:
		pose = 37 + roundi(enter * 11)
	var passenger := origin
	if t >= 2.79:
		passenger = ground - Vector2(0, 10 * SIZE)
	elif t >= 2.1:
		passenger = ground + Vector2(0, (feet - hand + 3) * SIZE)

	Art.shadow(canvas, ground, Vector2(36, 8), Color("081d3566"))
	if t < 2.52:
		Art.shadow(canvas, origin, Vector2(19, 5), Color("081d35", 0.36 * (1 - scoop)))
	for side in [-1, 1]:
		Art.shadow(canvas, ground + Vector2(spread * side, feet) * SIZE, Vector2(10, 5), Color("081d355c"))
	_wood(canvas, coffin, 0)
	if lid < 12:
		_wood(canvas, coffin, 2 + lid)
	if t >= 2.52 and lid < 16:
		_player(canvas, victim, passenger, 8)
	_wood(canvas, coffin, 1)
	if lid >= 12:
		_wood(canvas, coffin, 2 + lid)
	if t < 2.52:
		_player(canvas, victim, passenger, 8)
	for side in [-1, 1]:
		var at := ground + Vector2(spread * side, feet) * SIZE
		canvas.draw_set_transform(at.round(), 0, Vector2(-side, 1) * SIZE)
		var src := Rect2((pose % 28) * 48, 560 + (pose / 28) * 48, 48, 48)
		canvas.draw_texture_rect_region(SHEET, Rect2(-24, -41, 48, 48), src)
	if t > 3.5 and t < 3.82:
		var glint := roundi(6 * sin(PI * (t - 3.5) / 0.32))
		canvas.draw_set_transform(coffin.round(), 0, Vector2.ONE * SIZE)
		for x in [-16, 16]:
			canvas.draw_rect(Rect2(x - glint, -13, 2 * glint + 1, 1), Color("fff49b"))
			canvas.draw_rect(Rect2(x, -13 - glint, 1, 2 * glint + 1), Color.WHITE)


static func _impact(canvas:Control, origin:Vector2, u:float) -> void:
	canvas.draw_set_transform(origin.round(), 0, Vector2.ONE * SIZE)
	for i in 10:
		var d := Vector2.from_angle(i * TAU / 10 + 0.2) * Vector2(1, 0.55)
		var end := d * (23 + u * 14 + i % 3)
		canvas.draw_line((end - d * 8 * (1 - u)).round(), end.round(), Color("ffde72", 1 - u), 2)
		canvas.draw_rect(Rect2(end.round(), Vector2(2, 2)), Color("ffffed", 1 - u))


static func _pain(canvas:Control, at:Vector2, phase:float, t:float) -> void:
	var head := at + Vector2(-11, -17 - 5 * absf(sin(phase * 2))) * SIZE
	canvas.draw_set_transform(head.round(), 0, Vector2.ONE * SIZE)
	for i in 2:
		var u := fposmod(t * 2.5 + i * 0.5, 1.0)
		var p := Vector2(-6 + 12 * i, -4 * u).round()
		var bolt := PackedVector2Array([p, p + Vector2(-2, -4), p + Vector2(1, -4), p + Vector2(-1, -8)])
		canvas.draw_polyline(bolt, Color("86381d", 1 - u), 3)
		canvas.draw_polyline(bolt, Color("ffef79", 1 - u), 1.5)
		var tear := Vector2(-9 - 9 * u, 6 - 5 * sin(PI * u)).round()
		canvas.draw_rect(Rect2(tear, Vector2(3, 2)), Color("adf5ff", 1 - u))
