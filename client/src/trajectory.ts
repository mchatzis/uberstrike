import type { Aabb, Arena, Rules, Vec3, WeaponDef } from './protocol';
import { directionFromAngles, lerpVec3, mulVec3, subVec3 } from './vector';

export interface Trajectory {
  points: Vec3[];
  detonation: Vec3;
  splashRadius: number;
}

const STEP = 1 / 60;

// Re-simulates the server's projectile arc so the preview matches exactly: it mirrors
// shotPosition (origin = feet + eye height, velocity = aim * speed, drop = gravity *
// gravity_scale) and stops at the same point the server would detonate — world contact
// or fuse (max_age) expiry, whichever comes first. Moving players are ignored; the arc
// is an aim aid, not a hit prediction.
export function computeTrajectory(
  feet: Vec3,
  yaw: number,
  pitch: number,
  weapon: WeaponDef,
  arena: Arena,
  rules: Rules,
  scoped: boolean,
): Trajectory | null {
  if (weapon.kind !== 'projectile' || weapon.projectile_speed <= 0) {
    return null;
  }
  const origin: Vec3 = { x: feet.x, y: feet.y + rules.eye_height, z: feet.z };
  const speed =
    scoped && weapon.scoped_range_mul > 1 ? weapon.projectile_speed * weapon.scoped_range_mul : weapon.projectile_speed;
  const velocity = mulVec3(directionFromAngles(yaw, pitch), speed);
  const g = rules.gravity * weapon.gravity_scale;
  const maxT = weapon.max_age > 0 ? weapon.max_age : 3;

  const at = (t: number): Vec3 => ({
    x: origin.x + velocity.x * t,
    y: origin.y + velocity.y * t - 0.5 * g * t * t,
    z: origin.z + velocity.z * t,
  });

  const points: Vec3[] = [origin];
  let prev = origin;
  for (let t = STEP; ; t += STEP) {
    const clamped = Math.min(t, maxT);
    const next = at(clamped);
    const hit = segmentWorldHit(prev, next, arena);
    if (hit) {
      points.push(hit);
      return { points, detonation: hit, splashRadius: weapon.splash_radius };
    }
    points.push(next);
    prev = next;
    if (clamped >= maxT) {
      break;
    }
  }
  return { points, detonation: prev, splashRadius: weapon.splash_radius };
}

// Earliest world contact along start->end: leaving the arena bounds or entering an
// obstacle. Mirrors the backend's segmentHitsWorld (bounds exit + obstacle entry).
function segmentWorldHit(start: Vec3, end: Vec3, arena: Arena): Vec3 | null {
  let best = Infinity;
  const exit = segmentBoundsExit(start, end, arena.bounds);
  if (exit !== null && exit < best) {
    best = exit;
  }
  for (const box of arena.obstacles) {
    const entry = segmentBoxEntry(start, end, box);
    if (entry !== null && entry < best) {
      best = entry;
    }
  }
  if (!Number.isFinite(best)) {
    return null;
  }
  return lerpVec3(start, end, best);
}

function containsPoint(bounds: Aabb, p: Vec3): boolean {
  return (
    p.x >= bounds.min.x &&
    p.x <= bounds.max.x &&
    p.y >= bounds.min.y &&
    p.y <= bounds.max.y &&
    p.z >= bounds.min.z &&
    p.z <= bounds.max.z
  );
}

function segmentBoundsExit(start: Vec3, end: Vec3, bounds: Aabb): number | null {
  if (!containsPoint(bounds, start)) {
    return 0;
  }
  if (containsPoint(bounds, end)) {
    return null;
  }
  const dir = subVec3(end, start);
  let exit = 1;
  const axes: Array<[number, number, number, number]> = [
    [start.x, dir.x, bounds.min.x, bounds.max.x],
    [start.y, dir.y, bounds.min.y, bounds.max.y],
    [start.z, dir.z, bounds.min.z, bounds.max.z],
  ];
  for (const [s, d, min, max] of axes) {
    if (d > 0) {
      const t = (max - s) / d;
      if (t >= 0 && t < exit) exit = t;
    } else if (d < 0) {
      const t = (min - s) / d;
      if (t >= 0 && t < exit) exit = t;
    }
  }
  return exit;
}

// Slab test: entry fraction in [0,1] where start->end first enters the box, or null.
function segmentBoxEntry(start: Vec3, end: Vec3, box: Aabb): number | null {
  const dir = subVec3(end, start);
  let tmin = 0;
  let tmax = 1;
  const axes: Array<[number, number, number, number]> = [
    [start.x, dir.x, box.min.x, box.max.x],
    [start.y, dir.y, box.min.y, box.max.y],
    [start.z, dir.z, box.min.z, box.max.z],
  ];
  for (const [s, d, min, max] of axes) {
    if (Math.abs(d) < 1e-9) {
      if (s < min || s > max) return null;
      continue;
    }
    let t1 = (min - s) / d;
    let t2 = (max - s) / d;
    if (t1 > t2) [t1, t2] = [t2, t1];
    tmin = Math.max(tmin, t1);
    tmax = Math.min(tmax, t2);
    if (tmin > tmax) return null;
  }
  return tmin;
}
