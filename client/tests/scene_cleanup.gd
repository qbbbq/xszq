extends RefCounted

# Let the audio driver finish queued playback before freeing the scene under test.
static func close(tree:SceneTree,scene:Node):
	var player:AudioStreamPlayer=scene.music.player
	player.stop()
	await tree.create_timer(0.15).timeout
	player.stream=null
	# Background reads (manager list, inbox) own HTTPRequest children until completion.
	var deadline:=Time.get_ticks_msec()+8500
	while Time.get_ticks_msec()<deadline and not scene.net.find_children("*","HTTPRequest",true,false).is_empty():
		await tree.process_frame
	scene.queue_free()
	await tree.process_frame
	await tree.process_frame
	await tree.create_timer(0.15).timeout
