from catlib import *; from slim import slim,SHAPES
rad=math.radians; sin,cos,pi=math.sin,math.cos,math.pi
HZ,FZ=.116,.044                       # joint heights of a planted fore and hind paw
STAND=dict(py=0,pz=.635,pp=0,pyaw=0,roll=0,s1=0,s2=0,ch=0,nk=0,hp=0,hy=14,sc=(0,0),fl=('g',-.45,HZ),fr=('g',-.42,HZ),hl=('g',.14,FZ),hr=('g',.17,FZ),
  wl=0,wr=0,ml=4,mr=8,tl=0,tr=0,tb=-20,tc=9,ts=0,blink=0,ear=0)
class M(Cat):
    def __init__(s,shape='lean',**k):
        super().__init__('.',**k)
        if SHAPES[shape]: slim(s,*SHAPES[shape])
    def on(s,v):
        for o in (s.skin,s.fur): o.hide_viewport=not v
    def ang(s,n):
        v=s.arm.pose.bones[n].matrix.to_3x3()@Vector((0,1,0)); return math.degrees(math.atan2(-v.y,v.z))
    def setabs(s,n,a): s.turn(n,(a-s.ang(n)+180)%360-180)
    def ik(s,a,b,c,ty,tz,back):
        B=s.arm.pose.bones; A,Bb,C=(B[k].matrix.translation.copy() for k in(a,b,c))
        l1=math.hypot(Bb.y-A.y,Bb.z-A.z); l2=math.hypot(C.y-Bb.y,C.z-Bb.z); dy,dz=ty-A.y,tz-A.z; d=max(abs(l1-l2)+.02,min(math.hypot(dy,dz),(l1+l2)*.998))
        g=math.atan2(dz,dy); al=math.acos(max(-1,min(1,(l1*l1+d*d-l2*l2)/(2*l1*d))))
        o=[(A.y+l1*cos(g+k*al),A.z+l1*sin(g+k*al)) for k in(1,-1)]
        # elbow behind the shoulder-paw line, knee in front of the hip-hock line
        side=lambda e:(e[0]-A.y)*(-sin(g))+(e[1]-A.z)*cos(g)
        o.sort(key=side); e=o[1] if back else o[0]
        s.aimbone(a,b,*e); s.aimbone(b,c,A.y+d*cos(g),A.z+d*sin(g))
    def go(s,p,yaw=18):
        P=dict(STAND); P.update(p); s.on(False)
        I={b.name:(Vector((0,0,0)),Quaternion((1,0,0,0)),Vector((1,1,1))) for b in s.arm.pose.bones}; I['blink']=0
        s.apply(I,yaw=yaw,blink=P['blink'])
        B=s.arm.pose.bones; b=B['pelvis']; m=b.matrix.copy(); m.translation=Vector((0,.25+P['py'],P['pz'])); b.matrix=m; bpy.context.view_layer.update()
        s.turn('pelvis',P['pp']); s.turn('pelvis',P['pyaw'],(0,0,1)); s.turn('pelvis',P['roll'],(0,1,0))
        s.turn('spine1',P['s1']); s.turn('spine1',-P['pyaw']*.9,(0,0,1)); s.turn('spine2',P['s2']); s.turn('spine2',-P['pyaw']*.9,(0,0,1)); s.turn('chest',P['ch']); s.turn('chest',-P['roll']*1.6,(0,1,0))
        s.turn('neck',P['nk']); s.setabs('head',P['hp']); s.turn('head',P['hy'],(0,0,1))
        s.turn('earL',P['ear']); s.turn('earR',P['ear'])
        for i,k in enumerate('LR'):
            s.turn('scap'+k,P['sc'][i]); t=P['f'+k.lower()]; S_=B['arm'+k].matrix.translation
            y,z=(t[1],t[2]) if t[0]=='g' else (S_.y+t[1],S_.z+t[2])
            s.ik('arm'+k,'fore'+k,'hand'+k,y,z,True); s.setabs('hand'+k,P['w'+k.lower()])
        for k in 'LR':
            t=P['h'+k.lower()]; S_=B['thigh'+k].matrix.translation
            y,z=(t[1],t[2]) if t[0]=='g' else (S_.y+t[1],S_.z+t[2]); a=rad(P['m'+k.lower()]); vy,vz=.08,.1135
            hy,hz=y+vy*cos(a)-vz*sin(a),z+vy*sin(a)+vz*cos(a)
            s.ik('thigh'+k,'shin'+k,'meta'+k,hy,hz,False); s.setabs('meta'+k,P['m'+k.lower()]); s.setabs('foot'+k,P['t'+k.lower()])
        for i in range(1,7):
            s.turn(f'tail{i}',P['tb'] if i==1 else P['tc']*(.6+.18*i)); s.turn(f'tail{i}',P['ts']*sin(i*.8+P.get('tph',0))+P.get('tz',0),(0,0,1))
        s.on(True)
    def grab(s): 
        r={b.name:(b.location.copy(),b.rotation_quaternion.copy(),b.scale.copy()) for b in s.arm.pose.bones}; r['blink']=0; return r
