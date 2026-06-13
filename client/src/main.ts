import './style.css';
import { AudioBus } from './audio';
import { defaultSocketUrl, GameConnection, normalizeSocketUrl, nowSeconds } from './network';
import { blendPredictionCorrection, predictionFromSnapshot, stepPrediction, type PredictionState } from './movement';
import type { Arena, GameEvent, JoinedMessage, PlayerId, PlayerInput, PlayerSnapshot, Rules, Snapshot } from './protocol';
import { GameRenderer } from './renderer';
import { SnapshotStore } from './state';
import { Hud } from './ui';
import { clamp } from './vector';

const root = document.querySelector<HTMLElement>('#app');
if (!root) {
  throw new Error('Missing #app');
}

const hud = new Hud(root, defaultSocketUrl());
const ui = hud.elements();
const renderer = new GameRenderer(ui.viewport, ui.labelLayer);
const audio = new AudioBus();
const snapshots = new SnapshotStore();

let arena: Arena | undefined;
let rules: Rules | undefined;
let localPlayerId: PlayerId | undefined;
let prediction: PredictionState | null = null;
let joined = false;
let sequence = 0;
let lastFrame = nowSeconds();
let inputAccumulator = 0;
let pendingInputs: PendingInput[] = [];
let interpolationDelay = 0.16;
let pointerLocked = false;
let softFocused = false;
let jumpBufferedUntil = 0;

const JUMP_BUFFER_SECONDS = 0.14;
const MIN_INTERPOLATION_DELAY = 0.12;
const MAX_INTERPOLATION_DELAY = 0.28;
const INTERPOLATION_DELAY_PADDING = 0.04;
const MAX_REPLAY_SECONDS = 0.35;
const MAX_PENDING_INPUTS = 180;

interface PendingInput {
  input: PlayerInput;
  serverTime: number | null;
}

const keys = {
  forward: false,
  back: false,
  left: false,
  right: false,
  jump: false,
};

const aim = {
  yaw: 0,
  pitch: 0,
  scoped: false,
  scopeMouse: false,
  scopeKey: false,
};

const connection = new GameConnection({
  onJoined: handleJoined,
  onSnapshot: handleSnapshot,
  onEvents: handleEvents,
  onError: (message) => {
    hud.setJoinStatus(message);
    hud.message(message, 'bad');
  },
  onStateChange: () => updateHud(),
});

ui.joinForm.addEventListener('submit', (event) => {
  event.preventDefault();
  const playerName = ui.nameInput.value.trim().slice(0, 18) || 'Sniper';
  const socketUrl = normalizeSocketUrl(ui.serverInput.value);
  const avatarId = ui.avatarSelect.value;

  window.localStorage.setItem('robot-sniper.name', playerName);
  window.localStorage.setItem('robot-sniper.socket-url', socketUrl);
  ui.serverInput.value = socketUrl;
  hud.setJoinStatus('Connecting...');
  hud.setJoined(false);
  joined = false;
  arena = undefined;
  rules = undefined;
  localPlayerId = undefined;
  prediction = null;
  pendingInputs = [];
  snapshots.reset();
  connection.join(socketUrl, playerName, avatarId);
});

renderer.domElement.addEventListener('click', () => {
  if (joined && !inputFocused()) {
    const requestPointerLock = renderer.domElement.requestPointerLock;
    if (typeof requestPointerLock !== 'function') {
      enableSoftFocus();
      return;
    }
    try {
      const lockRequest = requestPointerLock.call(renderer.domElement) as Promise<void> | undefined;
      if (lockRequest) {
        lockRequest.catch(() => enableSoftFocus());
      }
    } catch {
      enableSoftFocus();
    }
    window.setTimeout(() => {
      if (joined && document.pointerLockElement !== renderer.domElement) {
        enableSoftFocus();
      }
    }, 150);
  }
});

renderer.domElement.addEventListener('mousedown', (event) => {
  if (!joined) {
    return;
  }
  if (event.button === 2) {
    aim.scopeMouse = true;
    updateScopedAim();
    return;
  }
  if (event.button === 0 && inputFocused()) {
    tryShoot();
  }
});

document.addEventListener('mouseup', (event) => {
  if (event.button === 2) {
    aim.scopeMouse = false;
    updateScopedAim();
  }
});

renderer.domElement.addEventListener('contextmenu', (event) => event.preventDefault());

document.addEventListener('pointerlockchange', () => {
  pointerLocked = document.pointerLockElement === renderer.domElement;
  if (pointerLocked) {
    softFocused = false;
  } else {
    clearScopedAim();
  }
  hud.setPointerLocked(inputFocused(), joined);
});

