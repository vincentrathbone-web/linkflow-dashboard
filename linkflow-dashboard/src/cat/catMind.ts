/**
 * What the cat does and how it moves. No DOM here: CatWorld supplies the
 * surfaces and Cat.tsx draws whatever `clip`, `frame`, `x` and `feet` say.
 *
 * Every behaviour is a generator that is resumed once per step with the
 * seconds that have passed. That keeps a move like "crouch, leap, land,
 * recover" readable from top to bottom, and lets one behaviour run another.
 *
 * Rules that must hold: the cat always faces the way it moves, only travels in
 * clips made for travelling, and climbs on the outside of a card, belly to it.
 */
import { CLIPS, type ClipName } from './sprites/catAtlas';
import { between, clamp, pick } from './catMath';
import type { CatWorld, Surface, Tile } from './catWorld';

type Act<T = void> = Generator<void, T, number>;
type Dir = 1 | -1;
type Posture = 'stand' | 'sit' | 'lie' | 'nap';
export type Doing = 'link' | 'climb' | 'peek' | 'scratch' | 'nap' | 'wash' | 'stretch' | 'reach' | 'wander' | 'rest';

const FPS = 24;
/** Seconds in which one clip dissolves into the next. */
const DISSOLVE = 0.13;
const seconds = (clip: ClipName, fps = FPS) => CLIPS[clip].length / fps;

/** Standing, sitting, lying and napping, and the clips that link them. */
const POSTURES: Posture[] = ['stand', 'sit', 'lie', 'nap'];
const POSTURE_STEPS: ClipName[] = ['standSit', 'sitLie', 'lieSleep'];

/** Clips in which nothing travels, so a slow redraw is enough. */
const RESTING = new Set<ClipName>(['sit', 'sitBlink', 'look', 'lie', 'sleep']);

/** Clips whose last picture runs on into their first. */
const LOOPS = new Set<ClipName>(['sit', 'lie', 'sleep', 'wash', 'walk', 'trot', 'climb', 'hang', 'peek', 'scratch', 'wiggle', 'held']);

/** What an idle cat gets up to: mostly nothing much, this is a work screen. */
const HABITS: [Doing, number][] = [
  ['rest', 26],
  ['wash', 16],
  ['nap', 13],
  ['wander', 14],
  ['link', 9],
  ['climb', 9],
  ['peek', 4],
  ['scratch', 5],
  ['stretch', 4],
];
/** A livelier start, so the cat says hello. */
const HELLO: Doing[] = ['climb', 'link', 'wash'];

interface Pose {
  clip: ClipName;
  frame: number;
  /** How far it is on its way to the next picture, 0-1. */
  blend: number;
  dir: Dir;
}

/** One picture to draw and its share of the whole; the shares add up to 1. */
export type Layer = [clip: ClipName, frame: number, dir: Dir, share: number];

interface Hop {
  from: number;
  to: number;
  cost: number;
}
type Leg = { to: Surface; hop: Hop } | { to: Surface; side: Dir };

export class CatMind {
  x: number;
  /** Direction it faces; 1 is right. The pictures face left. */
  dir: Dir = 1;
  clip: ClipName = 'sit';
  frame = 0;
  /** How far it is on its way to the next picture, 0-1. */
  blend = 0;
  /** Poses still dissolving, oldest first, each into the one after it. */
  private past: (Pose & { fade: number })[] = [];
  /** What it stands on; null while airborne, climbing or held. */
  on: Surface | null;
  /** Card it is hiding behind. */
  behind: Surface | null = null;
  isHidden = false;
  isHeld = false;

  private airY = 0;
  /** Surface it is leaping to or climbing. */
  private target: Surface | null = null;
  private posture: Posture = 'sit';
  private stride = 0;
  private heldTime = 0;
  private lostTime = 0;
  /** Seconds until it is interested in the pointer again. */
  private patience = 8;
  private order: Doing | null = null;
  private hello = [...HELLO];
  private act: Act;

  constructor(
    private world: CatWorld,
    private isStill: boolean,
  ) {
    this.on = world.floor;
    this.x = world.width / 2;
    this.act = this.live();
    this.act.next();
  }

  /** Where its paws are. */
  get feet(): number {
    return this.on ? this.world.top(this.on, this.x) : this.airY;
  }

