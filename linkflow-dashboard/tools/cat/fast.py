"""Step 1: slims the model and saves it as lean.blend, so the later steps start in seconds. Run from the work folder."""
from motion import *
BL=os.path.abspath('lean.blend')
if __name__=='__main__':
    c=M('lean')
    c.sc['m']=[float(v) for v in [*c.camq,*[v for r in c.top0 for v in r],*c.nose,c.mz,*[v for r in c.headrest for v in r],*c.target]]
    bpy.ops.wm.save_as_mainfile(filepath=BL,compress=False)
class Q(M):
    def __init__(s,samples=8,w=380,h=300,ppu=115,down=0,dq=True):
        bpy.ops.wm.open_mainfile(filepath=BL); D=bpy.data.objects; sc=s.sc=bpy.context.scene; m=list(sc['m'])
        s.arm,s.skin,s.fur,s.top=D['root'],D['cat_skin'],D['cat_fur'],D['ragdoll_cat']; s.blobs=[D['mouth'],D['tongue']]; s.lights=[D['key'],D['rim']]; s.cam=D['cam']
        X=mathutils.Matrix; s.camq=Quaternion(m[:4]); s.top0=X([m[4+4*i:8+4*i] for i in range(4)]); s.nose=np.array(m[20:23]); s.mz=m[23]; s.headrest=X([m[24+4*i:28+4*i] for i in range(4)]); s.cache={}; s.ppu,s.w,s.h=ppu,w,h; s.legs=.26
        sc.cycles.samples=samples; sc.render.resolution_x=w; sc.render.resolution_y=h; s.cam.data.ortho_scale=max(w,h)/ppu
        p=rad(6); d=Vector((cos(p),0,sin(p))); s.target=Vector((0,0,h/ppu/2-.18-down)); s.cam.location=s.target+d*6; s.gy=h/2+s.target.z*cos(p)*ppu
        for o in (s.skin,s.fur,D['cat_eyes'],D['cat_whiskers']):
            for md in o.modifiers:
                if md.type=='ARMATURE': md.use_deform_preserve_volume=dq