document.addEventListener('mousemove', (event) => {
  if (!inputFocused()) {
    return;
  }
  const sensitivity = aim.scoped ? 0.00075 : 0.00165;
  aim.yaw -= event.movementX * sensitivity;
  aim.pitch -= event.movementY * sensitivity;
  aim.pitch = Math.max(-Math.PI * 0.49, Math.min(Math.PI * 0.49, aim.pitch));
});

document.addEventListener('keydown', (event) => {
  if (isTypingTarget(event.target)) {
    return;
  }
  if (event.code === 'Escape') {
    softFocused = false;
    hud.setPointerLocked(inputFocused(), joined);
  }
  if (event.code === 'ShiftLeft' || event.code === 'ShiftRight') {
    aim.scopeKey = true;
    updateScopedAim();
    event.preventDefault();
    return;
  }
  setKey(event.code, true);
  if (['KeyW', 'KeyA', 'KeyS', 'KeyD', 'Space'].includes(event.code)) {
    event.preventDefault();
  }
});

document.addEventListener('keyup', (event) => {
  if (isTypingTarget(event.target)) {
    return;
  }
  if (event.code === 'ShiftLeft' || event.code === 'ShiftRight') {
    aim.scopeKey = false;
    updateScopedAim();
    event.preventDefault();
    return;
  }
  setKey(event.code, false);
});

window.addEventListener('blur', () => {
  keys.forward = false;
  keys.back = false;
  keys.left = false;
  keys.right = false;
  keys.jump = false;
  jumpBufferedUntil = 0;
  clearScopedAim();
  softFocused = false;
});

requestAnimationFrame(frame);

function handleJoined(message: JoinedMessage) {
  arena = message.arena;
  rules = message.rules;
  localPlayerId = message.player_id;
  sequence = 0;
  inputAccumulator = 0;
  pendingInputs = [];
  interpolationDelay = 0.16;
  snapshots.reset(message.snapshot, nowSeconds());
  const local = snapshots.localPlayer(localPlayerId);
  if (local) {
    prediction = predictionFromSnapshot(local);
    aim.yaw = local.yaw;
    aim.pitch = local.pitch;
  }
  renderer.setArena(arena, rules);
  joined = true;
  hud.setJoined(true);
  hud.setJoinStatus('');
  hud.setPointerLocked(pointerLocked, true);
  hud.message('Joined arena', 'good');
  updateHud();
}

function handleSnapshot(snapshot: Snapshot) {
  snapshots.add(snapshot, nowSeconds());
  const local = snapshots.localPlayer(localPlayerId);
  if (!local) {
    return;
  }
  if (!prediction || prediction.alive !== local.alive) {
    prediction = predictionFromSnapshot(local);
    pendingInputs = [];
    aim.yaw = local.yaw;
    aim.pitch = local.pitch;
    return;
  }
  reconcileLocalPrediction(local, snapshot.time);
}

function handleEvents(events: GameEvent[]) {
  events.forEach((event) => {
    switch (event.type) {
      case 'player_joined':
        if (event.player_joined?.player.id !== localPlayerId) {
          hud.message(`${event.player_joined?.player.name ?? 'Player'} joined`, 'info');
        }
        break;
      case 'player_left':
        hud.message(`${nameFor(event.player_left?.player)} left (${event.player_left?.reason ?? 'left'})`, 'info');
        break;
      case 'shot_fired':
        if (event.shot_fired) {
          const localShot = event.shot_fired.shooter === localPlayerId;
          renderer.addShotFlash(event.shot_fired.origin, event.shot_fired.velocity, localShot);
          audio.play('shot');
        }
        break;
      case 'shot_resolved':
      case 'shot_rejected':
        handleShotResolved(event);
        break;
      case 'player_died':
        handlePlayerDied(event);
        break;
      case 'player_respawned':
        if (event.player_respawned?.player === localPlayerId) {
          hud.message('Respawned', 'good');
        }
        break;
      case 'match_started':
        hud.message(`Round ${event.match_started?.round ?? ''} started`, 'good');
        break;
      case 'match_ended':
        hud.message(`Round ${event.match_ended?.round ?? ''} ended`, 'info');
        break;
      default:
        break;
    }
  });
}

function handleShotResolved(event: GameEvent) {
  const resolved = event.shot_resolved;
  if (!resolved) {
    return;
  }

  if (resolved.result === 'rejected') {
    if (resolved.shooter === localPlayerId) {
      hud.message(`Shot rejected: ${resolved.reject_reason ?? 'unknown'}`, 'bad');
    }
    return;
  }

  if (resolved.result === 'hit_head' || resolved.result === 'hit_body' || resolved.result === 'hit_world') {
    const kind = resolved.result === 'hit_head' ? 'head' : resolved.result === 'hit_body' ? 'body' : 'world';
    renderer.addImpact(resolved.position, kind);
  }

  if (resolved.result === 'hit_head') {
    audio.play('headshot');
  } else if (resolved.result === 'hit_body' || resolved.result === 'hit_world') {
    audio.play('impact');
  }

  if (resolved.target === localPlayerId && resolved.damage > 0) {
    hud.flashDamage();
    audio.play('damage');
    hud.message(`Hit for ${resolved.damage}`, 'bad');
  }

  if (resolved.shooter === localPlayerId && resolved.damage > 0 && !resolved.killed) {
    hud.message(`${resolved.damage} damage to ${nameFor(resolved.target)}`, 'good');
  }
}