  get isResting(): boolean {
    return !this.isHeld && this.on !== null && this.past.length === 0 && RESTING.has(this.clip);
  }

  /** What to draw. Mixed by share, a solid cat stays solid. */
  get layers(): Layer[] {
    const layers: Layer[] = [];
    let left = 1;
    const add = ({ clip, frame, blend, dir }: Pose, share: number) => {
      const n = CLIPS[clip].length;
      const next = LOOPS.has(clip) ? (frame + 1) % n : Math.min(frame + 1, n - 1);
      if (share * (1 - blend) > 0) layers.push([clip, frame, dir, share * (1 - blend)]);
      if (share * blend > 0) layers.push([clip, next, dir, share * blend]);
    };
    const poses: Pose[] = [...this.past, this];
    for (let i = poses.length - 1; i >= 0; i--) {
      const older = i > 0 ? this.past[i - 1].fade / DISSOLVE : 0;
      add(poses[i], left * (1 - older));
      left *= older;
    }
    return layers;
  }

  /** Asks for something particular next; it finishes what it is doing first. */
  ask(what: Doing) {
    this.order = what;
  }

  step(dt: number) {
    for (const pose of this.past) pose.fade -= dt;
    // Whatever is older than a finished dissolve is out of sight.
    while (this.past.some((pose) => pose.fade <= 0)) this.past.shift();
    this.patience -= dt;
    if (this.isHeld) {
      this.heldTime += dt;
      this.show('held', this.isStill ? 0 : (this.heldTime * 12) % CLIPS.held.length);
      return;
    }
    if (this.on?.isGone || this.target?.isGone || this.behind?.isGone) this.fall();
    if (this.on) {
      const { x, w } = this.on;
      if (this.on.kind === 'floor') this.x = clamp(this.x, x - this.world.unit, x + w + this.world.unit);
      else if (this.x < x - 2 || this.x > x + w + 2) this.fall();
    }
    this.comeBackWhenLost(dt);
    this.act.next(dt);
  }

  /* Being picked up */

  grab() {
    this.past = [];
    this.isHeld = true;
    this.on = this.target = this.behind = null;
    this.isHidden = false;
    this.posture = 'stand';
  }

  /** Held by the scruff at this point. */
  carry(x: number, y: number) {
    this.x = x - this.dir * 0.25 * this.world.unit;
    this.airY = y + 1.62 * this.world.unit;
  }

  /** Lets go: it falls to the first surface below its paws. */
  drop() {
    this.isHeld = false;
    this.fall();
  }

  private fall() {
    const { world } = this;
    const u = world.unit;
    const y = this.feet;
    const x = clamp(this.x, 20, world.width - 20);
    let landing = world.floor;
    for (const s of world.surfaces) {
      if (s.isGone || x <= s.x || x >= s.x + s.w || world.top(s, x) < y - u) continue;
      if (world.top(s, x) < world.top(landing, x)) landing = s;
    }
    this.x = x;
    this.airY = y;
    this.on = this.behind = null;
    this.isHidden = false;
    this.posture = 'stand';
    this.act = this.tumble(landing, y);
    this.act.next();
  }

  private *tumble(landing: Surface, y: number): Act {
    const { world } = this;
    const x = this.within(landing, this.x);
    const height = Math.max(0, world.top(landing, x) - y);
    if (this.isStill) {
      this.x = x;
      this.on = landing;
      this.target = null;
    } else {
      this.target = landing;
      yield* this.fly('down', 0.62, 0.94, clamp(Math.sqrt(height / 900), 0.12, 0.8), x, () => world.top(landing, x), 0, 2);
      this.land(landing, clamp(90 + height * 0.6, 90, 300));
      yield* this.play('down', { from: 0.94 });
    }
    yield* this.live();
  }

