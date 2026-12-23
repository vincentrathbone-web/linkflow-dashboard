"""Pose system for the long cat. Faces -y, z up. Paw targets: g(y,z)=planted/absolute joint, r(y,z)=from the shoulder/hip."""
import sys
import fast; fast.BL=__import__('os').path.abspath('long.blend')
from fast import Q,bpy,math,mathutils,np,os,Vector,Quaternion,smooth
rad=math.radians; sin,cos,pi=math.sin,math.cos,math.pi
HZ,FZ=.14,.048
g=lambda y,z=None:('g',y,z); r=lambda y,z:('r',y,z)
STAND=dict(py=0,pz=.735,pp=0,pyaw=0,roll=0,s1=0,s2=0,ch=0,nk=0,hp=0,hy=14,htilt=0,sc=(0,0),fl=g(-.59),fr=g(-.54),hl=g(.27),hr=g(.33),
  wl=0,wr=0,ml=16,mr=22,tl=0,tr=0,ts=0,tz=0,tph=0,ta=-12,tcu=12,yaw=18,ab=0,ez=.075,blink=0,yawn=0,ear=0)
class Cat3(Q):
    def __init__(s,w=460,h=330,samples=8,**k):
        super().__init__(samples=samples,w=w,h=h,**k); s.arm.matrix_basis.identity(); R=lambda n:s.arm.data.bones[n].head_local
        s.hk={k:(R('meta'+k).y-R('foot'+k).y,R('meta'+k).z-R('foot'+k).z) for k in 'LR'}; s.p0=R('pelvis').copy()
    def on(s,v):
        for o in (s.skin,s.fur): o.hide_viewport=not v
    def go(s,p):
        "pose the cat; if an elbow would sink into the ground the chest is lifted until it clears"
        P={**STAND,**p}
        for _ in range(4):
            s._go(P); B=s.arm.pose.bones
            low=[P['ez']-B['fore'+k].matrix.translation.z for k in 'LR' if P['f'+k.lower()][0]=='g' and P['ez']>-5]; d=max(low+[0])
            if d<.004: break
            P['s1']-=math.degrees(d/.72); P['nk']+=math.degrees(d/.72)*.6
        s.on(True)
    def _go(s,P):
        yaw=P['yaw']; s.on(False); s.arm.matrix_basis.identity()
        I={b.name:(Vector((0,0,0)),Quaternion((1,0,0,0)),Vector((1,1,1))) for b in s.arm.pose.bones}; I['blink']=0
        s.apply(I,yaw=yaw,blink=P['blink'],yawn=P['yawn'])
        B=s.arm.pose.bones; b=B['pelvis']; m=b.matrix.copy(); m.translation=Vector((0,s.p0.y+P['py'],P['pz'])); b.matrix=m; bpy.context.view_layer.update()
        X,Y,Z=(1,0,0),(0,1,0),(0,0,1)
        s.turn('pelvis',P['pp']); s.turn('pelvis',P['pyaw'],Z); s.turn('pelvis',P['roll'],Y)
        s.turn('spine1',P['s1']); s.turn('spine1',-P['pyaw']*.9,Z); s.turn('spine2',P['s2']); s.turn('spine2',-P['pyaw']*.9,Z); s.turn('chest',P['ch']); s.turn('chest',-P['roll']*1.6,Y)
        s.turn('neck',P['nk']); s.setabs('head',P['hp']); s.turn('head',P['hy'],Z)
        if P['htilt']: s.turn('head',P['htilt'],Y)
        s.turn('earL',P['ear']); s.turn('earR',P['ear'])
        for i,k in enumerate('LR'):
            s.turn('scap'+k,P['sc'][i]); t=P['f'+k.lower()]; S_=B['arm'+k].matrix.translation
            y,z=(t[1],HZ if t[2] is None else t[2]) if t[0]=='g' else (S_.y+t[1],S_.z+t[2])
            s.ik('arm'+k,'fore'+k,'hand'+k,y,z,True); s.setabs('hand'+k,P['w'+k.lower()])
        for k in 'LR':
            if P['ab']: s.turn('thigh'+k,P['ab']*(1 if k=='L' else -1),(0,0,1)); s.turn('thigh'+k,-P['ab']*.5*(1 if k=='L' else -1),Y)
            t=P['h'+k.lower()]; S_=B['thigh'+k].matrix.translation
            y,z=(t[1],FZ if t[2] is None else t[2]) if t[0]=='g' else (S_.y+t[1],S_.z+t[2]); a=rad(P['m'+k.lower()]); vy,vz=s.hk[k]
            s.ik('thigh'+k,'shin'+k,'meta'+k,y+vy*cos(a)-vz*sin(a),z+vy*sin(a)+vz*cos(a),False); s.setabs('meta'+k,P['m'+k.lower()]); s.setabs('foot'+k,P['t'+k.lower()])
        for i in range(1,7):
            s.setabs(f'tail{i}',P['ta']+P['tcu']*(i-1)); s.turn(f'tail{i}',P['ts']*sin(i*.8+P['tph'])+P['tz'],Z)
    def ang(s,n):
        v=s.arm.pose.bones[n].matrix.to_3x3()@Vector((0,1,0)); return math.degrees(math.atan2(-v.y,v.z))
    def joints(s,yaw=18):
        "screen positions (px, relative to anchor) of the joints, for checking"
        a=rad(yaw); o={}
        for n in ('pelvis','spine1','spine2','chest','neck','head','scapL','armL','foreL','handL','thighL','shinL','metaL','footL'):
            p=s.arm.pose.bones[n].matrix.translation; o[n]=(p.x*sin(a)+p.y*cos(a),p.z)
        return o

