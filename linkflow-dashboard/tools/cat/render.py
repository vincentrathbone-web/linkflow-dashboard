"""Renders the cat's animation frames. Usage: render.py WORKDIR SHARD SHARDS [CLIP ...]"""
import sys,os,json; S,shard,n=sys.argv[1],int(sys.argv[2]),int(sys.argv[3]); only=sys.argv[4:]; sys.path.insert(0,os.path.dirname(os.path.abspath(__file__)))
from catlib import *
O=S+'/frames'; os.makedirs(O,exist_ok=True)
Z=(0,0,1);X=(1,0,0)
ease=lambda t:t*t*(3-2*t)
RUN=12.48
# node: (action, frame, yaw, head yaw)
N={'stand':('run',0,18,18),'sit':('sit',0,30,8),'lie':('lie',0,30,8),'groom':('groom',0,30,0),'paw':('paw',0,30,8)}
J=[]
def clip(name,cnt,fn): J.extend((name,i,fn(i)) for i in range(cnt))
def fr(a,f,yaw,hy,**k): return dict(p=(a,f),yaw=yaw,hy=hy,**k)
clip('walk',15,lambda i:fr('run',i*RUN/15,18,18,blink=0))
clip('walkSmile',15,lambda i:fr('run',i*RUN/15,18,18,blink=1))
clip('sit',36,lambda i:fr('sit',i*4,30,8))
clip('sitSmile',2,lambda i:fr('sit',0,30,8,blink=(.55,1)[i]))
def yawn(a,c):
    def f(i):
        t=i/(c-1); y=float(smooth(.08,.38,t)*smooth(.95,.68,t)); return fr(a,0,30,8,blink=min(1,y*1.6),yawn=y)
    return f
clip('sitYawn',20,yawn('sit',20))
clip('lie',24,lambda i:fr('lie',i*6,30,8))
clip('lieSmile',2,lambda i:fr('lie',0,30,8,blink=(.55,1)[i]))
clip('lieYawn',20,yawn('lie',20))
clip('groom',29,lambda i:fr('groom',i*57.6/29,30,0))
clip('paw',24,lambda i:fr('paw',i*57.6/24,30,8,blink=0))
def tr(a,b,c): return lambda i:dict(mix=(a,b,ease((i+1)/(c+1))))
clip('standSit',10,tr('stand','sit',10)); clip('sitLie',8,tr('sit','lie',8)); clip('sitGroom',5,tr('sit','groom',5)); clip('sitPaw',4,tr('sit','paw',4))
clip('lifted',14,lambda i:fr('lifted',i*57.6/14,30,8,up=.4))  # raised: the tail hangs below the paws
clip('turn',5,lambda i:fr('run',(i+1)*RUN/15,18+72*(i+1)/5,18*(1-(i+1)/5),blink=0))
clip('climb',16,lambda i:dict(climb=i/16))
if only: J=[j for j in J if j[0] in only]
c=Cat(S,samples=40); mine=[j for k,j in enumerate(J) if k%n==shard]
flat=[j for j in mine if 'climb' not in j[2]]; wall=[j for j in mine if 'climb' in j[2]]
meta={}
for name,i,d in flat+wall:
    f=f'{O}/{name}_{i:02}.png'; y=d.get('yawn',0)
    if 'climb' in d:
        if 'climb0' not in meta: meta['climb0']=1; c.set_roll(80,(0,-.05,.55))
        c.climb(d['climb'])
        b=c.arm.pose.bones; meta['climbWall']=[c.project('footL'),c.project('footR'),c.project('handL'),c.project('handR')]
    elif 'mix' in d:
        a,b,t=d['mix']; A,B=N[a],N[b]
        c.apply(c.mix(c.pose(*A[:2]),c.pose(*B[:2]),t),yaw=A[2]+(B[2]-A[2])*t,world={'head':[(Z,A[3]+(B[3]-A[3])*t)]})
    else:
        c.apply(c.pose(*d['p']),yaw=d['yaw'],blink=d.get('blink'),yawn=y,world={'head':[(Z,d['hy']),(X,-20*y)]})
        if 'up' in d: c.top.matrix_world=mathutils.Matrix.Translation((0,0,d['up']))@c.top.matrix_world; bpy.context.view_layer.update()
        if name=='lifted': meta.setdefault('lifted',{})[i]=c.project('neck')
    if not os.path.exists(f): c.render(f,y)
json.dump(meta,open(f'{S}/work/meta{shard}{"_".join(only)}.json','w'))
print('done')
