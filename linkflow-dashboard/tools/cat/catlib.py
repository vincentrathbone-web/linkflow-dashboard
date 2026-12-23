"""The cat in Blender: grey and white coat, yawn, climbing pose, camera and light."""
import os,bpy,math,mathutils,mathutils.kdtree,numpy as np
from mathutils import Vector,Quaternion,Euler
def smooth(a,b,x):
    t=np.clip((x-a)/(b-a),0,1); return t*t*(3-2*t)
def lin(h):
    c=np.array([int(h[i:i+2],16) for i in (1,3,5)])/255; return np.where(c<=.04045,c/12.92,((c+.055)/1.055)**2.4)
def noise(p,f):
    x,y,z=(p*f).T
    return (np.sin(x*1.7+np.sin(y*1.3+z))+np.sin(y*2.1+np.sin(z*1.9+x*.7))+np.sin(z*2.3+np.sin(x*1.1+y*1.5)))/3
def recolour(o):
    me=o.data; n=len(me.vertices); co=np.empty(n*3,'f'); me.vertices.foreach_get('co',co); co=co.reshape(-1,3)
    vi=np.empty(len(me.loops),'i'); me.loops.foreach_get('vertex_index',vi); p=co[vi]
    at=me.color_attributes[0]; c=np.empty(len(vi)*4,'f'); at.data.foreach_get('color',c); c=c.reshape(-1,4)
    x,y,z=p.T; L=c[:,:3]@np.array([.3,.59,.11],'f')
    pink=smooth(.06,.16,c[:,0]-c[:,2]*1.0)*smooth(-.5,-.56,y)  # nose, inner ear
    dark=smooth(.62,.25,np.sqrt(np.clip(L,0,1)))               # the model's own markings
    n1=noise(p,8); n2=noise(p,21); n3=noise(p,4)
    head=(y<-.40)&(z>.62)
    edge=.37+.05*np.sin(y*7+1)                                  # wavy flank line, socks below it
    body=smooth(edge-.035,edge+.035,z+.035*n1+.015*n2)*smooth(-.40,-.31,y+.03*n1+.25*np.clip(z-.62,0,.2))
    tail=smooth(.30,.38,y)
    ax=np.abs(x)
    # grey cap and cheeks; white blaze that widens into the muzzle, white bib below
    blaze=smooth(.018,.040,ax-.55*np.clip(.80-z,0,.2)+.006*n2)
    cap=blaze*smooth(.665,.735,z+.018*n1+.25*(np.clip(ax-.1,0,.2)))
    g=np.where(head,np.maximum(np.maximum(cap,body*smooth(.70,.80,z)),dark),np.maximum(body,tail))
    st=np.sin((y+.09*np.sin(z*8+1)+.030*n1+.016*n2+.02*n3)*40)+.35*n3
    st=smooth(.1,.95,st)*np.where(y>.36,.7,.42*smooth(.42,.60,z+.03*n1))*np.where(head,0,1)
    spine=smooth(.055,.0,ax)*smooth(.7,.8,z)*(y>-.35)*.45
    hs=head*smooth(.80,.86,z)*smooth(.2,.9,np.sin(ax*75+.6))*.45    # forehead lines
    tip=smooth(.78,.92,y)*.6
    s=np.clip(np.maximum.reduce([st,spine,hs,tip]),0,1)[:,None]
    grey=lin('#a0a3aa')*(1-s)+lin('#53565f')*s
    grey=grey*(1-.30*(dark*head)[:,None])
    white=lin('#fbfaf8')*(np.clip(.82+.18*L/.8,0,1.03))[:,None]
    v=(1+.10*n2)[:,None]
    out=white*(1-g[:,None])+grey*v*g[:,None]
    out=out*(1-pink[:,None])+c[:,:3]*pink[:,None]
    c[:,:3]=np.clip(out,0,1); at.data.foreach_set('color',c.astype('f').ravel()); me.update()
