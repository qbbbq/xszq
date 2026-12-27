extends RefCounted

# Use only this fixture's final attributes. No team lookup, RNG or wall clock.
# Neutral values retain legacy animation for incomplete / historical reports.
const HALF_MS:=2700000
var drive:=false
var placement:=false
var flying:=false
var signature:=""

func shot_style(speed:int) -> String:
	if speed>=95 and drive:return "drive"
	if speed>0 and speed<95 and placement:return "place"
	return ""

func finishing(a:Dictionary):
	var shooting:=rating_bias(a,"shooting")
	var power:=rating_bias(a,"strength")
	drive=power>0.10 and shooting>=0.0 and a.has("shooting")
	placement=shooting>0.10 and rating_bias(a,"control")>0.05
	flying=rating_bias(a,"reaction")>0.10 and rating_bias(a,"positioning")>=0 and a.has("positioning")
	# A clear strength sets the signature; ties and partial reports keep seeded variety.
	var best:=0.12
	var runner:=0.0
	for key in ["speed","strength","passing","ball_control"]:
		if not a.has(key):
			signature=""
			return
		var value:=rating_bias(a,key)
		if value>best:
			runner=best
			best=value
			signature={"speed":"slide_goal","strength":"punch_goal","passing":"huddle_goal","ball_control":"arms_goal"}[key]
		else:runner=maxf(runner,value)
	if best-runner<0.05:signature=""
var duel:=""
var duel_time:=0.34
var slide:=false
var rise_ms:=0
var plant:=0.0
var stride:=2.65
var touch:=2.0
var lean:=0.0
var fatigue_scale:=0.0
var prep:={}
var recovery:={}

static func rating_bias(a:Dictionary,key:String) -> float:
	var v=a.get(key)
	if not (v is int or v is float) or not is_finite(v) or v<0:return 0.0
	return (float(v)-100.0)/(float(v)+100.0)

func _init(player:Dictionary):
	var raw=player.get("attributes")
	if not raw is Dictionary or raw.is_empty():return
	var a:Dictionary=raw
	finishing(a)
	var pace:=rating_bias(a,"speed")
	var skill:=rating_bias(a,"ball_control")
	var balance:=rating_bias(a,"control")
	var power:=rating_bias(a,"strength")
	var craft:=0.65*skill+0.35*balance
	if a.has("speed") and a.has("ball_control") and a.has("strength"):
		duel="burst" if pace>maxf(power,craft) else ("shield" if power>craft else "feint")
		duel_time=0.34-0.09*maxf(pace,maxf(power,craft))
	if a.has("control"):
		plant=balance+0.35*skill
		rise_ms=roundi(530-130*balance-90*power)
	slide=rating_bias(a,"tackling")>0.12 and rating_bias(a,"aggression")>0.08
	stride=2.65-0.32*pace
	touch=2.0-1.25*skill-0.55*balance
	lean=0.13*pace
	var stamina=a.get("stamina")
	if (stamina is int or stamina is float) and is_finite(stamina) and stamina>=0:
		fatigue_scale=150.0/(150.0+stamina)
	# Shorter preparation for a clean strike, earlier set for a well-positioned keeper.
	prep={"kick":-0.26*rating_bias(a,"shooting"),"free":-0.26*rating_bias(a,"free_kick"),
		"pass_kick":-0.24*rating_bias(a,"passing"),"pass_trap":0.24*rating_bias(a,"awareness"),
		"pick":-0.22*rating_bias(a,"tackling"),"miss":0.19*rating_bias(a,"aggression"),
		"block":0.23*rating_bias(a,"interference"),"save":0.3*rating_bias(a,"positioning")}
	recovery={"save":-0.34*rating_bias(a,"handling"),"pick":-0.2*rating_bias(a,"strength"),
		"pass_trap":-0.28*skill,"receive":-0.28*skill,"miss":-0.21*balance}
	prep.save+=0.28*rating_bias(a,"reaction")

func loss(now:int) -> float:
	var t:=float(now)/HALF_MS
	return fatigue_scale*(0.2*t if t<1.0 else 0.05+0.25*(t-1.0))
