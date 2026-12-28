from lib import *
from perch import *
PET=dict(who='pebble',state='message',n=1)
def pet(c,x,y,l,T):
    perch(c,x,y,l,PET['who'],PET['state'],PET['n'],T['ac'])
    s=SAY.get(PET['state'])
    if s: bubble(c,x+3,y,s,l)
def TH(**k): return {a:h(b) for a,b in k.items()}
A={0:TH(bg=0x0e1a24,surf=0x142430,raise_=0x1c3040,sel=0x2a4a60,bar=0x0a141c,tx=0xe4eef5,mu=0x8fa6b6,fa=0x55697a,ac=0xff8fa3,on=0x10202b,good=0x5fd08c,warn=0xf0b849,link=0x7cc4ff,tg=0x37aee2,wa=0x25c45f,lo=0xf5b83d,mine=0x1f4a63,their=0x1b2f3d,**{'in':0x9d97f2}),
   1:TH(bg=0xf3f7fa,surf=0xe3ebf1,raise_=0xffffff,sel=0xc0d6e5,bar=0xd0dde6,tx=0x14232f,mu=0x4d6373,fa=0x8ea1b0,ac=0xc92f55,on=0xffffff,good=0x0f7a48,warn=0x8f5a00,link=0x0b62b0,tg=0x1b86c4,wa=0x12894a,lo=0xb87200,mine=0xcfe6f3,their=0xffffff,**{'in':0x5a55b8})}
B={0:TH(bg=0x191521,surf=0x191521,raise_=0x241e2f,sel=0x3a3050,bar=0x191521,tx=0xeee9f5,mu=0xa598b8,fa=0x5b5070,ac=0xf7c35c,on=0x241a05,good=0x7fd49a,warn=0xf7c35c,link=0x9cc4ff,tg=0x4bb4e6,wa=0x37cc70,lo=0xf0a13a,mine=0x241e2f,their=0x191521,**{'in':0xb9a5ff}),
   1:TH(bg=0xf7f4fb,surf=0xf7f4fb,raise_=0xebe5f4,sel=0xdad0ec,bar=0xf7f4fb,tx=0x241c33,mu=0x67597d,fa=0xb5a9c8,ac=0x8a5200,on=0xffffff,good=0x18713c,warn=0x8a5200,link=0x2358b8,tg=0x1878b4,wa=0x14803f,lo=0xa65f00,mine=0xebe5f4,their=0xf7f4fb,**{'in':0x6a48c8})}
G={0:TH(bg=0x0d1f1e,surf=0x0d1f1e,raise_=0x16302e,sel=0x1f4643,bar=0x0d1f1e,tx=0xe3f3ef,mu=0x8db3ab,fa=0x3f6660,ac=0x6ee7b7,on=0x06281c,good=0x6ee7b7,warn=0xf2bf5b,link=0x8fd0ff,tg=0x37aee2,wa=0x2fd06a,lo=0xf5b83d,mine=0x1c4f47,their=0x1a3532,**{'in':0xa9a3f5}),
   1:TH(bg=0xf1f8f5,surf=0xf1f8f5,raise_=0xe2efea,sel=0xc9e4da,bar=0xf1f8f5,tx=0x10302a,mu=0x4b6f66,fa=0x9dbdb3,ac=0x0a7a55,on=0xffffff,good=0x0a7a55,warn=0x8f5a00,link=0x0b62b0,tg=0x1b86c4,wa=0x12894a,lo=0xb87200,mine=0xc3e6d8,their=0xffffff,**{'in':0x5a55b8})}
