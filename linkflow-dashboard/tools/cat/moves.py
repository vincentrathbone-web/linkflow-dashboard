"""Every movement of the long cat, posed after pictures of real cats. y<0 is forward, 1 unit = 46 px on screen."""
from rig import *
A=lambda **k:k
def step(p,d,cy,A_,lift,g0):
    "one paw: planted for d of the cycle, then carried forward. returns y, z, planted share, swing share"
    p%=1
    if p<d: q=p/d; return cy-A_+2*A_*q,g0,q,None
    q=(p-d)/(1-d); e=.35*q+.65*q*q*(3-2*q); return cy+A_-2*A_*e,g0+lift*sin(pi*q**.8),None,q
def gait(t,stride,d,off,lf,lh,pz,bob,**k):
    A_=stride*d/2; T=2*pi; P={}; sc=[]
    for s_,ph in(('l',0),('r',.5)):
        y,z,q,u=step(t+ph,d,.35,A_,lh,FZ); P['h'+s_]=g(y,z); P['m'+s_]=-20+58*q**1.2 if u is None else 38-58*u+34*sin(pi*u); P['t'+s_]=40*max(0,q-.72)/.28 if u is None else 40*(1-u)**2+16*sin(pi*u)
        y,z,q,u=step(t+ph+off,d,-.68,A_,lf,HZ); P['f'+s_]=g(y,z+(.035*max(0,q-.8)/.2 if u is None else .035*(1-u))); P['w'+s_]=40*max(0,q-.75)/.25 if u is None else 40*(1-u)**1.5+46*sin(pi*u)-24*u*u*(1-u)*4; sc.append(-14+28*q if u is None else 14-28*u)
    P.update(sc=sc,pz=pz+bob*cos(2*T*t+.6),pp=1.4*sin(2*T*t),pyaw=4*sin(T*t+.4),roll=1.8*sin(T*t),nk=-6+1.5*sin(2*T*t),hp=2+1.5*sin(2*T*t+.9),ts=6,tph=-T*t); P.update(k); return P
