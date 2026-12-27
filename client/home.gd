extends "res://art_board.gd"

const TOP = preload("res://assets/city_header.png")
const CITY = preload("res://assets/city_wide.png")
const ICONS = preload("res://assets/city_icons.png")
const NAV = preload("res://assets/city_nav.png")
const Album = preload("res://album.gd")
const Inbox = preload("res://inbox.gd")
var dot:Panel
var quest_dot:Panel
var message_epoch:=0
const VOUCHER = preload("res://assets/voucher.svg")
const BOTTOM = preload("res://assets/home_bottom.png")
const ENTRIES = ["俱乐部","球队阵容","赛事","任务","交易","球员强化","卡片背包","联赛","礼包"]
const EDGES = [426,480,540,583,638,700,755,812,871,934]
var manager_strip:Control
var manager_list:Dictionary
var manager_tools:Control
var manager_loading:=false
var manager_next:Button
var manager_prev:Button
const MAP_PAD = 570.0 # tools/club_hd.py 两侧街区的设计宽度
var rails:Array[Control]=[]
var bars:Array[Control]=[]
var wings:Array[Control]=[]
var narrow_backdrop:TextureRect
var settings_button:Button

func render(host,interactive:=true):
	mount(host,1150,910)
	narrow_backdrop=scenery(CITY,Color("626777"))
	var map_width:=1150+2*MAP_PAD
	var city:TextureRect=image(board,CITY,-MAP_PAD,75,map_width,595)
	city.texture_filter=CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
	# 超宽屏只向外延展两侧街区，中心建筑及其点击范围保持原比例。
	var outer:=CITY.get_width()*MAP_PAD/map_width
	for x in [0,CITY.get_width()-outer]:
		var strip:TextureRect=image(board,region_texture(CITY,Rect2(x,0,outer,CITY.get_height())),0,75,0,595)
		strip.flip_h=true
		wings.append(strip)
	# Stretch clean metal, never the buildings, buttons or their hit areas.
	bars.append(image(board,region_texture(TOP,Rect2(0,0,8,155)),0,0,0,77.5))
	bars.append(image(board,region_texture(NAV,Rect2(2291,68,8,106)),0,669,0,53))
	image(board,NAV,0,635,1150,87)
	bars.append(image(board,region_texture(BOTTOM,Rect2(385,0,12,183)),0,722,0,188))
	for x in [26,1035]:image(board,region_texture(BOTTOM,Rect2(x,0,80,164)),x,722,80,168)
	resources()
	city()
	navigation()
	friends()
	fit_board()
	identity=[app.team.manager,app.team.club]
	controls=board.find_children("*","Button",true,false)
	set_interactive(interactive)

var identity:Array=[]
var controls:Array=[]

func matches(snapshot:Dictionary) -> bool:
	return identity==[snapshot.manager,snapshot.club]

func set_interactive(active:bool):
	close_tools()
	message_epoch+=1
	for control in controls:control.visible=active
	manager_strip.visible=active
	quest_dot.visible=active and app.team.get("quest_ready",false)
	dot.visible=int(app.team.get("unread_messages",0))>0
	app.sync_wallet_labels()
	if active and app.manager_page>0:load_managers(app.manager_page)

func fit_board():
	super.fit_board()
	if settings_button:
		settings_button.position=Vector2(1086,14)
		if settings_button.get_global_rect().grow(5).intersects(app.music.toggle.get_global_rect()):
			settings_button.position=Vector2(896,71)
	if narrow_backdrop:narrow_backdrop.visible=board.position.y>(720-get_viewport_rect().size.y)/2+0.01
	var margin:=maxf((get_viewport_rect().size.x/board.scale.x-1150)/2,0)
	for bar in bars:
		bar.position.x=-margin
		bar.size.x=1150+margin*2
	for i in wings.size():
		wings[i].position.x=-margin if i==0 else 1150+MAP_PAD
		wings[i].size.x=maxf(0,margin-MAP_PAD)
		wings[i].visible=margin>MAP_PAD
	for i in rails.size():rails[i].position.x=margin*(-1 if i==0 else 1)

func outline(label:Label):
	label.add_theme_color_override("font_outline_color",Color("090a0e"))
	label.add_theme_constant_override("outline_size",4)

