export const clamp = (v: number, min: number, max: number) => Math.max(min, Math.min(max, v));
/** A random number between two others. */
export const between = (a: number, b: number) => a + Math.random() * (b - a);
export const pick = <T,>(list: T[]): T => list[Math.floor(Math.random() * list.length)];
