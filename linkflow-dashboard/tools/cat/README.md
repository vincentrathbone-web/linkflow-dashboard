# How the cat's pictures are made

The Virtual Pet is a 3D cat, rendered in Blender ahead of time into one picture sheet
(`src/cat/sprites/cat-atlas.webp`) plus a frame list (`catAtlas.ts`). The app only plays pictures:
no WebGL, no 3D library, no model file. Neither Blender nor the model is in this repo.

To change the coat, light, size or a pose, edit these scripts and render again:

```powershell
# WORK is any empty folder outside the repo
python -m venv WORK\venv                                  # Python 3.13
WORK\venv\Scripts\python -m pip install bpy==5.3.1 pillow
# save the model as WORK\glb\ragdoll-cat.glb (74 MB):
# https://github.com/lin-pycom/ragdoll-pet/releases/download/v1.0.0/ragdoll-cat.glb
WORK\venv\Scripts\python tools\cat\render.py WORK 0 1     # about 10-20 minutes on CPU
WORK\venv\Scripts\python tools\cat\pack.py WORK src\cat\sprites
```

- `render.py WORK 0 2` and `render.py WORK 1 2` side by side halve the work. Existing frames in
  `WORK\frames` are skipped, so delete the ones to redo. Clip names at the end render only those.
- `catlib.py`: `recolour()` paints the grey and white coat, `faceprep()` adds the yawn (the model has
  none), `climb()` is the hand-made climbing pose, `Cat.__init__` holds the light and camera.
- The walk uses the model's `run` clip: at this size its stride matches the engine's 55 px/s, so the
  paws do not slide. Change `WALK_SPEED` and the `walk` fps together.

## Credit and licence

Ragdoll cat model by lin-pycom, https://github.com/lin-pycom/ragdoll-pet, CC BY 4.0
(https://creativecommons.org/licenses/by/4.0/). Changed for LinkFlow: recoloured, yawn, climbing and
in-between poses added, rendered to pictures. The credit must stay visible in the app (Settings >
Virtual Pet).

The author says the model's first rough shape was generated with Tencent Hunyuan3D 2.0 and then
reworked by their own scripts. Tencent claims no rights to generated results, but its licence does not
cover the EU, the UK or South Korea and forbids using results to train other AI models. Check that
before selling LinkFlow in those places.
