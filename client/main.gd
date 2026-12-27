extends "res://ui.gd"

const Network = preload("res://network.gd")
const Login = preload("res://login.gd")
const Home = preload("res://home.gd")
const Quests = preload("res://quests.gd")
const Bag = preload("res://bag.gd")
const Lab = preload("res://lab.gd")
const Lineup = preload("res://lineup.gd")
const Practice = preload("res://practice.gd")
const Tactics = preload("res://tactics.gd")
const SkillPreview = preload("res://skill_preview.gd")
const Music = preload("res://music.gd")
const PlayerHover = preload("res://player_hover.gd")
const Wallet = preload("res://wallet.gd")
const ExchangeOrder = preload("res://exchange_order.gd")
const Stamina = preload("res://stamina.gd")
var stamina:=Stamina.new(self)
var friendly_unsettled:=false
var player_hover:PlayerHover
var music_settings_path:="user://music.cfg"
var game_settings_path:="" if OS.has_environment("CLUB_CHECK") else "user://game_settings.cfg"
var auto_skip_matches:=false
var match_crowd:=true
var match_voice:=false
var music:Music
const NAV = ["俱乐部", "球队阵容", "卡片背包", "球员强化"]
var net := Network.new()
var manager_page:=0
var team := {}
var busy := false
var tab := 0
var selected := 0
var selected_material := 0
var lab_source := 0
var lab_mode:=Lab.Mode.ENHANCE
var lab_main_id:=0
var bag_kind := "card"
var bag_sorted := false
var bag_filter := 0
var bag_query := ""
var bag_batch_supported := true
var bag_batch_busy := false
var bag_batch_serial := 0
var bag_batch_shown: Dictionary = {}
var player_id := 0
var use_film := false
var offset := 0
var layer: Control
var notice: Control
var overlay: Control
var login_name := ""
var guide_pending:=false
var guide_on_registration:=not OS.has_environment("CLUB_CHECK")
var login_form:Login
var bench_position := ""
var tactics:=Tactics.new()
var lineup_read_only:=false

const SkillStudio=preload("res://skill_studio.gd")

func _ready():
	setup()
	if SkillStudio.requested():
		set_process(false)
		net.free()
		get_window().content_scale_aspect=Window.CONTENT_SCALE_ASPECT_KEEP
		place(self,SkillStudio.new(),0,0,1280,720)
		return
	if "--local-trial" in OS.get_cmdline_user_args():
		game_settings_path=""
		music_settings_path=""
	load_game_settings()
	add_child(net)
	add_child(preload("res://card_art.gd").new())
	if net.get_script()==Network:net.add_child(preload("res://portrait_sync.gd").new())
	for slot in range(3):
		var c := Control.new()
		place(self,c,0,0,1280,720)
		match slot:
			0: layer=c
			1: notice=c
			2: overlay=c
	player_hover=PlayerHover.new()
	player_hover.app=self
	add_child(player_hover)
	music=Music.new()
	# Windows 的系统目录查询不一定采用启动器临时设置的 APPDATA。
	music.settings_path="" if OS.has_environment("CLUB_CHECK") else music_settings_path
	add_child(music)
	login_screen()

func load_game_settings():
	var config:=ConfigFile.new()
	if not game_settings_path.is_empty() and config.load(game_settings_path)==OK:
		match_crowd=config.get_value("matches","crowd",true)!=false
		match_voice=config.get_value("matches","voice_opt_in",false)==true
		auto_skip_matches=config.get_value("matches","auto_skip",false)==true

func toggle_match_skip():
	auto_skip_matches=not auto_skip_matches
	save_game_settings()

func save_game_settings():
	if game_settings_path.is_empty():return
	var config:=ConfigFile.new()
	config.set_value("matches","auto_skip",auto_skip_matches)
	config.set_value("matches","crowd",match_crowd)
	config.set_value("matches","voice_opt_in",match_voice)
	if config.save(game_settings_path)!=OK:toast("设置未能保存，本次仍然有效",false)

func audio_setting(panel:Control,key:String,title:String,y:int):
	var control:=button(panel,title,28,y,444,52,Callable(),false,true,20)
	control.name=key
	control.alignment=HORIZONTAL_ALIGNMENT_LEFT
	for state in ["normal","hover","pressed"]:control.get_theme_stylebox(state).content_margin_left=24
	var value:Label=center(control,"",304,0,134,52,19,GOLD,true)
	var is_music:=key=="BackgroundMusic"
	var refresh_value:=func():
		var active:bool=music.enabled if is_music else get(key)
		value.text="已开启" if active else "已关闭"
		value.add_theme_color_override("font_color",Color("8eedab") if active else MUTED)
	refresh_value.call()
	control.pressed.connect(func():
		if is_music:music.set_enabled(not music.enabled)
		else:
			set(key,not get(key))
			save_game_settings()
		refresh_value.call())