AV=[0x4a7fc4,0x1f8f83,0xa45fa8,0xc0643a,0x68853a,0x6c70cc,0xb84a70,0x3a8cac]
chats=[('Weekend trek','wa','Tomas: train leaves 7:40','19:42',3,'@','WT',1),('Asha Raman','tg','typing…','19:38',2,'','AR',0),
('Mum','wa','✓✓ Photo','18:55',0,'','M',6),('Nearby room','lo','Leo: anyone got a charger?','18:20',5,'','NR',3),('Dev Kapoor','tg','✓ Sent you the draft','17:04',0,'','DK',5),
('Design crit','tg','Mina: Voice note 0:42','16:31',0,'mute','DC',2),('Leo','lo','◦ Queued: see you at 6','15:12',0,'','L',7),('Priya N','wa','File: lease-final.pdf','Sun',0,'','PN',4),
('Book club','wa','You: chapter 9 by Friday','Sat',0,'mute','BC',6),('Flat 4B','tg','Boiler is fixed now','Fri',0,'','F4',1),('Sam Ortiz','tg','✓✓ Thank you!','Fri',0,'','SO',3)]
PN={'tg':'tg','wa':'wa','lo':'lan'}
info={'in':('Inbox','10 unread','3 chats need a reply'),'tg':('Telegram','2 unread','Connected as Nila'),'wa':('WhatsApp','3 unread','Connected as Nila'),'lo':('Local','5 unread','2 people nearby')}
msgs=[('sep','Today'),
('Mina','Route is up: www.example.org/ridge-loop','18:51',dict(link=1,like='♥ 3')),
('Mina','12 km, mostly shade','18:51',{}),
('me','I can bring the stove and coffee','18:58',dict(tick='✓✓')),
('Tomas','','19:20',dict(photo=('ridge.jpg','4032 x 3024'))),
('new','3 new messages'),
('Tomas','Then I am bringing cake','19:39',dict(quote=('You','I can bring the stove and coffee'))),
('Mina','@Nila can you book the train seats?','19:41',dict(men=1)),
('Tomas','train leaves 7:40','19:42',{})]
def photo(c,x,y,w,hh,l):
    import math
    k=SKY[l]
    for j in range(hh*2):
        for i in range(w):
            q=mix(h(0xf6b27a),h(0x7fb7d8),1-j/(hh*2))
            if j>hh*2*.75-abs(((i*1.0)%16)-8)*.55: q=h(0x4c6f7d)
            if j>hh*2*.95-abs(((i+5)%13)-6)*.6: q=h(0x274a45)
            c.dot(x+i,y*2+j,q)
def rich(c,x,y,s,T,col,b=0):
    for wd in s.split(' '):
        x=c.t(x,y,wd+' ',T['link'] if '.org' in wd else T['ac'] if wd[0:1]=='@' else col,1 if wd[0:1]=='@' else b)
def conns(c,x,y,T,pre='●'):
    for k,n in (('lo','Local'),('wa','WhatsApp'),('tg','Telegram')):
        c.r(x,y,n,T['mu']); x-=len(n)+1; c.t(x-1,y,pre,T[k]); x-=4
def keys(c,x,y,T,ks):
    for a,b in ks: x=c.t(x,y,a,T['ac'],1); x=c.t(x+1,y,b,T['mu'])+3
def avatar(c,x,y,i,ini,T):
    col=h(AV[i]); c.fill(x,y,4,2,col); c.t(x,y,ini.center(4),(255,255,255),1)
def badge(c,x,y,n,T): s=' %s '%n; c.t(x-len(s),y,s,T['on'],1,T['ac'])
# ---------- A Floe
def a_bar(c,T):
    c.fill(0,0,120,1,T['bar']); c.t(2,0,'ZetaChat',T['ac'],1); c.t(12,0,'10 unread',T['tx']); conns(c,118,0,T)
def a_home(l):
    T=A[l]; c=C(120,35,T['bg']); a_bar(c,T)
    zeta(c,3,2,T['ac'],T); c.t(18,3,'Good evening, Nila',T['tx'],1); c.t(18,4,'10 unread in 3 chats. 1 message is waiting for Leo to come back.',T['mu'])
    for i,k in enumerate(('in','tg','wa','lo')):
        x=3+i*29; w=27; sel=i==0; c.fill(x,8,w,11,T['sel'] if sel else T['surf'])
        if sel:
            for j in range(8,19): c.t(x,j,'▌',T['ac'])
        logo(c,k,x+2,9,T[k]); n,u,s=info[k]
        c.r(x+w-2,9,str(i+1),T['tx'] if sel else T['fa'],1)
        c.t(x+16,11,u.split()[0],T['tx'],1); c.t(x+16,12,'unread',T['mu'])
        c.t(x+2,16,n,T['tx'],1); c.t(x+2,17,s,T['mu'])
    c.t(3,20,'Pick up where you left off',T['tx'],1)
    for i in range(3):
        n,p,pv,t,u,f,ini,av=chats[i]; x=3+i*39; c.fill(x,22,36,2,T['bg']); avatar(c,x,22,av,ini,T)
        c.t(x+5,22,n,T['tx'],1); c.t(x+6+len(n),22,PN[p],T[p]); c.t(x+5,23,pv,T['good'] if 'typ' in pv else T['mu'],w=29)
    scene(c,0,25,120,9,l,'Pebble','idle',T['ac'],at=90,seed=4,snow_h=2,rnd=False)
    c.fill(72,27,15,1,(255,255,255)); c.t(73,27,'3 new for you',INK)
    c.fill(0,34,120,1,T['bar']); keys(c,2,34,T,[('1-4','open'),('arrows','move'),('ctrl+k','commands'),('ctrl+f','search'),(',','settings'),('?','help'),('q','quit')])
    return c.png()
