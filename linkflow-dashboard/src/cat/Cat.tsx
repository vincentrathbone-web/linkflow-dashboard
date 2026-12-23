import { lazy, Suspense, useEffect, useRef, useState } from 'react';
import {
  CAT_HEIGHT,
  CAT_WIDTH,
  PAW_OFFSET,
  createInitialCatState,
  resolveDrop,
  stepCat,
  type CatActivity,
  type CatExpression,
  type PerchTarget,
} from './catEngine';
import { CatAnimator, type FrameRef } from './catAnimator';
import { ATLAS_DENSITY, CLIPS, SCRUFF } from './sprites/catAtlas';

/** Only fetched if the realistic cat's picture sheet can't be loaded. */
const KawaiiCat = lazy(() => import('./sprites/KawaiiCat').then((m) => ({ default: m.KawaiiCat })));

const ATLAS_URL = new URL('./sprites/cat-atlas.webp', import.meta.url).href;

/** Redraw interval while the cat stays in one spot; its idle clips are slow. */
const IDLE_FRAME_MS = 1000 / 15;

/** Everything the cat can draw, in CSS px around its anchor (paws, centred). */
const STAGE = Object.values(CLIPS).reduce(
  (s, { box: [l, t, r, b] }) => ({
    // Symmetrical, because the cat is mirrored when it faces right.
    half: Math.max(s.half, -l, r),
    up: Math.max(s.up, -t),
    down: Math.max(s.down, b),
  }),
  { half: 0, up: 0, down: 0 },
);

/** Perch targets are any element in the document carrying data-cat-perch="true". */
function measurePerches(): PerchTarget[] {
  return Array.from(document.querySelectorAll<HTMLElement>('[data-cat-perch]')).map((node, index) => {
    const rect = node.getBoundingClientRect();
    return { id: node.dataset.catPerchId || `perch-${index}`, left: rect.left, top: rect.top, width: rect.width, height: rect.height };
  });
}

/**
 * Occasionally pulls a face. Kept on its own timer rather than in the
 * movement state machine, so the cat can smile or yawn regardless of what
 * it's currently doing.
 */
function startExpressions(set: (expression: CatExpression) => void): () => void {
  let timer = 0;
  const schedule = () => {
    timer = window.setTimeout(() => {
      const next: CatExpression = Math.random() < 0.55 ? 'smile' : 'yawn';
      set(next);
      timer = window.setTimeout(() => {
        set('neutral');
        schedule();
      }, next === 'yawn' ? 1800 : 1300);
    }, 5000 + Math.random() * 9000);
  };
  schedule();
  return () => window.clearTimeout(timer);
}

/** A soft patch of shade under the paws, so the cat stands on things. */
function drawShadow(ctx: CanvasRenderingContext2D, frame: FrameRef, alpha: number) {
  if (frame.clip === 'lifted' || frame.clip === 'climb') return;
  const [, , w, , ox] = CLIPS[frame.clip].frames[frame.index];
  const isLow = frame.clip.startsWith('lie') || frame.clip.startsWith('sit') || frame.clip === 'groom' || frame.clip === 'paw';
  const left = ox / ATLAS_DENSITY;
  const width = (w / ATLAS_DENSITY) * (isLow ? 0.92 : 0.68); // not under a raised tail
  ctx.save();
  ctx.translate(left + width / 2 + 2, -1);
  ctx.scale(width / 2, 3.2);
  const shade = ctx.createRadialGradient(0, 0, 0, 0, 0, 1);
  shade.addColorStop(0, `rgba(20, 24, 32, ${0.34 * alpha})`);
  shade.addColorStop(0.6, `rgba(20, 24, 32, ${0.16 * alpha})`);
  shade.addColorStop(1, 'rgba(20, 24, 32, 0)');
  ctx.fillStyle = shade;
  ctx.fillRect(-1, -1, 2, 2);
  ctx.restore();
}

function drawFrame(ctx: CanvasRenderingContext2D, atlas: CanvasImageSource, frame: FrameRef, alpha: number) {
  const [sx, sy, w, h, ox, oy] = CLIPS[frame.clip].frames[frame.index];
  ctx.save();
  ctx.scale(frame.facing, 1);
  drawShadow(ctx, frame, alpha);
  ctx.globalAlpha = alpha;
  ctx.drawImage(atlas, sx, sy, w, h, ox / ATLAS_DENSITY, oy / ATLAS_DENSITY, w / ATLAS_DENSITY, h / ATLAS_DENSITY);
  ctx.restore();
}

export function Cat({ enabled }: { enabled: boolean }) {
  const [atlas, setAtlas] = useState<HTMLImageElement | 'failed' | null>(null);

  useEffect(() => {
    if (!enabled || atlas) return;
    let isCurrent = true;
    const image = new Image();
    image.src = ATLAS_URL;
    image.decode().then(
      () => isCurrent && setAtlas(image),
      () => isCurrent && setAtlas('failed'),
    );
    return () => {
      isCurrent = false;
    };
  }, [enabled, atlas]);

  if (!enabled || !atlas) return null;
  return <LiveCat atlas={atlas === 'failed' ? null : atlas} />;
}