  /** Scrolled out of view for a while: it strolls back in along the floor. */
  private comeBackWhenLost(dt: number) {
    const { world } = this;
    const isLost = !this.behind && (this.feet < 40 || this.feet > world.floor.y + 3 * world.unit);
    this.lostTime = isLost ? this.lostTime + dt : 0;
    if (this.lostTime < 1.5) return;
    this.lostTime = 0;
    const side: Dir = this.x < world.width / 2 ? -1 : 1;
    this.on = world.floor;
    this.target = null;
    this.posture = 'stand';
    this.past = [];
    if (this.isStill) {
      this.x = this.within(world.floor, this.x);
      return;
    }
    this.x = side < 0 ? -world.unit : world.width + world.unit;
    this.dir = side < 0 ? 1 : -1;
    this.act = this.live(side < 0 ? 2.5 * world.unit : world.width - 2.5 * world.unit);
    this.act.next();
  }

  /* Pictures */

  private show(clip: ClipName, frame: number) {
    if (clip !== this.clip) this.dissolve();
    const last = CLIPS[clip].length - 1;
    const at = clamp(frame, 0, LOOPS.has(clip) ? last + 0.999 : last);
    this.clip = clip;
    this.frame = Math.floor(at);
    this.blend = at - this.frame;
  }

  /** Lets the current pose melt into whatever is shown next. */
  private dissolve() {
    this.past.push({ clip: this.clip, frame: this.frame, blend: this.blend, dir: this.dir, fade: DISSOLVE });
  }

  /** Switches picture without a dissolve, for when the cat was out of sight. */
  private cut(clip: ClipName) {
    this.past = [];
    this.clip = clip;
    this.frame = this.blend = 0;
  }

  private *wait(time: number): Act {
    for (let t = 0; t < time; t += yield);
  }

  /** Plays a clip once, or from/to a time in it, calling `cues` on the way. */
  private *play(
    clip: ClipName,
    { fps = FPS, from = 0, to = seconds(clip, fps), cues = [] }: { fps?: number; from?: number; to?: number; cues?: [number, () => void][] } = {},
  ): Act {
    let done = 0;
    for (let t = from; t < to; t += yield) {
      this.show(clip, t * fps);
      while (done < cues.length && t >= cues[done][0]) cues[done++][1]();
    }
  }

  private *rewind(clip: ClipName, fps = FPS): Act {
    const n = CLIPS[clip].length;
    for (let t = 0; t * fps < n; t += yield) this.show(clip, n - 1 - t * fps);
  }

  private *loop(clip: ClipName, fps: number, time: number, isDone?: () => unknown): Act {
    for (let t = 0; t < time && !isDone?.(); t += yield) this.show(clip, (t * fps) % CLIPS[clip].length);
  }

  /* Moving about */

  /** Goes through the in-between poses until it stands, sits, lies or naps. */
  private *settle(posture: Posture): Act {
    const goal = POSTURES.indexOf(posture);
    for (let at = POSTURES.indexOf(this.posture); at !== goal; this.posture = POSTURES[at]) {
      if (goal > at) yield* this.play(POSTURE_STEPS[at++], { fps: 22 });
      else yield* this.rewind(POSTURE_STEPS[--at], 26);
    }
  }

  private *face(dir: Dir): Act {
    yield* this.settle('stand');
    if (this.dir === dir) return;
    const n = CLIPS.turn.length;
    for (let t = 0; t < 0.2; t += yield) this.show('turn', (t / 0.2) * n);
    // Now it faces us; the mirrored picture is lit from the other side.
    this.dissolve();
    this.dir = dir;
    for (let t = 0; t < 0.2; t += yield) this.show('turn', n - 1 - (t / 0.2) * n);
  }

  /** Walks, or trots when it is far. Paws and ground stay in step. */
  private *walk(x: number): Act {
    const u = this.world.unit;
    if (Math.abs(x - this.x) < 4) return;
    yield* this.face(x > this.x ? 1 : -1);
    const isFar = Math.abs(x - this.x) > 5.5 * u;
    const clip = isFar ? 'trot' : 'walk';
    const stride = isFar ? 1.25 : 0.8;
    const rate = isFar ? 2.1 : 1.12;
    let warmth = 0;
    for (;;) {
      const dt = yield;
      warmth = Math.min(1, warmth + dt * 5);
      const left = Math.abs(x - this.x);
      const steps = rate * (0.45 + 0.55 * Math.min(warmth, left / (0.5 * u))) * dt;
      const move = steps * stride * u;
      this.stride = (this.stride + steps) % 1;
      if (left <= move) {
        this.x = x;
        return;
      }
      this.x += this.dir * move;
      this.show(clip, this.stride * CLIPS[clip].length);
    }
  }