func open_game_settings():
	if busy or team.is_empty() or layer.get_child_count()>0:return
	player_hover.dismiss()
	var shade:=screen_layer(layer,Color("00000099"))
	var panel:=box(shade,390,116,500,488,Color("24272e"),Color("919aa5"),12)
	center(panel,"游戏设置",0,8,500,48,25,GOLD,true)
	box(panel,24,62,452,1,Color("555b64"))
	var setting:=button(panel,"自动跳过比赛",28,85,444,54,Callable(),false,true,20)
	setting.name="AutoSkipMatches"
	setting.alignment=HORIZONTAL_ALIGNMENT_LEFT
	for state in ["normal","hover","pressed"]:setting.get_theme_stylebox(state).content_margin_left=24
	var status:Label=center(setting,"",304,0,134,54,19,GOLD,true)
	var update:=func():
		status.text="已开启" if auto_skip_matches else "已关闭"
		status.add_theme_color_override("font_color",Color("8eedab") if auto_skip_matches else MUTED)
	update.call()
	setting.pressed.connect(func():
		toggle_match_skip()
		update.call())
	center(panel,"正式比赛直接结算，练习赛、演练和回放正常播放。",12,148,476,44,17,MUTED)
	audio_setting(panel,"BackgroundMusic","背景音乐",201)
	audio_setting(panel,"match_crowd","球场环境声",265)
	audio_setting(panel,"match_voice","中文解说",329)
	dialog_button(panel,"新手引导",55,410,185,48,open_guide).name="ReplayGuide"
	dialog_button(panel,"完成",260,410,185,48,clear.bind(layer),true)

func open_guide():
	if busy or tab!=0 or team.is_empty():return
	guide_pending=false
	player_hover.dismiss()
	clear(layer)
	if not has_node("ClubGuide"):preload("res://club_guide.gd").new().start(self)

func login_screen(register:=false, lineup_a:=false):
	if has_node("ClubGuide"):get_node("ClubGuide").finish()
	guide_pending=false
	var had_batch:=bag_batch_busy
	tactics=Tactics.new()
	tactics.app=self
	player_hover.dismiss()
	clear(page)
	clear(layer)
	clear(notice)
	if had_batch:
		if overlay:clear(overlay)
		busy=false
	bag_batch_serial+=1
	team={}
	indexed_versions=[]
	version_indices.clear()
	indexed_size=-1
	net.token=""
	net.catalog={}
	stamina=Stamina.new(self)
	friendly_unsettled=false
	manager_page=0
	selected=0
	selected_material=0
	lab_source=0
	lab_mode=Lab.Mode.ENHANCE
	lab_main_id=0
	bag_kind="card"
	bag_sorted=false
	bag_filter=0
	bag_query=""
	bag_batch_supported=true
	bag_batch_busy=false
	bag_batch_shown.clear()
	player_id=0
	offset=0
	bench_position=""
	use_film=false
	login_form=Login.new()
	login_form.render(self,register,lineup_a)

func wait_for_server(value:bool):
	if value and busy and overlay.get_child_count()>0:return
	player_hover.dismiss()
	busy=value
	if login_form:login_form.set_busy(value)
	clear(overlay)
	if value:
		var cover:=screen_layer(overlay,Color.TRANSPARENT)
		var delay:=cover.create_tween()
		delay.tween_interval(0.35)
		delay.tween_callback(func():
			if not cover.is_inside_tree():return
			var panel:=box(cover,531,604,218,46,Color("252626ed"),Color("bbbbbb"))
			var status:Label=center(panel,"正在处理…",0,0,218,46,18)
			var slow:=panel.create_tween()
			slow.tween_interval(1.65)
			slow.tween_callback(func():
				panel.position.x=455
				panel.size.x=370
				status.size.x=370
				status.text="网络较慢，正在等待服务器响应…"))

func sign_in(input:Dictionary):
	music.resume_web_audio()
	wait_for_server(true)
	if input.has("manager"):
		var reg:=await net.send("register",input)
		if reg.has("error"):
			wait_for_server(false)
			login_form.show_error("账号已存在，请直接登录" if reg.status==409 else reg.error)
			return
		login_screen()
	var reply:=await net.send("login",{"username":input.username,"password":input.password})
	if reply.has("error"):
		wait_for_server(false)
		login_form.show_error(reply.error)
		return
	net.token=reply.token
	music.on_login()
	bag_batch_serial+=1
	bag_batch_busy=false
	bag_batch_supported=true
	bag_batch_shown.clear()
	manager_page=1
	tab=1 if input.get("lineup_a",false) else 0
	await refresh()
	if guide_on_registration and input.has("manager") and net.token==reply.token:
		guide_pending=true

func session_expired(reason:String):
	if tactics.dirty():
		toast("登录已过期，未保存的阵容仍保留在本页",false)
		return
	# 登录重置会移除仍在等待响应的页面，不能再依赖它们解除遮罩。
	wait_for_server(false)
	login_screen()
	toast(reason,false)

# A source freed during await cannot be passed to a typed Control parameter.
func preview_source_visible(source) -> bool:
	return is_instance_valid(source) and is_ancestor_of(source) and source.is_visible_in_tree() and source not in [page,layer]

func start_practice(drill:=false,album:Control=null):
	if busy or (tab not in [0,1] and not (album and tab==2)) or team.is_empty():return
	if album and (not preview_source_visible(album) or not SkillPreview.supports(team,301)):return
	if not album and tab==1 and guard_draft(start_practice.bind(drill)):return
	player_hover.dismiss()
	clear(notice)
	wait_for_server(true)
	var path:="skill-drill" if drill else "practice"
	if album:path="red-black-drill"
	var result:=await net.send(path)
	wait_for_server(false)
	if path=="red-black-drill" and not preview_source_visible(album):return
	if result.has("error"):
		if result.status==401:return session_expired(result.error)
		toast("比赛或演练接口不可用，请重新启动新版服务" if result.status==404 else result.error,false)
		return
	if not Practice.playable(result) or (drill and result.get("statuses",[]).is_empty()):
		toast("比赛记录不完整，请重试",false)
		return
	if album:
		if not Practice.has_red_black_intercept(result):
			toast("专属拦截或状态记录不完整，请更新服务端后重试",false)
			return
		# 保存原列表、详情和阵容节点；只有演练承接输入。
		album.hide()
		var view:=Practice.new()
		view.back_to_album=func():
			view.queue_free()
			if is_instance_valid(album) and is_ancestor_of(album):album.show()
		view.render(self,result,true)
		return
	clear(layer)
	clear(page)
	Practice.new().render(self,result,drill)

