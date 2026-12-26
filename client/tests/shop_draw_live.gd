extends "res://tests/exchange_live.gd"

# 临时服：whysss，橙池独立档 10000，元老池无巨星。禁止回落到默认端口。
func _run():
	var raw:=OS.get_environment("CLUB_TEST_PORT")
	port=test_port(raw)
	admin_password=OS.get_environment("CLUB_ADMIN_PASSWORD")
	var password:=OS.get_environment("CLUB_TEST_PASSWORD")
	if not check("--live" in OS.get_cmdline_user_args() and port>0 and raw==str(port) and raw==OS.get_environment("CLUB_PORT") and not password.is_empty() and not admin_password.is_empty() and DisplayServer.get_name()!="headless","需要独立临时服、临时账号和图形窗口"):return
	if not await admin_login() or not await admin_find_owner():return
	if not check(base_vouchers==0,"必须是新建的测试账号"):return
	if not await adjust("vouchers","grant",4100,"临时抽卡测试","draw-fund"):return
	ui=load("res://main.tscn").instantiate()
	ui.music_settings_path=""
	ui.net.address="http://127.0.0.1:%d/v1/"%port
	root.add_child(ui)
	await process_frame
	fill("Username","whysss")
	fill("Password",password)
	await touch("进入俱乐部")
	if failed or not check(ui.team.wallet.vouchers==4100,"初始点券"):return
	var before:int=ui.team.cards.size()
	await tap("交易")
	await tap("系统商城")
	await tap("每日精选")
	if not check(control("DailyClock") and not control("橙卡包"),"每日入口隔离"):return
	await tap("常驻商品")
	await tap("橙卡包")
	if not await ready_button("抽一次"):return
	if not check(ui.team.wallet.vouchers==4100,"打开不扣款"):return
	await tap("抽一次")
	if not await ready_button("DrawBack2"):return
	await capture("draw-pick")
	await tap("返回商城")
	await tap("元老卡包")
	if not await ready_button("DrawBack2"):return
	if not check(not control("抽一次") and ui.team.wallet.vouchers==4000,"跨池恢复单抽"):return
	await tap("DrawBack2")
	if not await ready_button("再抽十次"):return
	if not check(control("Shine2") and ui.team.cards.size()==before+1,"仅发所选格"):return
	await tap("再抽十次")
	if not await ready_button("跳过"):return
	await tap("返回商城")
	await tap("橙卡包")
	if not await ready_button("跳过"):return
	var deadline:=Time.get_ticks_msec()+3000
	while not control("Spotlight") and Time.get_ticks_msec()<deadline:await process_frame
	if not check(control("Spotlight")!=null,"未确认结果恢复聚光"):return
	await capture("draw-star")
	await tap("跳过")
	if not await ready_button("再抽十次"):return
	await capture("draw-ten")
	if not check(ui.team.cards.size()==before+11 and ui.team.wallet.vouchers==3000,"十连资产"):return
	for i in 10:
		if not check(control("Shine%d"%i)!=null,"指定橙卡全部强调"):return
	await tap("再抽十次")
	if not await ready_button("跳过"):return
	await tap("跳过")
	if not await ready_button("再抽十次"):return
	await tap("返回商城")
	await tap("元老卡包")
	if not await ready_button("抽十次"):return
	await tap("抽十次")
	if not await ready_button("再抽十次"):return
	for i in 10:
		if not check(control("DrawFace%d"%i) and not control("Shine%d"%i),"元老正常翻牌"):return
	await tap("再抽十次")
	if not check(ui.team.wallet.vouchers==0 and ui.team.cards.size()==before+31 and "点券不足" in control("ShopDraw").status.text,"余额不足及最终背包"):return
	print("PASS: live shop draw")
	await finish_flow()

func ready_button(key:String) -> bool:
	var deadline:=Time.get_ticks_msec()+15000
	while not failed and Time.get_ticks_msec()<deadline:
		await process_frame
		var b:=control(key) as Button
		if b and not b.disabled:return true
	return check(false,"等待抽卡按钮超时："+key)
