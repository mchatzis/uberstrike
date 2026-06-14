import type { Arena, PlayerInput, PlayerSnapshot, Rules, Vec3 } from './protocol';
import { cloneVec3, clamp, distanceSquared, lerpVec3, vec3 } from './vector';

const AIR_CONTROL = 6;
// Ground acceleration (units/sec^2) toward the input target velocity. Higher =
// snappier / closer to instant; lower = weightier. Must match moveAccel in the
// server's movement.go. Bounding the per-tick velocity change is what smooths the
// reconciliation tug on hard direction reversals.
const MOVE_ACCEL = 120;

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
  if (error > 16) {
    return corrected;
  }

  const alpha = clamp(error > 1 ? 0.45 : correctionAlpha, 0, 1);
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

  const weapon = rules.weapons?.find((w) => w.id === input.weapon);
  const moveMul = weapon?.move_speed_mul ?? 1;
  const scopedMul = weapon?.scoped_move_mul ?? rules.scoped_move_speed_multiplier;
  const baseMoveSpeed = rules.move_speed * moveMul;
  const moveSpeed = input.scoped && scopedMul > 0 ? baseMoveSpeed * scopedMul : baseMoveSpeed;
  const sinYaw = Math.sin(input.yaw);
  const cosYaw = Math.cos(input.yaw);
  let vx = 0;
  let vz = 0;
  let hasHorizontalInput = false;

  if (input.forward) {
    hasHorizontalInput = true;
    vx += moveSpeed * sinYaw;
    vz += moveSpeed * cosYaw;
  }
  if (input.back) {
    hasHorizontalInput = true;
    vx -= moveSpeed * sinYaw;
    vz -= moveSpeed * cosYaw;
  }
  if (input.left) {
    hasHorizontalInput = true;
    vx += moveSpeed * cosYaw;
    vz -= moveSpeed * sinYaw;
  }
  if (input.right) {
    hasHorizontalInput = true;
    vx -= moveSpeed * cosYaw;
    vz += moveSpeed * sinYaw;
  }

  const horizontalSpeed = Math.sqrt(vx * vx + vz * vz);
  if (horizontalSpeed > moveSpeed && horizontalSpeed > 0) {
    const scale = moveSpeed / horizontalSpeed;
    vx *= scale;
    vz *= scale;
  }
  if (!state.onGround) {
    const airborneSpeed = Math.sqrt(state.velocity.x * state.velocity.x + state.velocity.z * state.velocity.z);
    if (airborneSpeed > baseMoveSpeed && hasHorizontalInput) {
      const control = Math.min(AIR_CONTROL * dt, 1);
      vx = state.velocity.x + vx * control;
      vz = state.velocity.z + vz * control;
      const controlledSpeed = Math.sqrt(vx * vx + vz * vz);
      if (controlledSpeed > airborneSpeed && controlledSpeed > 0) {
        const scale = airborneSpeed / controlledSpeed;
        vx *= scale;
        vz *= scale;
      }
    } else if (airborneSpeed > baseMoveSpeed) {
      vx = state.velocity.x;
      vz = state.velocity.z;
    }
  } else {
    const maxDelta = MOVE_ACCEL * dt;
    let ddx = vx - state.velocity.x;
    let ddz = vz - state.velocity.z;
    const deltaMag = Math.sqrt(ddx * ddx + ddz * ddz);
    if (deltaMag > maxDelta && deltaMag > 0) {
      const scale = maxDelta / deltaMag;
      ddx *= scale;
      ddz *= scale;
    }
    vx = state.velocity.x + ddx;
    vz = state.velocity.z + ddz;
  }

  const gravityMul = weapon && weapon.gravity_mul > 0 ? weapon.gravity_mul : 1;
  let vy = state.velocity.y - rules.gravity * gravityMul * dt;
  let onGround = state.onGround;
  if (input.jump && onGround) {
    const jumpMul = weapon && weapon.jump_mul > 0 ? weapon.jump_mul : 1;
    vy = rules.jump_speed * jumpMul;
    onGround = false;
  }

  let position = cloneVec3(state.position);
  const dx = vx * dt;
  const dz = vz * dt;
  const dy = vy * dt;

  const phase = weapon?.phase_obstacles ?? false;

  position.x += dx;
  position = resolveX(position, dx, arena, rules, phase);

  position.z += dz;
  position = resolveZ(position, dz, arena, rules, phase);

  position.y += dy;
  const yResult = resolveY(position, dy, vy, arena, rules, phase);
  position = clampToArena(yResult.position, arena, rules);
  vy = yResult.vy;
  onGround = yResult.onGround;
  if (onGround) {
    const portalDest = portalDestination(position, arena);
    if (portalDest) {
      position = cloneVec3(portalDest);
      vx = 0;
      vy = 0;
      vz = 0;
      onGround = false;
    } else {
      const jumpPadResult = applyJumpPads(position, vx, vy, vz, arena);
      position = jumpPadResult.position;
      vx = jumpPadResult.vx;
      vy = jumpPadResult.vy;
      vz = jumpPadResult.vz;
      onGround = jumpPadResult.onGround;
    }
  }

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

const resolveX = (position: Vec3, dx: number, arena: Arena, rules: Rules, phase: boolean): Vec3 => {
  if (phase) {
    return position;
  }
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

const resolveZ = (position: Vec3, dz: number, arena: Arena, rules: Rules, phase: boolean): Vec3 => {
  if (phase) {
    return position;
  }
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

const resolveY = (position: Vec3, dy: number, vy: number, arena: Arena, rules: Rules, phase: boolean) => {
  if (!phase) {
    const obstacle = collidingObstacle(position, arena, rules);
    if (obstacle) {
      if (dy > 0) {
        position.y = obstacle.min.y - rules.player_height;
        return { position, vy: 0, onGround: false };
      }
      position.y = obstacle.max.y;
      return { position, vy: 0, onGround: true };
    }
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

// Mirror of the server's PortalTriggerY (movement.go / config.go) — keep in sync.
const PORTAL_TRIGGER_Y = 0.5;

// Mirror of the server's portalDestination: a grounded player within a portal's radius
// (at roughly its height) teleports to its destination. Must match exactly so prediction
// agrees with authority and avoids rubber-banding.
const portalDestination = (position: Vec3, arena: Arena): Vec3 | null => {
  for (const portal of arena.portals ?? []) {
    if (Math.abs(position.y - portal.position.y) > PORTAL_TRIGGER_Y) {
      continue;
    }
    const dx = position.x - portal.position.x;
    const dz = position.z - portal.position.z;
    if (dx * dx + dz * dz <= portal.radius * portal.radius) {
      return portal.destination;
    }
  }
  return null;
};

const applyJumpPads = (position: Vec3, vx: number, vy: number, vz: number, arena: Arena) => {
  for (const pad of arena.jump_pads ?? []) {
    if (Math.abs(position.y - pad.position.y) > 0.25) {
      continue;
    }
    const dx = position.x - pad.position.x;
    const dz = position.z - pad.position.z;
    if (dx * dx + dz * dz <= pad.radius * pad.radius) {
      const launch = pad.launch_velocity;
      const hasLaunch = launch && (launch.x !== 0 || launch.y !== 0 || launch.z !== 0);
      return {
        position: { ...position, y: pad.position.y + 0.05 },
        vx: hasLaunch ? launch.x : vx,
        vy: hasLaunch ? launch.y : pad.jump_speed,
        vz: hasLaunch ? launch.z : vz,
        onGround: false,
      };
    }
  }
  return { position, vx, vy, vz, onGround: true };
};