func start_card_preview(version_id:int,source:Control,back_label:="返回背包"):
	if busy or tab not in [0,1,2] or team.is_empty() or not SkillPreview.supports(team,version_id):return
	if not preview_source_visible(source):return
	player_hover.dismiss()
	clear(notice)
	wait_for_server(true)
	var result:=await net.send("crown-drill" if version_id==105 else "red-black-drill",{})
	wait_for_server(false)
	if not preview_source_visible(source) or team.is_empty():return
	if result.has("error"):
		if result.get("status")==401:return session_expired(result.error)
		toast("技能预览接口不可用，请更新并重启服务端" if result.get("status")==404 else str(result.error),false)
		return
	if not Practice.has_preview(result,version_id):
		toast("专属技能或完整状态记录缺失，请更新服务端后重试",false)
		return
	var layer_visible:=layer.visible
	var source_ref:WeakRef=weakref(source)
	source.hide()
	# 弹层在 page 上方；只隐藏来源不够，旧确认框也不能挡住演练。
	layer.hide()
	var view:=Practice.new()
	view.preview_version=version_id
	view.back_label=back_label
	view.back_to_album=func():
		view.set_process(false)
		view.get_parent().remove_child(view)
		view.queue_free()
		layer.visible=layer_visible
		var original:Control=source_ref.get_ref()
		if is_instance_valid(original) and is_ancestor_of(original) and not team.is_empty():original.show()
	view.render(self,result,true)

func open_quests(category:="daily"):
	if busy or tab!=0 or team.is_empty():return
	player_hover.dismiss()
	clear(layer)
	clear(notice)
	Quests.new().render(self,category)

func open_contests(selection_only:=false):
	if busy or team.is_empty():return
	player_hover.dismiss()
	clear(layer)
	preload("res://competitions.gd").new().render(self,selection_only)

func recover_friendly(after_match:=false) -> bool:
	if busy or net.token.is_empty() or team.is_empty() or layer.has_node("FriendlyReward"):return true
	return await preload("res://friendly_reward.gd").new().open(self,after_match)

func _process(_delta:float):
	stamina.tick()
	# 先完成登录同步和未结算奖励。预设阵容开局的经理首次返回首页时再引导。
	if guide_pending and tab==0 and not busy and not team.is_empty() and not friendly_unsettled and not layer.get_child_count() and not overlay.get_child_count():
		open_guide()

func refresh_stamina():
	await stamina.refresh()

func prompt_stamina_drink():
	await stamina.open(true)

func open_wallet(currency:="coins"):
	if busy or team.is_empty():return
	player_hover.dismiss()
	clear(layer)
	Wallet.new().render(self,currency)

func open_exchange_sale(kind:String,asset:Dictionary):
	if busy or team.is_empty() or layer.has_node("Order"):return
	if not ExchangeOrder.sellable(kind,asset):return toast("该物品当前不可上架",false)
	var row:=ExchangeOrder.snapshot(self,kind,asset)
	var session:=net.token
	wait_for_server(true)
	var rules:=await net.send("exchange/rules")
	if session!=net.token:return
	wait_for_server(false)
	if rules.has("error"):
		if rules.get("status")==401:session_expired(rules.error)
		else:toast(rules.error,false)
		return
	ExchangeOrder.new().open(self,layer,"list",row,rules,refresh)

func wallet_balance_font(value:int) -> int:
	return 20 if str(value).length()<=10 else 14

func sync_wallet_labels():
	if not is_instance_valid(page) or team.is_empty():return
	var wallet:Dictionary={}
	if team.get("wallet") is Dictionary:wallet=team.wallet
	var coins_label:=page.find_child("HomeCoins",true,false)
	if coins_label is Label:
		var coins:=int(wallet.get("coins",0))
		coins_label.text=str(coins)
		coins_label.add_theme_font_size_override("font_size",wallet_balance_font(coins))
		coins_label.tooltip_text=str(coins)
		page.find_child("HomeWalletCoins",true,false).tooltip_text="打开钱包 · 金币 "+str(coins)
	var vouchers_label:=page.find_child("HomeVouchers",true,false)
	if vouchers_label is Label:
		var vouchers:=int(wallet.get("vouchers",0))
		vouchers_label.text=str(vouchers)
		vouchers_label.add_theme_font_size_override("font_size",wallet_balance_font(vouchers))
		vouchers_label.tooltip_text=str(vouchers)
		page.find_child("HomeWalletVouchers",true,false).tooltip_text="打开钱包 · 点券 "+str(vouchers)

func open_tactics(auto_pick:=false):
	if busy or tab!=1:return
	if tactics.current.is_empty():toast("阵容仅供查看，请同步或更新服务端",false)
	elif auto_pick:tactics.choose(0)
	else:page.get_child(0).formation_popup()

