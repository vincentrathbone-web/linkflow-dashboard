/**
 * Decides which pre-rendered frame of the realistic cat is on screen. Pure
 * logic, no DOM: Cat.tsx feeds it what the engine is doing and draws the
 * result.
 *
 * The clips form a small graph. Standing, sitting, lying, grooming and pawing
 * are linked by rendered in-between clips, so the cat really sits down or gets
 * up. Being picked up and climbing have no in-betweens: those cut with a short
 * cross-fade.
 */
import { CLIPS, type ClipName } from './sprites/catAtlas';
import type { CatActivity, CatExpression } from './catEngine';

type Pose = 'stand' | 'sit' | 'lie' | 'groom' | 'paw' | 'air' | 'wall';

const POSE_CLIP: Record<Pose, ClipName> = {
  stand: 'walk',
  sit: 'sit',
  lie: 'lie',
  groom: 'groom',
  paw: 'paw',
  air: 'lifted',
  wall: 'climb',
};

/** Everything reaches everything else through `sit`; reversed clips go back. */
const LINKS: { from: Pose; to: Pose; clip: ClipName }[] = [
  { from: 'stand', to: 'sit', clip: 'standSit' },
  { from: 'sit', to: 'lie', clip: 'sitLie' },
  { from: 'sit', to: 'groom', clip: 'sitGroom' },
  { from: 'sit', to: 'paw', clip: 'sitPaw' },
];

const FADE_MS = 130;
/** How long the eyes take to close and to open again in a slow blink. */
const LID_MS = 90;

export interface FrameRef {
  clip: ClipName;
  index: number;
  facing: 1 | -1;
}

export interface AnimatorInput {
  activity: CatActivity;
  facing: 1 | -1;
  expression: CatExpression;
  isDragging: boolean;
}

function poseFor(activity: CatActivity, isDragging: boolean): Pose {
  if (isDragging) return 'air';
  switch (activity) {
    case 'climbing':
    case 'descending':
      return 'wall';
    case 'walking':
    case 'perchWalking':
      return 'stand';
    case 'perched':
      return 'lie';
    case 'grooming':
      return 'groom';
    case 'nudging':
      return 'paw';
    default:
      return 'sit';
  }
}

/** A one-shot in-between clip, played forwards or backwards. */
interface Move {
  clip: ClipName;
  reverse: boolean;
  then: Pose;
  /** Turning around: the mirrored half of the turn follows this one. */
  flip?: boolean;
}

export class CatAnimator {
  private pose: Pose;
  private facing: 1 | -1;
  private move: Move | null = null;
  private time = 0;
  private face: { kind: 'smile' | 'yawn'; time: number; closing: number | null } | null = null;
  private lastExpression: CatExpression = 'neutral';
  private fadeFrom: FrameRef | null = null;
  private fadeTime = 0;
  private shown: FrameRef;

  constructor(pose: Pose, facing: 1 | -1) {
    this.pose = pose;
    this.facing = facing;
    this.shown = { clip: POSE_CLIP[pose], index: 0, facing };
  }

  /** True while the cat is between poses: it must not travel meanwhile. */
  get isSettling(): boolean {
    return this.move !== null;
  }

  /** 0-1 while the previous frame is still fading out, otherwise null. */
  get fade(): { from: FrameRef; amount: number } | null {
    return this.fadeFrom ? { from: this.fadeFrom, amount: Math.min(1, this.fadeTime / FADE_MS) } : null;
  }

  update(dtMs: number, input: AnimatorInput): FrameRef {
    const target = poseFor(input.activity, input.isDragging);
    this.time += dtMs;
    if (this.fadeFrom && (this.fadeTime += dtMs) >= FADE_MS) this.fadeFrom = null;

    const isCut = (p: Pose) => p === 'air' || p === 'wall';
    if (target !== this.pose && (isCut(target) || isCut(this.pose))) {
      this.cutTo(target, input.facing);
    } else if (target === 'wall' || target === 'air') {
      this.facing = input.facing;
    }

    if (this.move && this.time >= this.duration(this.move.clip)) {
      const done = this.move;
      this.move = null;
      this.time = 0;
      this.pose = done.then;
      if (done.flip) {
        this.facing = this.facing === 1 ? -1 : 1;
        this.move = { clip: 'turn', reverse: true, then: 'stand' };
      }
    }
    if (!this.move) this.planMove(target, input.facing);

    this.updateFace(dtMs, input.expression);
    this.shown = this.currentFrame(input);
    return this.shown;
  }

