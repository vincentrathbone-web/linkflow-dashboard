import { useEffect, useRef, useState } from 'react';
import { CatMind, type Layer } from './catMind';
import { clamp } from './catMath';
import { CatWorld } from './catWorld';
import { CLIPS, SHEET_PPU } from './sprites/catAtlas';

const ATLAS_URL = new URL('./sprites/cat-atlas.webp', import.meta.url).href;

/** Redraw interval while the cat rests; those clips are slow. */
const IDLE_FRAME_MS = 1000 / 15;
/** Longest simulated step: long gaps are cut up so springs stay calm. */
const MAX_STEP = 1 / 40;

/**
 * A hair over true size. At exactly half size or below, browsers switch to a
 * pre-shrunk copy of the sheet, and then a picture's sharpness depends on
 * whether it sits on an even or an odd sheet pixel. Keep smoothing "low" too.
 */
const CRISP = 1.001;

/** Everything the cat can draw, in cat units around its paws. */
const STAGE = Object.values(CLIPS)
  .flat()
  .reduce(
    (s, [, , w, h, x, y]) => ({
      // Symmetrical, because the pictures are mirrored when it faces right.
      half: Math.max(s.half, -x / SHEET_PPU, (x + w) / SHEET_PPU),
      up: Math.max(s.up, -y / SHEET_PPU),
      down: Math.max(s.down, (y + h) / SHEET_PPU),
    }),
    { half: 0, up: 0, down: 0 },
  );

/** Here a press belongs to the page: typing, sliders and widget handles. */
const HANDS_OFF = 'input, textarea, select, [contenteditable], .cursor-grab, .cursor-ns-resize';

export function Cat({ enabled }: { enabled: boolean }) {
  const [atlas, setAtlas] = useState<HTMLImageElement | null>(null);

  useEffect(() => {
    if (!enabled || atlas) return;
    let isCurrent = true;
    const image = new Image();
    image.src = ATLAS_URL;
    image.decode().then(
      () => isCurrent && setAtlas(image),
      () => {}, // no pictures, no cat
    );
    return () => {
      isCurrent = false;
    };
  }, [enabled, atlas]);

  return enabled && atlas ? <LiveCat atlas={atlas} /> : null;
}

/**
 * Runs the cat. Its place and picture go straight to the DOM from one loop
 * rather than through React state: it is on screen all day, and re-rendering
 * 60 times a second is wasted battery. The loop drops to a slow tick while the
 * cat rests and stops while the page is hidden.
 *
 * The cat never gets in the way of the page. Its layer ignores the pointer, so
 * a click on it lands on whatever is underneath; only a press that then moves
 * picks it up.
 */