func metal_button(title:String,x:int,w:int,action:Callable):
	var frame:=box(board,x,76,w,34,Color("151515"),Color("080808"),6)
	box(frame,2,2,w-4,28,Color("313131"),Color("858585"),5)
	box(frame,3,3,w-6,12,Color("ffffff29"),Color.TRANSPARENT,4)
	outline(center(frame,title,0,0,w,31,17,Color.WHITE,true))
	hit(Rect2(x,76,w,34),title,action)

func resource_icon(slot:Panel,x:int,source:Rect2) -> TextureRect:
	var mask:=box(slot,x,10,26,26,Color.WHITE,Color.TRANSPARENT,13)
	mask.clip_children=CanvasItem.CLIP_CHILDREN_ONLY
	return image(mask,region_texture(TOP,source),0,0,26,26)

func resource_capsule(x:int,w:int) -> Panel:
	var frame:=box(board,x,13,w,46,Color("131316"),Color("82838a"),11)
	frame.name="ResourceSlot%d"%x
	box(frame,2,2,w-4,42,Color("222327"),Color("4b4c52"),10)
	box(frame,3,3,w-6,16,Color("ffffff14"),Color.TRANSPARENT,8)
	return frame

func resources():
	var team:Dictionary=app.team
	# 原头像连框在顶栏图中，单独等比缩放，不带下方旧名称槽。
	var avatar:TextureRect=image(board,region_texture(TOP,Rect2(101,65,170,165)),8,9,56,54)
	avatar.stretch_mode=TextureRect.STRETCH_KEEP_ASPECT_CENTERED
	avatar.name="HomeAvatar"
	var manager:=text(board,team.manager,73,13,112,46,19,Color.WHITE,true)
	manager.name="HomeManager"
	outline(manager)
	var club:=text(board,team.club,192,13,136,46,18,Color("b6e6ff"),true)
	club.name="HomeClub"
	outline(club)
	var coin_slot:=resource_capsule(336,210)
	var voucher_slot:=resource_capsule(556,210)
	var stamina_slot:=resource_capsule(776,238)
	resource_icon(coin_slot,12,Rect2(779,44,60,60)).name="HomeCoinIcon"
	# 票券图案周围有透明留白，按可见部分与圆形金币对齐。
	var voucher_icon:TextureRect=image(voucher_slot,VOUCHER,8,8,34,34)
	voucher_icon.name="HomeVoucherIcon"
	voucher_icon.texture_filter=CanvasItem.TEXTURE_FILTER_LINEAR_WITH_MIPMAPS
	center(coin_slot,"",40,0,158,46,20,Color.WHITE,true).name="HomeCoins"
	center(voucher_slot,"",40,0,158,46,20,Color("ffe3a1"),true).name="HomeVouchers"
	center(stamina_slot,"体能",8,0,46,46,17,Color("c7e4ff"))
	var energy:Label=center(stamina_slot,"",54,0,80,46,20,Color.WHITE,true)
	energy.name="HomeStamina"
	var recovery:Label=center(stamina_slot,"",134,0,64,46,16,Color("c7e4ff"))
	recovery.name="HomeRecovery"
	resource_icon(stamina_slot,202,Rect2(1485,43,52,52))
	app.stamina.bind_labels(energy,recovery)
	metal_button("同步",950,66,app.refresh)
	metal_button("退出登录",1022,103,app.login_screen)
	settings_button=hit(Rect2(1086,14,44,44),"设置",app.open_game_settings)
	settings_button.name="GameSettings"
	for state in ["normal","hover","pressed"]:
		settings_button.add_theme_stylebox_override(state,skin(Color("242832") if state=="normal" else Color("414b5b"),Color("939da9"),9))
	settings_button.draw.connect(draw_settings)
	var info:String=team.manager+"   /   "+team.club
	var profile:=hit(Rect2(8,9,320,54),"经理人信息",app.toast.bind(info))
	profile.name="HomeProfile"
	profile.tooltip_text=info
	hit(coin_slot.get_rect(),"打开钱包",app.open_wallet.bind("coins")).name="HomeWalletCoins"
	hit(voucher_slot.get_rect(),"打开钱包",app.open_wallet.bind("vouchers")).name="HomeWalletVouchers"
	hit(stamina_slot.get_rect(),"体能饮料",app.stamina.open).name="HomeDrink"
	var x:=stamina_slot.get_rect().end.x+10
	image(board,region_texture(TOP,Rect2(2192,57,86,62)),x,20.5,43,31).name="HomeEnvelope"
	dot=box(board,x+34,14,14,14,Color("ef3535"),Color("720d12"),7)
	dot.name="HomeUnread"
	dot.visible=int(team.get("unread_messages",0))>0
	hit(Rect2(x-3,13,54,46),"邮件",open_inbox).name="HomeEnvelopeButton"