  /**
   * Through the air while clip time runs a -> b. `arc` is the extra height;
   * `power` below 1 starts fast (leaping up), above 1 ends fast (falling).
   */
  private *fly(clip: ClipName, a: number, b: number, time: number, x: number, y: () => number, arc: number, power: number): Act {
    const x0 = this.x;
    const y0 = this.feet;
    this.airY = y0;
    this.on = null;
    for (let t = 0; t < time; t += yield) {
      const u = t / time;
      const p = power > 1 ? u ** power : 1 - (1 - u) ** (1 / power);
      this.x = x0 + (x - x0) * u;
      this.airY = y0 + (y() - y0) * p - 4 * arc * u * (1 - u);
      this.show(clip, (a + (b - a) * u) * FPS);
    }
    this.x = x;
    this.airY = y();
  }

  private land(s: Surface, force: number) {
    this.on = s;
    this.target = null;
    this.world.push(s, this.x, force, 1);
  }

  private *leap(s: Surface, x: number): Act {
    const { world } = this;
    const u = world.unit;
    yield* this.face(x >= this.x ? 1 : -1);
    const from = this.on!;
    const isUp = world.top(s, x) < world.top(from, this.x) - 4;
    const clip = isUp ? 'jump' : 'down';
    const [takeOff, touchDown] = isUp ? [0.66, 1] : [0.58, 0.94];
    this.target = s;
    yield* this.play(clip, { to: takeOff });
    world.push(from, this.x, 90, 1);
    const dy = Math.abs(world.top(s, x) - world.top(from, this.x));
    const dx = Math.abs(x - this.x);
    const time = clamp(0.26 + dy / 950 + dx / 1200, 0.34, 0.72);
    yield* this.fly(clip, takeOff, touchDown, time, x, () => world.top(s, x), (isUp ? 0.45 : 0.3) * u + dx * 0.1, isUp ? 0.6 : 1.8);
    this.land(s, isUp ? 150 : clamp(130 + dy * 0.5, 130, 300));
    yield* this.play(clip, { from: touchDown });
  }

  /** Jumps onto a card's side, climbs, hangs from the edge and pulls itself up. */
  private *climb(s: Surface, side: Dir, hang: number): Act {
    const { world } = this;
    const u = world.unit;
    const edge = () => (side < 0 ? s.x : s.x + s.w);
    const dir: Dir = side < 0 ? 1 : -1;
    yield* this.walk(clamp(edge() - dir * 1.75 * u, 0.7 * u, world.width - 0.7 * u));
    yield* this.face(dir);
    this.target = s;
    yield* this.play('jump', { to: 0.66 });
    world.push(this.on, this.x, 60, 0);
    const wallX = () => edge() + dir * 0.5 * u;
    const goal = () => world.top(s, edge());
    /** How far below the edge it still is; the cat stays on a scrolling card. */
    let below = Math.max(0, world.floor.y - 2.35 * u - goal());
    const rise = Math.max(0, world.floor.y - 1.9 * u - goal() - below);
    const startX = edge() - dir * 0.35 * u;
    yield* this.fly('jump', 0.66, 0.76, 0.24 + rise / 900, startX, () => goal() + below + 2 * u, 0.1 * u, 0.6);
    this.x = wallX();
    this.airY = goal() + below;
    this.cut('climb');
    world.push(s, edge(), 60, 2.4);
    world.scratchMarks(edge(), this.airY + 0.3 * u, dir);
    for (let reach = 0; below > 0.5; ) {
      const dt = yield;
      reach = (reach + dt * 1.35) % 1;
      below = Math.max(0, below - dt * 0.7 * u);
      this.x = wallX();
      this.airY = goal() + below;
      this.show('climb', reach * CLIPS.climb.length);
    }
    world.push(s, edge(), 70, 2.4);
    for (let t = 0; t < hang; t += yield) {
      this.x = wallX();
      this.airY = goal();
      this.show('hang', (t * 13) % CLIPS.hang.length);
    }
    for (let t = 0; t < seconds('pull'); t += yield) {
      this.x = wallX();
      this.airY = t < 0.5 ? goal() : world.top(s, this.x);
      this.show('pull', t * FPS);
    }
    this.land(s, 20);
  }

