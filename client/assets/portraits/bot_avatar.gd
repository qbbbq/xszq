extends RefCounted

# JSON-compatible atlas shared with Vite. Order defines the seed mapping;
# expand silhouettes before their nested colour tokens.
const ATLAS = {
"svg": "<svg xmlns='http://www.w3.org/2000/svg' width='100' height='100' viewBox='0 0 100 100'><rect width='100' height='100' fill='{bg}'/><path fill='#fff' opacity='.22' d='{pattern}'/><circle cx='50' cy='52' r='43' fill='none' stroke='#fff' stroke-opacity='.35' stroke-width='3'/><g stroke='#201e35' stroke-width='2.6' stroke-linejoin='round' stroke-linecap='round'><path fill='{kit}' d='M4 104Q5 81 40 77H60Q95 81 96 104Z'/>{outfit}<path fill='{skin}' d='M24 49C9 39 9 66 25 63M76 49C91 39 91 66 75 63'/><path fill='{skin}' d='{face}'/><path fill='#752338' opacity='.17' stroke='none' d='M22 46L26 30L75 26L78 46L67 38L44 45L47 39Z M28 64Q48 83 72 64Q52 91 28 64'/><path stroke='#df544a' stroke-width='5' opacity='.35' d='M29 61h5M66 61h5'/><g fill='{ink}'>{hair}</g><g fill='none' stroke-width='3.6'><path d='{brows}'/></g><g fill='#201e35'>{eyes}</g><path stroke='#873e36' stroke-width='2' fill='none' d='{nose}'/>{mouth}{extra}</g></svg>",
"layers": {
"pattern": ["M0 0H23L0 45ZM0 63L36 0H46L0 83ZM100 13V42L67 100H50Z", "M50 50L0 0H29ZM50 50L62 0H91ZM50 50L100 29V52ZM50 50L100 75V100ZM50 50L0 90V65ZM50 50L0 40V19Z", "M0 24H100V30H0ZM0 35H100V46H0ZM0 51H100V76H0Z", "M10 6l3 8 8 3-8 3-3 8-3-8-8-3 8-3ZM88 61l4 10 10 4-10 4-4 10-4-10-10-4 10-4ZM89 5l3 6 6 3-6 3-3 6-3-6-6-3 6-3Z"],
"outfit": [
"<path fill='white' d='M31 79L50 107L69 79Z'/><path fill='#ec4246' d='M43 82L48 89L44 102H56L52 89L57 82Z'/><path fill='#303953' d='M40 102L23 89L30 87L25 81L36 77L49 104M60 102L77 89L70 87L75 81L64 77L51 104'/>",
"<path fill='{kit}' d='M50 103L26 89L23 73L50 79L77 73L74 89Z'/><path stroke='white' d='M50 86V101M14 91L29 98M86 91L71 98'/><path stroke='#ffc740' d='M50 90V94'/>",
"<path fill='#fff' d='M26 80L50 98L74 80L61 76H39Z'/><path fill='#20263d' d='M36 80L50 90L64 80Z'/><path stroke='#fff' stroke-width='5' d='M20 88L14 98M80 88L86 98'/>",
"<path fill='#24263d' d='M32 80L38 103H62L68 80Z'/><path fill='{kit}' d='M24 74Q50 84 76 74L73 87Q50 98 27 87Z'/><path stroke='#fff' stroke-width='4' d='M35 81L36 88M46 84V90M57 83V90M67 81L66 88'/>",
"<path fill='white' d='M34 77L27 94L50 84L73 94L66 77Z'/><path fill='#fcb332' d='M38 84L50 89L62 84V98L50 93L38 98Z'/><circle cx='50' cy='91' r='4' fill='#ffdf75'/>"
],
"face": ["M20 37Q20 13 50 13Q80 13 80 37L77 60Q73 80 50 81Q27 80 23 60Z", "M19 36Q20 14 50 14Q80 14 81 36L80 66L65 81H35L20 66Z", "M22 34Q50 0 78 34L74 58Q70 74 50 84Q30 74 26 58Z", "M21 36Q50 0 79 36L78 50C94 82 55 83 50 83C45 83 6 82 22 50Z", "M23 35Q50 0 77 35L73 64L58 82H42L27 64Z"],
"hair": [
"<path d='M22 51L10 24L21 27L16 9L34 14L61 2L57 11L83 6L78 18L91 24L78 51L68 29L45 40L49 29L28 38Z'/><path fill='white' opacity='.25' stroke='none' d='M22 16L35 20L50 11L39 25L29 29Z'/>",
"<path d='M19 50Q7 21 30 12Q47 -2 66 12Q90 13 80 52L72 37Q63 35 59 24Q49 37 25 39Z'/><path fill='none' stroke='white' opacity='.3' d='M23 27Q31 14 47 14M28 31L39 25'/>",
"<path d='M20 51Q8 40 15 31Q6 16 24 16Q26 3 40 9Q48 -2 61 8Q76 3 78 17Q94 20 85 33Q89 42 79 51L72 33Q63 38 58 31Q49 40 40 31Q34 39 27 34Z'/><path fill='none' stroke='white' opacity='.3' d='M22 24Q25 19 30 22M34 17Q37 12 42 16M51 13L54 12'/>",
"<path d='M21 51L16 25L25 13L72 10L84 22L79 51L72 29H28Z'/><path stroke='white' opacity='.32' d='M26 20L49 18M56 18H61'/>",
"<circle cx='70' cy='15' r='13'/><path d='M21 51Q7 6 49 8Q92 7 79 51L72 35Q54 33 47 20Q43 35 28 36Z'/><path stroke='white' opacity='.32' fill='none' d='M25 29Q29 19 37 17M55 17L68 26'/>",
"<path d='M21 51L15 31Q14 22 24 20Q20 13 27 6Q42 14 68 4Q87 4 77 22Q90 25 79 51L72 28Q48 37 28 28Z'/><path stroke='white' opacity='.35' fill='none' d='M31 15Q42 22 66 13M38 23L48 24'/>",
"<path d='M20 52L14 29Q40 5 83 26L79 51L72 34H28Z'/><path fill='{kit}' d='M15 32Q16 6 47 6Q79 5 83 30Z'/><path fill='#fff' d='M15 30Q50 19 89 32Q80 40 62 35Q41 30 15 35Z'/><path stroke='white' d='M43 14L48 19L54 13'/>",
"<path d='M20 52L14 31Q12 12 42 15L42 6L54 10L65 3L62 15Q88 14 80 52L72 31L58 40L59 31L32 39L37 30L26 35Z'/><path fill='{kit}' d='M16 25Q50 15 82 25V31Q50 22 16 31Z'/>"
],
"brows": ["M29 42L43 46M57 46L71 42", "M29 45Q35 39 42 43M58 43Q65 39 71 45", "M29 45L42 42M58 46L71 44", "M30 44H42M58 44H70", "M29 45L42 41M58 41L71 45"],
"eyes": [
"<path stroke='none' fill='white' d='M28 54Q36 42 45 54Q37 64 28 54M55 54Q64 42 72 54Q63 64 55 54'/><circle cx='37' cy='53' r='4'/><circle cx='63' cy='53' r='4'/><path stroke='white' d='M36 51h.5M62 51h.5'/>",
"<path stroke-width='4' fill='none' d='M30 55Q36 46 42 55M58 55Q64 46 70 55'/>",
"<path stroke-width='3.5' d='M29 51L43 52M57 52L71 51M38 53V56M62 53V56'/>",
"<path stroke-width='7' d='M36 51V55M64 51V55'/><path stroke='white' d='M35 51h.5M63 51h.5'/>",
"<path stroke-width='3.5' fill='none' d='M30 54Q36 49 42 54'/><ellipse cx='63' cy='53' rx='3' ry='5'/><path stroke='white' d='M62 51h.5'/>"
],
"nose": ["M48 61Q50 63 52 61", "M50 55L47 61L52 62", "M45 60Q50 55 55 60Q54 64 49 63"],
"mouth": [
"<path fill='#fff' d='M39 66Q50 69 61 66Q51 82 39 66Z'/>",
"<path fill='none' stroke-width='3' d='M43 69Q53 72 59 66'/>",
"<path fill='#722638' d='M40 66H60Q58 76 50 76Q42 76 40 66Z'/><path fill='#ff7780' stroke='none' d='M45 72Q50 68 55 72Q50 77 45 72'/>",
"<path fill='none' d='M43 70Q50 67 57 70M48 74H52'/>",
"<path fill='{ink}' d='M50 65Q43 62 35 71L46 70L50 67L54 70L65 71Q57 62 50 65Z'/><path d='M47 73H53'/>",
"<path fill='none' d='M42 67Q50 75 58 67'/>"
],
"extra": ["", "", "", "<g fill='none'><circle cx='36' cy='53' r='10'/><circle cx='64' cy='53' r='10'/><path d='M46 52Q50 49 54 52M21 50L26 52M79 50L74 52'/></g>", "<path fill='none' stroke-width='3' d='M21 49H46Q46 65 29 59L26 49M46 52H54M79 49H54Q54 65 71 59L74 49'/>", "<path fill='#343859' d='M10 48Q10 39 20 39V63Q10 64 10 54ZM90 48Q90 39 80 39V63Q90 64 90 54Z'/><path fill='none' d='M84 59Q84 73 67 73'/><path stroke-width='6' d='M65 73H68'/><path stroke='#56ddff' d='M15 47V54M85 47V54'/>", "<path stroke='white' d='M29 62L35 60M65 60L71 62'/>", "<circle cx='18' cy='63' r='3' fill='#ffda48'/><circle cx='82' cy='63' r='3' fill='#ffda48'/>"],
"ink": ["#29283f", "#773e2b", "#c74a31", "#efad42", "#d5dfeb", "#394b69", "#533652", "#422b29"],
"skin": ["#ffd2a4", "#e9a169", "#be7550", "#995c46", "#ffe0c2", "#f4b28a"],
"kit": ["#cf354b", "#3276dc", "#198d88", "#e27c19", "#6248a5", "#33435e", "#24965b"],
"bg": ["#238cbc", "#db6437", "#239889", "#6562b5", "#ae538e", "#398b56", "#dc9930", "#4571ad", "#c24c51"]
}}

static func svg(value:int) -> String:
	var state := value & 0xffffffff
	var result:String = ATLAS.svg
	for key in ATLAS.layers:
		state = (1664525 * state + 1013904223) & 0xffffffff
		state ^= state >> 16
		var options:Array = ATLAS.layers[key]
		result = result.replace("{" + key + "}", options[(state >> 8) % options.size()])
	return result

static func texture(value:int) -> Texture2D:
	var image := Image.new()
	if image.load_svg_from_string(svg(value), 2) != OK: return null
	return ImageTexture.create_from_image(image)