  private planMove(target: Pose, facing: 1 | -1) {
    let next: Move | null = null;
    if (this.pose !== target) {
      const direct = LINKS.find((l) => l.from === this.pose && l.to === target);
      // Not directly linked: back up towards `sit`, the hub, first.
      const link =
        direct ??
        LINKS.find((l) => l.to === this.pose) ??
        LINKS.find((l) => l.from === this.pose);
      if (link) {
        const reverse = link.to === this.pose;
        next = { clip: link.clip, reverse, then: reverse ? link.from : link.to };
      }
    } else if (this.pose === 'stand' && facing !== this.facing) {
      next = { clip: 'turn', reverse: false, then: 'stand', flip: true };
    }
    if (next) {
      this.startFade();
      this.move = next;
      this.time = 0;
    }
  }

  private cutTo(pose: Pose, facing: 1 | -1) {
    this.startFade();
    this.move = null;
    this.face = null;
    this.pose = pose;
    this.facing = facing;
    this.time = 0;
  }

  private startFade() {
    this.fadeFrom = this.shown;
    this.fadeTime = 0;
  }

  /**
   * A cat's smile is a slow blink. Yawns need a still cat; while it is on the
   * move both simply close its eyes.
   */
  private updateFace(dtMs: number, expression: CatExpression) {
    const hasChanged = expression !== this.lastExpression;
    this.lastExpression = expression;
    if (this.move || (this.pose !== 'sit' && this.pose !== 'lie' && this.pose !== 'stand')) {
      this.face = null;
      return;
    }
    if (hasChanged && expression !== 'neutral') {
      if (expression === 'yawn' && this.pose !== 'stand') this.startFade();
      this.face = { kind: expression, time: 0, closing: null };
      return;
    }
    if (!this.face) return;
    this.face.time += dtMs;
    if (this.face.kind === 'yawn' && this.pose !== 'stand') {
      if (this.face.time >= this.duration('sitYawn')) this.endFace();
    } else if (expression === 'neutral') {
      this.face.closing = (this.face.closing ?? 0) + dtMs;
      if (this.face.closing >= LID_MS) this.endFace();
    }
  }

  private endFace() {
    this.face = null;
    if (this.pose !== 'stand') this.time = 0;
    this.startFade();
  }

  private duration(clip: ClipName) {
    return (CLIPS[clip].frames.length / CLIPS[clip].fps) * 1000;
  }

  private at(clip: ClipName, timeMs: number, loop: boolean): number {
    const { frames, fps } = CLIPS[clip];
    const i = Math.floor((timeMs / 1000) * fps);
    return loop ? i % frames.length : Math.min(i, frames.length - 1);
  }

  private currentFrame(input: AnimatorInput): FrameRef {
    const { facing } = this;
    if (this.move) {
      const i = this.at(this.move.clip, this.time, false);
      const last = CLIPS[this.move.clip].frames.length - 1;
      return { clip: this.move.clip, index: this.move.reverse ? last - i : i, facing };
    }
    const clip = POSE_CLIP[this.pose];
    if (this.face && this.pose === 'stand') return { clip: 'walkSmile', index: this.at('walk', this.time, true), facing };
    if (this.face && (this.pose === 'sit' || this.pose === 'lie')) {
      if (this.face.kind === 'yawn') {
        const yawn = this.pose === 'sit' ? 'sitYawn' : 'lieYawn';
        return { clip: yawn, index: this.at(yawn, this.face.time, false), facing };
      }
      const halfShut = this.face.time < LID_MS || this.face.closing !== null;
      return { clip: this.pose === 'sit' ? 'sitSmile' : 'lieSmile', index: halfShut ? 0 : 1, facing };
    }
    const index = this.at(clip, this.time, true);
    // Coming down is the climb played backwards, tail first.
    const isDescending = this.pose === 'wall' && input.activity === 'descending';
    return { clip, index: isDescending ? CLIPS[clip].frames.length - 1 - index : index, facing };
  }
}
