#!/usr/bin/env python3
"""Draws web/src/assets/collectibles.png, one tile of 16x16 for each collectible.

Needed only to change the drawings: the game uses the PNG. It wants Pillow.
The order of the tiles is the one of web/src/collectibles.ts. Relics are
original drawings; some skins start from Kenney's Tiny Dungeon (CC0).
"""
from pathlib import Path

from PIL import Image

ASSETS = Path(__file__).resolve().parent.parent / "web/src/assets"
COLUMNS = 8
OUTLINE = (63, 38, 49, 255)
PALETTE = {
    "K": "2a1a24", "k": "544460", "W": "ffffff", "w": "c0cbdc", "g": "8b9bb4", "G": "5a6988", "R": "e43b44", "r": "ff8b8b",
    "O": "f77622", "Y": "feae34", "y": "fee761", "B": "0095e9", "b": "7fe0ff", "N": "1f4e8c", "L": "63c74d", "l": "b4f07a",
    "D": "2f7d46", "P": "d95c9e", "p": "ffb3d1", "V": "68386c", "v": "b07ae0", "T": "b86f50", "t": "e4a672", "M": "733e39",
    "S": "ffd7a8", "C": "f4e3b2",
}


def rgb(code):
    return tuple(int(code[i : i + 2], 16) for i in (0, 2, 4)) + (255,)


def draw(rows, outline=True):
    """Centers a drawing of letters in a tile, with a dark line around it."""
    rows = rows.split()
    width = max(map(len, rows))
    assert width <= 16 and len(rows) <= 16, rows
    tile = Image.new("RGBA", (16, 16))
    left, top = (16 - width) // 2, (16 - len(rows)) // 2
    for y, row in enumerate(rows):
        for x, c in enumerate(row):
            if c != ".":
                tile.putpixel((left + x, top + y), rgb(PALETTE[c]))
    if outline:
        full = tile.copy()
        for y in range(16):
            for x in range(16):
                near = ((x + 1, y), (x - 1, y), (x, y + 1), (x, y - 1))
                if not tile.getpixel((x, y))[3] and any(0 <= a < 16 and 0 <= b < 16 and tile.getpixel((a, b))[3] for a, b in near):
                    full.putpixel((x, y), OUTLINE)
        tile = full
    return tile


SHEET = Image.open(ASSETS / "tiny-dungeon.png").convert("RGBA")


def kenney(n):
    x, y = n % 12 * 16, n // 12 * 16
    return SHEET.crop((x, y, x + 16, y + 16))


def recolor(tile, colors, box=(0, 0, 16, 16)):
    """Replaces colors, given as hexadecimal codes, inside a box."""
    out = tile.copy()
    swap = {rgb(a)[:3]: rgb(PALETTE.get(b, b)) for a, b in colors.items()}
    for y in range(box[1], box[3]):
        for x in range(box[0], box[2]):
            p = out.getpixel((x, y))
            if p[3] and p[:3] in swap:
                out.putpixel((x, y), swap[p[:3]])
    return out


def over(tile, x, y, rows):
    """Paints letters on a tile. A dot leaves what is there."""
    out = tile.copy()
    for dy, row in enumerate(rows.split()):
        for dx, c in enumerate(row):
            if c != ".":
                out.putpixel((x + dx, y + dy), OUTLINE if c == "#" else rgb(PALETTE[c]))
    return out


HAIR, LOCKS, SKIN, SHIRT, CUFFS = "763b36", "bd6c4a", "f7c282", "c0cbdc", "8b9bb4"


def hero(shirt, cuffs, pants, hair="M", locks="T"):
    """The hero of the map, in other clothes."""
    tile = recolor(kenney(85), {SHIRT: shirt, CUFFS: cuffs, LOCKS: pants}, (0, 10, 16, 16))
    return recolor(tile, {HAIR: hair, LOCKS: locks}, (0, 0, 16, 6))


def bat(body, wings, dark):
    return recolor(kenney(120), {"eaa56c": body, LOCKS: wings, HAIR: dark})