function LiveCat({ atlas }: { atlas: HTMLImageElement }) {
  const layerRef = useRef<HTMLDivElement>(null);
  const canvasRef = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    const layer = layerRef.current!;
    const canvas = canvasRef.current!;
    const ctx = canvas.getContext('2d')!;
    const root = document.documentElement;
    const isStill = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    const world = new CatWorld(layer);
    const cat = new CatMind(world, isStill);
    const unit = world.unit;
    /** Page pixels per sheet pixel. */
    const scale = unit / SHEET_PPU;

    let press: { id: number; x: number; y: number } | null = null;
    let last = performance.now();
    let raf = 0;
    let timer = 0;
    let drawn = '';

    const drawLayer = ([clip, frame, dir, share]: Layer) => {
      const [sx, sy, w, h, x, y] = CLIPS[clip][frame];
      const k = scale * CRISP;
      ctx.save();
      ctx.globalAlpha = share;
      if (dir > 0) ctx.scale(-1, 1);
      ctx.drawImage(atlas, sx, sy, w, h, x * scale, y * scale, w * k, h * k);
      ctx.restore();
    };

    const draw = () => {
      const { x, feet, layers } = cat;
      const dpr = Math.min(2, window.devicePixelRatio || 1);
      // The canvas moves by whole screen pixels and the rest is drawn, in steps
      // of one sheet pixel. That way every picture lands on the screen's grid
      // the same way, and the fur doesn't flicker between sharp and soft.
      const snap = (v: number) => Math.round(v / scale) * scale * dpr;
      const left = Math.floor(snap(x));
      const top = Math.floor(snap(feet));
      const half = Math.ceil(STAGE.half * unit * dpr) + 3;
      const up = Math.ceil(STAGE.up * unit * dpr) + 3;
      const width = half * 2;
      const height = up + Math.ceil(STAGE.down * unit * dpr) + 6;
      canvas.style.transform = `translate(${(left - half) / dpr}px, ${(top - up) / dpr}px)`;
      const offX = snap(x) - left;
      const offY = snap(feet) - top;
      const edge = cat.behind ? Math.round(world.top(cat.behind, x) - feet) : '';
      const mix = layers.map(([clip, frame, dir, share]) => clip + frame + dir + share.toFixed(2));
      const key = cat.isHidden ? 'hidden' : [offX.toFixed(2), offY.toFixed(2), cat.on ? 'on' : '', edge, dpr, ...mix].join();
      if (key === drawn) return;
      drawn = key;
      if (canvas.width !== width || canvas.height !== height) {
        Object.assign(canvas, { width, height });
        Object.assign(canvas.style, { width: `${width / dpr}px`, height: `${height / dpr}px` });
      }
      ctx.setTransform(1, 0, 0, 1, 0, 0);
      ctx.clearRect(0, 0, width, height);
      if (cat.isHidden) return;
      ctx.setTransform(dpr, 0, 0, dpr, half + offX, up + offY);
      ctx.imageSmoothingQuality = 'low';
      ctx.save();
      if (edge !== '') {
        ctx.beginPath();
        ctx.rect(-width, -height, width * 2, height + edge + 1);
        ctx.clip();
      }
      // Adding up shares keeps the cat solid; painting one see-through
      // picture over another would let the page shine through.
      ctx.globalCompositeOperation = 'lighter';
      layers.forEach(drawLayer);
      if (cat.on) {
        ctx.globalCompositeOperation = 'destination-over';
        ctx.fillStyle = 'rgba(20, 20, 35, .18)';
        ctx.beginPath();
        ctx.ellipse(0, 0, unit * 0.6, 3, 0, 0, 7);
        ctx.fill();
      }
      ctx.restore();
    };

    const update = (now: number) => {
      // A pause doesn't make the cat jump ahead.
      const passed = clamp((now - last) / 1000, 0, 0.1);
      last = now;
      world.follow(cat.on);
      const steps = Math.max(1, Math.ceil(passed / MAX_STEP));
      for (let i = 0; i < steps; i++) {
        world.step(passed / steps);
        cat.step(passed / steps);
      }
      draw();
    };

    const schedule = () => {
      cancelAnimationFrame(raf);
      window.clearTimeout(timer);
      if (document.hidden) return;
      if (cat.isHeld || world.isBusy || !(cat.isResting || isStill)) raf = requestAnimationFrame(tick);
      else timer = window.setTimeout(() => tick(performance.now()), IDLE_FRAME_MS);
    };
    const tick = (now: number) => {
      update(now);
      schedule();
    };

    const remeasure = () => {
      world.measure();
      update(performance.now());
      schedule();
    };
    const onVisibility = () => {
      last = performance.now();
      schedule();
    };

    /** Whether a point is on the cat's body, tail and air around it left out. */
    const isOnCat = (x: number, y: number) => {
      if (cat.isHidden || cat.behind) return false;
      const isOnWall = cat.clip === 'hang' || cat.clip === 'climb';
      const dx = Math.abs(x - cat.x + (isOnWall ? cat.dir * 0.7 * unit : 0));
      const dy = y - cat.feet;
      return isOnWall ? dx < 0.7 * unit && dy > -10 && dy < 2 * unit : dx < unit && dy > -1.35 * unit && dy < 4;
    };

    const swallow = (e: MouseEvent) => {
      e.preventDefault();
      e.stopPropagation();
    };
    const onDown = (e: PointerEvent) => {
      if (press || e.button !== 0 || !isOnCat(e.clientX, e.clientY)) return;
      if (e.target instanceof Element && e.target.closest(HANDS_OFF)) return;
      press = { id: e.pointerId, x: e.clientX, y: e.clientY };
    };
    const onMove = (e: PointerEvent) => {
      const { clientX: x, clientY: y } = e;
      if (e.pointerType !== 'touch') Object.assign(world.pointer, { x, y, time: world.now });
      if (!press) {
        root.classList.toggle('cat-hover', e.pointerType !== 'touch' && isOnCat(x, y));
        return;
      }
      if (e.pointerId !== press.id) return;
      if (!cat.isHeld) {
        if (Math.hypot(x - press.x, y - press.y) < 5) return;
        window.getSelection()?.removeAllRanges();
        // Until it is let go, the page below feels nothing.
        Object.assign(layer.style, { pointerEvents: 'auto', cursor: 'grabbing' });
        cat.grab();
      }
      cat.carry(x, Math.min(y, world.floor.y - 8));
      schedule();
    };
    const onUp = (e: PointerEvent) => {
      if (e.pointerId !== press?.id) return;
      press = null;
      if (!cat.isHeld) return;
      Object.assign(layer.style, { pointerEvents: 'none', cursor: '' });
      // Letting go of the cat is not a click on what lies below.
      window.addEventListener('click', swallow, true);
      window.setTimeout(() => window.removeEventListener('click', swallow, true));
      world.measure();
      cat.drop();
      schedule();
    };
    // Carrying the cat must not scroll the page or drag what lies below.
    const keepStill = (e: Event) => {
      if (press) e.preventDefault();
    };

    const interval = window.setInterval(() => {
      if (!document.hidden) world.measure();
    }, 1000);
    window.addEventListener('scroll', remeasure, { passive: true });
    window.addEventListener('resize', remeasure);
    document.addEventListener('visibilitychange', onVisibility);
    window.addEventListener('pointerdown', onDown, true);
    window.addEventListener('pointermove', onMove);
    window.addEventListener('pointerup', onUp);
    window.addEventListener('pointercancel', onUp);
    window.addEventListener('dragstart', keepStill);
    if (navigator.maxTouchPoints > 0) window.addEventListener('touchmove', keepStill, { passive: false });
    update(performance.now());
    schedule();
    // Only in test builds (`vite build --mode cat-test`): lets a script drive the cat.
    if ((import.meta as any).env.MODE === 'cat-test') {
      Object.assign(window, { catTest: { cat, world, draw, CLIPS } });
    }

    return () => {
      cancelAnimationFrame(raf);
      window.clearTimeout(timer);
      window.clearInterval(interval);
      root.classList.remove('cat-hover');
      window.removeEventListener('scroll', remeasure);
      window.removeEventListener('resize', remeasure);
      document.removeEventListener('visibilitychange', onVisibility);
      window.removeEventListener('pointerdown', onDown, true);
      window.removeEventListener('pointermove', onMove);
      window.removeEventListener('pointerup', onUp);
      window.removeEventListener('pointercancel', onUp);
      window.removeEventListener('dragstart', keepStill);
      window.removeEventListener('touchmove', keepStill);
      world.destroy();
    };
  }, [atlas]);

  return (
    <div ref={layerRef} aria-hidden="true" style={{ position: 'fixed', inset: 0, pointerEvents: 'none', overflow: 'hidden', zIndex: 9000 }}>
      <canvas ref={canvasRef} data-cat-companion style={{ position: 'absolute', left: 0, top: 0, maxWidth: 'none', willChange: 'transform' }} />
    </div>
  );
}