function handlePlayerDied(event: GameEvent) {
  const died = event.player_died;
  if (!died) {
    return;
  }
  renderer.addImpact(died.position, 'death');
  if (died.player === localPlayerId) {
    hud.flashDamage();
    hud.message(`Eliminated by ${nameFor(died.killer)}`, 'bad');
    return;
  }
  if (died.killer === localPlayerId) {
    hud.message(`Eliminated ${nameFor(died.player)} +${died.score_awarded}`, 'good');
  }
}

function frame() {
  requestAnimationFrame(frame);
  const now = nowSeconds();
  const dt = Math.min(0.05, Math.max(0, now - lastFrame));
  lastFrame = now;

  if (joined && arena && rules) {
    const local = snapshots.localPlayer(localPlayerId);
    const input = currentInput(sequence);
    if (local?.alive) {
      prediction = prediction ? stepPrediction(prediction, input, arena, rules, dt) : predictionFromSnapshot(local);
    } else if (local) {
      prediction = predictionFromSnapshot(local);
    }

    inputAccumulator += dt;
    const sendInterval = 1 / Math.min(30, rules.snapshot_rate || 30);
    if (inputAccumulator >= sendInterval) {
      inputAccumulator = 0;
      sequence = (sequence + 1) >>> 0;
      const sentInput = currentInput(sequence);
      rememberPendingInput(sentInput);
      connection.sendInput(sentInput);
    }
  }

  const snapshot = snapshots.latest();
  const serverNow = estimatedServerNow();
  const renderTime = snapshot ? (serverNow ?? snapshot.time) - updateInterpolationDelay(dt, serverNow, snapshot.time) : 0;
  const players = snapshot ? snapshots.interpolatedPlayers(renderTime) : [];
  const scoped = joined && inputFocused() && aim.scoped;
  hud.setScoped(scoped);
  renderer.update({
    local: prediction,
    players,
    shots: snapshot?.shots ?? [],
    localPlayerId,
    serverNow: serverNow ?? snapshot?.time ?? 0,
    scoped,
  });

  const moving = keys.forward || keys.back || keys.left || keys.right;
  const local = snapshots.localPlayer(localPlayerId);
  audio.setSteps(joined && inputFocused() && moving && Boolean(local?.alive) && Boolean(local?.on_ground));
  updateHud();
}

function currentInput(inputSequence: number): PlayerInput {
  return {
    forward: keys.forward,
    back: keys.back,
    left: keys.left,
    right: keys.right,
    jump: keys.jump || nowSeconds() < jumpBufferedUntil,
    scoped: joined && inputFocused() && aim.scoped,
    yaw: aim.yaw,
    pitch: aim.pitch,
    sequence: inputSequence,
  };
}

function rememberPendingInput(input: PlayerInput) {
  pendingInputs.push({
    input,
    serverTime: connection.estimatedServerTime(),
  });
  if (pendingInputs.length > MAX_PENDING_INPUTS) {
    pendingInputs.splice(0, pendingInputs.length - MAX_PENDING_INPUTS);
  }
}

function reconcileLocalPrediction(authoritative: PlayerSnapshot, snapshotTime: number) {
  if (!arena || !rules) {
    return;
  }
  if (!authoritative.alive) {
    prediction = predictionFromSnapshot(authoritative);
    pendingInputs = [];
    return;
  }

  pendingInputs = pendingInputs.filter((pending) => pending.input.sequence > authoritative.sequence);
  const corrected = replayPendingInputs(authoritative, snapshotTime);
  prediction = prediction ? blendPredictionCorrection(prediction, corrected) : corrected;
}