def a_chat(l):
    T=A[l]; c=C(120,35,T['bg']); a_bar(c,T)
    c.fill(0,1,12,33,T['bar'])
    for i,k in enumerate(('in','tg','wa','lo')):
        y=2+i*6
        if i==0: c.fill(0,y-1,12,6,T['surf'])
        logo(c,k,2,y,T[k],True); u=info[k][1].split()[0]; c.m(0,12,y+4,u+' new',T['tx'] if i==0 else T['mu'])
    c.fill(12,1,38,33,T['surf']); c.t(14,1,'Inbox',T['tx'],1); c.r(48,1,'All  Unread  Groups',T['mu'])
    for i,(n,p,pv,t,u,f,ini,av) in enumerate(chats[:10]):
        y=3+i*3
        if i==0: c.fill(12,y,38,2,T['sel']); c.t(12,y,'▌',T['ac']); c.t(12,y+1,'▌',T['ac'])
        avatar(c,14,y,av,ini,T); x=c.t(19,y,n,T['tx'],1); x=c.t(x+1,y,PN[p],T[p])
        if f=='mute': c.t(x+1,y,'muted',T['fa'])
        c.r(48,y,t,T['ac'] if u else T['mu']); c.t(19,y+1,pv,T['good'] if 'typ' in pv else T['warn'] if 'Queued' in pv else T['mu'],w=25)
        if u: badge(c,48,y+1,u,T)
    X=52; c.fill(50,1,70,2,T['raise_']); c.t(X,1,'Weekend trek',T['tx'],1); c.t(X,2,'6 members, Mina is online',T['mu']); c.r(118,1,'WhatsApp',T['wa']); c.r(118,2,'i info',T['mu'])
    y=3; last=None
    for m in msgs:
        if m[1]=='12 km, mostly shade': continue
        if m[0]=='sep': c.m(50,70,y,m[1],T['mu']); y+=2; last=None; continue
        if m[0]=='new': y+=1; c.t(X,y,'─'*66,T['ac']); c.m(50,70,y,' '+m[1]+' ',T['ac'],1); y+=2; last=None; continue
        who,s,t,o=m; me=who=='me'; bg=T['mine'] if me else T['their']; 
        w=max(len(s),len(o.get('quote',('',''))[1])+2, 27 if 'photo' in o else 0)+4+7; 
        if who!=last and last is not None: y+=1
        x=117-w if me else X+2
        hh=(1 if (who!=last and not me) else 0)+(2 if 'quote' in o else 0)+(4 if 'photo' in o else 0)+(1 if s else 0)
        c.fill(x,y,w,hh,bg)
        if not me:
            for j in range(hh): c.t(X,y+j,'▌',h(0xd98adf if who=='Mina' else 0x4bb5a8) if not l else h(0x9a4f9e if who=='Mina' else 0x0f7f73))
        if who!=last and not me: c.t(x+1,y,who,h(0xe3a5e8 if who=='Mina' else 0x6fd0c4) if not l else h(0x8a3f8e if who=='Mina' else 0x0b6a60),1); y+=1
        if 'quote' in o: c.t(x+1,y,'│ '+o['quote'][0],T['ac'],1); c.t(x+1,y+1,'│',T['ac']); c.t(x+3,y+1,o['quote'][1],T['mu']); y+=2
        if 'photo' in o: photo(c,x+1,y,18,4,l); c.t(x+21,y,'Photo',T['tx'],1); c.t(x+21,y+1,o['photo'][0],T['mu']); c.t(x+21,y+2,'enter opens',T['mu']); y+=4 if s else 3
        rich(c,x+1,y,s,T,T['tx']); 
        c.r(x+w-1,y,t+(' '+o['tick'] if 'tick' in o else ''),T['link'] if 'tick' in o else T['mu'])
        if 'like' in o: c.t(x+w+1,y,o['like'],T['ac'],1)
        y+=1; last=who
    for j in range(4,28): c.t(119,j,'│',T['raise_'])
    for j in range(20,28): c.t(119,j,'│',T['mu'])
    c.t(X,28,'Mina is typing…',T['mu'])
    c.fill(50,29,70,5,T['raise_']); c.t(X,29,'Replying to Mina',T['ac'],1); c.t(X+18,29,'can you book the seats?',T['mu'])
    c.t(X,30,'On it, six seats by the window :cof',T['tx']); c.t(X+35,30,' ',T['tx'],0,T['ac'])
    c.t(X,33,'tickets.png attached',T['good']); c.r(98,33,'35',T['mu'])
    pet(c,101,28,l,T)
    c.fill(0,34,120,1,T['bar']); keys(c,2,34,T,[('enter','send'),('alt+enter','new line'),('up','pick a message'),('ctrl+o','attach'),('esc','back'),('?','help')])
    return c.png()
