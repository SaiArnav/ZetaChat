package tui

// Muelle companion art, ported from crafter-station/Muelle
// (apps/dock/src/mascot/{art,crab,groove}.rs). Muelle is MIT licensed;
// see THIRD_PARTY_LICENSES.md at the repo root. Grids are the upstream
// sprite cells verbatim (faces and step frames pre-composed);
// rendering downsamples them smoothly, as Muelle does. Only the crab
// is shipped for now; the map shape leaves room for the others.

var muellePalette = map[byte]Color{
	'A': rgb(0xe29656),
	'B': rgb(0xaad7fa),
	'C': rgb(0xff3f27),
	'D': rgb(0xd7241c),
	'E': rgb(0xff6143),
	'F': rgb(0xee7026),
	'G': rgb(0xffc638),
	'H': rgb(0x3a2440),
	'I': rgb(0x966896),
	'J': rgb(0xf7cab6),
	'K': rgb(0xffe4d2),
	'L': rgb(0x6e3422),
	'M': rgb(0xa05e3a),
	'N': rgb(0xffb67a),
	'O': rgb(0xf6aa4e),
	'P': rgb(0x9c76dc),
	'Q': rgb(0xbaa0f0),
	'R': rgb(0xff9696),
	'S': rgb(0xe4842e),
	'T': rgb(0xffaacd),
	'U': rgb(0x8c5236),
	'V': rgb(0xe5e2fa),
	'W': rgb(0xf6f5fc),
	'X': rgb(0x583e6e),
	'Y': rgb(0xffce3c),
	'Z': rgb(0xeca01e),
	'a': rgb(0xd08046),
	'b': rgb(0x46a0eb),
	'c': rgb(0xfff1de),
	'd': rgb(0xcc542c),
	'e': rgb(0x2b1412),
	'f': rgb(0xd45618),
	'g': rgb(0xff8e84),
	'h': rgb(0xffd6a0),
	'i': rgb(0x468232),
	'j': rgb(0xfff6ea),
	'k': rgb(0x2b1412),
	'l': rgb(0x78be50),
	'm': rgb(0xe2463c),
	'n': rgb(0xf28a96),
	'o': rgb(0xe87440),
	'p': rgb(0xf48c8c),
	'q': rgb(0x18161e),
	'r': rgb(0xec4848),
	's': rgb(0xe7d7cc),
	't': rgb(0xffd8a0),
	'u': rgb(0xcc7856),
	'v': rgb(0xcec7f0),
	'w': rgb(0xffffff),
	'x': rgb(0xf0468c),
	'y': rgb(0xffdeba),
	'z': rgb(0xebeef5),
}