func guard_draft(action:Callable) -> bool:
	if not tactics.dirty():return false
	player_hover.dismiss()
	clear(layer)
	clear(notice)
	var shade:=screen_layer(layer,Color("00000094"))
	var p:=box(shade,365,250,550,220,Color("303131"),Color("c9c9c9"),9)
	box(p,3,3,544,42,Color("1b1b1b"),Color.TRANSPARENT,6)
	center(p,"阵容尚未保存",16,3,518,42,20,LIGHT,true)
	center(p,"阵容不完整，请先补位或放弃修改。" if tactics.incomplete() else "是否保存当前阵容后继续？",20,60,510,65,18,GOLD)
	dialog_button(p,"取消",20,155,132,40,clear.bind(layer))
	dialog_button(p,"放弃修改",168,155,156,40,func():
		tactics.reset()
		if action.is_valid():action.call())
	var save:=dialog_button(p,"保存并继续",340,155,190,40,save_lineup.bind(action),true)
	save.name="SaveAndContinue"
	save.disabled=not tactics.can_save()
	return true

func lineup_conflict(title:String):
	dialog(title,"本地草稿已保留。重新加载将放弃草稿，读取服务器最新阵容。","重新加载",refresh.bind({"kind":"reload_lineup"}),"保留草稿")

func save_lineup(after:=Callable()):
	if busy or not tactics.can_save():return
	clear(layer)
	var revision:=int(tactics.state.revision)
	var next:=tactics.current
	wait_for_server(true)
	var result:=await net.send("lineup",next.merged({"revision":revision,"fingerprint":tactics.state.fingerprint}))
	wait_for_server(false)
	if result.has("error") or not result.has("score"):
		var reason:String=result.get("error","未确认保存结果")
		if reason=="替补席已满，请扩充席位或退回球员":
			tactics.redraw("保存失败")
			return toast(reason,false)
		if result.get("status")==409:return lineup_conflict("阵容版本冲突")
		if result.get("status")==401:return session_expired(reason)
		tactics.redraw("保存失败")
		toast(reason+"，修改已保留",false)
		return
	# Only the main scene survives readback. Never continue on a failed or stale read.
	var original:=tactics
	await refresh({"kind":"lineup","next":next,"revision":revision+1,"slots":result.get("slots",next.slots)})
	if tactics!=original and int(tactics.state.get("revision",-1))==revision+1:
		if after.is_valid() and after!=refresh:after.call()

func refresh(result:Dictionary={},retry_snapshot:=true,batch_serial:=-1):
	if tab==1 and result.is_empty() and guard_draft(refresh):return
	player_hover.dismiss()
	clear(layer)
	wait_for_server(true)
	if batch_serial>=0:bag_batch_busy=true
	var session:=net.token
	var reply:Dictionary=result.get("team_snapshot",{})
	result.erase("team_snapshot")
	if reply.is_empty():reply=await net.send("team")
	if session!=net.token:return
	if batch_serial>=0:
		if batch_serial!=bag_batch_serial:return
		bag_batch_busy=false
	if not reply.has("error") and (tab==0 or team.is_empty()):
		var current:=stamina
		await refresh_stamina()
		if current!=stamina:
			wait_for_server(false)
			return
	wait_for_server(false)
	if reply.has("error"):
		if reply.status==401:session_expired(reply.error)
		elif tactics.dirty():dialog("同步未完成",reply.error,"重新同步",refresh.bind(result),"保留草稿")
		else: dialog("同步未完成",reply.error,"重新同步",refresh.bind(result),"返回登录",login_screen)
		return
	var editor:=Tactics.new()
	editor.app=self
	if tab==1 and not lineup_read_only:
		if await editor.load_editor(reply):
			if result.get("kind")=="lineup":
				if int(editor.state.revision)!=result.revision or editor.confirmed!=result.next or not result.slots is Array or Tactics.ids(result.slots)!=result.next.slots:
					return lineup_conflict("保存后阵容或版本已变化")
				editor.message="已保存"
		elif editor.snapshot_changed:
			if retry_snapshot:await refresh(result,false)
			elif tactics.dirty():lineup_conflict("球队或阵型持续变化")
			else:dialog("同步未完成","球队或阵型持续变化，请重新同步。","重新同步",refresh.bind(result),"返回登录",login_screen)
			return
		elif editor.session_ended:return
		elif result.get("kind")=="reload_lineup":
			lineup_conflict("暂时无法读取最新阵容")
			return
		elif result.get("kind")=="lineup":
			dialog("保存结果待核对","提交已成功，暂时无法读取最新阵容。","重新同步",refresh.bind(result))
			return
		else:editor.message="仅查看，请同步或更新服务端"
	var signing_in:=team.is_empty() and is_instance_valid(login_form)
	team=reply
	tactics=editor
	if R.stock(team,106)==0:use_film=false
	var next_tab:=tab
	if result.get("kind")=="enhance" and result.level==9:
		next_tab=2
		selected=int(result.card_id)
	if result.get("kind")=="enhance" and result.get("material_consumed",false) and lab_source==0:
		selected_material=Lab.RESELECT_MATERIAL
	var bag:=page.find_child("Bag",true,false) as Bag if tab==2 and next_tab==2 else null
	if bag and result.get("kind","") in ["lock","unlock","use","open_pack","open_all","use_exp","enhance_gear","redeem_random","redeem_choice"]:
		clear(notice)
		sync_wallet_labels()
		var dot:=page.find_child("HomeUnread",true,false) as Control
		if dot:dot.visible=int(team.get("unread_messages",0))>0
		bag.redraw(true)
	else:show_tab(next_tab,0,true)
	if signing_in or (friendly_unsettled and tab==0 and result.is_empty()):await recover_friendly()
	if result.is_empty():return
	match result.kind:
		"fuse":
			var fusion=page.find_child("Fusion",true,false)
			if fusion: fusion.show_award(int(result.card_id))
		"return_player":
			var card_no:=" #%d"%result.card_id if result.get("card_id") else ""
			toast("已退回为 +1 球员卡%s，培养经验已保留"%card_no)
		"expand_bench":toast("扩充成功，替补席容量为 %d"%team.bench_capacity.capacity)
		"exchange_order":toast(result.message,result.ok)
		"use_exp":toast("球员 #%d 已成长至 LV%d"%[result.player_id,result.level])
		"enhance_gear":toast(("装备强化成功，当前 +%d" if result.success else "装备强化失败，仍为 +%d")%result.level+"  ·  强化石 -1",result.success)
		"redeem_random","redeem_choice","open_pack","open_all":show_rewards(result.rewards)
		"enhance":
			if result.success:
				preload("res://enhance_effect.gd").play(self,result)
			else:
				var highlight:=screen_layer(notice,Color("f762542e"),false)
				var effect:=highlight.create_tween()
				effect.tween_property(highlight,"modulate:a",0.0,0.4)
				effect.tween_callback(highlight.queue_free)
			var msg:="强化成功！  +%d"%result.level if result.success else "强化失败，主卡仍为 +%d"%result.level
			toast(msg + ("   ·   已消耗保护膜，材料保留" if result.film_consumed else "   ·   已消耗材料"),result.success,false)
		"lock":toast("已锁定")
		"unlock":toast("已解锁")
		"dismantle":toast("已分解   ·   金币 +%d"%result.coins_gained)
		"dismantle_batch":
			if bag_batch_result_once(result):
				var processed:Array=result.get("processed",[]) if result.get("processed") is Array else []
				var skipped:Array=result.get("skipped",[]) if result.get("skipped") is Array else []
				var gained:=int(result.get("coins_gained",0))
				if skipped.is_empty():
					toast("批量分解完成   ·   分解 %d 张   ·   金币 +%d"%[processed.size(),gained])
				else:
					show_bag_batch_result(result)
		"use":toast("新球员已加入替补席，可在球队阵容中上场")
		"equip":toast("强化卡已佩戴")
		"unequip":toast("卡片已卸下")
		"wear_gear":toast("已穿戴装备，属性已更新")
		"remove_gear":toast("已卸下装备，属性已更新")
		"swap":toast("已更新首发阵容")