def walk(t,stride=.60,d=.64):
    A=stride*d/2; T=2*pi
    def leg(ph,cy,h,g):
        p=(t+ph)%1
        if p<d: q=p/d; return cy-A+2*A*q,g,q,0
        q=(p-d)/(1-d); e=q*q*(3-2*q); e=.35*q+.65*e
        return cy+A-2*A*e,g+h*sin(pi*q**.8),1-e,sin(pi*q)
    P={}; sc=[]
    for k,ph in(('l',0),('r',.5)):     # hind paw, then the fore paw of the same side a quarter later
        y,z,q,u=leg(ph,.14,.055,FZ); P['h'+k]=('g',y,z); P['m'+k]=-14+34*q+22*u; P['t'+k]=(26*max(0,q-.82)/.18 if u==0 else 34*u*(q))
        y,z,q,u=leg(ph-.25+.0,-.44,.075,HZ); P['f'+k]=('g',y,z+(.03*max(0,q-.85)/.15 if u==0 else .03*q)); P['w'+k]=(30*max(0,q-.85)/.15 if u==0 else 30*q+48*u); sc.append(-13+26*q)
    P.update(sc=sc,pz=.615+.007*cos(2*T*t+.6),pp=1.6*sin(2*T*t),s1=-1.2*sin(2*T*t),pyaw=4.5*sin(T*t+.4),roll=2.2*sin(T*t),hp=1.5*sin(2*T*t+.9)+2,nk=3+1.5*sin(2*T*t),tb=22,tc=-11+2*sin(T*t),ts=7,tph=-T*t)
    return P
g=lambda y,z:('g',y,z)
r=lambda y,z:('r',y,z)
JUMP=[ # seconds, pose
(0,{}),
(.16,dict(py=.03,pz=.52,pp=2,hp=-14,nk=-4,tb=-8,tc=6)),
(.34,dict(py=.07,pz=.40,pp=4,s1=3,ch=-4,nk=-8,hp=-26,sc=(-6,-4),ml=-24,mr=-20,tb=4,tc=3,ear=-4)),
(.46,dict(py=.09,pz=.375,pp=2,s1=5,ch=-6,nk=-10,hp=-30,sc=(-8,-6),ml=-28,mr=-24,tb=8,tc=2,ts=8,ear=-4)),
(.56,dict(py=.05,pz=.44,pp=-24,s1=4,s2=0,ch=-4,nk=-4,hp=-32,fl=r(-.12,-.34),fr=r(-.06,-.36),wl=30,wr=40,ml=-14,mr=-10,tb=4,tc=4)),
(.64,dict(py=-.16,pz=.63,pp=-46,s1=-6,s2=-6,ch=-6,nk=8,hp=-34,fl=r(-.22,-.20),fr=r(-.17,-.22),wl=62,wr=70,ml=26,mr=30,tl=20,tr=20,tb=18,tc=5)),
(.74,dict(py=-.20,pz=.74,pp=-42,s1=-5,s2=-5,ch=-2,nk=12,hp=-22,fl=r(-.33,-.10),fr=r(-.28,-.13),wl=45,wr=55,hl=r(.25,-.42),hr=r(.29,-.38),ml=48,mr=54,tl=55,tr=60,tb=12,tc=4)),
(.88,dict(py=-.12,pz=.78,pp=-14,s1=5,s2=5,ch=5,nk=6,hp=-4,fl=r(-.30,-.25),fr=r(-.26,-.28),wl=8,wr=14,hl=r(-.02,-.36),hr=r(.04,-.36),ml=10,mr=16,tl=25,tr=30,tb=-8,tc=8)),
(1.0,dict(py=-.02,pz=.66,pp=12,s1=8,s2=6,ch=2,nk=-6,hp=10,fl=g(-.55,HZ),fr=g(-.50,HZ),sc=(-12,-9),hl=r(-.16,-.28),hr=r(-.10,-.28),ml=-6,mr=0,tl=10,tr=12,tb=-28,tc=9)),
(1.10,dict(py=-.02,pz=.545,pp=9,s1=8,s2=6,ch=-6,nk=-8,hp=6,fl=g(-.50,HZ),fr=g(-.46,HZ),sc=(2,4),hl=g(.03,FZ),hr=g(.07,FZ),ml=-22,mr=-18,tb=-30,tc=10)),
(1.22,dict(py=.0,pz=.49,pp=3,s1=4,ch=-5,nk=-6,hp=4,sc=(3,4),fl=g(-.48,HZ),fr=g(-.44,HZ),hl=g(.06,FZ),hr=g(.10,FZ),ml=-22,mr=-18,tb=-18,tc=9)),
(1.44,dict(pz=.62,hl=g(.12,FZ),hr=g(.15,FZ))),
(1.55,{})]
SWAT=[(0,{}),(.18,dict(py=.05,pz=.58,pp=-3,hp=-8,fl=r(-.16,-.28),wl=55,ch=-3,ear=5)),
(.34,dict(py=.05,pz=.585,pp=-6,hp=-6,fl=r(-.24,-.10),wl=30,ch=-4)),(.44,dict(py=.0,pz=.60,pp=-5,hp=2,sc=(-18,0),fl=r(-.35,-.12),wl=-28,ch=-3)),
(.54,dict(py=.03,pz=.59,pp=-6,hp=-4,fl=r(-.24,-.12),wl=30,ch=-4)),(.64,dict(py=.0,pz=.60,pp=-5,hp=2,sc=(-18,0),fl=r(-.35,-.14),wl=-28,ch=-3)),
(.76,dict(py=.03,pz=.59,pp=-6,hp=-4,fl=r(-.24,-.14),wl=30,ch=-4)),(.86,dict(py=-.01,pz=.60,pp=-4,hp=5,sc=(-20,0),fl=r(-.34,-.20),wl=-20,ch=-2)),
(1.06,dict(py=.02,pz=.61,hp=2,fl=r(-.10,-.32),wl=30)),(1.2,{})]
def cr(a,b,c,d,ta,tb,tc,td,t):
    u=(t-tb)/(tc-tb); m1=(c-a)/(tc-ta)*(tc-tb) if tc>ta else 0; m2=(d-b)/(td-tb)*(tc-tb) if td>tb else 0
    m1=0 if a is b else m1; m2=0 if c is d else m2
    return (2*u**3-3*u*u+1)*b+(u**3-2*u*u+u)*m1+(-2*u**3+3*u*u)*c+(u**3-u*u)*m2