// muelleArt[kind][face][step], face: neutral, happy, love, sad, sleep.
var muelleArt = map[string][5][2]sprite{
	"crab": {
		{sprite{"....kkkkkkkkkkkkkk....", "...khhooooooooooook...", "...khoooooooooooook...", "...kooooooooooooook...", "...kooooooooooooook...", "kkkkoooeooooooeoookkkk", "kooooooeooooooeooooook", "kooooooeooooooeooooook", "kkkkooooooooooooookkkk", "...kooooooooooooook...", "...kooooooooooooook...", "...kddddddddddddddk...", "...kddkkddkkddkkddk...", "...kddkkddkkddkkddk...", "...kkkkkkkkkkkkkkkk..."}, sprite{"....kkkkkkkkkkkkkk....", "...khhooooooooooook...", "...khoooooooooooook...", "...kooooooooooooook...", "...kooooooooooooook...", "kkkkoooeooooooeoookkkk", "kooooooeooooooeooooook", "kooooooeooooooeooooook", "kkkkooooooooooooookkkk", "...kooooooooooooook...", "...kooooooooooooook...", "...kddddddddddddddk...", "...kddkkddkkddkkddk...", "...kkkkkddkkkkkkddk...", ".......kkkk....kkkk..."}},
		{sprite{"....kkkkkkkkkkkkkk....", "...khhooooooooooook...", "...khoooooooooooook...", "...kooooooooooooook...", "...kooooooooooooook...", "kkkkoooeooooooeoookkkk", "koooooeoeooooeoeoooook", "koooooooooeeoooooooook", "kkkkoooooommooooookkkk", "...kooooooooooooook...", "...kooooooooooooook...", "...kddddddddddddddk...", "...kddkkddkkddkkddk...", "...kddkkddkkddkkddk...", "...kkkkkkkkkkkkkkkk..."}, sprite{"....kkkkkkkkkkkkkk....", "...khhooooooooooook...", "...khoooooooooooook...", "...kooooooooooooook...", "...kooooooooooooook...", "kkkkoooeooooooeoookkkk", "koooooeoeooooeoeoooook", "koooooooooeeoooooooook", "kkkkoooooommooooookkkk", "...kooooooooooooook...", "...kooooooooooooook...", "...kddddddddddddddk...", "...kddkkddkkddkkddk...", "...kkkkkddkkkkkkddk...", ".......kkkk....kkkk..."}},
		{sprite{"....kkkkkkkkkkkkkk....", "...khhooooooooooook...", "...khoooooooooooook...", "...kooooooooooooook...", "...kooooooooooooook...", "kkkkooeooooooooeookkkk", "kooooooeooooooeooooook", "koooppeooooooooeppoook", "kkkkooooooooooooookkkk", "...kooooooooooooook...", "...kooooooooooooook...", "...kddddddddddddddk...", "...kddkkddkkddkkddk...", "...kddkkddkkddkkddk...", "...kkkkkkkkkkkkkkkk..."}, sprite{"....kkkkkkkkkkkkkk....", "...khhooooooooooook...", "...khoooooooooooook...", "...kooooooooooooook...", "...kooooooooooooook...", "kkkkooeooooooooeookkkk", "kooooooeooooooeooooook", "koooppeooooooooeppoook", "kkkkooooooooooooookkkk", "...kooooooooooooook...", "...kooooooooooooook...", "...kddddddddddddddk...", "...kddkkddkkddkkddk...", "...kkkkkddkkkkkkddk...", ".......kkkk....kkkk..."}},
		{sprite{"....kkkkkkkkkkkkkk....", "...khhooooooooooook...", "...khoooooooooooook...", "...kooooooooooooook...", "...kooooooooooooook...", "kkkkooooooooooooookkkk", "koooooeoeooooeoeoooook", "kooooooeooooooeooooook", "kkkkooooooooooobookkkk", "...kooooooooooobook...", "...kooooooooooooook...", "...kddddddddddddddk...", "...kddkkddkkddkkddk...", "...kddkkddkkddkkddk...", "...kkkkkkkkkkkkkkkk..."}, sprite{"....kkkkkkkkkkkkkk....", "...khhooooooooooook...", "...khoooooooooooook...", "...kooooooooooooook...", "...kooooooooooooook...", "kkkkooooooooooooookkkk", "koooooeoeooooeoeoooook", "kooooooeooooooeooooook", "kkkkooooooooooobookkkk", "...kooooooooooobook...", "...kooooooooooooook...", "...kddddddddddddddk...", "...kddkkddkkddkkddk...", "...kkkkkddkkkkkkddk...", ".......kkkk....kkkk..."}},
		{sprite{"....kkkkkkkkkkkkkk....", "...khhooooooooooook...", "...khoooooooooooook...", "...kooooooooooooook...", "...kooooooooooooook...", "kkkkooooooooooooookkkk", "koooooeeeooooeeeoooook", "kooooooooooooooooooook", "kkkkoooooommooooookkkk", "...kooooooooooooook...", "...kooooooooooooook...", "...kddddddddddddddk...", "...kddkkddkkddkkddk...", "...kddkkddkkddkkddk...", "...kkkkkkkkkkkkkkkk..."}, sprite{"....kkkkkkkkkkkkkk....", "...khhooooooooooook...", "...khoooooooooooook...", "...kooooooooooooook...", "...kooooooooooooook...", "kkkkooooooooooooookkkk", "koooooeeeooooeeeoooook", "kooooooooooooooooooook", "kkkkoooooommooooookkkk", "...kooooooooooooook...", "...kooooooooooooook...", "...kddddddddddddddk...", "...kddkkddkkddkkddk...", "...kkkkkddkkkkkkddk...", ".......kkkk....kkkk..."}},
	},
}

// muelleProp[kind][glint]: the groove act prop (sunglasses), on a grid
// 3 rows taller than the sprite, as upstream.
var muelleProp = map[string][2]sprite{
	"crab": {sprite{"......................", "......................", "......................", "......................", "......................", "......................", "......................", "......................", "....qqqqqqqqqqqqqq....", "....qwwqqq..qwwqqq....", ".....qqqq....qqqq.....", "......................", "......................", "......................", "......................", "......................", "......................", "......................"}, sprite{"......................", "......................", "......................", "......................", "......................", "......................", "......................", "......................", "....qqqqwqqqqqqqwq....", "....qqqwqq..qqqwqq....", ".....qwqq....qwqq.....", "......................", "......................", "......................", "......................", "......................", "......................", "......................"}},
}

// Muelle's mail envelope, carried on a new message.
var muelleMail = sprite{"kkkkkkkkkkkkk", "ktccccccccctk", "kctcccccccctk", "kcctccccctcck", "kccctmmmtccck", "kcccctmtcccck", "kccccccccccck", "kccccccccccck", "kkkkkkkkkkkkk"}