# ---------- B Ledger
def b_top(c,T,s): c.t(2,0,'ZetaChat',T['ac'],1); c.t(12,0,s,T['mu']); conns(c,118,0,T); c.t(0,1,'─'*120,T['fa'])
def b_home(l):
    T=B[l]; c=C(120,35,T['bg']); b_top(c,T,'10 unread')
    for i,k in enumerate(('in','tg','wa','lo')):
        y=2+i*5; 
        if i==0: c.fill(0,y,120,4,T['sel'])
        c.t(2,y+1,str(i+1),T['ac'],1); logo(c,k,6,y,T[k],True); n,u,s=info[k]
        c.t(18,y+1,n,T['tx'],1); c.t(18,y+2,s,T['mu']); c.t(44,y+1,u,T['ac'],1)
        cs=[q for q in chats if (k=='in' or q[1]==k)][:2]
        for j,q in enumerate(cs): c.t(60,y+1+j,q[0],T['tx'],w=16); c.t(77,y+1+j,q[2],T['mu'],w=32); c.r(118,y+1+j,q[3],T['mu'])
        c.t(0,y+4,'─'*120,T['fa'])
    c.t(2,23,'Waiting to send',T['tx'],1); c.t(2,25,'Leo',T['tx'],1); c.t(14,25,'see you at 6',T['mu']); c.t(34,25,'sends when Leo is nearby',T['warn'])
    c.t(2,28,'Today',T['tx'],1); c.t(2,30,'31 messages in, 12 out',T['mu']); c.t(2,31,'2 people joined the Nearby room',T['mu'])
    scene(c,80,23,38,10,l,'Pebble','idle',T['ac'],seed=4,snow_h=2)
    c.t(0,33,'─'*120,T['fa']); keys(c,2,34,T,[('1-4','open'),('arrows','move'),('ctrl+k','commands'),('ctrl+f','search'),(',','settings'),('?','help'),('q','quit')])
    return c.png()