walk=lambda t:gait(t,.80,.64,-.25,.09,.07,.715,.008)
trot=lambda t:gait(t,1.25,.46,.5,.12,.12,.72,.020,ta=8,tcu=6)
# --- jumping (pictures: preparing to jump, jumping, preparing to jump downward)
PREP=A(pz=.50,pp=-14,s1=10,s2=9,ch=2,nk=-14,hp=-24,hl=g(.19),hr=g(.26),ml=-14,mr=-8,fl=g(-.56),fr=g(-.50),ta=-8,tcu=12)
LEAP=A(py=-.14,pz=.98,pp=-28,s1=1,nk=-6,hp=-8,fl=r(-.46,-.06),fr=r(-.42,.0),wl=-88,wr=-96,hl=r(.34,-.58),hr=r(.28,-.56),ml=58,mr=54,tl=44,tr=44,ta=14,tcu=5,ez=-9)
LAND=[(1.0,A(py=-.02,pz=.78,pp=13,s1=4,s2=2,nk=-10,hp=10,fl=g(-.72),fr=g(-.66),hl=r(-.18,-.36),hr=r(-.11,-.36),ml=-10,mr=-4,ta=30,tcu=6)),
(1.10,A(pz=.65,pp=6,s1=4,s2=2,nk=-10,hp=8,fl=g(-.70),fr=g(-.64),hl=g(.15),hr=g(.20),ml=-14,mr=-8,sc=(4,6),ta=30,tcu=4)),
(1.22,A(pz=.57,pp=1,s1=4,nk=-10,hp=6,fl=g(-.68),fr=g(-.62),hl=g(.17),hr=g(.22),ml=-12,mr=-6,sc=(4,6),ta=14,tcu=6)),(1.42,A(pz=.70,fl=g(-.64),fr=g(-.58),hl=g(.22),hr=g(.28))),(1.55,{})]
JUMP=[(0,{}),(.16,A(pz=.63,pp=-6,s1=4,s2=4,nk=-10,hp=-16,hl=g(.24),hr=g(.30),ml=2,mr=8)),(.34,PREP),(.46,{**PREP,'pz':.465,'ear':-4,'ts':8}),
(.56,A(py=-.05,pz=.64,pp=-34,s1=5,s2=3,nk=-6,hp=-26,fl=r(-.16,-.34),fr=r(-.10,-.36),wl=20,wr=30,hl=g(.20),hr=g(.26),ml=16,mr=20,ta=-20,tcu=10)),
(.65,A(py=-.22,pz=.90,pp=-46,nk=0,hp=-20,fl=r(-.38,-.14),fr=r(-.32,-.18),wl=-20,wr=0,hl=g(.22,.07),hr=g(.28,.07),ml=46,mr=50,tl=34,tr=34,ta=-20,tcu=8)),(.76,LEAP),
(.88,A(py=-.08,pz=.92,pp=-6,s1=5,s2=5,ch=2,nk=-6,hp=4,fl=r(-.38,-.32),fr=r(-.33,-.36),wl=-24,wr=-16,hl=r(-.04,-.44),hr=r(.03,-.44),ml=6,mr=12,tl=22,tr=26,ta=24,tcu=6))]+LAND
PDN=A(pz=.58,pp=-2,s1=8,s2=6,ch=2,nk=4,hp=26,hl=g(.18),hr=g(.26),ml=-8,mr=-2,fl=g(-.62),fr=g(-.55),ta=2,tcu=10)
DOWN=[(0,{}),(.20,A(pz=.64,pp=0,s1=4,s2=3,nk=2,hp=22,fl=g(-.64),fr=g(-.57))),(.40,PDN),(.52,A(py=-.16,pz=.66,pp=8,s1=2,nk=2,hp=20,fl=r(-.28,-.30),fr=r(-.23,-.32),wl=0,wr=8,hl=g(.20),hr=g(.27),ml=30,mr=34,tl=20,tr=20,ta=20,tcu=6)),
(.64,A(py=-.12,pz=.78,pp=16,nk=0,hp=14,fl=r(-.30,-.40),fr=r(-.25,-.42),wl=-12,wr=-6,hl=r(.30,-.42),hr=r(.25,-.40),ml=60,mr=62,tl=50,tr=52,ta=36,tcu=4)),
(.80,A(py=-.04,pz=.82,pp=16,s1=4,nk=-6,hp=10,fl=r(-.20,-.47),fr=r(-.15,-.48),wl=-4,wr=0,hl=r(-.02,-.42),hr=r(.04,-.40),ml=10,mr=16,tl=16,tr=20,ta=40,tcu=2))]+[(t-.06,p) for t,p in LAND]
# --- hunting (picture: leopard stalk)
SK=A(pz=.41,pp=0,s1=3,ch=-2,nk=0,hp=4,hl=g(.12),hr=g(.20),ml=-10,mr=-4,fl=g(-.76),fr=g(-.66),ta=22,tcu=5,ear=-3,ab=6)
def wig(t): w=sin(2*pi*t); return {**SK,'pyaw':6*w,'roll':5*w,'ml':-10+7*w,'mr':-4-7*w,'pz':.415+.008*cos(4*pi*t),'ts':10,'tph':2*pi*t}
CROUCH=[(0,{}),(.36,SK)]
HOLD=A(pz=.62,pp=4,s1=3,nk=8,hp=34,fl=g(-.84),fr=g(-.78),hl=g(.16),hr=g(.24),ml=-10,mr=-4,ta=20,tcu=8)
POUNCE=[(0,SK),(.10,{**SK,'pz':.38}),(.20,A(py=-.18,pz=.70,pp=-26,nk=-2,hp=4,fl=r(-.32,-.20),fr=r(-.26,-.22),wl=10,wr=20,hl=g(.18),hr=g(.25),ml=36,mr=40,tl=26,tr=26,ta=10,tcu=6)),
(.31,A(py=-.12,pz=.90,pp=-8,nk=0,hp=14,fl=r(-.44,-.14),fr=r(-.40,-.18),wl=-46,wr=-40,hl=r(.32,-.48),hr=r(.27,-.46),ml=58,mr=60,tl=48,tr=50,ta=28,tcu=4)),
(.44,A(py=-.05,pz=.86,pp=14,s1=3,nk=2,hp=26,fl=r(-.34,-.40),fr=r(-.30,-.42),wl=-20,wr=-14,hl=r(.04,-.42),hr=r(.09,-.40),ml=16,mr=20,tl=20,tr=22,ta=34,tcu=4)),
(.52,A(pz=.72,pp=12,s1=4,nk=4,hp=30,fl=g(-.88),fr=g(-.82),hl=r(-.16,-.36),hr=r(-.10,-.34),ml=-6,mr=0,ta=36,tcu=2)),(.64,HOLD),(.86,{**HOLD,'ts':10,'ear':4}),(1.10,A(hp=8,pz=.70)),(1.25,{})]
# --- climbing (pictures: cat climbing 1 and 2). card top z=0, card side at y=Wl. Chest well clear of the wall, forearms straight, hind feet pushing.
Wl=.5; SHZ=-.56; CR=.32; CL=A(yaw=8,ez=-9,ab=4)
def climb(t):
    P=A(**CL,py=Wl+.71-.36,pz=-1.45+.02*sin(4*pi*t),pp=-78,s1=1+2*sin(2*pi*t),s2=2,ch=4,roll=5*sin(2*pi*t),nk=0,hp=-24,hy=20,ta=-62,tcu=11,ts=6,tph=2*pi*t,sc=[0,0])
    def cyc(p):
        p%=1
        if p<.62: return 1-p/.62,0
        q=(p-.62)/.38; return q*q*(3-2*q),sin(pi*q)
    for i,k in enumerate('lr'):
        e,l=cyc(t+.5*i); P['f'+k]=g(Wl+.05+.09*l,SHZ-.03+CR*e); P['w'+k]=-146+50*l; P['sc'][i]=-22*e+6
        e,l=cyc(t+.5*i+.5); P['h'+k]=g(Wl+.05+.08*l,-1.90+CR*e); P['m'+k]=-54-6*e; P['t'+k]=-78+24*l
    return P