def cr(a,b,c,d,ta,tb,tc,td,t):
    u=(t-tb)/(tc-tb); m1=0 if a is b else (c-a)/(tc-ta)*(tc-tb); m2=0 if c is d else (d-b)/(td-tb)*(tc-tb)
    if (c-b)*m1<=0: m1=0          # no overshoot past a key: joints ease in and out, never swing through
    if (c-b)*m2<=0: m2=0
    L=3*abs(c-b); m1=max(-L,min(L,m1)); m2=max(-L,min(L,m2))
    return (2*u**3-3*u*u+1)*b+(u**3-2*u*u+u)*m1+(-2*u**3+3*u*u)*c+(u**3-u*u)*m2
PAWS=('fl','fr','hl','hr')
def absolute(c,p):
    "turn paw targets measured from the shoulder or hip into places in space"
    P={**STAND,**p}
    if any(P[k][0]=='r' for k in PAWS):
        P['fl'],P['fr'],P['hl'],P['hr']=P['fl'],P['fr'],P['hl'],P['hr']; c._go(dict(P)); B=c.arm.pose.bones
        for k in PAWS:
            if P[k][0]=='r': S=B[('arm' if k[0]=='f' else 'thigh')+k[1].upper()].matrix.translation; P[k]=('g',S.y+P[k][1],S.z+P[k][2])
    for k in PAWS:
        if P[k][2] is None: P[k]=('g',P[k][1],HZ if k[0]=='f' else FZ)
    return P
CACHE={}
def keyed(c,K,t):
    if id(K) not in CACHE: CACHE[id(K)]=[(a,absolute(c,p)) for a,p in K]
    K=CACHE[id(K)]; i=max(0,min(len(K)-2,sum(k[0]<=t for k in K)-1)); ix=[max(0,i-1),i,i+1,min(len(K)-1,i+2)]; T=[K[j][0] for j in ix]; Q=[K[j][1] for j in ix]
    f=lambda v:cr(*v,*T,t); out={}
    for k in STAND:
        v=[q[k] for q in Q]; same=lambda n:[v[0][n] if ix[0]!=ix[1] else v[1][n],v[1][n],v[2][n],v[3][n] if ix[3]!=ix[2] else v[2][n]]
        if k=='sc': out[k]=tuple(f(same(n)) for n in(0,1))
        elif k in PAWS: out[k]=('g',f(same(1)),f(same(2)))
        elif k=='ez': out[k]=min(v[1],v[2])
        else: out[k]=f(v)
    return out
def mix(c,a,b,t):
    a,b=absolute(c,a),absolute(c,b); o={}; t=t*t*(3-2*t)
    for k in STAND: o[k]=tuple(x+(y-x)*t for x,y in zip(a[k],b[k])) if k=='sc' else ('g',*[x+(y-x)*t for x,y in zip(a[k][1:],b[k][1:])]) if k in PAWS else a[k]+(b[k]-a[k])*t
    return o
