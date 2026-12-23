"""Step 2: rebuilds lean.blend as long.blend, with a real cat's proportions (measured from photos and drawings) and proper hinge joints."""
import fast; from fast import *
D=.125; t0=__import__('time').time()
c=Q(samples=1); arm=c.arm; c.on(False)
for b in arm.pose.bones: b.location,b.rotation_quaternion,b.scale=(0,0,0),(1,0,0,0),(1,1,1)
R={b.name:np.array(b.head_local) for b in arm.data.bones}
# how far each joint of the BODY SHAPE moves (y,z)
J={'pelvis':(D,0),'spine1':(D*.36,0),'spine2':(-D*.36,0),'chest':(-D,0),'neck':(-D,0),'head':(-D-.105,-.03)}
for k in 'LR': J.update({'ear'+k:J['head'],'scap'+k:(-D,0),'arm'+k:(-D,0),'fore'+k:(-D,.085),'hand'+k:(-D,.024),'thigh'+k:(D,0),'shin'+k:(D-.03,.07),'meta'+k:(D+.055,.087),'foot'+k:(D,.004)})
for i in range(1,7): J[f'tail{i}']=(D,0)
NEXT={'pelvis':'spine1','spine1':'spine2','spine2':'chest','chest':'neck','neck':'head'}
for k in 'LR': NEXT.update({'arm'+k:'fore'+k,'fore'+k:'hand'+k,'thigh'+k:'shin'+k,'shin'+k:'meta'+k,'meta'+k:'foot'+k})
def disp(p,b):
    d0=np.array([0,*J[b]]); n=NEXT.get(b)
    if b.startswith('hand'): n=None; a=R[b]; t=np.clip((a[2]-p[:,2])/a[2],0,1)[:,None]; return d0*(1-t)+np.array([0,J[b][0],0])*t
    if not n: return np.repeat(d0[None],len(p),0)
    a,e=R[b],R[n]; v=e-a; t=np.clip((p-a)@v/(v@v),0,1)[:,None]; d1=np.array([0,*J[n]])
    if b=='pelvis': return d0*(1-t)+d1*t
    return d0*(1-t)+d1*t
def getw(o):
    names=[g.name.split('_')[0] for g in o.vertex_groups]; W=np.zeros((len(o.data.vertices),len(names)),'f')
    for i,v in enumerate(o.data.vertices):
        for g in v.groups: W[i,g.group]=g.weight
    return names,W
# final hinge positions
P={b:R[b]+np.array([0,*J[b]]) for b in J}
Hd={}
for b in ('pelvis','spine1','spine2','chest'): P[b][2]+=.10
P['neck'][2]+=.03
for k in 'LR':
    P['scap'+k]+=(0,0,.07); P['arm'+k]+=(0,-.01,.08); P['fore'+k]+=(0,.02,0); P['thigh'+k]+=(0,.04,.155)
P['tail1'][2]+=.05
def S(a,b,x): return smooth(a,b,x)
def resplit(p,names,W):
    ix={n:i for i,n in enumerate(names)}; ch=[]
    # haunch: the flesh over the thigh follows the thigh, so it folds forward when the cat crouches or sits
    for k,sg in (('L',1),('R',-1)):
        a,e=P['thigh'+k][1:],P['shin'+k][1:]; v=e-a; q=p[:,1:]-a; t=q@v/(v@v); d=np.linalg.norm(q-np.clip(t,0,1)[:,None]*v,axis=1)
        f=.85*S(.23,.04,d)*S(.0,.11,p[:,0]*sg)*S(-.45,.55,t); src=[ix[n] for n in ('pelvis','spine1')]
        for i in src: W[:,ix['thigh'+k]]+=W[:,i]*f; W[:,i]*=1-f
        ch+=src
    for k in 'LR':
        for chain,rad_ in ((('arm','fore','hand'),(.05,.035)),(('thigh','shin','meta','foot'),(.055,.03,.03))):
            I=[ix[n+k] for n in chain]; tot=W[:,I].sum(1); m=tot>1e-4; q=p[m]; q=q[:,1:]; pts=[P[n+k][1:] for n in chain]
            end=np.array([pts[-1][0]-(.02 if chain[0]=='arm' else .08),.0]); pts=pts+[end]; low=np.ones(len(q)); out=[]
            for j in range(1,len(chain)):
                u=pts[j]-pts[j-1]; w=pts[j+1]-pts[j]; n_=u/np.linalg.norm(u)+w/np.linalg.norm(w); n_/=np.linalg.norm(n_)
                s_=S(-rad_[j-1],rad_[j-1],(q-pts[j])@n_); out.append(low*(1-s_)); low=low*s_
            out.append(low)
            for i,o_ in zip(I,out): W[m,i]=o_*tot[m]
            ch+=I
    return W,sorted(set(ch))
for o in (c.skin,c.fur):
    me=o.data; n=len(me.vertices); co=np.empty(n*3,'f'); me.vertices.foreach_get('co',co); co=co.reshape(-1,3).astype('f8')
    names,W=getw(o); tot=W.sum(1); d=sum(W[:,i:i+1]*disp(co,b) for i,b in enumerate(names) if b in J and W[:,i].any())/np.maximum(tot,1e-6)[:,None]
    for kb in me.shape_keys.key_blocks:
        v=np.empty(n*3,'f'); kb.data.foreach_get('co',v); kb.data.foreach_set('co',(v+d.ravel()).astype('f'))
    nb=co+d; me.vertices.foreach_set('co',nb.astype('f').ravel()); me.update()
    W0=W.copy(); W,ch=resplit(nb,names,W)
    for i in ch:
        g=o.vertex_groups[i]; idx=np.nonzero(abs(W[:,i]-W0[:,i])>1e-3)[0]; q=np.round(W[idx,i]*50)/50
        for val in np.unique(q): 
            ids=idx[q==val].tolist()
            if val<=0: g.remove(ids)
            else: g.add(ids,float(val),'REPLACE')
    print(o.name,'done',round(__import__('time').time()-t0,1),flush=True)
hd=np.array([0,*J['head']])
for nm in ('cat_eyes','cat_whiskers'):
    for v in bpy.data.objects[nm].data.vertices: v.co=v.co+Vector(hd)
bpy.context.view_layer.objects.active=arm; bpy.ops.object.mode_set(mode='EDIT')
for b in arm.data.edit_bones:
    if b.name in P:
        r_=b.roll; v=b.tail-b.head; b.use_connect=False; 
for b in arm.data.edit_bones:
    nm=b.name.split('_')[0] if b.name!='root_skin' else None
    if nm in P: r_=b.roll; v=b.tail-b.head; b.head=Vector(P[nm]); b.tail=b.head+v; b.roll=r_
bpy.ops.object.mode_set(mode='OBJECT')
c.nose=c.nose+hd; c.mz+=hd[2]; c.headrest=arm.data.bones['head'].matrix_local.copy()
for o in c.blobs: o['loc']=[o['loc'][i]+hd[i] for i in range(3)]
c.on(True); m=list(c.sc['m']); m[20:23]=[float(v) for v in c.nose]; m[23]=float(c.mz); m[24:40]=[float(v) for r in c.headrest for v in r]; c.sc['m']=m
bpy.ops.wm.save_as_mainfile(filepath=os.path.abspath('long.blend'),compress=False); print('saved',round(__import__('time').time()-t0,1))