def hang(t):
    w=sin(2*pi*t); c_=cos(2*pi*t); return A(**CL,py=Wl+.60-.36+.012*w,pz=-1.32+.01*c_,pp=-85+1.2*w,s1=2,s2=4,ch=4,nk=4,hp=-14,hy=24,fl=g(Wl-.01,.075),fr=g(Wl-.01,.075),wl=-34,wr=-38,sc=(-14,-14),hl=g(Wl+.06+.04*w,-1.72+.05*w),hr=g(Wl+.06-.04*w,-1.56-.05*w),ml=-50+5*w,mr=-50-5*w,tl=-74,tr=-74,ta=-64,tcu=10,ts=7,tph=2*pi*t)
H0=hang(0)
PULL=[(0,H0),(.13,{**H0,'pz':-1.27,'hl':g(Wl+.05,-1.40),'ml':-56}),(.27,{**H0,'py':Wl+.54-.36,'pz':-1.04,'pp':-82,'s1':3,'hp':-14,'fl':g(Wl-.18,.14),'wl':-8,'hl':g(Wl+.05,-1.34),'hr':g(Wl+.05,-1.08),'mr':-56}),
(.42,A(yaw=9,ez=-9,py=Wl+.44-.36,pz=-.66,pp=-73,s1=6,s2=8,ch=4,nk=4,hp=-6,hy=18,fl=g(Wl-.40),fr=g(Wl-.26),hl=g(Wl+.05,-.86),hr=g(Wl+.05,-1.02),ml=-56,mr=-34,tl=-76,tr=-66,ta=-56,tcu=8,sc=(-6,-6))),
(.56,A(yaw=11,ez=-9,py=Wl+.30-.36,pz=-.18,pp=-56,s1=8,s2=8,ch=4,nk=2,hp=0,hy=16,fl=g(Wl-.42),fr=g(Wl-.27),hl=g(Wl+.05,-.76),hr=g(Wl+.05,-.52),ml=-20,mr=-52,tl=-50,tr=-76,ta=-46,tcu=8)),
(.70,A(yaw=14,ez=-9,py=Wl+.10-.36,pz=.26,pp=-32,s1=7,s2=7,ch=2,nk=-2,hp=4,fl=g(-.18),fr=g(-.30),hl=g(Wl+.05,-.36),hr=g(Wl-.10,.06),ml=18,mr=-20,tl=0,tr=0,ta=-30,tcu=9)),
(.84,A(yaw=16,py=.04,pz=.55,pp=-12,s1=5,s2=4,nk=-6,hp=4,fl=g(-.46,.22),fr=g(-.42),wl=20,hl=g(.36,.12),hr=g(.34),ml=6,mr=0,ta=-20,tcu=10)),(1.0,A(yaw=18,py=.01,pz=.68,pp=-3,fl=g(-.59),fr=g(-.52),hl=g(.24),hr=g(.32),ml=10,mr=20)),(1.14,{})]
# --- scratching (picture: cat climbing 1, standing against a wall at y=-.66)
def scr(t):
    P=A(yaw=10,ez=-9,py=.0,pz=.70,pp=-56,s1=0,s2=2,ch=2,nk=2,hp=-18,hy=20,hl=g(.24),hr=g(.34),ml=12,mr=20,ta=-30,tcu=14,ts=5,tph=2*pi*t,sc=[0,0])
    for i,k in enumerate('lr'):
        p=(t+.5*i)%1; e,l=(1-p/.45,0) if p<.45 else ((lambda q:q*q*(3-2*q))((p-.45)/.55),sin(pi*(p-.45)/.55))
        P['f'+k]=g(-.605+.09*l,1.30+.34*e); P['w'+k]=-142+50*l; P['sc'][i]=-18*e+4
    P['pz']+=.010*sin(4*pi*t); return P