class Cat:
    def __init__(s,S,ppu=115,w=330,h=300,samples=40):
        bpy.ops.wm.read_factory_settings(use_empty=True); bpy.ops.import_scene.gltf(filepath=S+'/glb/ragdoll-cat.glb'); os.makedirs(S+'/work',exist_ok=True); sc=s.sc=bpy.context.scene
        bpy.data.objects.remove(bpy.data.objects['Icosphere'])
        s.arm=bpy.data.objects['root']; s.skin=bpy.data.objects['cat_skin']; s.fur=bpy.data.objects['cat_fur']; s.top=bpy.data.objects['ragdoll_cat']
        s.top.rotation_mode='XYZ'; s.base=s.top.rotation_euler.copy()
        recolour(s.skin); recolour(s.fur)
        f=bpy.data.materials['fur'].node_tree.nodes['Principled BSDF']; f.inputs['Roughness'].default_value=.75; f.inputs['Specular IOR Level'].default_value=.25
        sc.render.engine='CYCLES'; sc.cycles.samples=samples; sc.cycles.use_denoising=True; sc.render.use_persistent_data=True
        sc.render.film_transparent=True; sc.render.resolution_x=w; sc.render.resolution_y=h; sc.view_settings.view_transform='Standard'
        s.ppu,s.w,s.h=ppu,w,h
        cam=s.cam=bpy.data.objects.new('cam',bpy.data.cameras.new('cam')); sc.collection.objects.link(cam); sc.camera=cam
        cam.data.type='ORTHO'; cam.data.ortho_scale=max(w,h)/ppu
        p=math.radians(6); d=Vector((math.cos(p),0,math.sin(p))); s.target=Vector((0,0,h/ppu/2-.18)); cam.location=s.target+d*6; cam.rotation_euler=(-d).to_track_quat('-Z','Y').to_euler()
        s.camq=cam.rotation_euler.to_quaternion()
        def light(name,dir,e,ang,col):
            l=bpy.data.objects.new(name,bpy.data.lights.new(name,'SUN')); sc.collection.objects.link(l); l.data.energy=e; l.data.angle=ang; l.data.color=col
            l.rotation_mode='QUATERNION'; l.rotation_quaternion=Vector(dir).to_track_quat('-Z','Y'); return l
        s.lights=[light('key',(-1,.8,-1.5),2.3,.5,(1,.97,.93)),light('rim',(1,-.5,-.8),1.3,.4,(.85,.92,1))]
        w_=sc.world=bpy.data.worlds.new('w'); b=w_.node_tree.nodes['Background'] if w_.node_tree else None
        if b: b.inputs[0].default_value=(.85,.9,1,1); b.inputs[1].default_value=.55
        s.cache={}; bpy.context.view_layer.update(); s.top0=s.top.matrix_world.copy()
        s.faceprep()
    def pose(s,name,f):
        k=(name,round(f,3))
        if k in s.cache: return s.cache[k]
        a=bpy.data.actions[name]
        for o,pre in ((s.arm,'OBroot'),(s.skin.data.shape_keys,'KEcat_skin')):
            o.animation_data_create(); o.animation_data.action=a
            for sl in a.slots:
                if sl.identifier==pre: o.animation_data.action_slot=sl
        s.sc.frame_set(int(f),subframe=f-int(f))
        r={b.name:(b.location.copy(),b.rotation_quaternion.copy() if b.rotation_mode=='QUATERNION' else b.matrix_basis.to_quaternion(),b.scale.copy()) for b in s.arm.pose.bones}
        r['blink']=s.skin.data.shape_keys.key_blocks['blink'].value
        s.arm.animation_data.action=None; s.skin.data.shape_keys.animation_data.action=None
        s.cache[k]=r; return r
    @staticmethod
    def mix(a,b,t):
        r={}
        for k in a:
            if k=='blink': r[k]=a[k]*(1-t)+b[k]*t
            else:
                q=b[k][1].copy()
                if a[k][1].dot(q)<0: q.negate()
                r[k]=(a[k][0].lerp(b[k][0],t),a[k][1].slerp(q,t),a[k][2].lerp(b[k][2],t))
        return r
    def apply(s,p,yaw=0,blink=None,world={},roll=0,yawn=0):
        """world: bone -> [(axis,deg)] extra turns in armature space, about the bone head."""
        for o in (s.arm,s.skin.data.shape_keys,s.fur.data.shape_keys):
            if o.animation_data: o.animation_data.action=None
        for b in s.arm.pose.bones:
            b.rotation_mode='QUATERNION'; b.location,b.rotation_quaternion,b.scale=p[b.name]
        bv=p['blink'] if blink is None else blink
        for o in (s.skin,s.fur):
            o.data.shape_keys.key_blocks['blink'].value=bv
            if 'yawn' in o.data.shape_keys.key_blocks: o.data.shape_keys.key_blocks['yawn'].value=yawn
        s.top.matrix_world=mathutils.Matrix.Rotation(math.radians(yaw),4,'Z')@s.top0
        bpy.context.view_layer.update()
        for name,turns in world.items():
            b=s.arm.pose.bones[name]
            for ax,deg in turns:
                h=b.matrix.translation.copy(); R=mathutils.Matrix.Translation(h)@mathutils.Matrix.Rotation(math.radians(deg),4,Vector(ax))@mathutils.Matrix.Translation(-h)
                b.matrix=R@b.matrix; bpy.context.view_layer.update()
    def faceprep(s):
        me=s.skin.data; n=len(me.vertices); co=np.empty(n*3,'f'); me.vertices.foreach_get('co',co); co=co.reshape(-1,3)
        ny=co[:,1].min(); front=co[(co[:,1]<ny+.01)]; s.nose=front.mean(0); nz=s.nose[2]
        s.mz=mz=nz-.045
        for o in (s.skin,s.fur):
            m=o.data; k=len(m.vertices); q=np.empty(k*3,'f'); m.vertices.foreach_get('co',q); q=q.reshape(-1,3)
            hy,hz=ny+.17,mz+.01
            w=smooth(ny+.16,ny+.07,q[:,1])*smooth(mz+.004,mz-.012,q[:,2])*smooth(mz-.16,mz-.07,q[:,2])*smooth(.12,.06,np.abs(q[:,0]))
            t=np.radians(34)*w; dy,dz=q[:,1]-hy,q[:,2]-hz
            r=q.copy(); r[:,1]=hy+dy*np.cos(t)-dz*np.sin(t); r[:,2]=hz+dy*np.sin(t)+dz*np.cos(t)
            kb=o.shape_key_add(name='yawn',from_mix=False); kb.data.foreach_set('co',r.astype('f').ravel()); kb.value=0
        def blob(name,col,loc,sc):
            bpy.ops.mesh.primitive_uv_sphere_add(radius=1,segments=24,ring_count=16); o=bpy.context.object; o.name=name
            mt=bpy.data.materials.new(name); nt=mt.node_tree; b=nt.nodes['Principled BSDF']; b.inputs['Base Color'].default_value=(*lin(col),1); b.inputs['Roughness'].default_value=.5; o.data.materials.append(mt)
            o['loc']=[float(v) for v in loc]; o['sc']=[float(v) for v in sc]; return o
        s.blobs=[blob('mouth','#6b2630',(0,ny+.078,mz-.030),(.030,.040,.036)),blob('tongue','#e08a94',(0,ny+.066,mz-.047),(.019,.036,.012))]
        s.headrest=s.arm.data.bones['head'].matrix_local.copy()
    def place_blobs(s,yawn):
        for o in s.blobs:
            o.hide_render=yawn<.08
            M=s.arm.matrix_world@s.arm.pose.bones['head'].matrix@s.headrest.inverted()
            c=o['sc']; o.matrix_world=M@mathutils.Matrix.Translation(Vector(o['loc']))@mathutils.Matrix.Diagonal((c[0]*min(1,.5+yawn/2),c[1],c[2]*yawn,1))
    def turn(s,name,deg,ax=(1,0,0)):
        b=s.arm.pose.bones[name]; h=b.matrix.translation.copy()
        b.matrix=mathutils.Matrix.Translation(h)@mathutils.Matrix.Rotation(math.radians(deg),4,Vector(ax))@mathutils.Matrix.Translation(-h)@b.matrix
        bpy.context.view_layer.update()
    def aimbone(s,name,child,ty,tz):
        B=s.arm.pose.bones; h=B[name].matrix.translation; c=B[child].matrix.translation
        s.turn(name,math.degrees(math.atan2(tz-h.z,ty-h.y)-math.atan2(c.z-h.z,c.y-h.y)))
    def climb(s,ph):
        """Wall-climbing pose, phase 0..1. The wall is the line z = slope*(.15-y)."""
        B=s.arm.pose.bones; sl=.17
        s.apply(s.pose('idle',0),yaw=0,blink=0)
        s.turn('chest',4); s.turn('neck',6); s.turn('head',12); s.turn('head',32,(0,0,1))
        for i in range(1,6): s.turn(f'tail{i}',(-2 if i<3 else 9)+4*math.sin(2*math.pi*(ph)-i*.5))
        def cyc(p):  # 0..1 -> reach (1 far, 0 near) and lift; pull is slow, reach is quick
            p%=1
            if p<.62: return .5+.5*math.cos(math.pi*p/.62),0
            q=(p-.62)/.38; return .5-.5*math.cos(math.pi*q),math.sin(math.pi*q)
        for sd,off in (('L',0),('R',.5)):
            e,l=cyc(ph+off); y=-.50-.24*e; z=sl*(.15-y)+.075+.06*l
            S_=B['arm'+sd].matrix.translation; E=B['fore'+sd].matrix.translation; W=B['hand'+sd].matrix.translation
            a=math.hypot(E.y-S_.y,E.z-S_.z); b=math.hypot(W.y-E.y,W.z-E.z); dy,dz=y-S_.y,z-S_.z; d=min(math.hypot(dy,dz),(a+b)*.995)
            base=math.atan2(dz,dy); al=math.acos(max(-1,min(1,(a*a+d*d-b*b)/(2*a*d))))
            c=[(S_.y+a*math.cos(base+k*al),S_.z+a*math.sin(base+k*al)) for k in (1,-1)]; ey,ez=max(c)
            ty,tz=S_.y+d*math.cos(base),S_.z+d*math.sin(base)
            s.aimbone('arm'+sd,'fore'+sd,ey,ez); s.aimbone('fore'+sd,'hand'+sd,ty,tz); s.turn('hand'+sd,-38+20*l)
            e,l=cyc(ph+off+.5); s.turn('thigh'+sd,14-30*e); s.turn('shin'+sd,-6+22*e-14*l); s.turn('meta'+sd,8*l)
    def set_roll(s,deg,target):
        d=(s.cam.location-s.target).normalized(); s.target=Vector(target); s.cam.location=s.target+d*6
        s.cam.rotation_mode='QUATERNION'; q=s.camq@Quaternion((0,0,1),math.radians(deg)); s.cam.rotation_quaternion=q
        R=Quaternion((1,0,0),math.radians(deg))
        for l in s.lights:
            v=l.rotation_quaternion@Vector((0,0,-1)); v.y*=-1; v=R@v; l.rotation_quaternion=v.to_track_quat('-Z','Y')
        bpy.context.view_layer.update()
    def render(s,path,yawn=0):
        s.place_blobs(yawn); s.sc.render.filepath=path; bpy.ops.render.render(write_still=True)
    def project(s,bone,tail=False):
        v=s.arm.matrix_world@s.arm.pose.bones[bone].matrix.translation
        l=s.cam.matrix_world.inverted()@v
        return (s.w/2+l.x*s.ppu, s.h/2-l.y*s.ppu)
