extends SceneTree

const Avatar = preload("res://assets/portraits/bot_avatar.gd")
const Home = preload("res://home.gd")

func _init():
	var batch := ""
	var unique := {}
	for value in range(1, 257) + [2147483647]:
		var svg := Avatar.svg(value)
		var image := Image.new()
		if image.load_svg_from_string(svg, 2) != OK or image.get_size() != Vector2i(200,200) or image.get_pixel(100,100).a < 0.99:
			push_error("Render failed: %d" % value)
			quit(1)
			return
		unique[svg] = true
		batch += svg
	var bot := {"id":8, "is_bot":true, "avatar_seed":245}
	var expected := Avatar.texture(245).get_image().get_data()
	var normal := Home.manager_portrait({"id":245}).get_image().get_data()
	var valid := Home.manager_portrait(bot).get_image().get_data() == expected
	bot.id = 245
	bot.avatar_seed = 0
	valid = valid and Home.manager_portrait(bot).get_image().get_data() == expected
	valid = valid and normal != expected and normal == Home.manager_portrait({"id":8,"is_bot":false,"avatar_seed":245}).get_image().get_data()
	print("Avatar SVG batch: ", batch.sha256_text(), "; unique: ", unique.size(), "; routing: ", valid)
	quit(0 if valid and unique.size() == 257 and batch.sha256_text() == "d8f893f2c32feca6d93bea0b3c9469d090e4109249c5bbbbf51bc667877519f2" else 1)