UP=[(0,{}),(.14,A(pz=.62,pp=-10,s1=3,s2=3,nk=-8,hp=-18,ml=4,mr=10)),(.30,A(yaw=14,ez=-9,pz=.68,pp=-40,nk=-2,hp=-20,fl=r(-.30,.02),fr=r(-.26,-.08),wl=-30,wr=-20,hl=g(.24),hr=g(.34),ml=10,mr=18,ta=-24,tcu=13)),(.42,scr(0))]
# --- playing (pictures: ball of yarn)
_p=lambda y,z,w,**k:A(pz=.66,pp=10,s1=3,nk=8,hp=34,fl=g(y,z),fr=g(-.52),wl=w,hl=g(.26),hr=g(.40),ml=14,mr=30,ta=52,tcu=6,ez=-9,**k)
PAT=[(0,{}),(.20,A(pz=.68,pp=6,s1=2,nk=4,hp=28,fl=r(-.24,-.24),wl=20,ta=40,ez=-9)),(.38,_p(-.86,-.10,-2)),(.48,_p(-1.02,.10,-46)),(.58,_p(-.84,-.12,0,ts=8)),(.68,_p(-1.02,.09,-46,ts=8)),(.78,_p(-.85,-.12,-2)),(1.0,A(pz=.69,pp=3,hp=16,fl=r(-.20,-.34),wl=10,ta=20,ez=-9)),(1.2,{})]
_s=lambda y,z,w,**k:A(pz=.70,pp=3,nk=6,hp=16,fl=r(y,z),wl=w,fr=g(-.56),hl=g(.24),hr=g(.40),mr=30,ta=50,tcu=7,ez=-9,**k)
SWAT=[(0,{}),(.18,_s(-.24,-.24,24)),(.32,_s(-.36,-.12,-20)),(.43,_s(-.46,-.30,-44)),(.53,_s(-.34,-.14,-16)),(.63,_s(-.46,-.32,-44,ts=8)),(.74,_s(-.34,-.12,-16,ts=8)),(.86,_s(-.47,-.30,-44)),(1.04,_s(-.20,-.38,6)),(1.2,{})]
RUB=[(0,{}),(.22,A(nk=6,hp=16,hy=6)),(.42,A(py=-.06,nk=10,hp=6,hy=34,htilt=20,blink=1,ta=64,tcu=6,fl=g(-.64))),(.62,A(py=-.08,nk=2,hp=-12,hy=44,htilt=26,blink=1,ta=74,tcu=6,fl=g(-.64))),(.84,A(py=-.06,nk=8,hp=10,hy=24,htilt=8,blink=.7,ta=74,tcu=6,fl=g(-.64))),(1.02,A(py=-.08,nk=2,hp=-10,hy=42,htilt=24,blink=1,ta=70,tcu=6,fl=g(-.64))),(1.3,{})]
def peek(t): w=sin(2*pi*t); return A(yaw=84,ez=-9,py=.0,pz=-.98,pp=-80,s1=4,s2=5,ch=6,nk=16,hp=2,hy=16*w,htilt=7*w,fl=g(-.52,.03),fr=g(-.52,.03),wl=-34,wr=-34,hl=g(.1,-1.8),hr=g(.1,-1.8),ta=-60,blink=1 if .46<t<.54 else 0,ear=3*w)
# --- resting
SIT=A(yaw=30,py=-.12,pz=.22,pp=-54,s1=10,s2=17,ch=11,nk=-12,hp=0,hy=8,hl=g(-.12),hr=g(-.08),ml=-57,mr=-57,fl=g(-.47),fr=g(-.42),ab=8,ta=34,tcu=0,tz=-24)
def sit(t=0,**k): w=sin(2*pi*t); return {**SIT,'ch':11-.8*w,'s2':17+.5*w,'nk':-12+.4*w,**k}
LIE=A(yaw=24,pz=.30,pp=-3,s1=0,s2=2,nk=-16,hp=0,hl=g(.0,.05),hr=g(.04,.05),ml=-60,mr=-60,fl=g(-.78,.06),fr=g(-.72,.06),wl=-64,wr=-64,ab=8,ta=20,tcu=3,tz=-16)
def lie(t): w=sin(2*pi*t); return {**LIE,'pz':.30+.004*w,'hp':1.5*w,'tz':-16+3*w}
NAP={**LIE,'pz':.285,'s1':2,'nk':26,'hp':22,'hy':26,'htilt':10,'blink':1,'tz':-28,'ear':6,'ez':.06}
def nap(t): w=sin(2*pi*t); return {**NAP,'pz':.285+.006*w,'s2':2+1.0*w,'hp':22-.8*w}
BEG=A(yaw=24,py=-.06,pz=.30,pp=-78,s1=4,s2=2,ch=2,nk=-4,hp=-32,hy=10,hl=g(-.08),hr=g(-.02),ml=-57,mr=-57,ab=8,ta=30,tz=-14,tcu=2,ez=-9)
_b=lambda a,b,wa,wb,**k:{**BEG,'fl':r(*a),'fr':r(*b),'wl':wa,'wr':wb,**k}
REACH=[(0,SIT),(.26,{**_b((-.20,-.16),(-.18,-.18),10,14),'pp':-64,'pz':.26}),(.46,_b((-.30,.36),(-.30,.02),-150,-96)),(.60,_b((-.44,.12),(-.28,.14),-104,-120)),(.74,_b((-.30,.04),(-.28,.38),-90,-150)),(.88,_b((-.28,.16),(-.42,.14),-120,-106)),(1.02,_b((-.30,.40),(-.28,.04),-154,-96)),(1.30,{**_b((-.20,-.16),(-.18,-.18),10,14),'pp':-64,'pz':.26}),(1.55,SIT)]
def wash(t,k=1):
    "two licks at the paw, then a wipe from behind the ear down the cheek"
    if t<.45: w=sin(4*pi*t/.45); y,z,wr_,nod,tl,bl=-.80,.60+.035*w,-128+14*w,22+6*w,0,.7
    else: q=(t-.45)/.55; e=.5-.5*cos(2*pi*q); y,z,wr_,nod,tl,bl=-.80+.02*e,.60+.24*e,-128-26*e,22+12*e,-16*e,.7+.3*e
    return A(**{**SIT,'nk':-2,'hp':nod,'hy':12,'htilt':tl,'blink':bl,'fl':g(y,z),'wl':wr_,'ez':-9})
