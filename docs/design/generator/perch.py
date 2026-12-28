"""The composer penguin: small sprites per state, on an ice chip that hugs it."""
from lib import *
BASE={
'pebble':[".KKKKKKKK.",".KWWKKWWK.",".KWEOOEWK.",".RRRRRRRR.","KKWWWWWWKK","KKWWWWWWKK",".KWWWWWWK.",".OOO..OOO."],
'ziggy':["..RRRRRR..",".KSSSSSSK.",".KWWWWWWK.",".KEWOOWEK.","KKWWWWWWKK","KKWWWWWWKK",".KWWWWWWK.",".OOO..OOO."],
'bloc':[".KKKKKKKK.",".KEKKKKEK.",".KKKOOKKK.","KKWWWWWWKK","KKWWWWWWKK",".KWWRRWWK.",".KWWWWWWK.",".OO....OO."]}
EYES={'pebble':([1,2],{'shut':[".KKKKKKKK.",".KSSOOSSK."],'squeak':[".KEWKKWEK.",".KWEOOEWK."],'wide':[".KWWKKWWK.",".KEWOOWEK."]}),
'ziggy':([2,3],{'shut':[".KWWWWWWK.",".KSSOOSSK."],'squeak':[".KEWWWWEK.",".KWEOOEWK."],'wide':[".KEWWWWEK.",".KEWOOWEK."]}),
'bloc':([1,2],{'shut':[".KKKKKKKK.",".KSKOOKSK."],'squeak':[".KEKKKKEK.",".KKOOOOKK."],'wide':[".KEEKKEEK.",".KKKOOKKK."]})}
SLIDE={'pebble':["..........KKKK..","..KKKKKKKRKWWKO.","KKKKKKKKKRKEWKOO","OOWWWWWWWRKKKK..",".OWWWWWWWR......"],
'ziggy':["..........KSRR..","..KKKKKKKKWWSRR.","KKKKKKKKKKWESRR.","OOWWWWWWWWWWOO..",".OWWWWWWWWK....."],
'bloc':["..........KKKK..","..KKKKKKKKKKKKO.","KKKKKKKKKKKEKKOO","OOWWWWRRWWKKKK..",".OWWWWWWWW......"]}
def eyes(who,k):
    r=list(BASE[who]); at,m=EYES[who]
    for i,row in zip(at,m[k]): r[i]=row
    return r
def frame(who,state,n):
    """rows, dx, dy (px, up is positive), marks [(cell dx, cell dy, char)]"""
    b=list(BASE[who])
    if state=='idle':
        q=n%8
        if q==5: b=eyes(who,'shut')
        if q in(2,3,6,7): b=[b[0]]+b[1:5]+b[6:]           # bob: one belly row less
        return b,0,0,[]
    if state=='typing':
        s=-1 if n%2 else 1
        feet=b[7]; f=(feet[:5]+'.....') if n%2 else ('.....'+feet[5:])
        up=[r for r in b[:7]]
        return up+[f],s,0,[]
    if state=='message':
        f=[r+'..' for r in b]
        if n%2: # flipper up
            k=[('KK',0),('KK',1),('K.',2)]
            for t,i in k: f[i]=f[i][:9]+('K' if i==2 else '.')+t if i<2 else f[i][:9]+'KK.'
            f[3]=f[3][:9]+'K..'
            for i in(4,5): 
                if f[i][9]=='K': f[i]=f[i][:9]+'...'
        return f,1,2 if n%2 else 0,[]
    if state=='sleep':
        f=eyes(who,'shut'); f=f[:5]+f[7:]
        return f,-2,0,[(4,0 if n%4<2 else 1,'z'),(6,0 if n%4>1 else 1,'Z')]
    if state=='offline': return eyes(who,'wide'),(-1 if n%2 else 1),0,[]
    if state=='sent':
        return SLIDE[who],[-6,-3,0,3,5,2][n%6],0,[]
    if state=='poke':
        f=eyes(who,'squeak'); 
        if n%2==0: f=f[:4]+f[6:]
        return f,0,2 if n%2 else 0,[]
W,H=18,6
INSET=[5,3,2,1,1,0,0,0,0,0,0,1]
def perch(c,x,y,light,who,state,n,accent,mono=False):
    k=SKY[light]; cold=state=='offline'
    top,low=(mix(k['top'],h(0x5b6b7a),.5),mix(k['low'],h(0x9aa8b3),.5)) if cold else (k['top'],k['low'])
    pic={}
    for j in range(12):
        for i in range(INSET[j],W-INSET[j]):
            pic[i,j]=k['snow'] if j>=10 else mix(top,low,j/9)
    rows,dx,dy,marks=frame(who,state,n)
    ox=(W-10)//2+dx if len(rows[0])<14 else (W-16)//2+dx
    oy=11-len(rows)-dy
    for i in range(max(0,ox+1),min(W,ox+len(rows[0])-1)):
        if (i,10) in pic: pic[i,10]=k['shade']
        if (i,11) in pic and dy==0: pic[i,11]=k['shade']
    pal={'K':INK,'W':h(0xffffff),'E':h(0xffffff) if who=='bloc' else INK,'O':h(0xff9a2e),'R':accent,'S':mix(accent,(255,255,255),.55) if who=='ziggy' else h(0x7f93a8)}
    sol={(ox+a,oy+b):z for b,r in enumerate(rows) for a,z in enumerate(r) if z!='.'}
    for (a,b) in sol:
        for d in((1,0),(-1,0),(0,-1)):
            p=(a+d[0],b+d[1])
            if p in pic and p not in sol and p[1]<10: pic[p]=mix(low,(255,255,255),.55)
    for p,z in sol.items():
        if 0<=p[0]<W and 0<=p[1]<12: pic[p]=pal[z]
    if who=='ziggy' and state in('sleep','idle','typing','message','offline','poke'): pass
    for (i,j),col in pic.items(): c.dot(x+i,2*y+j,col)
    for mx,my,ch in marks: c.t(x+8+mx,y+my,ch,(255,255,255),1)
def bubble(c,x,y,txt,light=0):
    """ends at column x, tail towards the penguin"""
    p,q=(INK,(255,255,255)) if light else ((255,255,255),INK)
    w=len(txt)+2; c.fill(x-w-1,y,w,1,p); c.t(x-w,y,txt,q,1); c.t(x-1,y,'▌',p)
SAY={'message':'3 new','offline':'offline','sent':'sent to Leo!','poke':'squeak!'}
ASCII=[('idle',["  .--.  "," ( o>o) "," /(  )\\ ","  ^^ ^^ "]),('blink',["  .--.  "," ( ->-) "," /(  )\\ ","  ^^ ^^ "]),('new message',["  .--. /"," ( ^>^)/"," /(  )  ","  ^^ ^^ "]),('asleep',["     z Z","  .--.  "," ( ->-) ","  (__)  "]),('offline',["  .--.  ","~( o>o)~"," /(  )\\ ","  ^^ ^^ "]),('queued sent',["        ","  ____  "," /____o> ","~~~~~~~ "])]
