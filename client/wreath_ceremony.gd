extends Control

const SKY=preload("res://assets/wreath_meadow.png")
const TITLE=preload("res://assets/wreath_bubble.png")
const PEOPLE=preload("res://assets/wreath_bow.png")
const CASKET=preload("res://assets/wreath_casket.png")
const LENGTH:=1.90
const FADE_IN:=0.15
const FADE_OUT:=0.18
const DEEPEST:=15
var caster:int
var target:int
var roster:Array[int]=[]
var time:=0.0

func _init(defender:int,opponent:int):
	assert(defender>=0 and defender<14 and opponent>=0 and opponent<14 and defender/7!=opponent/7)
	caster=defender
	target=opponent
	for i in range(caster/7*7,caster/7*7+7):
		if i!=caster:roster.append(i)
	roster.append(caster)
	texture_filter=CanvasItem.TEXTURE_FILTER_LINEAR

func sample(t:float):
	time=t
	queue_redraw()

func bow_frame(i:int) -> int:
	# The captain leads; the two wings follow in pairs.
	var t:=time-0.016*(3-i/2)
	return roundi(DEEPEST*(smoothstep(0.54,0.94,t)-smoothstep(1.26,1.64,t)))

func _draw():
	draw_texture(SKY,Vector2.ZERO)
	for j in 17:
		var x:=fposmod(j*287+time*24+sin(time+j)*31,1360)-40
		var y:=fposmod(j*113+time*(28+j%6*6),805)-45
		draw_set_transform(Vector2(x,y),time+j,Vector2(1.0,0.65+0.29*sin(2*time+j)))
		draw_colored_polygon(PackedVector2Array([Vector2(-9,-1),Vector2(-4,-5),Vector2(3,-4),Vector2(9,0),Vector2(4,4),Vector2(-3,4)]),Color("fffdf1d9"))
	draw_set_transform(Vector2.ZERO)
	for i in 3:
		var t:=time-0.035*i
		var arrive:=smoothstep(0.0,0.22,t)
		var bounce:=sin(PI*smoothstep(0.16,0.34,t))*0.09
		var center:=Vector2(640+(i-1)*161,110+abs(i-1)*12-(1-arrive)*161+3*sin(time*2.6-i))
		draw_set_transform(center,(i-1)*0.115,Vector2(0.86-bounce,0.86+bounce))
		draw_texture_rect_region(TITLE,Rect2(-100,-100,200,200),Rect2(200*i,0,200,200))
	draw_set_transform(Vector2.ZERO)
	for j in 7:attendant(j)
	var enter:=smoothstep(0.0,0.30,time)
	var settle:=sin(PI*smoothstep(0.27,0.42,time))
	draw_set_transform(Vector2(640,645),0,Vector2(329,32))
	draw_circle(Vector2.ZERO,1,Color(0.14,0.28,0.36,0.28*enter))
	draw_set_transform(Vector2(640,659+330*(1-enter)-9*settle),0,Vector2(1.07+0.035*settle,1.07-0.07*settle))
	draw_texture(CASKET,Vector2(-296,-201))
	draw_set_transform(Vector2.ZERO)

func attendant(j:int):
	var pair:=j/2
	var side:=1 if j%2==0 else -1
	var offset:=0 if j==6 else (3-pair)*161
	var t:=time-0.028*(3-pair)
	var enter:=smoothstep(0.07,0.36,t)
	var hop:=sin(PI*enter)*35
	var y:=454+0.00026*offset*offset
	var x:=640-side*offset
	var size_px:=1.13 if j==6 else 1.0
	draw_set_transform(Vector2(x,y),0,Vector2(68,12))
	draw_circle(Vector2.ZERO,1,Color(0.14,0.28,0.36,0.26*enter))
	var anchor:=Vector2(x-side*42*(1-enter),y+35*(1-enter)-hop)
	draw_set_transform(anchor,0,Vector2(side,1)*size_px)
	draw_texture_rect_region(PEOPLE,Rect2(-96,-211,192,224),Rect2(bow_frame(j)*192,roster[j]*224,192,224),Color(1,1,1,enter))
	draw_set_transform(Vector2.ZERO)