func show_rewards(rewards:Dictionary):
	var shade:=screen_layer(layer,Color("00000094"))
	var panel:=box(shade,365,155,550,410,Color("292929"),Color("c9c9c9"))
	center(panel,"获得球员卡  ·  已放入背包",15,10,520,48,22,GOLD,true)
	var scroll:=ScrollContainer.new()
	place(panel,scroll,20,65,510,270)
	scroll.mouse_filter=Control.MOUSE_FILTER_STOP
	var list:=VBoxContainer.new()
	scroll.add_child(list)
	for id in rewards:
		var v:=R.find(team.versions,"id",int(id))
		var title:="%s  %s"%[v.name,R.title(v)] if not v.is_empty() else "球员卡"
		center(list,"%s  #%s  +1   ×%d"%[title,id,rewards[id]],0,0,480,40,18).custom_minimum_size=Vector2(480,40)
	dialog_button(panel,"确定",190,350,170,42,clear.bind(layer),true)

func submit(a:Dictionary,key:=""):
	if busy:return
	if (tab==1 or a.kind in ["fuse","card_max","dismantle"]) and guard_draft(submit.bind(a,key)):return
	clear(layer)
	if key=="":key=Crypto.new().generate_random_bytes(16).hex_encode()
	wait_for_server(true)
	var session:=net.token
	var result:=await net.send("actions",R.action_payload(a),key)
	if session!=net.token:return
	if result.has("error"):
		wait_for_server(false)
		if result.status==0 or result.status>=500:
			dialog("操作结果未确认","请重试同一笔操作，或重新读取背包。","重试原操作",submit.bind(a,key),"重新同步",refresh)
		elif result.status==401:
			login_screen()
			toast(result.error,false)
		else:
			await refresh()
			if result.status==409 and a.kind=="fuse":
				return toast("材料状态已变化，请重新选择材料后合成",false)
			if result.status==409 and a.kind in ["return_player","expand_bench"]:
				return toast(result.error+"，请重新确认",false)
			toast("卡片等级已变化，请重新确认分解" if result.status==409 and a.kind=="dismantle" else result.error,false)
		return
	if a.kind=="swap":player_id=int(a.player_id)
	if a.kind=="return_player" and player_id==a.player_id:player_id=0
	await refresh(result)

func redraw_dismantle():
	var view:=page.find_child("Dismantle",true,false)
	if view:view.redraw(true)

func show_bag_batch_uncertain(payload:Array,key:String):
	dialog("操作结果未确认","请重试同一批次，或重新同步后再确认。","重试原批次",submit_bag_batch.bind(payload,key),"重新同步",reconcile_bag_batch.bind(payload,key))