func draw_settings():
	var origin:=Vector2(22,22)
	for i in 8:
		var axis:=Vector2.RIGHT.rotated(i*TAU/8)
		settings_button.draw_line(origin+axis*9,origin+axis*14,Color.WHITE,5,true)
	settings_button.draw_arc(origin,8.5,0,TAU,48,Color.WHITE,5,true)

func open_inbox():
	if app.busy:return
	app.player_hover.dismiss()
	clear(app.layer)
	clear(app.notice)
	Inbox.new().render(self)

func set_unread(count:int):
	# 重查未读数时保留原始网络快照的数值类型。
	if app.team.get("unread_messages")!=maxi(0,count):app.team.unread_messages=maxi(0,count)
	dot.visible=count>0

func refresh_unread():
	message_epoch+=1
	app.net.message_request("messages",{"page":1},apply_unread.bind(message_epoch))

func apply_unread(reply:Dictionary,epoch:int):
	if epoch!=message_epoch or app.busy:return
	if reply.get("status")==401:app.session_expired(reply.error)
	elif reply.has("unread"):set_unread(int(reply.unread))

func mark_read(id:int,notify:Callable):
	app.net.message_request("messages/read",{"id":id},read_result.bind(id,message_epoch,notify))

func bulk_messages(remove:bool,through:int,notify:Callable):
	message_epoch+=1
	var path:="messages/delete-all" if remove else "messages/read-all"
	app.net.message_request(path,{"through_id":through},bulk_result.bind(message_epoch,notify))

func needs_bulk_refresh(reply:Dictionary) -> bool:
	var status:=int(reply.get("status",0))
	return not reply.has("error") or status in [0,408] or status>=500

func bulk_result(reply:Dictionary,epoch:int,notify:Callable):
	if app.busy or epoch!=message_epoch:return
	if notify.is_valid() and notify.get_object().is_inside_tree():
		notify.call(reply)
	elif needs_bulk_refresh(reply):
		refresh_unread()

func bulk_page_result(reply:Dictionary,epoch:int,notify:Callable):
	if notify.is_valid() and notify.get_object().is_inside_tree():
		notify.call(reply)
	elif not reply.has("error"):
		apply_unread(reply,epoch)

func read_result(reply:Dictionary,id:int,epoch:int,notify:Callable):
	if app.busy:return
	# 版本号只淘汰旧快照。同一会话的已读写入仍有效，重开后按 ID 对齐，不能盲减新快照。
	if not reply.has("error"):
		var inbox:=app.layer.get_node_or_null("Inbox") as Inbox
		if inbox and inbox.home==self:
			if inbox.submitting:return # 批量写入后会回读，旧单条响应不能抢占其版本号。
			if inbox.confirm_read(id):set_unread(int(app.team.unread_messages)-1)
		elif epoch==message_epoch:
			set_unread(int(app.team.unread_messages)-1)
		refresh_unread()
	if notify.is_valid() and notify.get_object().is_inside_tree():notify.call(reply)

func unavailable(rect:Rect2,title:String,parent:Control=null):
	hit(rect,title,app.toast.bind(title+"暂未开放"),parent)

func venue(rect:Rect2,title:String,action:Callable):
	var w:=title.length()*16+18
	var tag:=box(board,rect.get_center().x-w/2,rect.end.y-32,w,25,Color("000000b0"),Color.TRANSPARENT,5)
	outline(center(tag,title,0,0,w,25,16,Color.WHITE))
	hit(rect,title,action)