more=[('Hostel Lena','wa','Two beds are free','Thu',0,'','HL',2),('Ravi','tg','✓✓ See you there','Thu',0,'','R',0),('Climbing','wa','Mina: Tuesday at 7?','Wed',0,'mute','C',4),('Uncle Ben','tg','Voice note 1:10','Tue',0,'','UB',7)]
def b_chat(l):
    T=B[l]; c=C(120,35,T['bg']); b_top(c,T,'Inbox, 10 unread')
    for j in range(2,33): c.t(42,j,'│',T['fa'])
    for i,(n,p,pv,t,u,f,ini,av) in enumerate(chats+more):
        y=2+i*2
        if i==0: c.fill(0,y,42,2,T['sel'])
        c.t(1,y,str(u) if u else ' ',T['ac'],1); x=c.t(4,y,n,T['tx'],1 if u or i==0 else 0); c.t(x+1,y,'muted' if f=='mute' else '',T['fa']); c.r(33,y,PN[p],T[p]); c.r(41,y,t,T['mu'])
        c.t(4,y+1,pv,T['good'] if 'typ' in pv else T['warn'] if 'Queued' in pv else T['mu'],w=36)
    c.t(44,2,'Weekend trek',T['tx'],1); c.t(58,2,'WhatsApp group, 6 members, Mina is online',T['mu']); c.t(43,3,'─'*77,T['fa'])
    y=4; last=None
    for m in msgs:
        if m[0]=='sep': c.t(44,y,m[1],T['mu'],1); y+=1; continue
        if m[0]=='new': c.t(43,y,'─'*77,T['ac']); c.t(43,y,' '+m[1]+' ',T['ac'],1); y+=1; last=None; continue
        who,s,t,o=m
        if last and who!=last: y+=1
        c.t(44,y,t,T['fa'] if not l else T['mu']); nm='You' if who=='me' else who
        if who!=last: c.r(58,y,nm,T['ac'] if who=='me' else T['tg'] if who=='Mina' else T['wa'],1)
        c.t(60,y,'│',T['fa'])
        if 'quote' in o: c.t(62,y,'You: '+o['quote'][1],T['mu']); y+=1; c.t(60,y,'│',T['fa'])
        if 'photo' in o:
            c.t(62,y,'Photo',T['tx'],1); c.t(68,y,'ridge.jpg, 4032 x 3024',T['mu']); 
            photo(c,62,y+1,20,4,l); [c.t(60,y+j,'│',T['fa']) for j in range(5)]; y+=4
        rich(c,62,y,s,T,T['tx'])
        if 'like' in o: c.t(63+len(s),y,o['like'],T['ac'],1)
        if 'tick' in o: c.r(118,y,'read '+o['tick'],T['link'])
        y+=1; last=who
    c.t(44,27,'Mina is typing…',T['mu']); c.t(43,28,'─'*77,T['fa']); c.t(44,29,'Reply to Mina',T['ac'],1); c.t(59,29,'can you book the train seats?',T['mu'])
    c.r(58,30,'You',T['ac'],1); c.t(62,30,'On it, six seats by the window :cof',T['tx']); c.t(97,30,' ',T['tx'],0,T['ac']); c.t(62,32,'tickets.png attached',T['good'])
    for j in (30,31,32): c.t(60,j,'│',T['fa'])
    pet(c,101,27,l,T)
    c.t(0,33,'─'*120,T['fa']); keys(c,2,34,T,[('enter','send'),('alt+enter','new line'),('up','pick a message'),('ctrl+o','attach'),('esc','back'),('?','help')])
    return c.png()
# ---------- C Igloo
def c_home(l):
    T=G[l]; c=C(120,35,T['bg']); zeta(c,54,1,T['ac'],T); c.m(0,120,7,'ZetaChat',T['tx'],1); c.m(0,120,8,'10 unread in 3 chats',T['mu'])
    for i,k in enumerate(('in','tg','wa','lo')):
        x=4+i*28; n,u,s=info[k]; sel=i==0
        if sel: c.fill(x+1,11,25,11,T['raise_'])
        c.box(x,10,27,13,T['ac'] if sel else T['fa'],'%d %s'%(i+1,n),T['tx']); logo(c,k,x+8,12,T[k]); c.m(x,27,19,u,T['ac'],1); c.m(x,27,20,s,T['mu'])
    c.box(4,24,74,9,T['fa'],'Recent',T['tx'])
    for i in range(3):
        n,p,pv,t,u,f,ini,av=chats[i]; y=25+i*2+(i>0)*0; c.t(6,y+0,ini.rjust(2),h(AV[av]) if l else mix(h(AV[av]),(255,255,255),.35),1); c.t(10,y,n,T['tx'],1); c.t(26,y,PN[p],T[p]); c.t(31,y,pv,T['good'] if 'typ' in pv else T['mu'],w=30); c.r(70,y,t,T['mu']); 
        if u: badge(c,76,y,u,T)
    c.box(79,24,37,9,T['fa'],'Pebble',T['tx']); scene(c,80,25,35,7,l,'Pebble','idle',T['ac'],seed=4,snow_h=1,rnd=False)
    keys(c,4,34,T,[('1-4','open'),('arrows','move'),('ctrl+k','commands'),('ctrl+f','search'),(',','settings'),('?','help'),('q','quit')])
    return c.png()
