/**
 * Everything the cat can stand on, push and play with, measured from the real
 * page. Coordinates are viewport pixels, y down.
 *
 * Any element with `data-cat-perch` is a card: the cat stands on its top edge
 * and climbs its sides. Link tiles (`data-cat-tile`) inside an expanded card
 * form rows it can stand on too. Cards and tiles sit on springs, written to
 * the separate CSS `translate`/`rotate` properties so they never fight with
 * the `transform` that motion/react puts on the same elements.
 */
import { clamp, between } from './catMath';

/** Bottom of the fixed top bar and a bit; surfaces above this are off limits. */
const TOP_LIMIT = 80;
const GRAVITY = 1250;

interface Spring {
  /** offset (px) and its speed; tilt (rad) and its speed */
  d: number;
  v: number;
  a: number;
  av: number;
}

export interface Card extends Spring {
  el: HTMLElement;
  x: number;
  y: number;
  w: number;
  h: number;
  isMoving: boolean;
}

export interface Tile extends Spring {
  el: HTMLElement;
  /** resting place within its card */
  dx: number;
  dy: number;
  x: number;
  y: number;
  w: number;
  isMoving: boolean;
}

export interface Surface {
  kind: 'floor' | 'card' | 'row';
  card: Card | null;
  tiles: Tile[];
  x: number;
  y: number;
  w: number;
  h: number;
  /** Its element has left the page or was collapsed. */
  isGone: boolean;
}

interface Toy {
  state: 'pop' | 'sit' | 'fly' | 'home';
  el: HTMLElement;
  tile: Tile;
  row: Surface;
  x: number;
  y: number;
  vx: number;
  vy: number;
  turn: number;
  time: number;
  fromX: number;
  fromY: number;
}

const newSpring = (): Spring => ({ d: 0, v: 0, a: 0, av: 0 });

/** Bottom of a tile's icon badge, from the tile's top edge. */
const ICON_BOTTOM = 60;

export class CatWorld {
  /** Pixels per cat unit (about its height at the shoulder). */
  readonly unit: number;
  readonly floor: Surface = { kind: 'floor', card: null, tiles: [], x: 0, y: 0, w: 0, h: 0, isGone: false };
  /** Where the cat may go now: the floor first, then whatever is in view. */
  surfaces: Surface[] = [this.floor];
  now = 0;
  pointer = { x: 0, y: 0, time: -99 };
  toy: Toy | null = null;

  private cards = new Map<HTMLElement, { surface: Surface; rows: Surface[]; tiles: Map<HTMLElement, Tile> }>();

  constructor(private layer: HTMLElement) {
    this.unit = window.innerWidth < 620 ? 38 : 46;
    this.measure();
  }

  get width() {
    return this.floor.w;
  }

  /** Reads the whole page. Run on scroll, resize and once a second. */
  measure() {
    Object.assign(this.floor, { w: document.documentElement.clientWidth, y: window.innerHeight - 5 });
    const seen = new Set<HTMLElement>();
    document.querySelectorAll<HTMLElement>('[data-cat-perch]').forEach((el) => {
      if (!el.offsetWidth) return;
      seen.add(el);
      let entry = this.cards.get(el);
      if (!entry) {
        const card: Card = { ...newSpring(), el, x: 0, y: 0, w: 0, h: 0, isMoving: false };
        entry = { surface: { kind: 'card', card, tiles: [], x: 0, y: 0, w: 0, h: 0, isGone: false }, rows: [], tiles: new Map() };
        this.cards.set(el, entry);
      }
      this.placeCard(entry.surface);
      this.placeRows(entry);
    });
    for (const [el, entry] of this.cards) {
      if (seen.has(el)) continue;
      for (const s of [entry.surface, ...entry.rows]) s.isGone = true;
      this.cards.delete(el);
    }
    const all = [...this.cards.values()].flatMap((e) => [e.surface, ...e.rows]);
    this.surfaces = [this.floor, ...all.filter((s) => s.y > TOP_LIMIT && s.y < this.floor.y - 0.5 * this.unit)];
    if (this.toy && !this.toy.tile.el.isConnected) this.dropToy();
  }