func city():
	venue(Rect2(119,119,299,157),"体育场",app.show_tab.bind(1))
	venue(Rect2(375,277,418,297),"中心球场",app.open_contests.bind(true))
	venue(Rect2(115,325,234,295),"游戏交易所",open_exchange)
	venue(Rect2(867,116,173,330),"合成研究所",app.show_tab.bind(3))
	unavailable(Rect2(685,111,181,164),"荣誉殿堂")
	unavailable(Rect2(807,494,232,141),"俱乐部会所")
	for edge in [0,1035]:
		var rail:=Control.new()
		place(board,rail,0,0,1150,910)
		rails.append(rail)
		image(rail,region_texture(ICONS,Rect2(edge*2,0,230,1070)),edge,115,115,535)
	var quests:=hit(Rect2(14,130,98,95),"任务中心",app.open_quests,rails[0])
	quests.name="HomeQuests"
	quest_dot=box(quests,quests.size.x-14,0,14,14,Color("ef3535"),Color("720d12"),7)
	quest_dot.name="HomeQuestDot"
	quest_dot.visible=app.tab==0 and app.team.get("quest_ready",false)
	unavailable(Rect2(16,510,98,88),"排行榜",rails[0])
	var right:=["杯赛","挑战赛","冠军榜","幸运转盘"]
	for i in 4:
		unavailable(Rect2(1041,153+i*110,99,110),right[i],rails[1])
	unavailable(Rect2(19,604,68,50),"更多活动",rails[0])

func open_exchange():
	if not app.busy:preload("res://exchange.gd").new().render(app)

func _process(_delta:float):
	if quest_dot:quest_dot.visible=app.tab==0 and app.team.get("quest_ready",false)

func navigation():
	center(board,"体育场调整阵容，中心球场选择赛事",37,679,350,30,16,Color("e4e4e4"))
	for i in ENTRIES.size():
		var rect:=Rect2(EDGES[i],635,EDGES[i+1]-EDGES[i],62)
		var title:String=ENTRIES[i]
		var tab:int=app.NAV.find(title)
		if title=="赛事":hit(rect,title,app.open_contests)
		elif title=="任务":continue
		elif title=="交易":hit(rect,title,open_exchange)
		elif tab==2:
			var bag:=hit(rect,title,app.show_tab.bind(2))
			bag.name="我的背包"
			bag.tooltip_text=bag.name
		elif tab<0:unavailable(rect,title)
		else:hit(rect,title,app.show_tab.bind(tab))
	Album.navigation_icon(self,Rect2(EDGES[-1],635,56,56))

func friends():
	var avatar:=region_texture(TOP,Rect2(112,76,148,148))
	box(board,130,735,116,116,Color("d8d8d8"),Color.WHITE,7)
	image(board,avatar,134,739,108,108)
	outline(center(board,app.team.manager,118,854,140,32,18,Color.WHITE,true))
	manager_strip=Control.new()
	place(board,manager_strip,274,731,750,168)
	center(board,"经理人",274,870,738,30,16,SILVER_TEXT).name="HomeFriends"
	manager_prev=hit(Rect2(24,732,88,154),"上一页经理人",turn_managers.bind(-1))
	manager_next=hit(Rect2(1030,732,88,154),"下一页经理人",turn_managers.bind(1))
	manager_prev.disabled=true
	manager_next.disabled=true

const SILVER_TEXT=Color("c2c2c2")

func turn_managers(direction:int):
	load_managers(app.manager_page+direction)

func load_managers(n:int):
	if manager_loading or n<1:return
	manager_loading=true
	close_tools()
	clear(manager_strip)
	app.net.message_request("contests/managers",{"page":n},apply_managers.bind(n))

func apply_managers(result:Dictionary,n:int):
	manager_loading=false
	if result.has("error"):
		button(manager_strip,"重新加载经理人",260,44,230,46,load_managers.bind(n))
		return
	if result.items.is_empty() and n>1:
		load_managers(maxi(1,ceili(float(result.total)/6)))
		return
	app.manager_page=n
	manager_list=result
	manager_prev.disabled=n==1
	manager_next.disabled=n*6>=result.total
	if result.items.is_empty():center(manager_strip,"暂无其他经理人",0,40,738,50,19,SILVER_TEXT)
	for i in result.items.size():
		var item:Dictionary=result.items[i]
		var id:=int(item.id)
		var slot:=manager_tile(self,manager_strip,item,i)
		var avatar_button:=hit(Rect2(4,28,100,105),item.manager,toggle_manager.bind(slot,id),slot)
		avatar_button.name="ManagerAvatar%d"%id
		avatar_button.tooltip_text=item.manager+" · "+item.club