func complete_bag_batch_result(result:Dictionary,key:String):
	result["_request_key"]=key
	await refresh(result,true,bag_batch_serial)

func refresh_batch_error(serial:int,message:String):
	await refresh({},true,serial)
	if serial==bag_batch_serial and not message.is_empty():toast(message,false)

func submit_bag_batch(items:Array,key:String):
	if busy or bag_batch_busy or team.is_empty() or items.is_empty():return
	if key=="":key=Crypto.new().generate_random_bytes(16).hex_encode()
	clear(layer)
	clear(notice)
	var payload:Array=[]
	for item in items:
		payload.append({"card_id":int(item.card_id),"expected_level":int(item.expected_level)})
	bag_batch_busy=true
	bag_batch_serial+=1
	var serial:=bag_batch_serial
	var session:=net.token
	wait_for_server(true)
	redraw_dismantle()
	var result:=await net.send("cards/dismantle-batch",{"items":payload},key)
	if serial!=bag_batch_serial:return
	bag_batch_busy=false
	if net.token!=session or team.is_empty() or tab!=3 or lab_mode!=Lab.Mode.DISMANTLE:
		if busy:wait_for_server(false)
		return
	wait_for_server(false)
	if result.has("error"):
		redraw_dismantle()
		var status:=int(result.get("status",0))
		if status==0 or status>=500:
			show_bag_batch_uncertain(payload,key)
		elif status==401:
			session_expired(str(result.get("error","登录已过期")))
		elif status==409 and str(result.error).contains("上限"):
			await refresh_batch_error(serial,"金币已达上限，无法继续分解")
		elif status==404:
			bag_batch_supported=false
			await refresh_batch_error(serial,"当前服务端不支持批量分解，请更新服务端；单卡分解仍可使用")
		else:
			await refresh_batch_error(serial,str(result.error))
		return
	await complete_bag_batch_result(result,key)

func reconcile_bag_batch(payload:Array,key:String):
	if busy or bag_batch_busy or team.is_empty():return
	clear(layer)
	clear(notice)
	bag_batch_busy=true
	bag_batch_serial+=1
	var serial:=bag_batch_serial
	var session:=net.token
	wait_for_server(true)
	redraw_dismantle()
	var result:=await net.send("cards/dismantle-batch/receipt",{},key)
	if serial!=bag_batch_serial:return
	bag_batch_busy=false
	if net.token!=session or team.is_empty() or tab!=3 or lab_mode!=Lab.Mode.DISMANTLE:
		if busy:wait_for_server(false)
		return
	wait_for_server(false)
	if result.has("error"):
		redraw_dismantle()
		var status:=int(result.get("status",0))
		if status==0 or status>=500:
			show_bag_batch_uncertain(payload,key)
		elif status==401:
			session_expired(str(result.get("error","登录已过期")))
		elif status==404:
			await refresh_batch_error(serial,"")
		else:
			await refresh_batch_error(serial,str(result.error))
		return
	await complete_bag_batch_result(result,key)

func bag_batch_result_once(result:Dictionary) -> bool:
	var signature:="sig:%s:%s:%s:%s"%[result.get("coins_gained",0),result.get("balance",0),str(result.get("processed",[])),str(result.get("skipped",[]))]
	var key:=str(result.get("_request_key",""))
	if not key.is_empty():
		if bag_batch_shown.has("key:"+key):return false
		bag_batch_shown["key:"+key]=true
		bag_batch_shown[signature]=true
		return true
	if bag_batch_shown.has(signature):return false
	bag_batch_shown[signature]=true
	return true

func bag_skip_reason(reason:String) -> String:
	match reason:
		"missing":return "卡片不存在"
		"locked":return "已锁定"
		"equipped":return "已佩戴"
		"listed":return "已上架或冻结"
		"level_changed":return "强化等级已变化"
		"unavailable":return "当前不可分解"
	return reason

