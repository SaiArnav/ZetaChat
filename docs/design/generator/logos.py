from lib import *
im=Image.new('RGB',(66*CW,2*15*CH)); 
for l in (0,1):
    bg,tx,mu=(h(0xf3f7fa),h(0x14232f),h(0x4d6373)) if l else (h(0x0e1a24),h(0xe4eef5),h(0x8fa6b6)); c=C(66,15,bg)
    cols=[(0x9d97f2,0x37aee2,0x25c45f,0xf5b83d),(0x5a55b8,0x1b86c4,0x12894a,0xb87200)][l]
    for i,(k,n) in enumerate((('in','Inbox'),('tg','Telegram'),('wa','WhatsApp'),('lo','Local'))):
        x=3+i*16; logo(c,k,x,1,h(cols[i])); logo(c,k,x+2,8,h(cols[i]),True); c.t(x+2,13,n,tx,1)
    im.paste(c.png(),(0,l*15*CH))
im.save('logos.png')