  /** Keeps up with a surface that scrolls or resizes under the cat's paws. */
  follow(surface: Surface | null) {
    const entry = surface?.card && this.cards.get(surface.card.el);
    if (!entry) return;
    const { x, y } = surface.card!;
    this.placeCard(entry.surface);
    if (surface.card!.x === x && surface.card!.y === y) return;
    for (const row of entry.rows) this.placeRow(row);
  }

  private placeCard(surface: Surface) {
    const card = surface.card!;
    const r = card.el.getBoundingClientRect();
    // The middle of the box stays put when it tilts; its edges don't.
    card.w = card.el.offsetWidth;
    card.h = card.el.offsetHeight;
    card.x = r.left + r.width / 2 - card.w / 2;
    card.y = r.top + r.height / 2 - card.h / 2 - card.d;
    Object.assign(surface, { x: card.x, y: card.y, w: card.w, h: card.h });
  }

  private placeRows(entry: { surface: Surface; rows: Surface[]; tiles: Map<HTMLElement, Tile> }) {
    const card = entry.surface.card!;
    const lines = new Map<number, Tile[]>();
    if (card.el.dataset.state !== 'collapsed') {
      card.el.querySelectorAll<HTMLElement>('[data-cat-tile]').forEach((el) => {
        const tile = entry.tiles.get(el) ?? { ...newSpring(), el, dx: 0, dy: 0, x: 0, y: 0, w: 0, isMoving: false };
        entry.tiles.set(el, tile);
        // offsetLeft/Top ignore every transform, so a tile mid-wobble or
        // mid-hover still reports its resting place.
        const isInside = el.offsetParent === card.el;
        tile.dx = el.offsetLeft - (isInside ? 0 : card.el.offsetLeft);
        tile.dy = el.offsetTop - (isInside ? 0 : card.el.offsetTop);
        tile.w = el.offsetWidth;
        const line = lines.get(tile.dy);
        if (line) line.push(tile);
        else lines.set(tile.dy, [tile]);
      });
    }
    for (const el of entry.tiles.keys()) if (!el.isConnected) entry.tiles.delete(el);
    const sorted = [...lines.values()];
    sorted.forEach((tiles, i) => {
      const row = (entry.rows[i] ??= { kind: 'row', card, tiles: [], x: 0, y: 0, w: 0, h: 0, isGone: false });
      row.tiles = tiles;
      this.placeRow(row);
    });
    for (const row of entry.rows.splice(sorted.length)) row.isGone = true;
  }

  private placeRow(row: Surface) {
    const { x, y } = row.card!;
    for (const t of row.tiles) Object.assign(t, { x: x + t.dx, y: y + t.dy });
    const first = row.tiles[0];
    const last = row.tiles[row.tiles.length - 1];
    Object.assign(row, { x: first.x, y: first.y, w: last.x + last.w - first.x, h: first.el.offsetHeight });
  }

  /** Height of a surface at x, including how far it dips and tilts just now. */
  top(s: Surface, x: number): number {
    if (!s.card) return s.y;
    const { card } = s;
    const y = s.y + card.d + card.a * (x - card.x - card.w / 2);
    return s.kind === 'row' ? y + this.nearestTile(s, x).d : y;
  }

  private nearestTile(row: Surface, x: number): Tile {
    const away = (t: Tile) => Math.abs(t.x + t.w / 2 - x);
    return row.tiles.reduce((best, t) => (away(t) < away(best) ? t : best));
  }

  /** The cat's weight arriving at x: the card dips and tilts. */
  push(s: Surface | null, x: number, force: number, twist: number) {
    const card = s?.card;
    if (!card) return;
    // Wide cards are heavier; a tile takes most of the blow itself.
    const share = (s.kind === 'row' ? 0.3 : 1) * clamp(520 / card.w, 0.5, 1);
    const lever = clamp(((x - card.x - card.w / 2) / card.w) * 2, -1, 1);
    card.v += force * share;
    card.av += (force * lever * twist * share * 1.1) / card.w;
    for (const t of s.tiles) if (x > t.x - 4 && x < t.x + t.w + 4) t.v += force * 0.9;
  }

