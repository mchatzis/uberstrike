import type { Arena, PlayerInput, PlayerSnapshot, Rules, Vec3 } from './protocol';
import { cloneVec3, clamp, distanceSquared, lerpVec3, vec3 } from './vector';

export interface PredictionState {
  position: Vec3;
  velocity: Vec3;
  yaw: number;
  pitch: number;
  onGround: boolean;
  alive: boolean;
}

export const predictionFromSnapshot = (player: PlayerSnapshot): PredictionState => ({
  position: cloneVec3(player.position),
  velocity: cloneVec3(player.velocity),
  yaw: player.yaw,
  pitch: player.pitch,
  onGround: player.on_ground,
  alive: player.alive,
});

export const blendPredictionCorrection = (
  predicted: PredictionState,
  corrected: PredictionState,
  correctionAlpha = 0.18,
): PredictionState => {
  if (!corrected.alive) {
    return corrected;
  }

  const error = distanceSquared(predicted.position, corrected.position);
  if (error > 64) {
    return corrected;
  }

  const alpha = clamp(correctionAlpha, 0, error > 1 ? 0.45 : 0.2);
  return {
    position: lerpVec3(predicted.position, corrected.position, alpha),
    velocity: {
      x: corrected.velocity.x,
      y: Math.abs(predicted.position.y - corrected.position.y) > 1 ? corrected.velocity.y : predicted.velocity.y,
      z: corrected.velocity.z,
    },
    yaw: predicted.yaw,
    pitch: predicted.pitch,
    onGround: corrected.onGround || predicted.onGround,
    alive: corrected.alive,
  };
};

export const reconcilePrediction = (
  predicted: PredictionState,
  authoritative: PlayerSnapshot,
  dt: number,
): PredictionState => {
  if (!authoritative.alive) {
    return predictionFromSnapshot(authoritative);
  }

  const error = distanceSquared(predicted.position, authoritative.position);
  if (error > 64) {
    return predictionFromSnapshot(authoritative);
  }

  const correctionAlpha = clamp(dt * 7, 0, error > 1 ? 0.45 : 0.18);
  return {
    position: lerpVec3(predicted.position, authoritative.position, correctionAlpha),
    velocity: {
      x: authoritative.velocity.x,
      y: Math.abs(predicted.position.y - authoritative.position.y) > 1 ? authoritative.velocity.y : predicted.velocity.y,
      z: authoritative.velocity.z,
    },
    yaw: predicted.yaw,
    pitch: predicted.pitch,
    onGround: authoritative.on_ground || predicted.onGround,
    alive: authoritative.alive,
  };
};

export const stepPrediction = (
  state: PredictionState,
  input: PlayerInput,
  arena: Arena,
  rules: Rules,
  dt: number,
): PredictionState => {
  if (!state.alive) {
    return state;
  }

  const moveSpeed = input.scoped ? rules.move_speed * rules.scoped_move_speed_multiplier : rules.move_speed;
  const sinYaw = Math.sin(input.yaw);
  const cosYaw = Math.cos(input.yaw);
  let vx = 0;
  let vz = 0;

  if (input.forward) {
    vx += moveSpeed * sinYaw;
    vz += moveSpeed * cosYaw;
  }
  if (input.back) {
    vx -= moveSpeed * sinYaw;
    vz -= moveSpeed * cosYaw;
  }
  if (input.left) {
    vx += moveSpeed * cosYaw;
    vz -= moveSpeed * sinYaw;
  }
  if (input.right) {
    vx -= moveSpeed * cosYaw;
    vz += moveSpeed * sinYaw;
  }

  const horizontalSpeed = Math.sqrt(vx * vx + vz * vz);
  if (horizontalSpeed > moveSpeed && horizontalSpeed > 0) {
    const scale = moveSpeed / horizontalSpeed;
    vx *= scale;
    vz *= scale;
  }

  let vy = state.velocity.y - rules.gravity * dt;
  let onGround = state.onGround;
  if (input.jump && onGround) {
    vy = rules.jump_speed;
    onGround = false;
  }

  let position = cloneVec3(state.position);
  const dx = vx * dt;
  const dz = vz * dt;
  const dy = vy * dt;

  position.x += dx;
  position = resolveX(position, dx, arena, rules);

  position.z += dz;
  position = resolveZ(position, dz, arena, rules);

  position.y += dy;
  const yResult = resolveY(position, dy, vy, arena, rules);
  position = clampToArena(yResult.position, arena, rules);
  vy = yResult.vy;
  onGround = yResult.onGround;

  return {
    position,
    velocity: vec3(vx, vy, vz),
    yaw: input.yaw,
    pitch: input.pitch,
    onGround,
    alive: true,
  };
};

const playerAabb = (position: Vec3, rules: Rules) => ({
  min: {
    x: position.x - rules.player_half_width,
    y: position.y,
    z: position.z - rules.player_half_depth,
  },
  max: {
    x: position.x + rules.player_half_width,
    y: position.y + rules.player_height,
    z: position.z + rules.player_half_depth,
  },
});

const intersects = (a: ReturnType<typeof playerAabb>, b: Arena['obstacles'][number]) =>
  a.min.x < b.max.x &&
  a.max.x > b.min.x &&
  a.min.y < b.max.y &&
  a.max.y > b.min.y &&
  a.min.z < b.max.z &&
  a.max.z > b.min.z;

const collidingObstacle = (position: Vec3, arena: Arena, rules: Rules) => {
  const playerBox = playerAabb(position, rules);
  return arena.obstacles.find((obstacle) => intersects(playerBox, obstacle));
};

const resolveX = (position: Vec3, dx: number, arena: Arena, rules: Rules): Vec3 => {
  const obstacle = collidingObstacle(position, arena, rules);
  if (!obstacle) {
    return position;
  }
  if (dx > 0) {
    position.x = obstacle.min.x - rules.player_half_width;
  } else if (dx < 0) {
    position.x = obstacle.max.x + rules.player_half_width;
  }
  return position;
};

const resolveZ = (position: Vec3, dz: number, arena: Arena, rules: Rules): Vec3 => {
  const obstacle = collidingObstacle(position, arena, rules);
  if (!obstacle) {
    return position;
  }
  if (dz > 0) {
    position.z = obstacle.min.z - rules.player_half_depth;
  } else if (dz < 0) {
    position.z = obstacle.max.z + rules.player_half_depth;
  }
  return position;
};

const resolveY = (position: Vec3, dy: number, vy: number, arena: Arena, rules: Rules) => {
  const obstacle = collidingObstacle(position, arena, rules);
  if (obstacle) {
    if (dy > 0) {
      position.y = obstacle.min.y - rules.player_height;
      return { position, vy: 0, onGround: false };
    }
    position.y = obstacle.max.y;
    return { position, vy: 0, onGround: true };
  }
  if (position.y <= arena.bounds.min.y) {
    position.y = arena.bounds.min.y;
    return { position, vy: 0, onGround: true };
  }
  return { position, vy, onGround: false };
};

const clampToArena = (position: Vec3, arena: Arena, rules: Rules): Vec3 => ({
  x: clamp(position.x, arena.bounds.min.x + rules.player_half_width, arena.bounds.max.x - rules.player_half_width),
  y: clamp(position.y, arena.bounds.min.y, arena.bounds.max.y - rules.player_height),
  z: clamp(position.z, arena.bounds.min.z + rules.player_half_depth, arena.bounds.max.z - rules.player_half_depth),
});