func show_bag_batch_result(result:Dictionary):
	player_hover.dismiss()
	clear(layer)
	clear(notice)
	var processed:Array=result.get("processed",[]) if result.get("processed") is Array else []
	var skipped:Array=result.get("skipped",[]) if result.get("skipped") is Array else []
	var gained:=int(result.get("coins_gained",0))
	var shade:=screen_layer(layer,Color("00000094"))
	var panel:=box(shade,350,115,580,490,Color("303131"),Color("c9c9c9"),9)
	panel.name="BagBatchResult"
	panel.get_theme_stylebox("panel").set_border_width_all(2)
	box(panel,3,3,574,42,Color("1b1b1b"),Color.TRANSPARENT,6)
	center(panel,"批量分解结果",16,3,548,42,20,LIGHT,true)
	var summary:Label=center(panel,"实际分解 %d 张 · 金币 +%d · 跳过 %d 张"%[processed.size(),gained,skipped.size()],30,56,520,34,18,GOLD)
	summary.name="BagBatchResultSummary"
	summary.autowrap_mode=TextServer.AUTOWRAP_WORD_SMART
	var scroll:=ScrollContainer.new()
	place(panel,scroll,32,102,516,308)
	scroll.mouse_filter=Control.MOUSE_FILTER_STOP
	var content:=VBoxContainer.new()
	scroll.add_child(content)
	var intro:=Label.new()
	intro.text="未分解任何卡片，金币未变化。" if processed.is_empty() else "已按服务端实际结果同步背包、金币与钱包。"
	intro.autowrap_mode=TextServer.AUTOWRAP_WORD_SMART
	intro.custom_minimum_size=Vector2(500,0)
	intro.add_theme_font_size_override("font_size",17)
	intro.add_theme_color_override("font_color",LIGHT)
	content.add_child(intro)
	if not skipped.is_empty():
		var groups:={}
		var order:Array=[]
		for item in skipped:
			var reason:=str(item.get("reason","unavailable"))
			var message:=str(item.get("message","")).strip_edges()
			var group_key:=reason+"|"+message
			if not groups.has(group_key):
				groups[group_key]={"reason":reason,"message":message,"ids":[]}
				order.append(group_key)
			groups[group_key].ids.append(int(item.get("card_id",0)))
		for group_key in order:
			var group:Dictionary=groups[group_key]
			var ids:Array=group.ids
			var reps:Array=[]
			for i in mini(ids.size(),5):reps.append("#%d"%ids[i])
			var more:="等 %d 张"%ids.size() if ids.size()>5 else ""
			var reason_name:=bag_skip_reason(str(group.reason))
			var detail:=str(group.message)
			var heading:="%s（%s）× %d"%[reason_name,str(group.reason),ids.size()]
			if not detail.is_empty() and detail!=reason_name:heading+="："+detail
			var row:=Label.new()
			row.text=heading+"；"+"、".join(reps)+more
			row.autowrap_mode=TextServer.AUTOWRAP_WORD_SMART
			row.custom_minimum_size=Vector2(500,0)
			row.add_theme_font_size_override("font_size",17)
			row.add_theme_color_override("font_color",Color("f3e6bd"))
			content.add_child(row)
	if not processed.is_empty():
		var ids_line:Array=[]
		for i in mini(processed.size(),8):ids_line.append("#%d"%int(processed[i].get("card_id",0)))
		var processed_row:=Label.new()
		processed_row.text="已分解实例："+"、".join(ids_line)+("等 %d 张"%processed.size() if processed.size()>8 else "")
		processed_row.autowrap_mode=TextServer.AUTOWRAP_WORD_SMART
		processed_row.custom_minimum_size=Vector2(500,0)
		processed_row.add_theme_font_size_override("font_size",17)
		processed_row.add_theme_color_override("font_color",LIGHT)
		content.add_child(processed_row)
	var close:=dialog_button(panel,"确定",213,432,153,40,clear.bind(layer),true)
	close.name="BagBatchResultClose"

func toast(message:String,ok:=true,reset:=true):
	if reset:clear(notice)
	var tag:=box(notice,346,80,588,54,Color("081522fa"),GOLD if ok else Color("f18773"),10)
	center(tag,message,10,0,568,54,19,GOLD if ok else Color("ffbcad"),true)
	var tw:=tag.create_tween()
	if tab in [2,3]:
		tag.position.y=360+get_viewport_rect().size.y/2-61
	else:tw.tween_property(tag,"position:y",94.0,0.14).from(66.0)
	tw.tween_interval(2.3)
	tw.tween_property(tag,"modulate:a",0.0,0.28)
	tw.tween_callback(tag.queue_free)

func dialog_button(parent:Control,title:String,x:int,y:int,w:int,h:int,action:Callable,primary:=false) -> Button:
	return framed_button(parent,title,Rect2(x,y,w,h),action,primary,true,18,ButtonShape.DIALOG,Vector2.ZERO,tab in [2,3] and not team.is_empty())

func dialog(title:String,desc:String,yes:String,accept:Callable,no:="取消",cancel:=Callable(),parent:Control=null):
	player_hover.dismiss()
	if not parent:parent=layer
	clear(parent)
	clear(notice)
	var shade:=screen_layer(parent,Color("00000094"))
	var p:=box(shade,412,250,456,220,Color("303131"),Color("c9c9c9"),9)
	p.get_theme_stylebox("panel").set_border_width_all(2)
	box(p,3,3,450,42,Color("1b1b1b"),Color.TRANSPARENT,6)
	center(p,title,16,3,424,42,20,LIGHT,true)
	var body:Label=center(p,desc,30,50,396,96,18,Color("f3e6bd"))
	body.autowrap_mode=TextServer.AUTOWRAP_WORD_SMART
	if no!="":dialog_button(p,no,52,155,153,40,cancel if cancel.is_valid() else clear.bind(parent))
	dialog_button(p,yes,251 if no!="" else 152,155,153,40,accept,true)

func open_gear():
	if busy:return
	if tab!=2:show_tab(2)
	page.find_child("Bag",true,false).change_kind("gear")

func switch_lab(mode:Lab.Mode):
	if busy or tab not in [0,3] or (tab==3 and lab_mode==mode):return
	if mode==Lab.Mode.DISMANTLE:
		lab_main_id=selected if tab==3 else 0
		bag_filter=0
		bag_query=""
		offset=0
	elif lab_mode==Lab.Mode.DISMANTLE:
		selected=lab_main_id
	lab_mode=mode
	show_tab(3)