TILES = {
    # Relics.
    "floppy": draw("""
        NNwwwwwwNN.
        NBwwwGGwBNN
        NBwwwGGwBBN
        NBwwwwwwBBN
        NBBBBBBBBBN
        NBBBBBBBBBN
        NBWWWWWWWBN
        NBWgggggWBN
        NBWWWWWWWBN
        NBWgggWWWBN
        NBWWWWWWWBN"""),
    "mug": draw("""
        ..w...w....
        ...w...w...
        ..w...w....
        ...........
        WWWWWWWWW..
        WTTTTTTTWWW
        WWWWWWWWW.W
        WWRWWWRWW.W
        WWRRWRRWW.W
        WWWRRRWWWWW
        WWWWRWWWW..
        wWWWWWWWw..
        .wwwwwwww.."""),
    "cable": draw("""
        ......wwwww.
        .....wYwYwYw
        .....wYwYwYw
        .....wwwwwww
        .....wwwwwww
        ......BBBB..
        .......BB...
        ..BBB..BB...
        .BB.BB.BB...
        .BB.BB.BB...
        .BB..BBBB...
        BBB...BB...."""),
    "sticky": draw("""
        yyyyRRyyyyy
        yyyyRRyyyyy
        yyyyyyyyyyy
        yGyGyGyGyGy
        yyGyGyGyGyy
        yGyGyGyGyGy
        yyyyyyyyyyy
        yGGGGyGGyyy
        yyyyyyyyyyY
        yyyyyyyyYY.
        yyyyyyyyY.."""),
    "pizza": draw("""
        TTTTTTTTTTT.
        tTTTTTTTTTTT
        YYYYYYYYYYYY
        .YRRYYYYRRY.
        .YRRYYDYRRY.
        ..YYYYYYYY..
        ..YYDRRYYY..
        ...YYRRYY...
        ...YYYYYY...
        ....YYYY....
        ....YDYY....
        .....YY.....
        .....Y......"""),
    "tab": draw("""
        wwwwwwwwwwww
        wWWWWWWWWWWw
        wWGWWWGWWGWw
        wWWWWWGGWGWw
        wWGGGGGGGGWw
        wWWWWWGGWGWw
        wWWWWWGWWGWw
        wWWWWWWWWWWw
        wwwwwwwwwwww
        gggggggggggg
        gggggggggggg"""),
    "plant": draw("""
        ....D...L..
        .L..D..LL..
        .LL.DD.L..D
        ..LLDDLL.DD
        ...LDDLDDD.
        .DDDLDDLL..
        DD..DDLLLL.
        ....DD...L.
        .TTTTTTTT..
        .tttttttt..
        ..TTTTTT...
        ..TTTTTT...
        ..TTTTTT..."""),
    "usb": draw("""
        ....wwwww...
        ....wGwGw...
        ....wwwww...
        ....wwwww...
        ...RRRRRRR..
        ...RrrrrrR..
        ...RrRRRrR..
        ...RrRRRrR..
        ...RRRRRRR..
        ...RRRRRRR..
        ...RRRRRRR..
        ....RRRRR..."""),
    "badge": draw("""
        ..BB....BB.
        ...BB..BB..
        ....BBBB...
        .....ww....
        .WWWWwwWWWW
        .WWWWWWWWWW
        .WTTTWGGGGW
        .WSSSWWWWWW
        .WSSSWGGGWW
        .WRRRWWWWWW
        .WRRRWGGGGW
        .WWWWWWWWWW
        .RRRRRRRRRR"""),
    "alarm": draw("""
        .RR......RR.
        RRRR....RRRR
        RR.RRRRRR.RR
        ..RWWWWWWR..
        .RWWWGWWWWR.
        .RWWWGWWWWR.
        .RWWWGWWWWR.
        .RWWWGGGWWR.
        .RWWWWWWWWR.
        ..RWWWWWWR..
        ...RRRRRR...
        ..RR....RR.."""),
    "runbook": draw("""
        .CCCCCCCCCC.
        tCttttttttCt
        tttttttttttt
        ..CCCCCCCC..
        ..CMMMMMCC..
        ..CCCCCCCC..
        ..CMMMMCCC..
        ..CCCCCCCC..
        ..CMMMCRRC..
        ..CCCCCRRC..
        tttttttttttt
        tCttttttttCt
        .CCCCCCCCCC."""),
    "compass": draw("""
        ....YYYY....
        ..YYWWWWYY..
        .YWWWWWWWWY.
        .YWWWWWRRWY.
        YWWWWWRRRWWY
        YWWWWRRRWWWY
        YWWWGGGWWWWY
        YWWGGGWWWWWY
        .YWGGWWWWWY.
        .YWWWWWWWWY.
        ..YYWWWWYY..
        ....YYYY...."""),
    "crystal": draw("""
        ....vvvv....
        ..vvpvvvvv..
        .vppvvvvvvv.
        .vpvvvvLvvv.
        vvvvvvLvLvvv
        vvLvvLvvvLvv
        vLvLLvvvvvvv
        .Vvvvvvvvvv.
        .VVvvvvvvvV.
        ..VVVVVVVV..
        ..YYYYYYYY..
        .YYyyyyyyYY.
        .TTTTTTTTTT."""),
    "lava-lamp": draw("""
        ....gggg....
        ....gggg....
        ...PPPPPP...
        ...PPyyPP...
        ..PPPyyPPP..
        ..PPPPPPPP..
        ..PyyPPPPP..
        ..PyyyPPyP..
        .PPPyyPPPPP.
        .PPPPPPPPPP.
        .PyyyyyyyyP.
        ..gggggggg..
        ...gggggg...
        ..GGGGGGGG.."""),
    "server": draw("""
        GGGGGGGGGGGG
        GggggggggggG
        GgKKKKKgLgLG
        GggggggggggG
        GGGGGGGGGGGG
        GCCCCCCCgggG
        GCRCRCRCgYgG
        GCCCCCCCgggG
        GGGGGGGGGGGG
        GggggggggggG
        GgKKKKKgLgRG
        GggggggggggG
        GGGGGGGGGGGG
        .GG......GG."""),
    "gold-nine": draw("""
        ..YYYYYYYY..
        .YyyyyyyyyY.
        .YyyYYYYyyY.
        .YyyY..YyyY.
        .YyyYYYYyyY.
        .YYyyyyyyyY.
        ..YYYYYYyyY.
        .......YyyY.
        .YYYYYYyyyY.
        .YyyyyyyyY..
        .YYYYYYYY...
        MMMMMMMMMMMM
        MTTTTTTTTTTM"""),
    "bonfire": draw("""
        ......w.....
        ....wwwww...
        ......w.....
        ...Y..w..O..
        ..YY..w.OO..
        ..YOO.wOOY..
        .OOYOOwOYO..
        .OYYYOwYYOO.
        OOYyyYwyYYO.
        OOYyWywWyYOO
        .OYyWWWWyYO.
        ..OYYWWyYO..
        gCCgMMMgCCgg
        gggCCCggggCg"""),
    "sword": draw("""
        ..........bb
        .........bWb
        ........bWb.
        .......bWb..
        ......bWb...
        .....bWb....
        Y...bWb.....
        YY.bWb......
        .YYWb.......
        ..YYY.......
        .MTYYY......
        MTM..YY.....
        yM.........."""),
    "gold-yaml": draw("""
        yyyyyyyyy...
        yYYYYYYYyy..
        yYYYYYYYyyy.
        yYMMYMYYYYYy
        yYYYYYYYYYYy
        yYYYMMYMMYYy
        yYYYYYYYYYYy
        yYYYMMYMMMYy
        yYYYYYYYYYYy
        yYMMYYYLYYYy
        yYYYYYLYYYYy
        yYYYLLYYYYYy
        yyyyyyyyyyyy"""),
    "pager": draw("""
        KKKKKKKKKKKK
        KkkkkkkkkkkK
        KkLLLLLLLLkK
        KkLDLDDLDLkK
        KkLDLDLLDLkK
        KkLLLLLLLLkK
        KkkkkkkkkkkK
        KkRRkkYkYkkK
        KkRRkkkkkkkK
        KKKKKKKKKKKK"""),
    # The hero.
    "hero-hoodie": over(hero("G", "k", "K", "K", "k"), 1, 4, """
        ..k........k..
        .RR........RR.
        .RR........RR."""),
    "hero-hiviz": over(hero("O", "y", "N"), 1, 0, """
        ....######....
        ...#yyyyyy#...
        ..#yyYyyYyy#..
        ..#yyYyyYyy#..
        .#yyyyyyyyyy#.
        .############."""),
    "hero-santa": over(hero("R", "R", "R"), 1, 0, """
        ...#######....
        ..#RRRRRRR##..
        .#RRRRRRRRRR#.
        #WW#RRRRRRRR#.
        #WW#WWWWWWWW#.
        .##WWWWWWWWWW#"""),
    "hero-wizard": recolor(kenney(84), {"9b4ca3": "N", "d176d0": "y", "bd6c4a": "T"}),
    "hero-ninja": over(hero("K", "K", "K", "K", "K"), 2, 2, """
        ...KKKKKK...
        ..KKKKKKKK..
        .KKKKKKKKKK.
        .RRRRRRRRRR.
        .KKKKKKKKKK.
        .KSSSKKSSSK.
        .KKKKKKKKKK.
        ..KKKKKKKK.."""),
    "hero-astronaut": over(hero("W", "w", "w"), 1, 0, """
        ....######....
        ..##WWWWWW##..
        .#WWWWWWWWWW#.
        .#WWNNNNNNWW#.
        #WWNNbbNNNNWW#
        #WWNbNNNNNNWW#
        #WWNNNNNNNNWW#
        .#WWNNNNNNWW#.
        .#wWWWWWWWWw#.
        ..##wwwwww##.."""),
    "hero-viking": recolor(recolor(kenney(87), {LOCKS: "R"}, (4, 9, 12, 14)), {"52607c": "N", "eaa56c": "C", LOCKS: "t"}, (0, 0, 16, 8)),
    "hero-robot": over(hero("g", "w", "G"), 1, 0, """
        ......RR......
        ......gg......
        ..##########..
        .#wwwwwwwwww#.
        .#wKKKKKKKKw#.
        g#wKbbKKbbKw#g
        g#wKbbKKbbKw#g
        .#wKKKKKKKKw#.
        .#wwLwLwLwww#.
        ..##########.."""),
    "hero-knight": over(recolor(kenney(97), {SHIRT: "y", CUFFS: "Y", "52607c": "T", LOCKS: "R", "e19a65": "K", SKIN: "K", "262b44": "O"}), 6, 0, """
        RRRr
        .RRR
        ..RR"""),
    # The companion.
    "pet-bat-blue": bat("b", "B", "N"),
    "pet-slime": recolor(kenney(108), {"69ffd4": "p", "43e1b3": "P", "25956a": "V"}),
    "pet-ghost": recolor(kenney(121), {CUFFS: "b", SHIRT: "W"}),
    "pet-duck": draw("""
        ....yyyy....
        ...yyyyyy...
        ...yyKyyy...
        .OOyyyyyy...
        OOOyyyyyy...
        ...yyyyy...y
        ..yyyyyyyyyy
        .yyyyYYYyyyy
        .yyyyyYYYyy.
        .yyyyyyyyyy.
        ..YyyyyyyY.."""),
    "pet-crab": draw("""
        RR........RR
        R.RR....RR.R
        RRR......RRR
        .R..W..W..R.
        .RR.K..K.RR.
        ..RRRRRRRR..
        ..RrrRRRRR..
        .RRRRRRRRRR.
        R.RRRRRRRR.R
        R..R.RR.R..R
        ..R......R.."""),
    "pet-cloud": draw("""
        ....WWWW....
        ...WWWWWWW..
        .WWWWWWWWWW.
        WWWKWWWKWWWW
        WWWKWWWKWWWW
        WpWWWKWWWpWW
        wWWWWWWWWWWw
        .wwwwwwwwww.
        ............
        ..b...b...b.
        .b...b...b.."""),
    "pet-bee": draw("""
        ..bb..bb....
        .bWWbbWWb...
        .bWWbbWWb...
        ..bWbbWb....
        ..yyKKyyKK..
        .yyyKKyyKKy.
        yKyyKKyyKKyK
        yyyyKKyyKKyK
        .yyyKKyyKKy.
        ..yyKKyyKK.."""),
    "pet-mimic": kenney(92),
    "pet-dragon": draw("""
        .Y......Y...
        .YRR..RRY...
        ..RRRRRR..OO
        ..RyKRyK.OYO
        ..RRRRRR..O.
        OORRrrRR.RR.
        RORRYYRR.R..
        RRORYYRORRR.
        .RRRYYRRRR..
        ..RRYYRRR...
        ..RRRRRR....
        ..YY..YY...."""),
}


if __name__ == "__main__":
    sheet = Image.new("RGBA", (COLUMNS * 16, -(-len(TILES) // COLUMNS) * 16))
    for i, tile in enumerate(TILES.values()):
        sheet.paste(tile, (i % COLUMNS * 16, i // COLUMNS * 16))
    sheet.save(ASSETS / "collectibles.png", optimize=True)
    print(len(TILES), *TILES)