  /* Finding a way: every surface is a stepping stone */

  /** Nearest spot on a surface where the whole cat fits. */
  private within(s: Surface, x: number): number {
    const margin = Math.min(0.8 * this.world.unit, s.w * 0.35);
    return clamp(x, s.x + margin, s.x + s.w - margin);
  }

  /** The best take-off and landing spots for one leap, if it can be done. */
  private hop(a: Surface, b: Surface, x: number): Hop | null {
    const u = this.world.unit;
    const rise = a.y - b.y;
    if (rise > 4.1 * u) return null;
    const far = (rise < 0 ? 7 : 5.4) * u;
    const want = clamp(Math.abs(rise) * 0.5, 1.6 * u, 3 * u);
    const start = this.within(a, x);
    let best: Hop | null = null;
    for (const at of [x, b.x - want, b.x + b.w + want, -1e9, 1e9]) {
      const from = this.within(a, at);
      for (const dir of [1, -1]) {
        const to = this.within(b, from + dir * want);
        const reach = Math.abs(to - from);
        if (reach < 1.3 * u || reach > far || Math.sign(to - from) !== dir) continue;
        const cost = Math.abs(from - start) + reach * 0.2;
        if (!best || cost < best.cost) best = { from, to, cost };
      }
    }
    return best;
  }

  /** Sides of a card it could climb from the floor. */
  private openSides(s: Surface): Dir[] {
    const { floor, unit } = this.world;
    if (s.kind !== 'card' || floor.y - s.y < 2 * unit || s.y + s.h < floor.y - 3 * unit) return [];
    return ([-1, 1] as Dir[]).filter((side) => !this.world.isBlocked(s, side));
  }

  private route(goal: Surface): Leg[] | null {
    const { surfaces, floor } = this.world;
    const queue: { at: Surface; x: number; cost: number; legs: Leg[] }[] = [{ at: this.on!, x: this.x, cost: 0, legs: [] }];
    const done = new Set<Surface>();
    while (queue.length) {
      queue.sort((a, b) => a.cost - b.cost);
      const { at, x, cost, legs } = queue.shift()!;
      if (at === goal) return legs;
      if (done.has(at)) continue;
      done.add(at);
      for (const to of surfaces) {
        if (done.has(to)) continue;
        const hop = this.hop(at, to, x);
        if (hop) queue.push({ at: to, x: hop.to, cost: cost + 260 + hop.cost, legs: [...legs, { to, hop }] });
        if (at !== floor) continue;
        for (const side of this.openSides(to)) {
          const edge = side < 0 ? to.x : to.x + to.w;
          queue.push({ at: to, x: edge, cost: cost + 430 + Math.abs(edge - x), legs: [...legs, { to, side }] });
        }
      }
    }
    return null;
  }

  /** Gets to a spot on any surface. The way is worked out again after each leap. */
  private *go(s: Surface, x: number): Act<boolean> {
    for (let k = 0; k < 7 && this.on !== s; k++) {
      if (!this.world.surfaces.includes(s)) return false;
      const leg = this.route(s)?.[0];
      if (!leg) return false;
      if ('side' in leg) {
        yield* this.climb(leg.to, leg.side, 0.55);
      } else {
        yield* this.walk(leg.hop.from);
        // The page may have scrolled while it walked.
        const hop = this.hop(this.on!, leg.to, this.x);
        if (!hop || !this.world.surfaces.includes(leg.to)) continue;
        yield* this.walk(hop.from);
        yield* this.leap(leg.to, this.within(leg.to, hop.to));
      }
    }
    if (this.on !== s) return false;
    yield* this.walk(this.within(s, x));
    return true;
  }

  /* The pointer */

  private get hasSeenPointer(): boolean {
    return this.world.now - this.world.pointer.time < 2.6;
  }

