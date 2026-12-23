"""slim(cat, legs, depth, fur): longer legs (share), torso depth (1 = as now), fur shortening (share)"""
from catlib import *
HIP=.46
def slim(c,legs,depth,fur,head=1.0):
    me=c.skin.data; n=len(me.vertices); co=np.empty(n*3,'f'); me.vertices.foreach_get('co',co); co=co.reshape(-1,3)
    L={g.index for g in c.skin.vertex_groups if g.name.split('_')[0][:-1] in('arm','fore','hand','thigh','shin','meta','foot')}
    T={g.index for g in c.skin.vertex_groups if g.name.startswith('thigh')}
    lw=np.array([sum(g.weight for g in v.groups if g.group in L) for v in me.vertices],'f')
    kd=mathutils.kdtree.KDTree(n)
    for i,v in enumerate(co): kd.insert(v,i)
    kd.balance()
    def warp(p,lw):
        x,y,z=p.T; q=p.copy()
        torso=smooth(-.60,-.40,y)*smooth(.44,.30,y)
        body=torso*(1-lw*smooth(.44,.34,z))
        d=1-(1-depth)*(1.0*np.exp(-((y-.08)/.20)**2)+.72*np.exp(-((y+.26)/.20)**2)).clip(0,1.05)
        top=.80
        nz=top-(top-z)*d-.02*(1-depth)*3*smooth(.6,.8,z)*(y>-.36)
        q[:,2]=z+(nz-z)*body*smooth(.86,.78,z)
        k=(1-depth)
        q[:,0]=x*(1-k*.75*torso*smooth(.22,.42,z))
        t=smooth(.42,.56,y); cy=.527-(y-.383)*.578; q[:,2]=q[:,2]*(1-t*k*.6)+cy*t*k*.6; q[:,0]*=1-t*k*.6
        hd=smooth(-.46,-.56,y)*smooth(.62,.70,z); ce=np.array([0,-.55,.80]); q=q+(q-ce)*((head-1)*hd)[:,None]
        # neck ruff pulled in
        ruff=np.exp(-((y+.56)/.10)**2)*smooth(.72,.64,z)*smooth(.36,.46,z); q[:,1]+=ruff*k*.22*(1-lw)
        z=q[:,2]; q[:,2]=np.where(z<HIP,z*(1+legs),z+HIP*legs)
        return q
    for o in (c.fur,c.skin):
        m=o.data; N=len(m.vertices); b=np.empty(N*3,'f'); m.vertices.foreach_get('co',b); b=b.reshape(-1,3)
        if o is c.fur:
            near=np.array([kd.find(v)[1] for v in b]); r=co[near]
            face=smooth(-.56,-.62,b[:,1])*smooth(.70,.76,b[:,2])
            nb=warp(r,lw[near])+(b-r)*(1-fur*(1-face))[:,None]
        else: nb=warp(b,lw)
        d=nb-b
        for kb in m.shape_keys.key_blocks:
            v=np.empty(N*3,'f'); kb.data.foreach_get('co',v); kb.data.foreach_set('co',v+d.ravel())
        m.vertices.foreach_set('co',nb.astype('f').ravel()); m.update()
    ce=Vector((0,-.55,.80))
    for nm in ('cat_eyes','cat_whiskers'):
        for v in bpy.data.objects[nm].data.vertices: v.co=v.co+(v.co-ce)*(head-1)+Vector((0,0,HIP*legs))
    bpy.context.view_layer.objects.active=c.arm; bpy.ops.object.mode_set(mode='EDIT')
    f=lambda z: z*(1+legs) if z<HIP else z+HIP*legs
    for b in c.arm.data.edit_bones:
        dz=f(b.head.z)-b.head.z; h,t=b.head.copy(),b.tail.copy(); h.z+=dz; t.z+=dz; b.use_connect=False
        r=b.roll; b.head=h; b.tail=t; b.roll=r
    bpy.ops.object.mode_set(mode='OBJECT')
    c.legs=legs; c.nose[2]+=HIP*legs; c.mz+=HIP*legs; c.headrest=c.arm.data.bones['head'].matrix_local.copy()
    for o in c.blobs: o['loc']=[o['loc'][0],o['loc'][1],o['loc'][2]+HIP*legs]
SHAPES={'now':None,'slim':(.14,.80,.30,1.0),'lean':(.26,.66,.45,.98),'sleek':(.36,.55,.60,.95)}