  wobble(tile: Tile, amount: number) {
    tile.av += amount * 3.2;
    tile.v += 60;
  }

  /** Whether another card leaves no room to climb this side (-1 left, 1 right). */
  isBlocked(s: Surface, side: -1 | 1): boolean {
    const edge = side < 0 ? s.x : s.x + s.w;
    const room = 0.85 * this.unit;
    if (side < 0 ? edge < room : edge > this.width - room) return true;
    return this.surfaces.some(
      (q) =>
        q.kind === 'card' &&
        q !== s &&
        (side < 0 ? q.x + q.w > edge - room && q.x < edge - 10 : q.x < edge + room && q.x + q.w > edge + 10) &&
        q.y + q.h > s.y,
    );
  }

  /* A copy of a link's icon, to bat around. The link itself never changes. */

  popToy(tile: Tile, row: Surface, x: number) {
    const icon = tile.el.querySelector<HTMLElement>('[data-cat-icon]');
    if (this.toy || !icon) return;
    const el = document.createElement('div');
    el.style.cssText = 'position:absolute;left:0;top:0;width:0;height:0;will-change:transform';
    const copy = icon.cloneNode(true) as HTMLElement;
    copy.style.cssText = 'position:absolute;left:-22px;top:-22px;margin:0;scale:.6;border-radius:50%';
    copy.style.setProperty('background', 'var(--color-brand)', 'important');
    (copy.firstElementChild as HTMLElement | null)?.style.setProperty('color', 'var(--text-inverse)', 'important');
    el.append(copy);
    this.layer.append(el);
    const fromX = tile.x + tile.w / 2;
    this.toy = { state: 'pop', el, tile, row, x: fromX, y: tile.y + ICON_BOTTOM, vx: (x - fromX) / 0.42, vy: -330, turn: 0, time: 0, fromX, fromY: 0 };
  }

  nudgeToy(by: number) {
    if (!this.toy) return;
    this.toy.x += by;
    this.toy.turn += by * 0.04;
  }

  batToy(dir: number) {
    if (this.toy?.state === 'sit') Object.assign(this.toy, { state: 'fly', vx: dir * between(170, 260), vy: -250, time: 0 });
  }

  private sendToyHome(t: Toy) {
    Object.assign(t, { state: 'home', time: 0, fromX: t.x, fromY: t.y, turn: t.turn % (2 * Math.PI) });
  }

  private dropToy() {
    this.toy?.el.remove();
    this.toy = null;
  }

  private stepToy(dt: number) {
    const t = this.toy;
    if (!t) return;
    t.time += dt;
    if (t.state === 'pop' || t.state === 'fly') {
      t.vy += GRAVITY * dt;
      t.x += t.vx * dt;
      t.y += t.vy * dt;
      t.turn += t.state === 'pop' ? dt * 9 : (t.vx * dt) / 11;
    }
    if (t.state === 'pop' && t.vy > 0 && t.y >= this.top(t.row, t.x)) Object.assign(t, { state: 'sit', turn: 0, time: 0 });
    if (t.state === 'sit') {
      t.y = this.top(t.row, t.x);
      if (t.time > 5 || t.row.isGone) this.sendToyHome(t);
    } else if (t.state === 'fly') {
      if (t.x < 14 || t.x > this.width - 14) {
        t.vx *= -0.7;
        t.x = clamp(t.x, 14, this.width - 14);
      }
      if (t.y > this.floor.y) {
        t.y = this.floor.y;
        t.vy = Math.abs(t.vy) < 100 ? 0 : t.vy * -0.5;
        t.vx *= 0.7;
      }
      if (t.time > 2.8) this.sendToyHome(t);
    } else if (t.state === 'home') {
      const u = Math.min(1, t.time / 0.7);
      const k = u * u * (3 - 2 * u);
      t.x = t.fromX + (t.tile.x + t.tile.w / 2 - t.fromX) * k;
      t.y = t.fromY + (t.tile.y + ICON_BOTTOM - t.fromY) * k - 180 * u * (1 - u);
      t.turn *= 0.9;
      if (u >= 1) {
        this.wobble(t.tile, 1);
        this.dropToy();
        return;
      }
    }
    t.el.style.transform = `translate(${t.x.toFixed(1)}px, ${(t.y - 13).toFixed(1)}px) rotate(${t.turn.toFixed(3)}rad)`;
  }