/**
 * Runs the cat. Position and picture are written straight to the DOM from one
 * loop rather than through React state: the cat is on screen all day, and
 * re-rendering 60 times a second just to sit still is wasted battery. The loop
 * drops to a slow tick while the cat stays put and stops while the page is
 * hidden.
 */
function LiveCat({ atlas }: { atlas: HTMLImageElement | null }) {
  const anchorRef = useRef<HTMLDivElement>(null);
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const hitRef = useRef<HTMLDivElement>(null);
  // Only the drawn fallback cat needs these in React.
  const [drawn, setDrawn] = useState<{ activity: CatActivity; facing: 1 | -1; expression: CatExpression; isDragging: boolean }>({
    activity: 'walking',
    facing: 1,
    expression: 'neutral',
    isDragging: false,
  });

  useEffect(() => {
    const anchor = anchorRef.current!;
    const hit = hitRef.current!;
    const canvas = canvasRef.current;
    const ctx = canvas?.getContext('2d') ?? null;
    const isStill = window.matchMedia('(prefers-reduced-motion: reduce)').matches;

    let state = createInitialCatState(window.innerWidth);
    let perches = measurePerches();
    let expression: CatExpression = 'neutral';
    // Dragging is handled entirely outside the stepCat simulation: picking the
    // cat up freezes its simulated state and the sprite follows the pointer.
    // Only on release does resolveDrop() decide where the cat ends up.
    let drag: { x: number; y: number; id: number; sway: number } | null = null;
    // With reduced motion the cat just sits wherever it is put.
    const animator = new CatAnimator(isStill ? 'sit' : 'stand', state.facing);

    let last = performance.now();
    let raf = 0;
    let timer = 0;
    let drawnKey = '';
    let hitKey = '';
    let wasTravelling = false;

    const place = () => {
      let { x } = state;
      let y = window.innerHeight - state.y;
      let turn = '';
      if (drag) {
        // Hang the cat from its scruff, not its middle.
        const facing = shownFacing;
        x = drag.x - SCRUFF.x * facing;
        y = drag.y - SCRUFF.y;
        turn = ` rotate(${drag.sway.toFixed(2)}deg)`;
        anchor.style.transformOrigin = `${SCRUFF.x * facing}px ${SCRUFF.y}px`;
      }
      anchor.style.transform = `translate(${x.toFixed(2)}px, ${y.toFixed(2)}px)${turn}`;
    };

    let shownFacing: 1 | -1 = state.facing;

    const draw = (frame: FrameRef) => {
      shownFacing = frame.facing;
      const [l, t, r, b] = CLIPS[frame.clip].box;
      const nextHit = `${frame.clip}${frame.facing}`;
      if (atlas && nextHit !== hitKey) {
        hitKey = nextHit;
        hit.style.left = `${frame.facing === 1 ? l : -r}px`;
        hit.style.top = `${t}px`;
        hit.style.width = `${r - l}px`;
        hit.style.height = `${b - t}px`;
      }
      if (!canvas || !ctx || !atlas) return;
      const dpr = window.devicePixelRatio || 1;
      const { fade } = animator;
      const key = `${frame.clip}${frame.index}${frame.facing}${dpr}${fade ? fade.amount : ''}`;
      if (key === drawnKey) return;
      drawnKey = key;
      const width = Math.ceil(STAGE.half * 2 * dpr);
      const height = Math.ceil((STAGE.up + STAGE.down) * dpr);
      if (canvas.width !== width || canvas.height !== height) {
        canvas.width = width;
        canvas.height = height;
      }
      ctx.setTransform(1, 0, 0, 1, 0, 0);
      ctx.clearRect(0, 0, width, height);
      ctx.setTransform(dpr, 0, 0, dpr, STAGE.half * dpr, STAGE.up * dpr);
      ctx.imageSmoothingQuality = 'high';
      if (fade) {
        // Adding the two keeps the cat solid where both frames overlap.
        ctx.globalCompositeOperation = 'lighter';
        drawFrame(ctx, atlas, fade.from, 1 - fade.amount);
        drawFrame(ctx, atlas, frame, fade.amount);
        ctx.globalCompositeOperation = 'source-over';
      } else {
        drawFrame(ctx, atlas, frame, 1);
      }
    };

    const update = (now: number) => {
      const dt = Math.min(80, Math.max(0, now - last)); // clamp so a pause doesn't teleport the cat
      last = now;
      const before = state;
      // Without pictures there are no in-between clips to wait for.
      if (!isStill && !drag && !(atlas && animator.isSettling)) state = stepCat(state, dt, window.innerWidth, perches);
      if (drag) drag.sway *= Math.exp(-dt / 160);
      const activity: CatActivity = isStill ? 'sitting' : state.activity;
      const frame = animator.update(dt, {
        activity,
        facing: state.facing,
        expression: isStill ? 'neutral' : expression,
        isDragging: Boolean(drag),
      });
      wasTravelling = before.x !== state.x || before.y !== state.y;
      draw(frame);
      if (!atlas) {
        shownFacing = state.facing;
        const isDragging = Boolean(drag);
        setDrawn((d) =>
          d.activity === activity && d.facing === state.facing && d.expression === expression && d.isDragging === isDragging
            ? d
            : { activity, facing: state.facing, expression, isDragging },
        );
      }
      place();
    };

    const schedule = () => {
      cancelAnimationFrame(raf);
      window.clearTimeout(timer);
      if (document.hidden) return;
      const isBusy = drag || wasTravelling || animator.isSettling || animator.fade;
      if (isBusy) raf = requestAnimationFrame(tick);
      else if (!isStill) timer = window.setTimeout(() => tick(performance.now()), IDLE_FRAME_MS);
    };
    const tick = (now: number) => {
      update(now);
      schedule();
    };
    const wake = () => {
      update(performance.now());
      schedule();
    };

    const remeasure = () => {
      perches = measurePerches();
      wake();
    };
    const onVisibility = () => {
      last = performance.now();
      schedule();
    };

    const onDown = (e: PointerEvent) => {
      if (drag || e.button !== 0) return;
      e.preventDefault();
      drag = { x: e.clientX, y: e.clientY, id: e.pointerId, sway: 0 };
      hit.style.cursor = 'grabbing';
      wake();
    };
    // Move/up listeners live on window (not the sprite element) so a fast
    // drag that outruns the cat's small hitbox doesn't drop the gesture.
    const onMove = (e: PointerEvent) => {
      if (!drag || e.pointerId !== drag.id) return;
      if (!isStill) drag.sway = Math.max(-28, Math.min(28, drag.sway + (e.clientX - drag.x) * 0.5));
      drag.x = e.clientX;
      drag.y = e.clientY;
    };
    const onUp = (e: PointerEvent) => {
      if (!drag || e.pointerId !== drag.id) return;
      drag = null;
      hit.style.cursor = 'grab';
      perches = measurePerches();
      state = resolveDrop(state, e.clientX, e.clientY, window.innerWidth, perches);
      wake();
    };

    // Rects are re-measured on scroll/resize and every couple of seconds to
    // catch layout changes (content reflow, collapsed sections).
    const interval = window.setInterval(() => {
      if (!document.hidden) perches = measurePerches();
    }, 1500);
    const stopExpressions = startExpressions((next) => {
      expression = next;
    });
    window.addEventListener('scroll', remeasure, { passive: true });
    window.addEventListener('resize', remeasure);
    document.addEventListener('visibilitychange', onVisibility);
    hit.addEventListener('pointerdown', onDown);
    window.addEventListener('pointermove', onMove);
    window.addEventListener('pointerup', onUp);
    window.addEventListener('pointercancel', onUp);
    wake();

    return () => {
      cancelAnimationFrame(raf);
      window.clearTimeout(timer);
      window.clearInterval(interval);
      stopExpressions();
      window.removeEventListener('scroll', remeasure);
      window.removeEventListener('resize', remeasure);
      document.removeEventListener('visibilitychange', onVisibility);
      hit.removeEventListener('pointerdown', onDown);
      window.removeEventListener('pointermove', onMove);
      window.removeEventListener('pointerup', onUp);
      window.removeEventListener('pointercancel', onUp);
    };
  }, [atlas]);

  return (
    <div aria-hidden="true" style={{ position: 'fixed', inset: 0, pointerEvents: 'none', overflow: 'hidden', zIndex: 9000 }}>
      {/* A zero-size point where the paws touch down; everything hangs off it. */}
      <div ref={anchorRef} data-cat-companion style={{ position: 'absolute', left: 0, top: 0, width: 0, height: 0, willChange: 'transform' }}>
        {atlas ? (
          <canvas
            ref={canvasRef}
            style={{
              position: 'absolute',
              left: -STAGE.half,
              top: -STAGE.up,
              width: STAGE.half * 2,
              height: STAGE.up + STAGE.down,
              maxWidth: 'none',
            }}
          />
        ) : (
          <div
            style={{
              position: 'absolute',
              left: -CAT_WIDTH / 2,
              top: PAW_OFFSET - CAT_HEIGHT,
              width: CAT_WIDTH,
              height: CAT_HEIGHT,
              transform: `scaleX(${drawn.facing})`,
            }}
          >
            <Suspense fallback={null}>
              <KawaiiCat {...drawn} />
            </Suspense>
          </div>
        )}
        <div
          ref={hitRef}
          style={{
            position: 'absolute',
            left: -CAT_WIDTH / 2,
            top: PAW_OFFSET - CAT_HEIGHT,
            width: CAT_WIDTH,
            height: CAT_HEIGHT,
            pointerEvents: 'auto',
            touchAction: 'none',
            cursor: 'grab',
          }}
        />
      </div>
    </div>
  );
}