  /** Frame of the `look` clip (three heights of five directions) nearest the pointer. */
  private gaze(): number {
    const { unit: u, pointer } = this.world;
    const ahead = (pointer.x - this.x - this.dir * 0.65 * u) * this.dir;
    const above = this.feet - u - pointer.y;
    const depth = 1.9 * u;
    const turn = Math.atan2(depth, ahead) * 57.3 - 30;
    const turns = [-10, 12, 34, 56, 76];
    const nearest = turns.reduce((best, a, i) => (Math.abs(a - turn) < Math.abs(turns[best] - turn) ? i : best), 0);
    const pitch = Math.atan2(above, Math.hypot(ahead, depth)) * 57.3;
    return (pitch > 13 ? 0 : pitch < -24 ? 2 : 1) * 5 + nearest;
  }

  private get isInterested(): boolean {
    return !this.isStill && this.patience <= 0 && this.hasSeenPointer && this.on !== null && this.posture !== 'nap';
  }

  /** The pointer moves along the same surface, close enough to pounce on. */
  private get hasPrey(): boolean {
    if (!this.isInterested) return false;
    const { unit: u, pointer } = this.world;
    const { x, w } = this.on!;
    const away = Math.abs(pointer.x - this.x);
    const up = this.feet - pointer.y;
    return away > 1.7 * u && away < 7 * u && up > -0.5 * u && up < 1.6 * u && pointer.x > x + 0.4 * u && pointer.x < x + w - 0.2 * u;
  }

  /** The pointer hangs above its head, within a paw's reach. */
  private get canReach(): boolean {
    if (!this.isInterested || this.posture !== 'sit') return false;
    const { unit: u, pointer } = this.world;
    const ahead = (pointer.x - this.x) * this.dir;
    const up = this.feet - pointer.y;
    return ahead > -0.5 * u && ahead < 1.7 * u && up > 1.1 * u && up < 3 * u;
  }

  private *reach(): Act {
    yield* this.settle('sit');
    yield* this.play('reach');
    this.patience = between(6, 14);
  }

  private *pounce(): Act {
    const { world } = this;
    const u = world.unit;
    yield* this.face(world.pointer.x > this.x ? 1 : -1);
    yield* this.play('crouch');
    yield* this.loop('wiggle', 22, between(0.7, 1.3));
    const s = this.on!;
    const x = this.within(s, this.x + this.dir * clamp((world.pointer.x - this.x) * this.dir - u, 0.7 * u, 3.4 * u));
    yield* this.play('pounce', { to: 0.24 });
    world.push(s, this.x, 70, 1);
    const far = Math.abs(x - this.x);
    this.target = s;
    yield* this.fly('pounce', 0.24, 0.5, clamp(0.2 + far / 900, 0.24, 0.42), x, () => world.top(s, x), 0.25 * u + far * 0.12, 0.8);
    this.land(s, 140);
    world.puff(this.x + this.dir * u, this.feet);
    yield* this.play('pounce', { from: 0.5 });
    this.patience = between(20, 45);
  }

  /* Things it does */

  /** Sits, blinks and watches the pointer. */
  private *sit(time: number): Act {
    yield* this.settle('sit');
    let looking = 7;
    let hold = 0;
    let blink = between(1.5, 4);
    for (let t = 0; t < time && !this.order && !this.hasPrey; ) {
      const dt = yield;
      t += dt;
      hold -= dt;
      blink -= dt;
      if (this.canReach) {
        yield* this.reach();
      } else if (this.hasSeenPointer) {
        if (hold <= 0) {
          const next = this.gaze();
          if (next !== looking) {
            hold = DISSOLVE;
            if (this.clip === 'look') this.dissolve();
          }
          looking = next;
        }
        this.show('look', looking);
      } else if (blink < 0.16) {
        this.show('sitBlink', blink < 0.05 || blink > 0.12 ? 0 : 1);
        if (blink <= 0) blink = between(2, 5);
      } else {
        this.show('sit', (t * 6) % CLIPS.sit.length);
      }
    }
  }

  private get cards(): Surface[] {
    return this.world.surfaces.filter((s) => s.kind === 'card');
  }