  /* Little drawings that fade out by themselves. */

  scratchMarks(x: number, y: number, dir: number) {
    this.sketch(x, y, 1.3, [0, 1, 2].map((k) => `M${dir * (2 + k * 3)} ${k}l${dir} ${14 + k}`).join(''), [{ opacity: 0.45 }, { opacity: 0 }], 3000);
  }

  puff(x: number, y: number) {
    const rays = [0, 1, 2, 3, 4].map((k) => {
      const a = Math.PI * (1.1 + k * 0.2);
      const at = (r: number) => `${(Math.cos(a) * r).toFixed(1)} ${(Math.sin(a) * r).toFixed(1)}`;
      return `M${at(9)}L${at(15)}`;
    });
    this.sketch(x, y, 2, rays.join(''), [{ opacity: 0.6, scale: 0.9 }, { opacity: 0, scale: 2 }], 450);
  }

  private sketch(x: number, y: number, width: number, path: string, frames: Keyframe[], ms: number) {
    const el = document.createElement('div');
    el.style.cssText = `position:absolute;left:${x}px;top:${y}px;width:0;height:0`;
    el.innerHTML = `<svg width="1" height="1" style="overflow:visible;display:block" fill="none" stroke="currentColor" stroke-linecap="round" stroke-width="${width}"><path d="${path}"/></svg>`;
    this.layer.append(el);
    el.animate(frames, { duration: ms, fill: 'forwards' }).finished.then(() => el.remove(), () => el.remove());
  }

  /* Springs */

  /** True while a card, tile or toy is still moving. */
  get isBusy(): boolean {
    if (this.toy) return true;
    for (const { surface, tiles } of this.cards.values()) {
      if (surface.card!.isMoving) return true;
      for (const t of tiles.values()) if (t.isMoving) return true;
    }
    return false;
  }

  step(dt: number) {
    this.now += dt;
    for (const { surface, tiles } of this.cards.values()) {
      swing(surface.card!, 190, 11, 170, 9, 1, dt);
      for (const t of tiles.values()) swing(t, 260, 13, 240, 9, 0.35, dt);
    }
    this.stepToy(dt);
  }

  destroy() {
    this.dropToy();
    for (const { surface, tiles } of this.cards.values()) for (const o of [surface.card!, ...tiles.values()]) settle(o);
    this.cards.clear();
  }
}

function swing(o: Card | Tile, k: number, c: number, kr: number, cr: number, tilt: number, dt: number) {
  if (!o.v && !o.av && !o.isMoving) return;
  o.v += (-k * o.d - c * o.v) * dt;
  o.d += o.v * dt;
  o.av += (-kr * o.a - cr * o.av) * dt;
  o.a += o.av * dt;
  if (Math.abs(o.d) < 0.05 && Math.abs(o.v) < 1 && Math.abs(o.a) < 1e-4 && Math.abs(o.av) < 2e-3) return settle(o);
  if (!o.isMoving) {
    o.isMoving = true;
    // Section cards carry `transition-all`, which would smear every step.
    o.el.style.transitionProperty = 'none';
  }
  o.el.style.translate = `0 ${o.d.toFixed(2)}px`;
  o.el.style.rotate = `${(o.a * tilt).toFixed(5)}rad`;
}

function settle(o: Card | Tile) {
  Object.assign(o, newSpring(), { isMoving: false });
  o.el.style.translate = o.el.style.rotate = o.el.style.transitionProperty = '';
}
