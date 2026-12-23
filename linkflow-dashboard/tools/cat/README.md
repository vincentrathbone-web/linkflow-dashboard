# How the cat's pictures are made

The Virtual Pet is a 3D cat, rendered in Blender ahead of time into one picture sheet
(`src/cat/sprites/cat-atlas.webp`) plus a frame list (`catAtlas.ts`). The app only plays pictures:
no WebGL, no 3D library, no model file. Neither Blender nor the model is in this repo.

To change the coat, build, light or a movement, edit these scripts and render again. Run everything
from an empty work folder outside the repo (`TOOLS` = this folder):

```powershell
python -m venv venv                                       # Python 3.13
venv\Scripts\python -m pip install bpy==5.3.1 pillow
# save the model as glb\ragdoll-cat.glb (74 MB):
# https://github.com/lin-pycom/ragdoll-pet/releases/download/v1.0.0/ragdoll-cat.glb
venv\Scripts\python TOOLS\fast.py                         # slimmer cat -> lean.blend, 1 minute
venv\Scripts\python TOOLS\build.py                        # real proportions -> long.blend, 15 seconds
venv\Scripts\python TOOLS\render.py frames 0 1 20 1       # all 580 or so frames, about an hour on CPU
venv\Scripts\python TOOLS\pack.py frames ..\src\cat\sprites
```

- `render.py frames 0 4 20 1` to `frames 3 4 20 1` side by side take about 20 minutes together.
  Existing frames are skipped, so use a new folder (or remove the old frames) to redo a clip. Clip names
  at the end render only those. For a quick look: `FAST=1` in the environment (no fur), fewer samples (8),
  every 4th frame (`frames 0 1 8 4 climb`).
- `catlib.py`: `recolour()` paints the grey and white coat, `Cat.__init__` holds light and camera.
  `slim.py`: the slimmer shape. `motion.py`, `fast.py`: posing base and quick loader.
- `build.py`: lengthens the body and puts sharp hinges at elbow, wrist, knee and heel.
- `rig.py`: how a pose becomes bones. A pose is a set of numbers over `STAND`; paws are placed with
  `g(y, z)` (on the ground) or `r(y, z)` (from the shoulder or hip) and the legs follow.
- `moves.py`: every movement. y < 0 is forward; 1 unit is 46 px on screen.
- Movement and code belong together: stride length (0.80 walk, 1.25 trot), leap, climb and landing times
  in `src/cat/catMind.ts` match the frames in `moves.py`. Change both or the paws slide.

**Proportions to keep** (measured from pictures of real cats, as a share of shoulder height): shoulder to
hip about 100 %, upper and lower front leg 32 % each, upper back leg 32 %, heel 31 % off the ground. The
owner rejected an earlier cat with a 72 % body and front legs that bent in a curve.

## Credit and licence

Ragdoll cat model by lin-pycom, https://github.com/lin-pycom/ragdoll-pet, CC BY 4.0
(https://creativecommons.org/licenses/by/4.0/). Changed for LinkFlow: recoloured, reshaped, all movements
new, rendered to pictures. The credit must stay visible in the app (Settings > Virtual Pet).

The author says the model's first rough shape was generated with Tencent Hunyuan3D 2.0 and then
reworked by their own scripts. Tencent claims no rights to generated results, but its licence does not
cover the EU, the UK or South Korea and forbids using results to train other AI models. Check that
before selling LinkFlow in those places.