  /** Taps a link, knocks out a copy of its icon and bats that away. */
  private *playWithLink(): Act {
    const { world } = this;
    const u = world.unit;
    const rows = world.surfaces.filter((s) => s.kind === 'row' && s.w > 2.5 * u);
    if (!rows.length || world.toy) return;
    const row = pick(rows);
    const tile: Tile = pick(row.tiles);
    const middle = () => tile.x + tile.w / 2;
    const spot = (d: Dir) => middle() - d * 0.95 * u;
    let dir: Dir = middle() < row.x + row.w / 2 ? -1 : 1;
    if (this.within(row, spot(dir)) !== spot(dir)) dir = dir === 1 ? -1 : 1;
    if (!(yield* this.go(row, spot(dir)))) return;
    yield* this.face(dir);
    yield* this.play('pat', {
      cues: [
        [0.36, () => world.wobble(tile, 1)],
        [0.56, () => world.wobble(tile, -1)],
        [
          0.76,
          () => {
            world.wobble(tile, 1.6);
            world.popToy(tile, row, clamp(this.x + dir * 1.25 * u, row.x + 8, row.x + row.w - 8));
          },
        ],
      ],
    });
    yield* this.wait(0.15);
    if (world.toy) {
      const beside = world.toy.x - dir * 1.12 * u;
      if (Math.abs(beside - this.x) > 3 && this.within(row, beside) === beside) yield* this.walk(beside);
      yield* this.face(dir);
      yield* this.play('swat', {
        cues: [
          [0.41, () => world.nudgeToy(dir * 5)],
          [0.62, () => world.nudgeToy(dir * 6)],
          [0.85, () => world.batToy(dir)],
        ],
      });
    }
    yield* this.sit(1.6);
  }

  /** Drops behind a card, peeks over its edge twice and jumps back up. */
  private *hideAndPeek(): Act {
    const { world } = this;
    const u = world.unit;
    if (this.on?.kind !== 'card') {
      const { cards } = this;
      if (!cards.length || !(yield* this.go(pick(cards), world.width * Math.random()))) return;
    }
    const card = this.on!;
    yield* this.face(this.x < card.x + card.w / 2 ? 1 : -1);
    yield* this.play('down', { to: 0.58 });
    this.behind = card;
    const x = this.x;
    yield* this.fly('down', 0.58, 0.8, 0.42, x + this.dir * 0.6 * u, () => world.top(card, x) + 2.4 * u, 0.3 * u, 1.6);
    this.isHidden = true;
    yield* this.wait(0.9);
    for (let k = 0; k < 2; k++) {
      this.x = this.within(card, card.x + card.w * between(0.12, 0.88));
      this.isHidden = false;
      this.cut('peek');
      for (let t = 0; t < 0.3; t += yield) this.airY = world.top(card, this.x) + (1 - t / 0.3) ** 2 * u;
      for (let t = 0, time = between(1.4, 2.2); t < time; t += yield) {
        this.airY = world.top(card, this.x);
        this.show('peek', (t * 7) % CLIPS.peek.length);
      }
      for (let t = 0; t < 0.16; t += yield) this.airY = world.top(card, this.x) + (t / 0.16) * u;
      this.isHidden = true;
      yield* this.wait(0.5);
    }
    const landing = this.within(card, this.x + this.dir * 1.1 * u);
    if (landing !== this.x) this.dir = landing > this.x ? 1 : -1;
    this.airY = world.top(card, this.x) + 2 * u;
    this.isHidden = false;
    this.cut('jump');
    yield* this.fly('jump', 0.72, 1, 0.46, landing, () => world.top(card, landing), 0.75 * u, 0.6);
    this.behind = null;
    this.land(card, 150);
    yield* this.play('jump', { from: 1 });
  }

  /** Rubs a cheek along a card that reaches the floor, then scratches it. No such card in view: plays instead. */
  private *scratch(): Act {
    const { world } = this;
    const { floor, unit: u } = world;
    const posts = this.cards
      .filter((s) => s.y + s.h > floor.y - 1.2 * u && s.y < floor.y - 1.8 * u)
      .flatMap((s) => [
        { s, edge: () => s.x, dir: 1 as Dir },
        { s, edge: () => s.x + s.w, dir: -1 as Dir },
      ])
      .filter(({ edge, dir }) => (dir > 0 ? edge() > 1.9 * u : edge() < world.width - 1.9 * u))
      .sort((a, b) => Math.abs(a.edge() - this.x) - Math.abs(b.edge() - this.x));
    if (!posts.length) return yield* this.playWithLink();
    const { s, edge, dir } = posts[0];
    if (!(yield* this.go(floor, edge() - dir * 1.08 * u))) return;
    yield* this.face(dir);
    const lean = () => world.push(s, edge(), 14, 1);
    yield* this.play('rub', { fps: 20, cues: [[0.5, lean], [0.95, lean]] });
    yield* this.walk(edge() - dir * 2.2 * u);
    yield* this.face(dir);
    yield* this.walk(edge() - dir * 0.66 * u);
    yield* this.play('scratchIn');
    let strokes = 0;
    for (let t = 0; t < 2.7; t += yield) {
      this.show('scratch', (t * FPS) % CLIPS.scratch.length);
      if (t / 0.25 < strokes + 1) continue;
      strokes++;
      world.scratchMarks(edge(), floor.y - 1.55 * u + between(-4, 4), dir);
      world.push(s, edge(), 16, 1.4);
    }
    yield* this.rewind('scratchIn');
  }