HIPR=lambda P:(P['py'],P['pz'])
def keyed(K,t):
    i=max(0,min(len(K)-2,sum(k[0]<=t for k in K)-1)); ix=[max(0,i-1),i,i+1,min(len(K)-1,i+2)]; T=[K[j][0] for j in ix]; Q=[{**STAND,**K[j][1]} for j in ix]
    f=lambda v:cr(*v,*T,t); out={}
    for k in STAND:
        v=[q[k] for q in Q]
        if k=='sc': out[k]=tuple(f([a[n] for a in v]) for n in(0,1))
        elif k in('fl','fr','hl','hr'):
            # joint in space, estimated from each pose, so planted and hanging paws blend
            def ab(q,x):
                if x[0]=='g': return x[1],x[2]
                a=rad(q['pp']+ (q['s1']+q['s2']+q['ch'] if k[0]=='f' else 0)); oy,oz=((-.71,-.10) if k[0]=='f' else(-.06,-.09))
                return .25+q['py']+oy*cos(a)-oz*sin(a)+x[1], q['pz']+oy*sin(a)+oz*cos(a)+x[2]
            z=[ab(q,x) for q,x in zip(Q,v)]; out[k]=('g',f([a[0] for a in z]),max(f([a[1] for a in z]),min([HZ if k[0]=='f' else FZ]+[a[1] for a in z])))
        elif k=='shz': u=max(0,min(1,(t-T[1])/(T[2]-T[1]))); out[k]=v[1]+(v[2]-v[1])*u
        else: out[k]=f(v)
    return out
DOWN=[(0,{}),(.22,dict(py=.02,pz=.50,pp=8,ch=2,hp=24,nk=6,fl=g(-.50,HZ),fr=g(-.45,HZ),tb=6,tc=4,ml=-16,mr=-12)),
(.40,dict(py=.0,pz=.46,pp=14,ch=4,hp=30,nk=8,fl=g(-.52,HZ),fr=g(-.49,HZ),hl=g(.10,FZ),hr=g(.13,FZ),ml=-20,mr=-16,tb=14,tc=2)),
(.52,dict(py=-.16,pz=.56,pp=12,hp=22,fl=r(-.26,-.30),fr=r(-.22,-.30),wl=20,wr=26,hl=g(.12,FZ),hr=g(.15,FZ),ml=26,mr=30,tl=25,tr=25,tb=22,tc=2)),
(.64,dict(py=-.12,pz=.64,pp=20,hp=16,fl=r(-.22,-.35),fr=r(-.17,-.36),wl=4,wr=8,hl=r(.22,-.30),hr=r(.26,-.27),ml=44,mr=48,tl=45,tr=48,tb=26,tc=0)),
(.80,dict(py=-.02,pz=.68,pp=20,s1=5,hp=10,fl=r(-.10,-.41),fr=r(-.06,-.41),hl=r(-.02,-.32),hr=r(.03,-.31),ml=6,mr=12,tl=15,tr=18,tb=0,tc=5))]+[(t-.06,p) for t,p in JUMP[8:]]