func show_tab(index:int,lab_card_id:=0,fresh_team:=false):
	if busy:return
	if tab==1 and index!=1 and guard_draft(show_tab.bind(index,lab_card_id)):return
	player_hover.dismiss()
	var entering:=index==1 and tab!=1
	if index!=tab:
		if index!=3:lab_mode=Lab.Mode.ENHANCE
		offset=0
		bench_position=""
		selected_material=0
		if index==3:
			lab_source=0
			selected=lab_card_id
			use_film=false
		elif index==2:
			bag_kind="card"
			bag_filter=0
			bag_query=""
	tab=index
	login_form=null
	if entering and not lineup_read_only:
		tactics=Tactics.new()
		tactics.app=self
		if not await tactics.load_editor(team):
			if team.is_empty():return
			if tactics.snapshot_changed:
				await refresh({"kind":"resync"},false)
				return
			tactics.message="仅查看，请同步或更新服务端"
	var home:=page.get_child(0) as Home if page.get_child_count()>0 else null
	if tab==1 or fresh_team or not home or not home.visible or not home.matches(team):
		clear(page)
		home=null
	else:
		# Only the top window changes between club, bag and lab.
		for window in page.get_children().slice(1):
			page.remove_child(window)
			window.queue_free()
	clear(layer)
	clear(notice)
	if tab==1:
		Lineup.new().render(self)
		return
	if home:home.set_interactive(tab==0)
	else:
		home=Home.new()
		home.render(self,tab==0)
	if tab==0 and not fresh_team and team.has("unread_messages") and net.token!="":home.refresh_unread()
	if tab==2:Bag.new().render(self)
	if tab==3:
		match lab_mode:
			Lab.Mode.FUSE:preload("res://fusion.gd").new().render(self)
			Lab.Mode.DISMANTLE:preload("res://dismantle.gd").new().render(self)
			_:Lab.new().render(self)

# A team snapshot replaces the catalog as a unit. Resolve JSON float IDs and
# native integer IDs to the same key, without rewriting cards or profiles.
var indexed_versions:Array=[]
var version_indices:Dictionary={}
var indexed_size:=-1

func version(obj:Dictionary) -> Dictionary:
	var versions:Array=team.versions
	if not is_same(versions,indexed_versions) or indexed_size!=versions.size():
		indexed_versions=versions
		indexed_size=versions.size()
		version_indices.clear()
		for i in versions.size():version_indices[int(versions[i].id)]=i
	var index:int=version_indices.get(int(obj.version_id),-1)
	return versions[index] if index>=0 else {}

func attach_player_hover(anchor:Control,v:Dictionary,instance:Dictionary={}):
	player_hover.bind_target(anchor,v,instance)

func players_for(card:Dictionary) -> Array:
	return team.players.filter(func(p):return p.version_id==card.version_id and R.find(team.cards,"player_id",p.id).is_empty())

func refresh_lineup_view(focus_only:=false):
	if busy or tab!=1 or page.get_child_count()==0:return
	var lineup:=page.get_child(0) as Lineup
	if not lineup or not lineup.visiting.is_empty():return
	player_hover.dismiss()
	clear(layer)
	clear(notice)
	if focus_only:lineup.focus_player(player_id)
	else:lineup.redraw_lineup()

func pick_player(id):
	if busy or tab!=1:return
	player_id=int(id)
	refresh_lineup_view(true)

func choose_target(options:Array,source:Dictionary,swap:=false):
	if options.is_empty():return
	if options.size()==1:
		confirm_target(source,options[0],swap)
		return
	var shade:=screen_layer(layer,Color("00000094"))
	var p:=box(shade,377,100,526,510,Color("303131"),Color("c9c9c9"))
	var heading:="选择换下的首发" if swap else "选择佩戴球员"
	center(p,"选择成长球员" if source.has("item") else heading,12,21,502,48,24,LIGHT,true)
	var scroll:=ScrollContainer.new()
	place(p,scroll,32,80,462,336)
	scroll.mouse_filter=Control.MOUSE_FILTER_STOP
	var content:=VBoxContainer.new()
	scroll.add_child(content)
	for item in options:
		var title:="%s   ·   %s   #%d"%[version(item).name,"首发" if item.starter else "替补",item.id]
		if source.has("item"):title+="  "+R.growth(item)
		dialog_button(content,title,0,0,430,54,confirm_target.bind(source,item,swap)).custom_minimum_size=Vector2(430,54)
	dialog_button(p,"取消",32,435,462,52,clear.bind(layer))

func confirm_target(source:Dictionary,target:Dictionary,swap:bool):
	if swap:
		dialog("更换首发",version(source).name+" 上场，换下 "+version(target).name,"确认换人",tactics.swap.bind(int(source.id),int(target.id)))
	elif source.has("item"):
		var data:={"kind":"use_exp","item":source.item,"player_id":target.id,"expected_level":target.growth_level}
		var desc:="%s #%d  ·  %s\n消耗 %s ×1，%s"%[version(target).name,target.id,R.growth(target),source.name,"经验 +1000" if source.item==103 else "直升 LV30"]
		dialog("使用道具",desc,"确认使用",submit.bind(data))
	elif source.has("bonus"):
		dialog("佩戴装备","为 %s #%d 佩戴 %s #%d"%[version(target).name,target.id,source.name,source.id],"确认佩戴",submit.bind({"kind":"wear_gear","gear_id":source.id,"player_id":target.id}))
	else:
		dialog("佩戴强化卡","为 %s #%d 佩戴 %s +%d 卡片 #%d"%[version(target).name,target.id,R.title(version(source)),source.level,source.id],"确认佩戴",submit.bind({"kind":"equip","card_id":source.id,"player_id":target.id}))

func turn(delta:int):
	offset+=delta
	if tab==1:refresh_lineup_view()
	else:show_tab(tab)