  /** Sleeps until it has had enough or the pointer comes to stroke it. */
  private *nap(time: number): Act {
    yield* this.settle('nap');
    const { pointer, unit: u } = this.world;
    for (let t = 0; t < time && !this.order; t += yield) {
      if (t > 2 && this.hasSeenPointer && Math.hypot(pointer.x - this.x, pointer.y - this.feet + 0.4 * u) < 0.8 * u) break;
      this.show('sleep', (t * 5) % CLIPS.sleep.length);
    }
    yield* this.settle('sit');
    yield* this.play('yawn', { fps: 14 });
    yield* this.settle('stand');
    yield* this.play('stretch', { fps: 16 });
  }

  private *wash(time: number): Act {
    yield* this.settle('sit');
    yield* this.play('sitWash');
    yield* this.loop('wash', 17, time, () => this.order);
    yield* this.rewind('sitWash');
  }

  private *climbSomething(): Act {
    const { floor, width, unit: u } = this.world;
    const options = this.cards.filter((s) => s !== this.on).flatMap((s) => this.openSides(s).map((side) => ({ s, side })));
    if (!options.length) return yield* this.wander();
    const { s, side } = pick(options);
    if (!(yield* this.go(floor, clamp(side < 0 ? s.x - 60 : s.x + s.w + 60, u, width - u)))) return;
    if (this.openSides(s).includes(side)) yield* this.climb(s, side, between(1.2, 2.2));
  }

  private *wander(): Act {
    const s = pick(this.world.surfaces);
    yield* this.go(s, s.x + s.w * Math.random());
  }

  private *do(what: Doing): Act {
    switch (what) {
      case 'link':
        return yield* this.playWithLink();
      case 'climb':
        return yield* this.climbSomething();
      case 'peek':
        return yield* this.hideAndPeek();
      case 'scratch':
        return yield* this.scratch();
      case 'reach':
        return yield* this.reach();
      case 'wander':
        return yield* this.wander();
      case 'wash':
        return yield* this.wash(between(4, 9));
      case 'nap':
        return yield* this.nap(between(50, 140));
      case 'stretch':
        yield* this.settle('stand');
        return yield* this.play('stretch', { fps: 16 });
      case 'rest':
        yield* this.settle('lie');
        return yield* this.loop('lie', 7, between(15, 40), () => this.order || this.hasPrey);
    }
  }

  /** The endless day of a cat. */
  private *live(strollTo?: number): Act {
    if (this.isStill) {
      this.posture = 'sit';
      this.cut('sit');
      for (;;) yield;
    }
    if (strollTo !== undefined) yield* this.walk(strollTo);
    yield* this.sit(2);
    let last: Doing | null = null;
    for (;;) {
      if (!this.order && this.hasPrey) {
        yield* this.pounce();
      } else {
        const next: Doing = this.order ?? this.hello.shift() ?? this.nextHabit(last);
        this.order = null;
        last = next;
        yield* this.do(next);
      }
      if (!this.order) yield* this.sit(this.hello.length ? between(2, 4) : between(5, 16));
    }
  }

  private nextHabit(last: Doing | null): Doing {
    const options = HABITS.filter(([what]) => what !== last);
    let roll = Math.random() * options.reduce((sum, [, weight]) => sum + weight, 0);
    return (options.find(([, weight]) => (roll -= weight) < 0) ?? options[0])[0];
  }
}
