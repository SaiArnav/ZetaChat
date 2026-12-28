from PIL import Image, ImageDraw, ImageFont
CW,CH=12,26
J='/usr/share/fonts/truetype/jetbrains-mono/JetBrainsMono-%s.ttf'
F={0:ImageFont.truetype(J%'Regular',20),1:ImageFont.truetype(J%'Bold',20)}
D=ImageFont.truetype('/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf',20)
def h(x): return ((x>>16)&255,(x>>8)&255,x&255)
def mix(a,b,t): return tuple(round(p+(q-p)*t) for p,q in zip(a,b))
class C:
    def __init__(s,w,hh,bg): s.W,s.H=w,hh; s.c=[[(' ',bg,bg,0) for _ in range(w)] for _ in range(hh)]; s.clip=None
    def ok(s,x,y): return 0<=x<s.W and 0<=y<s.H
    def fill(s,x,y,w,hh,bg):
        for j in range(y,y+hh):
            for i in range(x,x+w):
                if s.ok(i,j): s.c[j][i]=(' ',bg,bg,0)
    def t(s,x,y,txt,fg,b=0,bg=None,w=None):
        if w is not None and len(txt)>w: txt=txt[:w-1]+'…'
        for ch in txt:
            if s.ok(x,y): s.c[y][x]=(ch,fg,bg or s.c[y][x][2],b)
            x+=1
        return x
    def r(s,x,y,txt,fg,b=0,bg=None): s.t(x-len(txt),y,txt,fg,b,bg)
    def m(s,x,w,y,txt,fg,b=0,bg=None): s.t(x+(w-len(txt))//2,y,txt,fg,b,bg)
    def px(s,x,y,rows,pal):
        """pixels: 1 col x half row"""
        for py,row in enumerate(rows):
            for pxx,k in enumerate(row):
                if k in pal: s.dot(x+pxx,2*y+py,pal[k])
    def dot(s,x,py,col):
        y=py//2
        if not s.ok(x,y): return
        ch,fg,bg,b=s.c[y][x]
        top,bot=(fg,bg) if ch=='▀' else (bg,bg)
        if py%2: bot=col
        else: top=col
        s.c[y][x]=('▀',top,bot,0)
    def box(s,x,y,w,hh,col,title=None,tc=None):
        s.t(x,y,'╭'+'─'*(w-2)+'╮',col); s.t(x,y+hh-1,'╰'+'─'*(w-2)+'╯',col)
        for j in range(y+1,y+hh-1): s.t(x,j,'│',col); s.t(x+w-1,j,'│',col)
        if title: s.t(x+2,y,' '+title+' ',tc or col,1)
    def png(s):
        im=Image.new('RGB',(s.W*CW,s.H*CH)); d=ImageDraw.Draw(im)
        for y in range(s.H):
            for x in range(s.W):
                ch,fg,bg,b=s.c[y][x]; X,Y=x*CW,y*CH
                d.rectangle([X,Y,X+CW-1,Y+CH-1],fill=bg)
                if ch=='▀': d.rectangle([X,Y,X+CW-1,Y+CH//2-1],fill=fg)
        for y in range(s.H):
            for x in range(s.W):
                ch,fg,bg,b=s.c[y][x]; X,Y=x*CW,y*CH
                if ch in ' ▀': continue
                if ch=='▌': d.rectangle([X,Y,X+CW//2-1,Y+CH-1],fill=fg); continue
                if ch=='▄': d.rectangle([X,Y+CH//2,X+CW-1,Y+CH-1],fill=fg); continue
                if ch=='─': d.rectangle([X,Y+12,X+CW-1,Y+13],fill=fg); continue
                if ch=='│': d.rectangle([X+5,Y,X+6,Y+CH-1],fill=fg); continue
                if ch in '╭╮╰╯':
                    cx=X+CW-1 if ch in '╭╰' else X; dy=1 if ch in '╭╮' else -1
                    d.rectangle([X+5,Y+18,X+6,Y+CH-1] if dy>0 else [X+5,Y,X+6,Y+7],fill=fg)
                    bx=[X+5,Y+12,X+17,Y+24] if ch=='╭' else [X-6,Y+12,X+6,Y+24] if ch=='╮' else [X+5,Y+1,X+17,Y+13] if ch=='╰' else [X-6,Y+1,X+6,Y+13]
                    a={'╭':(180,270),'╮':(270,360),'╰':(90,180),'╯':(0,90)}[ch]
                    d.arc(bx,*a,fill=fg,width=2); continue
                f=D if ch in '✓♥☺▶●○◆◇▲▼⌕★⏸◦◐⌂' else F[b]
                d.text((X,Y+(3 if f is D else 0)),ch,font=f,fill=fg)
        return im
def wrap(t,w):
    out=['']
    for wd in t.split():
        if len(out[-1])+len(wd)+(1 if out[-1] else 0)<=w: out[-1]+=(' ' if out[-1] else '')+wd
        else: out.append(wd)
    return out
L={
'tg':"""...BBBBBB...
.BBBBBBBBBB.
.BBBBBBBBWB.
BBBBBBBWWWBB
BBBBBWWWWWBB
BBBWWWSSWWBB
BWWWWSSWWBBB
BBBWWSWWWBBB
BBBBSSWWWBBB
.BBBSBBWWBB.
.BBBBBBBBBB.
...BBBBBB...""",
'wa':"""...BBBBBB...
.BBBBBBBBBB.
.BBWWBBBBBB.
BBWWWBBBBBBB
BBWWBBBBBBBB
BBWWWBBBBBBB
BBBWWWBBWBBB
BBBBWWWWWWBB
.BBBBWWWWWB.
.BBBBBWWWBB.
BBBBBBBBBB..
BBB.BBBB....""",
'in':"""............
BBBBBBBBBBBB
WBBBBBBBBBBW
BWBBBBBBBBWB
BBWBBBBBBWBB
BBBWBBBBWBBB
BBBBWBBWBBBB
BBBBBWWBBBBB
BBBBBBBBBBBB
BBBBBBBBBBBB
BBBBBBBBBBBB
............""",
'lo':"""...BBBBBB...
.BBBBBBBBBB.
.BBWWWWWWBB.
BBWBBBBBBWBB
BWBBBBBBBBWB
BBBBWWWWBBBB
BBBWBBBBWBBB
BBBBBBBBBBBB
BBBBBWWBBBBB
.BBBBWWBBBB.
.BBBBBBBBBB.
...BBBBBB..."""}
S={
'tg':""".BBBBBB.
BBBBBBWB
BBBBWWWB
BBWWSWWB
BWWSWWBB
BBBSWWBB
BBBBBWBB
.BBBBBB.""",
'wa':""".BBBBBB.
BBWBBBBB
BWWBBBBB
BWWBBBBB
BBWWBWBB
BBBWWWWB
BBBBWWB.
BB.BB...""",
'in':"""BBBBBBBBBB
WBBBBBBBBW
BWBBBBBBWB
BBWBBBBWBB
BBBWBBWBBB
BBBBWWBBBB
BBBBBBBBBB
BBBBBBBBBB""",
'lo':"""..BBBBBBBB..
.BWWWWWWWWB.
BWWBBBBBBWWB
BBBBWWWWBBBB
BBBWWBBWWBBB
BBBBBBBBBBBB
.BBBBWWBBBB.
..BBBWWBBB.."""}
Z="""AAAAAAAAAAA.
AAAAAAAAAAAA
......LLLLL.
....LLLLL...
..LLLLL.....
.LLLLL......
AAAAAAAAAAAA
.AAAAAAAAAAA
.AAA........
.A.........."""
def logo(c,k,x,y,col,small=False):
    if small: x-={'in':1,'lo':2}.get(k,0)
    c.px(x,y,(S if small else L)[k].split('\n'),{'B':col,'W':(255,255,255),'S':mix(col,(255,255,255),.55)})
def zeta(c,x,y,col,T): c.px(x,y,Z.split('\n'),{'A':col,'L':mix(col,T['bg'],.35)})
# ---------------- penguins  K ink W white E eye O orange R scarf/hat H highlight
P={}
P['Pebble']=dict(idle="""..KKKKKKKKKK..
.KKKKKKKKKKKK.
.KKWWWKKWWWKK.
.KKWEWKKWEWKK.
.KKWWWOOWWWKK.
.RRRRRRRRRRRR.
KKRRWWWWWWWWKK
KKRRWWWWWWWWKK
KKWWWWWWWWWWKK
.KWWWWWWWWWWK.
.KKWWWWWWWWKK.
..OOO....OOO..""",wave="""KK..KKKKKKKKKK....
KK.KKKKKKKKKKKK...
KK.KKWWWKKWWWKK...
KKKKKWEWKKWEWKK...
.KKKKWWWOOWWWKK...
...RRRRROORRRRR...
...KRRWWWWWWWWKKK.
...KRRWWWWWWWWWKKK
...KWWWWWWWWWWK.KK
...KKWWWWWWWWKK...
....OOO....OOO....
..................""",mini=""".KKKKKKKK.
.KWWKKWWK.
.KWEOOEWK.
.RRRRRRRR.
KKWWWWWWKK
KKWWWWWWKK
.KWWWWWWK.
.OOO..OOO.""")
P['Ziggy']=dict(idle="""....RRRRRRR...
...RRRRRRRRR..
.KKSSSSSSSSKK.
.KWWWWWWWWWWK.
.KWEEWWWWEEWK.
.KWEEWOOWEEWK.
.KWWWWOOWWWWK.
KKKKWWWWWWKKKK
KKKWWWWWWWWKKK
K.KWWWWWWWWK.K
..KWWWWWWWWK..
..OOOO..OOOO..""",wave="""....RRRRRRR...
K..RRRRRRRRR.K
KKKSSSSSSSSKKK
KKWWWWWWWWWWKK
.KWEWWWWWWEWK.
.KWWEWOOWEWWK.
.KWWWWOOWWWWK.
.KKKWWWWWWKKK.
..KWWWWWWWWK..
..KWWWWWWWWK..
..OOOO..OOOO..
..............""",mini="""...RRRR...
.KSSSSSSK.
.KWWWWWWK.
.KEWOOWEK.
KKWWWWWWKK
KKWWWWWWKK
.KWWWWWWK.
.OOO..OOO.""")
P['Bloc']=dict(idle="""..KKKKKKKKKKKK..
..KKKKKKKKKKKK..
..KKEEKKKKEEKK..
..KKEEKOOKEEKK..
..KKKKOOOOKKKK..
KKKKWWWWWWWWKKKK
KKKWWWWWWWWWWKKK
...WWWWRRWWWW...
..KWWWWWWWWWWK..
..KKWWWWWWWWKK..
..OOO......OOO..""",wave="""KK..KKKKKKKKKK..KK
KK.KKKKKKKKKKKK.KK
KK.KEEKKKKKKEEK.KK
KKKKEEKKOOKKEEKKKK
.KKKKKKOOOOKKKKKK.
...KKWWWWWWWWKK...
...KWWWWWWWWWWK...
...KWWWWRRWWWWK...
...KWWWWWWWWWWK...
...OOO......OOO...
..................""",mini=""".KKKKKKKK.
.KEKKKKEK.
.KKKOOKKK.
KKWWWWWWKK
KKWWWWWWKK
.KWWRRWWK.
.KWWWWWWK.
.OO....OO.""")
P['Bloc']['idle']=P['Bloc']['idle'].replace('...WWWWRRWWWW...','..KWWWWRRWWWWK..')
SKY={0:dict(top=h(0x1f6f92),low=h(0x58b4cb),aur=h(0x74e0b8),snow=h(0xcfe9f3),shade=h(0x86b9cd),flake=h(0xe8f7fc)),
     1:dict(top=h(0x3a93b8),low=h(0x86cbdd),aur=h(0x9aedd0),snow=h(0xe4f4f9),shade=h(0xa3cddc),flake=h(0xffffff))}
INK=h(0x101a30)
def scene(c,x,y,w,hh,light,who=None,pose='idle',accent=h(0xff6f87),at=None,seed=3,aurora=True,snow_h=2,rnd=True):
    import random,math
    k=SKY[light]; r=random.Random(seed); H=hh*2
    img=[[None]*w for _ in range(H)]
    for j in range(H):
        for i in range(w):
            q=mix(k['top'],k['low'],min(1,j/(H-1)))
            if aurora and w>30:
                for n,(b,amp,ph,wid) in enumerate([(H*.22,H*.10,0,2.6),(H*.42,H*.12,1.7,1.8)]):
                    d=abs(j-(b+amp*math.sin(i/11+ph)+amp*.5*math.sin(i/5+ph)))
                    if d<wid: q=mix(q,k['aur'],(1-d/wid)*.55)
            img[j][i]=q
    g=[H-snow_h*2+(round(1.2*math.sin(i/9+seed)) if w>30 else 0) for i in range(w)]
    for i in range(w):
        for j in range(max(0,g[i]),H): img[j][i]=k['snow'] if j>g[i] or True else k['shade']
    for _ in range(w*H//26):
        i,j=r.randrange(w),r.randrange(H-snow_h*2-1)
        img[j][i]=k['flake']
    if who:
        rows=P[who][pose].split('\n'); pw=len(rows[0]); ph=len(rows)
        ox=(w-pw)//2 if at is None else at; oy=H-ph-(snow_h*2-3 if snow_h>1 else 1)
        if pose=='wave': pass
        base=oy+len(P[who]['idle' if pose!='mini' else 'mini'].split('\n'))
        for i in range(ox+1,ox+pw-1):
            for j in (base-1,base):
                if 0<=j<H and 0<=i<w: img[j][i]=k['shade']
        pal={'K':INK,'W':h(0xffffff),'E':INK,'O':h(0xff9a2e),'R':accent,'S':mix(accent,(255,255,255),.55)}
        if who=='Bloc': pal['E']=h(0xffffff)
        sol={(ox+a,oy+b) for b,row in enumerate(rows) for a,z in enumerate(row) if z!='.'}
        glow=mix(k['low'],(255,255,255),.55)
        for (a,b) in sol:
            for da,db in ((1,0),(-1,0),(0,-1)):
                p=(a+da,b+db)
                if p not in sol and 0<=p[0]<w and 0<=p[1]<base-1: img[p[1]][p[0]]=glow
        for b,row in enumerate(rows):
            for a,z in enumerate(row):
                if z!='.' and 0<=oy+b<H and 0<=ox+a<w: img[oy+b][ox+a]=pal[z]
    for j in range(H):
        for i in range(w):
            if rnd and (i in(0,w-1)) and (j in (0,H-1)): continue
            c.dot(x+i,2*y+j,img[j][i])