function replayPendingInputs(authoritative: PlayerSnapshot, snapshotTime: number): PredictionState {
  if (!arena || !rules) {
    return predictionFromSnapshot(authoritative);
  }

  let replayed = predictionFromSnapshot(authoritative);
  const serverNow = connection.estimatedServerTime() ?? snapshotTime;
  const replayEnd = Math.max(snapshotTime, Math.min(serverNow, snapshotTime + MAX_REPLAY_SECONDS));
  let cursor = snapshotTime;
  const inputs = pendingInputs.filter((pending) => pending.input.sequence > authoritative.sequence);

  if (inputs.length === 0) {
    return stepPredictionForDuration(replayed, currentInput(sequence), replayEnd - cursor);
  }

  inputs.forEach((pending, index) => {
    const nextServerTime = inputs[index + 1]?.serverTime ?? replayEnd;
    const start = clamp(pending.serverTime ?? cursor, cursor, replayEnd);
    const end = clamp(nextServerTime, start, replayEnd);
    if (start > cursor) {
      replayed = stepPredictionForDuration(replayed, pending.input, start - cursor);
      cursor = start;
    }
    if (end > cursor) {
      replayed = stepPredictionForDuration(replayed, pending.input, end - cursor);
      cursor = end;
    }
  });

  if (cursor < replayEnd) {
    replayed = stepPredictionForDuration(replayed, currentInput(sequence), replayEnd - cursor);
  }
  return replayed;
}

function stepPredictionForDuration(state: PredictionState, input: PlayerInput, duration: number): PredictionState {
  if (!arena || !rules || duration <= 0) {
    return state;
  }
  const maxStep = 1 / Math.max(1, rules.tick_rate || 60);
  let replayed = state;
  let remaining = Math.min(duration, MAX_REPLAY_SECONDS);
  while (remaining > 0) {
    const step = Math.min(maxStep, remaining);
    replayed = stepPrediction(replayed, input, arena, rules, step);
    remaining -= step;
  }
  return replayed;
}

function updateInterpolationDelay(dt: number, serverNow: number | null, snapshotTime: number): number {
  const snapshotDelay = serverNow === null ? nowSeconds() - snapshots.latestReceivedAt() : serverNow - snapshotTime;
  const target = clamp(snapshotDelay + INTERPOLATION_DELAY_PADDING, MIN_INTERPOLATION_DELAY, MAX_INTERPOLATION_DELAY);
  const response = target > interpolationDelay ? 8 : 1.4;
  interpolationDelay += (target - interpolationDelay) * clamp(dt * response, 0, 1);
  return interpolationDelay;
}

function tryShoot() {
  const local = snapshots.localPlayer(localPlayerId);
  if (!local?.alive) {
    hud.message('Respawning', 'bad');
    return;
  }
  const serverNow = connection.estimatedServerTime();
  if (serverNow !== null && local.reload_ready_at > serverNow) {
    hud.message(`Reloading ${(local.reload_ready_at - serverNow).toFixed(1)}s`, 'bad');
    return;
  }
  connection.shoot(serverNow ?? 0);
}

function estimatedServerNow(): number | null {
  return connection.estimatedServerTime() ?? snapshots.latest()?.time ?? null;
}

function snapshotAge(): number | null {
  const latest = snapshots.latest();
  if (!latest) {
    return null;
  }
  const serverNow = connection.estimatedServerTime();
  if (serverNow !== null) {
    return serverNow - latest.time;
  }
  return nowSeconds() - snapshots.latestReceivedAt();
}

function updateHud() {
  hud.update({
    connection: connection.status(),
    localPlayerId,
    localPlayer: snapshots.localPlayer(localPlayerId),
    snapshot: snapshots.latest(),
    serverNow: estimatedServerNow(),
    snapshotAge: snapshotAge(),
  });
}

function nameFor(playerId: PlayerId | undefined): string {
  if (!playerId) {
    return 'Player';
  }
  const snapshot = snapshots.latest();
  const player =
    snapshot?.players.find((candidate) => candidate.id === playerId) ??
    snapshot?.standings.find((candidate) => candidate.id === playerId);
  return player?.name ?? `Player ${playerId}`;
}

function setKey(code: string, pressed: boolean) {
  switch (code) {
    case 'KeyW':
    case 'ArrowUp':
      keys.forward = pressed;
      break;
    case 'KeyS':
    case 'ArrowDown':
      keys.back = pressed;
      break;
    case 'KeyA':
    case 'ArrowLeft':
      keys.left = pressed;
      break;
    case 'KeyD':
    case 'ArrowRight':
      keys.right = pressed;
      break;
    case 'Space':
      keys.jump = pressed;
      if (pressed) {
        jumpBufferedUntil = nowSeconds() + JUMP_BUFFER_SECONDS;
      }
      break;
    default:
      break;
  }
}

function isTypingTarget(target: EventTarget | null): boolean {
  return target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement || target instanceof HTMLSelectElement;
}

function inputFocused(): boolean {
  return pointerLocked || softFocused;
}

function enableSoftFocus() {
  softFocused = true;
  hud.setPointerLocked(true, joined);
}

function updateScopedAim() {
  aim.scoped = aim.scopeMouse || aim.scopeKey;
}

function clearScopedAim() {
  aim.scopeMouse = false;
  aim.scopeKey = false;
  aim.scoped = false;
}
