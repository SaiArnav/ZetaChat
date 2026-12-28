from lib import *
desc={'Pebble':('Round eyes, knotted scarf, flippers resting','Curious and a little clumsy'),
 'Ziggy':('White face, knit beanie, flippers out','Eager, first to the door'),
 'Bloc':('Widest and squarest, dark hood, badge on belly','Deadpan and loyal')}
def sheet(light):
    bg,tx,mu=(h(0xf3f7fa),h(0x14232f),h(0x4d6373)) if light else (h(0x0e1a24),h(0xe4eef5),h(0x8fa6b6))
    c=C(112,30,bg); c.t(2,1,'Penguins at real size, '+('light' if light else 'dark')+' theme',tx,1)
    for i,n in enumerate(P):
        x=2+i*37; ac=[h(0xff5f7e),h(0xff5f7e),h(0xff5f7e)][i]
        c.t(x,3,'%d  %s'%(i+1,n),tx,1)
        scene(c,x,5,34,9,light,n,'idle',ac,seed=i+2,snow_h=2)
        c.t(x,14,'idle',mu)
        scene(c,x,16,28,9,light,n,'wave',ac,seed=i+9,snow_h=2) if False else None
        scene(c,x,16,20,8,light,n,'wave',ac,seed=i+9,snow_h=2); c.t(x,24,'new message',mu)
        scene(c,x+22,18,12,6,light,n,'mini',ac,seed=i+5,snow_h=1); c.t(x+22,24,'mini',mu)
        c.t(x,26,desc[n][0][:31],mu) if len(desc[n][0])<=31 else [c.t(x,26+q,l,mu) for q,l in enumerate(wrap(desc[n][0],30))]
        c.t(x,28,desc[n][1],tx)
    return c.png()
for l,n in ((0,'dark'),(1,'light')): sheet(l).save(f'penguins-{n}.png')
c=C(60,8,h(0x0e1a24))
for i,k in enumerate(L): logo(c,k,1+i*14,1,[h(0x37aee2),h(0x25c45f),h(0x9d97f2),h(0xf5b83d)][i])
c.png().save('logos.png')