BOW=A(py=.06,pz=.74,pp=20,s1=2,s2=-2,ch=-6,nk=-24,hp=-10,fl=g(-1.02,.06),fr=g(-.94,.06),wl=-60,wr=-60,hl=g(.30),hr=g(.36),ml=22,mr=26,ta=84,tcu=8)
STRETCH=[(0,{}),(.35,A(pz=.72,pp=8,nk=-10,fl=g(-.86),fr=g(-.60),ta=40)),(.80,BOW),(1.35,{**BOW,'pz':.76,'py':.09,'blink':1,'hp':-16,'ts':5}),(1.75,A(pz=.72,pp=4,nk=-8,fl=g(-.70),fr=g(-.62),ta=50)),(2.05,{})]
def held(t): w=sin(2*pi*t); c_=cos(2*pi*t); return A(yaw=30,ez=-9,py=-.2,pz=.72,pp=-64+2*w,s1=6,s2=6,ch=2,nk=8,hp=6,hy=8,fl=r(-.16+.02*w,-.38),fr=r(-.11-.02*w,-.41),wl=16,wr=20,hl=r(-.12+.03*w,-.56),hr=r(-.06-.03*w,-.58),ml=30+4*w,mr=38-4*w,tl=44,tr=50,ta=-46,tcu=6,ts=8,tph=2*pi*t,ab=3)
# --- the list: name -> frames
K_=lambda k,n=24:[(lambda c,i=i:keyed(c,k,i/n)) for i in range(int(k[-1][0]*n+.5)+1)]
L_=lambda f,n:[(lambda c,i=i:f(i/n)) for i in range(n)]
X_=lambda a,b,n:[(lambda c,i=i:mix(c,a,b,(i+1)/(n+1))) for i in range(n)]
yw=lambda t:float(smooth(.08,.38,t)*smooth(.95,.68,t))
MOVES={'walk':L_(walk,24),'trot':L_(trot,16),'turn':[(lambda c,i=i:{**walk((i+1)/24),'hy':14*(1-(i+1)/6),'yaw':18+72*(i+1)/6}) for i in range(6)],
'jump':K_(JUMP),'down':K_(DOWN),'swat':K_(SWAT),'crouch':K_(CROUCH),'wiggle':L_(wig,14),'pounce':K_(POUNCE),
'standSit':X_({},SIT,10),'sit':L_(sit,12),'sitBlink':[(lambda c,b=b:sit(0,blink=b)) for b in(.55,1)],'look':[(lambda c,y=y,p=p:sit(0,hy=y,hp=p)) for p in(-22,-4,16) for y in(-10,12,34,56,76)],
'yawn':[(lambda c,t=i/15:sit(0,blink=min(1,1.6*yw(t)),yawn=yw(t),hp=-16*yw(t))) for i in range(16)],'sitWash':X_(SIT,wash(0),6),'wash':L_(wash,30),'reach':K_(REACH),
'sitLie':X_(SIT,LIE,9),'lie':L_(lie,14),'lieSleep':X_(LIE,NAP,8),'sleep':L_(nap,14),'stretch':K_(STRETCH,16),'pat':K_(PAT),'rub':K_(RUB,20),'held':L_(held,14),
'hang':L_(hang,16),'pull':K_(PULL),'climb':L_(climb,18),'peek':L_(peek,12),'scratchIn':K_(UP),'scratch':L_(scr,12)}
DEEP={'hang','pull','climb','peek'}
def cam(c,n):
    down,h=(2.35,580) if n in DEEP else (.45,400)
    if getattr(c,'cs',None)==(down,h): return
    c.cs=(down,h); c.h=h; c.sc.render.resolution_y=h; c.cam.data.ortho_scale=max(c.w,h)/c.ppu; p=rad(6); d=Vector((cos(p),0,sin(p))); c.target=Vector((0,0,h/c.ppu/2-.18-down)); c.cam.location=c.target+d*6; c.gy=h/2+c.target.z*cos(p)*c.ppu
