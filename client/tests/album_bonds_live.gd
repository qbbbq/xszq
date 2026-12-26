extends SceneTree

func _initialize():
	run.call_deferred()

func run():
	var net:=preload("res://network.gd").new()
	net.address=OS.get_environment("ALBUM_TEST_URL")
	net.token=OS.get_environment("ALBUM_TEST_TOKEN")
	if not net.address.begins_with("http://127.0.0.1:") or net.token.is_empty():
		quit(1)
		return
	root.add_child(net)
	var team:=await net.send("team")
	var view:=await net.send("album")
	var model:=preload("res://album_progress.gd").new(team,view)
	var cards:Array=[]
	for id in [103,2601001]:
		cards.append_array(model.stock[id].slice(-3))
	var body:=model.input(cards)
	var receipt:=await net.send("album/collect",body,"album-live-once")
	assert(receipt.has("rewards") and not receipt.rewards.is_empty(),str(receipt))
	var replay:=await net.send("album/collect",body,"album-live-once")
	assert(replay==receipt)
	var after:=await net.send("team")
	assert(after.cards.size()==team.cards.size()-6 and after.wallet.vouchers>team.wallet.vouchers)
	assert(after.cards.filter(func(c):return int(c.version_id) in [103,2601001] and c.locked).size()>=2)
	var equipped:=await net.send("album/equip",{"revision":model.revision,"sequence":int(receipt.sequence),"equipped":["duo"],"title":""})
	assert(equipped.progress.equipped==["duo"] and equipped.progress.counts["103"]==3)
	print("PASS: album live")
	quit()
