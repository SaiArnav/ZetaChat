import ui
from ui import *
import sys
chat=[('Aurora',a_chat,(50,26,70,8)),('Ledger',b_chat,(43,25,77,8)),('Frame',c_chat,(40,25,80,9))]
g=24
def shot(state,n,who='pebble'):
    ui.PET.update(who=who,state=state,n=n); out=[]
    for nm,f,(x,y,w,hh) in chat:
        for l in(0,1): out.append(f(l).crop(((120-80)*CW,25*CH,120*CW,34*CH)))
    return out
# 1. all three themes, full chat, dark and light
ui.PET.update(who='pebble',state='message',n=1)
w,hh=120*CW,35*CH
im=Image.new('RGB',(2*w+3*g,3*hh+4*g),(120,130,138))
for i,(nm,f,_) in enumerate(chat):
    for l in(0,1): im.paste(f(l),(g+l*(w+g),g+i*(hh+g)))
im.quantize(220,dither=0).save('pet-in-chat.png',optimize=True)
# 2. every state, every penguin
names=[('idle','idle',0),('idle','bob',2),('idle','blink',5),('typing','you type',0),('typing','',1),('message','new message',1),('sleep','asleep',0),('offline','offline',0),('sent','queued sent',2),('poke','poked',1)]
ims=[]
for l in(0,1):
    T=A[l]; c=C(3+len(names)*20,24,T['raise_'])
    for r,who in enumerate(('pebble','ziggy','bloc')):
        for i,(s,lab,n) in enumerate(names):
            perch(c,2+i*20,1+r*7,l,who,s,n,T['ac'])
            if r==2: c.t(2+i*20,22,lab,T['mu'])
        
    ims.append(c.png())
c=C(3+len(names)*20,8,(0,0,0)); c.t(2,0,'no colour, or ASCII icons',(200,200,200),1)
for i,(n_,rows) in enumerate(ASCII):
    for j,r in enumerate(rows): c.t(3+i*20,2+j,r,(230,230,230))
    c.t(2+i*20,7,n_,(150,150,150))
ims.append(c.png())
im=Image.new('RGB',(ims[0].width,sum(i.height for i in ims))); y=0
for i in ims: im.paste(i,(0,y)); y+=i.height
im.save('pet-states.png',optimize=True)
# 3. animation: composer in all six variants
seq=[('idle',9,300),('typing',10,170),('message',8,220),('sleep',8,450),('offline',10,130),('sent',6,200),('poke',6,220)]
lab={'idle':'idle: bobs and blinks','typing':'you type: waddles faster','message':'new message: hops and waves','sleep':'long idle: asleep','offline':'offline: shivers','sent':'queued message sent: belly slide','poke':'clicked: squeaks'}
fr=[];du=[]; font=F[1]
for s,cnt,ms in seq:
    for n in range(cnt):
        o=shot(s,n); w,hh=o[0].size
        im=Image.new('RGB',(2*w+3*g,3*hh+4*g+40),(96,106,114)); ImageDraw.Draw(im).text((g,14),lab[s],font=font,fill=(255,255,255))
        for i,q in enumerate(o): im.paste(q,(g+(i%2)*(w+g),40+g+(i//2)*(hh+g)))
        fr.append(im.resize((im.width*3//5,im.height*3//5),Image.LANCZOS)); du.append(ms)
fr[0].save('pet-composer.gif',save_all=True,append_images=fr[1:],duration=du,loop=0,optimize=True)
fr[21].save('gifcheck.png')
