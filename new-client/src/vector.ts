import type { Aabb, Vec3 } from './protocol';

export const vec3 = (x = 0, y = 0, z = 0): Vec3 => ({ x, y, z });

export const cloneVec3 = (v: Vec3): Vec3 => ({ x: v.x, y: v.y, z: v.z });

export const addVec3 = (a: Vec3, b: Vec3): Vec3 => ({ x: a.x + b.x, y: a.y + b.y, z: a.z + b.z });

export const subVec3 = (a: Vec3, b: Vec3): Vec3 => ({ x: a.x - b.x, y: a.y - b.y, z: a.z - b.z });

export const mulVec3 = (v: Vec3, scalar: number): Vec3 => ({ x: v.x * scalar, y: v.y * scalar, z: v.z * scalar });

export const lerp = (from: number, to: number, alpha: number): number => from + (to - from) * alpha;

export const lerpVec3 = (from: Vec3, to: Vec3, alpha: number): Vec3 => ({
  x: lerp(from.x, to.x, alpha),
  y: lerp(from.y, to.y, alpha),
  z: lerp(from.z, to.z, alpha),
});

export const distanceSquared = (a: Vec3, b: Vec3): number => {
  const dx = a.x - b.x;
  const dy = a.y - b.y;
  const dz = a.z - b.z;
  return dx * dx + dy * dy + dz * dz;
};

export const lengthVec3 = (v: Vec3): number => Math.sqrt(v.x * v.x + v.y * v.y + v.z * v.z);

export const normalizeVec3 = (v: Vec3): Vec3 => {
  const length = lengthVec3(v);
  if (length <= Number.EPSILON) {
    return vec3();
  }
  return mulVec3(v, 1 / length);
};

export const directionFromAngles = (yaw: number, pitch: number): Vec3 => {
  const cp = Math.cos(pitch);
  return normalizeVec3({
    x: Math.sin(yaw) * cp,
    y: Math.sin(pitch),
    z: Math.cos(yaw) * cp,
  });
};

export const clamp = (value: number, min: number, max: number): number => Math.min(max, Math.max(min, value));

export const smallestAngleDiff = (target: number, source: number): number => {
  let delta = (target - source) % (Math.PI * 2);
  if (delta < -Math.PI) {
    delta += Math.PI * 2;
  }
  if (delta > Math.PI) {
    delta -= Math.PI * 2;
  }
  return delta;
};

export const lerpAngle = (from: number, to: number, alpha: number): number => from + smallestAngleDiff(to, from) * alpha;

export const aabbCenter = (box: Aabb): Vec3 => ({
  x: (box.min.x + box.max.x) * 0.5,
  y: (box.min.y + box.max.y) * 0.5,
  z: (box.min.z + box.max.z) * 0.5,
});

export const aabbSize = (box: Aabb): Vec3 => ({
  x: box.max.x - box.min.x,
  y: box.max.y - box.min.y,
  z: box.max.z - box.min.z,
});