def c_chat(l):
    T=G[l]; c=C(120,35,T['bg']); c.t(2,0,'ZetaChat',T['ac'],1); c.t(12,0,'10 unread',T['mu']); conns(c,118,0,T)
    c.box(0,1,40,33,T['fa'],'Inbox',T['tx'])
    for i,(n,p,pv,t,u,f,ini,av) in enumerate(chats[:10]):
        y=3+i*3
        if i==0: c.fill(1,y,38,2,T['sel'])
        avatar(c,2,y,av,ini,T); x=c.t(7,y,n,T['tx'],1); c.t(x+1,y,PN[p],T[p]); c.r(38,y,t,T['mu']); c.t(7,y+1,pv,T['good'] if 'typ' in pv else T['warn'] if 'Queued' in pv else T['mu'],w=26)
        if u: badge(c,38,y+1,u,T)
    c.box(40,1,80,26,T['ac'],'Weekend trek',T['tx']); c.r(117,1,' 6 members, Mina is online ',T['mu'])
    y=2; last=None
    for m in msgs[1:]:
        if m[0]=='new': c.m(40,80,y,'3 new messages',T['ac'],1); y+=1; last=None; continue
        if m[1]=='12 km, mostly shade': continue
        who,s,t,o=m; me=who=='me'; col=T['ac'] if me else T['fa'] if not l else T['mu']
        body=([('│ '+o['quote'][1],T['mu'])] if 'quote' in o else [])+([('p',0)]*3 if 'photo' in o else [])+([(s,T['tx'])] if s else [])
        w=max([len(b[0]) for b in body]+[26 if 'photo' in o else 14])+4; hh=len(body)+2; x=118-w if me else 42
        if y+hh>26: break
        c.box(x,y,w,hh,col,None if me else who,T['tg'] if who=='Mina' else T['wa'])
        if 'photo' in o: photo(c,x+2,y+1,14,3,l); c.t(x+17,y+1,'ridge.jpg',T['mu'])
        for j,b in enumerate(body):
            if b[0]!='p': rich(c,x+2,y+1+j,b[0],T,b[1])
        tt=' '+t+(' '+o['tick'] if me else '')+' '; c.r(x+w-1,y+hh-1,tt,T['mu'])
        if 'like' in o: c.t(x+2,y+hh-1,' '+o['like']+' ',T['ac'],1)
        y+=hh; last=who
    c.t(42,27,'Mina is typing…',T['mu'])
    c.box(40,28,80,6,T['ac'],'Reply to Mina',T['tx']); c.t(42,29,'On it, six seats by the window :cof',T['tx']); c.t(77,29,' ',T['tx'],0,T['ac']); c.t(42,32,'tickets.png attached',T['good']); c.r(98,32,'35',T['mu'])
    pet(c,100,27,l,T)
    keys(c,2,34,T,[('enter','send'),('alt+enter','new line'),('up','pick a message'),('ctrl+o','attach'),('esc','back'),('?','help')])
    return c.png()
def sheet(name,ho,ch):
    ims=[ho(0),ho(1),ch(0),ch(1)]; w,hh=ims[0].size; g=30
    im=Image.new('RGB',(2*w+3*g,2*hh+3*g),(120,130,138))
    for i,m in enumerate(ims): im.paste(m,(g+(i%2)*(w+g),g+(i//2)*(hh+g))); m.save(f'{name}-{["home-dark","home-light","chat-dark","chat-light"][i]}.png')
    im.quantize(200,dither=0).save(f'{name}.png',optimize=True)
if __name__=='__main__': sheet('ui-1-aurora',a_home,a_chat); sheet('ui-2-ledger',b_home,b_chat); sheet('ui-3-frame',c_home,c_chat)
