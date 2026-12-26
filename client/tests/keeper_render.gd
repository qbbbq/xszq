extends SceneTree

const Runner = preload("res://runner.gd")
const ORIGIN = Vector2(80,80)

class Keepers extends Control:
	func _draw():
		for i in 2:
			var pose:={"point":ORIGIN+Vector2(160*i,0),"facing":1.0 if i==0 else -1.0,
				"stride":0.0,"dive":1.0,"hold":1.0,"receive":0.0,"kick":0.0}
			Runner.paint(self,i*7,pose)

func _initialize():
	var surface:=SubViewport.new()
	surface.size=Vector2i(320,128)
	surface.transparent_bg=true
	surface.render_target_update_mode=SubViewport.UPDATE_ALWAYS
	root.add_child(surface)
	surface.add_child(Keepers.new())
	await process_frame
	await RenderingServer.frame_post_draw
	var image:=surface.get_texture().get_image()
	var shots:=OS.get_environment("CLUB_SHOTS")
	if not shots.is_empty() and image.save_png(shots.path_join("keeper-catch.png"))!=OK:
		push_error("无法保存门将接球截图")
		quit(1)
		return
	var failed:=false
	for i in 2:
		var mass:=0
		var gloves:=0
		for y in range(32,88):
			for x in range(8,62):
				var pixel:=image.get_pixel(80+i*160+x*(1-2*i),y)
				if pixel.a>0.8:mass+=1
				if abs(x-24)<=11 and abs(y-70)<=12 and pixel.r>0.9 and pixel.g>0.9 and pixel.b>0.9:gloves+=1
		print("门将 %d 朝场内的身体像素 %d，接球点附近白色像素 %d"%[i,mass,gloves])
		if mass<600 or gloves<15:failed=true
	surface.queue_free()
	if not failed:print("PASS: 左右门将实际绘制方向与手套位置")
	quit(1 if failed else 0)
