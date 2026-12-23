"""Step 3: renders frames. Usage, from the work folder: render.py OUT SHARD SHARDS SAMPLES EVERY [CLIP...]
Frames that exist are skipped. SAMPLES 20 is final quality; FAST=1 leaves the fur off for quick looks."""
from moves import *
O=sys.argv[1]; sh,n=int(sys.argv[2]),int(sys.argv[3]); smp=int(sys.argv[4]); step_=int(sys.argv[5]); names=sys.argv[6:] or list(MOVES)
c=Cat3(w=460,samples=smp)
if os.environ.get('FAST'): c.fur.hide_render=True; c.on=lambda v:(setattr(c.skin,'hide_viewport',not v),setattr(c.fur,'hide_viewport',True)); os.makedirs(O,exist_ok=True)
J=[(k,i,f) for k in names for i,f in enumerate(MOVES[k]) if i%step_==0]
for j,(k,i,f) in enumerate(J):
    if j%n!=sh: continue
    cam(c,k); out=os.path.abspath(f'{O}/{k}_{i:02}_{round(c.gy)}.png')
    if os.path.exists(out): continue
    p=f(c); c.go(p); c.render(out,yw(i/15) if k=='yawn' else 0)