static func manager_tile(ui,parent:Control,item:Dictionary,index:int,selected:=false) -> Panel:
	var slot:Panel=ui.box(parent,index*126,0,108,137,Color("222a36"),Color("ffdc68") if selected else Color("818993"),7)
	if selected:slot.get_theme_stylebox("panel").set_border_width_all(3)
	var label:Label=ui.center(slot,item.manager,2,0,104,28,clampi(102/maxi(1,item.manager.length()),12,16),Color("ffdc68") if selected else Color.WHITE,true)
	label.text_overrun_behavior=TextServer.OVERRUN_TRIM_ELLIPSIS
	ui.image(slot,manager_portrait(item),4,28,100,105)
	return slot

static func manager_portrait(item:Dictionary) -> Texture2D:
	var id:=int(item.get("avatar_seed",item.id))
	if item.get("is_bot",false):
		return preload("res://assets/portraits/bot_avatar.gd").texture(id if id else int(item.id))
	var bg:String=["#2787b5","#d85e32","#298b80","#5657a8","#a44f92","#32855e","#b3833d"][id%7]
	var hair:String=["#182132","#703722","#322321","#d4ddec","#202031","#933625"][id%6]
	var tone:String=["#f7c798","#ffcfaa","#a86443","#eeb487"][id%4]
	var style:String=["M20 54L10 26L20 28L16 10L30 15L59 2L55 10L82 6L78 17L90 25L79 53L70 30L46 41L50 29L26 41Z","M18 68Q0 8 46 6Q96 0 83 68L72 38L50 22Q43 34 24 39Z","M18 47Q5 4 50 6Q93 3 81 48L71 28L33 28Z"][id%3]
	var svg:='<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100"><rect width="100" height="100" fill="%s"/><path fill="#15273b" d="M2 100Q3 78 49 76Q96 78 98 100"/><path fill="#fff" d="M24 79L50 100L76 79L59 74H41Z"/><path fill="%s" stroke="#422d2a" stroke-width="2" d="M19 32Q17 9 50 10T81 35L76 63Q67 80 50 83Q35 80 24 63Z"/><path fill="%s" stroke="#1a1b29" stroke-width="2" d="%s"/><path stroke="#302230" stroke-width="3" d="M29 44L43 47M57 47L71 43M31 52H42M58 52H69"/><path stroke="#191928" stroke-width="6" d="M38 52V57M62 52V57"/><path stroke="#793831" stroke-width="2" d="M43 68Q50 73 57 67"/></svg>'%[bg,tone,hair,style]
	var img:=Image.new()
	img.load_svg_from_string(svg,2)
	return ImageTexture.create_from_image(img)

func close_tools():
	if is_instance_valid(manager_tools):
		manager_tools.get_parent().remove_child(manager_tools)
		manager_tools.queue_free()
	manager_tools=null

func _input(event:InputEvent):
	if manager_tools and event is InputEventMouseButton and event.pressed:
		var slot:=manager_tools.get_parent() as Control
		if not slot.get_global_rect().has_point(event.position):close_tools()

func toggle_manager(slot:Panel,id:int):
	var same:=is_instance_valid(manager_tools) and manager_tools.get_parent()==slot
	close_tools()
	if same:return
	manager_tools=Control.new()
	place(slot,manager_tools,26,46,56,62)
	var view:=button(manager_tools,"查看",0,0,56,29,visit_manager.bind(id),false,true,15)
	view.name="VisitManager"
	view.add_theme_stylebox_override("normal",skin(Color("176aa6"),Color("75caff"),5))
	button(manager_tools,"挑战",0,32,56,29,challenge_manager.bind(id),true,true,15).name="ChallengeManager"

func visit_manager(id:int):
	if app.busy or manager_loading:return
	close_tools()
	var session:String=app.net.token
	app.wait_for_server(true)
	var result:Dictionary=await app.net.send("contests/visit",{"id":id})
	if not is_inside_tree() or app.net.token!=session:return
	app.wait_for_server(false)
	if result.has("error"):
		if result.get("status")==401:return app.session_expired(result.error)
		app.toast(result.error,false)
		return
	app.clear(app.page)
	app.Lineup.new().render_visit(app,result,id,manager_list)

func challenge_manager(id:int):
	if app.busy or app.team.is_empty() or not is_inside_tree():return
	# 随首页保留请求和赛后重试，不绘制赛事大厅或读取友谊赛场次。
	var contests=get_node_or_null("DirectChallenge")
	if not contests:
		contests=preload("res://competitions.gd").new()
		contests.name="DirectChallenge"
		contests.app=app
		contests.hide()
		add_child(contests)
	await contests.preview("challenge",id)
