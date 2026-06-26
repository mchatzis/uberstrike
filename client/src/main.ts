import './style.css';
import { AudioBus } from './audio';
import { defaultSocketUrl, GameConnection, normalizeSocketUrl, nowSeconds } from './network';
import { blendPredictionCorrection, predictionFromSnapshot, stepPrediction, type PredictionState } from './movement';
import type { Arena, GameEvent, JoinedMessage, PlayerId, PlayerInput, PlayerSnapshot, Rules, Snapshot, Vec3, WeaponDef } from './protocol';
import { GameRenderer } from './renderer';
import { SnapshotStore } from './state';
import { Hud, MAX_PLAYER_NAME_LENGTH } from './ui';
import { computeTrajectory } from './trajectory';
import { clamp, directionFromAngles, lerpVec3 } from './vector';
import { MobileControls } from './mobile-controls';
import { getPalette, PALETTES, storePaletteId } from './palettes';

const root = document.querySelector<HTMLElement>('#app');
if (!root) {
  throw new Error('Missing #app');
}

const hud = new Hud(root, defaultSocketUrl());
const ui = hud.elements();
const renderer = new GameRenderer(ui.viewport, ui.labelLayer);
const audio = new AudioBus();
const snapshots = new SnapshotStore();
const mobileControls = new MobileControls({
  shell: ui.gameShell,
  leftJoystickZone: ui.leftJoystickZone,
  rightJoystickZone: ui.rightJoystickZone,
  aimShootJoystickZone: ui.aimShootJoystickZone,
  jumpButton: ui.jumpButton,
  cancelScopeButton: ui.cancelScopeButton,
  fullscreenButton: ui.fullscreenButton,
  onCancelScope: updateScopedAim,
  onShootStart: beginMobileShootHold,
  onShootEnd: endMobileShootHold,
});

let arena: Arena | undefined;
let rules: Rules | undefined;
let localPlayerId: PlayerId | undefined;
let prediction: PredictionState | null = null;
let predictionRenderPrev: PredictionState | null = null;
let predictionAccumulator = 0;
let joined = false;
let sequence = 0;
let lastFrame = nowSeconds();
let inputAccumulator = 0;
let pendingInputs: PendingInput[] = [];
let interpolationDelay = 0.16;
let lastSnapshotMetricAt = 0;
let snapshotAgeSamples: TimedMetric[] = [];
let pointerLocked = false;
let softFocused = false;
let jumpBufferedUntil = 0;
let selectedWeapon = 0;
let previousWeapon: number | null = null;
let lastPhase: string | undefined;
let shotHold: ShotHold | null = null;
const pendingShots = new Map<number, { origin: Vec3; weapon: number }>();

const JUMP_BUFFER_SECONDS = 0.14;
const MIN_INTERPOLATION_DELAY = 0.07;
const MAX_INTERPOLATION_DELAY = 0.28;
const INTERPOLATION_DELAY_PADDING = 0.04;
const MAX_REPLAY_SECONDS = 0.6;
const MAX_PENDING_INPUTS = 180;
const MAX_PREDICTION_STEPS = 5;
const SNAPSHOT_METRIC_INTERVAL = 0.25;
const SNAPSHOT_METRIC_WINDOW = 12;

interface PendingInput {
  input: PlayerInput;
}

interface TimedMetric {
  time: number;
  value: number;
}

interface ShotHold {
  weapon: number;
  startedAt: number;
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
  scopeTouch: false,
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
  const playerName = ui.nameInput.value.trim().slice(0, MAX_PLAYER_NAME_LENGTH) || 'Sniper';
  const socketUrl = normalizeSocketUrl(ui.serverInput.value);
  const avatarId = ui.avatarSelect.value;

  window.localStorage.setItem('robot-sniper.name', playerName);
  window.localStorage.setItem('robot-sniper.socket-url', socketUrl);
  ui.serverInput.value = socketUrl;
  hud.setJoinStatus('Connecting...');
  hud.setJoined(false);
  mobileControls.setActive(false);
  joined = false;
  arena = undefined;
  rules = undefined;
  localPlayerId = undefined;
  prediction = null;
  pendingInputs = [];
  snapshotAgeSamples = [];
  lastSnapshotMetricAt = 0;
  snapshots.reset();
  connection.join(socketUrl, playerName, avatarId);
});

function applyTheme(id: string) {
  storePaletteId(id);
  renderer.setPalette(getPalette(id));
  ui.paletteSelect.value = id;
}

ui.paletteSelect.addEventListener('change', () => applyTheme(ui.paletteSelect.value));

renderer.domElement.addEventListener('click', () => {
  if (mobileControls.enabled) {
    return;
  }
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
    beginShootHold();
  }
});

document.addEventListener('mouseup', (event) => {
  if (event.button === 2) {
    aim.scopeMouse = false;
    updateScopedAim();
    return;
  }
  if (event.button === 0) {
    endShootHold();
  }
});

renderer.domElement.addEventListener('contextmenu', (event) => event.preventDefault());

document.addEventListener('pointerlockchange', () => {
  pointerLocked = document.pointerLockElement === renderer.domElement;
  if (pointerLocked) {
    softFocused = false;
  } else {
    cancelCharge();
    clearScopedAim();
  }
  hud.setPointerLocked(inputFocused(), joined);
});

document.addEventListener('mousemove', (event) => {
  if (!inputFocused()) {
    return;
  }
  const sensitivity = isScoped() ? 0.00075 : 0.00165;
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
  if (event.code === 'KeyQ' || event.code === 'KeyE') {
    cycleWeapon(event.code === 'KeyE' ? 1 : -1);
    event.preventDefault();
    return;
  }
  if (event.code === 'KeyF') {
    swapToPreviousWeapon();
    event.preventDefault();
    return;
  }
  if (event.code === 'KeyH' && joined) {
    hud.toggleHelp();
    event.preventDefault();
    return;
  }
  if (event.code === 'Enter' && joined) {
    releaseMovementKeys();
    hud.openChat();
    event.preventDefault();
    return;
  }
  if (event.code === 'KeyI' && joined) {
    hud.toggleDebug();
    event.preventDefault();
    return;
  }
  if (event.code === 'KeyC' && joined) {
    const ids = Object.keys(PALETTES);
    const next = ids[(ids.indexOf(ui.paletteSelect.value) + 1) % ids.length];
    applyTheme(next);
    hud.message(`Theme: ${getPalette(next).name}`, 'info');
    event.preventDefault();
    return;
  }
  const slotMatch = /^(?:Digit|Numpad)([1-9])$/.exec(event.code);
  if (slotMatch) {
    selectWeaponSlot(Number(slotMatch[1]) - 1);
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

ui.chatInput.addEventListener('keydown', (event) => {
  event.stopPropagation();
  if (event.code === 'Enter') {
    const text = ui.chatInput.value.trim();
    if (text) {
      connection.sendChat(text);
    }
    hud.closeChat();
    event.preventDefault();
  } else if (event.code === 'Escape') {
    hud.closeChat();
    event.preventDefault();
  }
});

function releaseMovementKeys() {
  keys.forward = false;
  keys.back = false;
  keys.left = false;
  keys.right = false;
  keys.jump = false;
  jumpBufferedUntil = 0;
}

window.addEventListener('blur', () => {
  cancelCharge();
  releaseMovementKeys();
  clearScopedAim();
  softFocused = false;
  mobileControls.reset();
});

requestAnimationFrame(frame);

function handleJoined(message: JoinedMessage) {
  arena = message.arena;
  rules = message.rules;
  localPlayerId = message.player_id;
  sequence = 0;
  inputAccumulator = 0;
  pendingInputs = [];
  selectedWeapon = baseWeaponId();
  previousWeapon = null;
  shotHold = null;
  audio.stopCharge();
  hud.setCharge(false);
  pendingShots.clear();
  interpolationDelay = 0.16;
  snapshotAgeSamples = [];
  lastSnapshotMetricAt = 0;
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
  hud.setPointerLocked(inputFocused(), true);
  mobileControls.setActive(true);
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
      case 'chat':
        if (event.chat) {
          hud.addChatMessage(event.chat.name, event.chat.text, event.chat.player === localPlayerId);
        }
        break;
      case 'shot_fired':
        if (event.shot_fired) {
          const fired = event.shot_fired;
          const def = weaponById(fired.weapon);
          if (def && def.pellet_count > 1) {
            renderer.addShotgunBlast(
              fired.origin,
              fired.velocity,
              fired.shooter === localPlayerId,
              def.pellet_count,
              def.spread_deg,
              def.color,
            );
          } else if (def?.kind === 'hitscan') {
            pendingShots.set(fired.shot_id, { origin: fired.origin, weapon: fired.weapon });
          } else if (def?.kind !== 'melee') {
            renderer.addShotFlash(fired.origin, fired.velocity, fired.shooter === localPlayerId);
          }
          if (def && def.splash_radius > 0) {
            pendingShots.set(fired.shot_id, { origin: fired.origin, weapon: fired.weapon });
          }
          audio.play(def?.sound ?? 'shot');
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
        hud.clearKillFeed();
        hud.setIntermission(false);
        cancelCharge(false);
        selectedWeapon = baseWeaponId();
        previousWeapon = null;
        hud.message(`Round ${event.match_started?.round ?? ''} started`, 'good');
        break;
      case 'match_ended':
        clearScopedAim();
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

  const pending = pendingShots.get(resolved.shot_id);
  if (pending) {
    pendingShots.delete(resolved.shot_id);
    const def = weaponById(pending.weapon);
    if (def?.kind === 'hitscan') {
      if (resolved.shooter === localPlayerId) {
        renderer.addLocalLaserBeam(resolved.position, def.color);
      } else {
        renderer.addLaserBeam(pending.origin, resolved.position, def.color);
      }
    }
    if (def && def.splash_radius > 0) {
      renderer.addExplosion(resolved.position, def.splash_radius, def.color);
    }
  }

  if (resolved.result === 'hit_head' || resolved.result === 'hit_body' || resolved.result === 'hit_world') {
    const kind = resolved.result === 'hit_head' ? 'head' : resolved.result === 'hit_body' ? 'body' : 'world';
    renderer.addImpact(resolved.position, kind);
  }

  if (resolved.result === 'hit_head') {
    if (!(resolved.killed && resolved.shooter === localPlayerId)) {
      audio.play('headshot');
    }
  } else if (resolved.result === 'hit_body') {
    audio.play('impact');
  }

  if (resolved.target === localPlayerId && resolved.damage > 0) {
    hud.flashDamage();
    audio.play('damage');
    hud.message(`Hit for ${resolved.damage}`, 'bad');
  }

  // Splash weapons (cannon, grenade) resolve against the world with no single target,
  // so confirm the hit to the shooter when the blast caught one or more players.
  const splashHits = resolved.players_hit ?? 0;
  if (resolved.shooter === localPlayerId && splashHits > 0) {
    audio.play('impact');
    if (!resolved.killed) {
      hud.message(splashHits > 1 ? `Splash hit ${splashHits} players` : `Splash hit for ${resolved.damage}`, 'good');
    }
  } else if (resolved.shooter === localPlayerId && resolved.damage > 0 && !resolved.killed) {
    hud.message(`${resolved.damage} damage to ${nameFor(resolved.target)}`, 'good');
  }
}

function handlePlayerDied(event: GameEvent) {
  const died = event.player_died;
  if (!died) {
    return;
  }
  renderer.addImpact(died.position, 'death');

  const localInvolvement =
    died.killer === localPlayerId ? 'killer' : died.player === localPlayerId ? 'victim' : 'none';

  if (died.player === localPlayerId) {
    hud.flashDamage();
  }

  hud.addKillFeedEntry({
    killerName: playerLabel(died.killer),
    victimName: playerLabel(died.player),
    headshot: died.result === 'hit_head',
    scoreAwarded: died.score_awarded,
    localInvolvement,
  });

  if (died.killer === localPlayerId && died.player !== localPlayerId) {
    const headshot = died.result === 'hit_head';
    hud.message(`You ⚔️ ${playerLabel(died.player)}${headshot ? ' 🎯' : ''}`, 'kill');
    if (headshot) {
      audio.playAfter('success', 'headshot');
    } else {
      audio.play('success');
    }
    const unlocked = weaponCatalog().find((weapon) => weapon.unlock_streak > 0 && weapon.unlock_streak === died.killer_streak);
    if (unlocked) {
      hud.message(`${unlocked.name} unlocked! Press Q / E or F to switch`, 'good');
    }
  }
}

function frame() {
  requestAnimationFrame(frame);
  const now = nowSeconds();
  const dt = Math.min(0.05, Math.max(0, now - lastFrame));
  lastFrame = now;

  if (joined && arena && rules && !inIntermission()) {
    if (mobileControls.enabled) {
      mobileControls.applyFrame(keys, aim, dt);
      updateScopedAim();
    }
    if (!availableWeapons().some((weapon) => weapon.id === selectedWeapon)) {
      commitWeaponSwitch(baseWeaponId());
    }
    const local = snapshots.localPlayer(localPlayerId);
    if (local?.alive) {
      if (!prediction) {
        prediction = predictionFromSnapshot(local);
        predictionRenderPrev = prediction;
        predictionAccumulator = 0;
      }
      const fixedStep = 1 / Math.max(1, rules.tick_rate || 60);
      predictionAccumulator += dt;
      let steps = 0;
      while (predictionAccumulator >= fixedStep && steps < MAX_PREDICTION_STEPS) {
        predictionRenderPrev = prediction;
        prediction = stepPrediction(prediction, currentInput(sequence), arena, rules, fixedStep);
        predictionAccumulator -= fixedStep;
        steps += 1;
      }
      if (steps >= MAX_PREDICTION_STEPS) {
        predictionAccumulator = 0;
      }
    } else if (local) {
      prediction = predictionFromSnapshot(local);
      predictionRenderPrev = prediction;
      predictionAccumulator = 0;
    }

    inputAccumulator += dt;
    const sendInterval = 1 / Math.min(60, rules.snapshot_rate || 60);
    if (inputAccumulator >= sendInterval) {
      inputAccumulator = 0;
      sequence = (sequence + 1) >>> 0;
      const sentInput = currentInput(sequence);
      rememberPendingInput(sentInput);
      connection.sendInput(sentInput);
    }
  }

  const snapshot = snapshots.latest();
  const intermission = inIntermission(snapshot);
  if (intermission && lastPhase !== 'intermission') {
    clearScopedAim();
    if (document.pointerLockElement === renderer.domElement) {
      document.exitPointerLock();
    }
  }
  lastPhase = snapshot?.phase;

  const serverNow = estimatedServerNow();
  const renderTime = snapshot ? (serverNow ?? snapshot.time) - updateInterpolationDelay(dt, serverNow, snapshot.time) : 0;
  sampleSnapshotMetrics(now);
  const players = snapshot && !intermission ? snapshots.interpolatedPlayers(renderTime) : [];
  const scoped = !intermission && isScoped();
  hud.setScoped(scoped && scopeModeFor(selectedWeapon) === 'sniper');
  renderer.update({
    local: intermission ? null : renderPrediction(),
    players,
    shots: intermission ? [] : (snapshot?.shots ?? []),
    localPlayerId,
    serverNow: serverNow ?? snapshot?.time ?? 0,
    scoped,
    weapon: selectedWeapon,
    trajectory: intermission ? null : currentTrajectory(),
    intermission: intermission
      ? {
          active: true,
          standings: snapshot?.standings ?? [],
          timeRemaining: snapshot?.intermission_time ?? 0,
          round: snapshot?.round ?? 0,
        }
      : null,
  });

  const moving = keys.forward || keys.back || keys.left || keys.right;
  const local = snapshots.localPlayer(localPlayerId);
  audio.setSteps(joined && !intermission && inputFocused() && moving && Boolean(local?.alive) && Boolean(local?.on_ground));
  updateHud(intermission);
}

function inIntermission(snapshot: Snapshot | undefined = snapshots.latest()): boolean {
  return snapshot?.phase === 'intermission';
}

function localPlacement(snapshot: Snapshot | undefined, playerId: PlayerId | undefined): number | null {
  if (!snapshot || !playerId) {
    return null;
  }
  const index = snapshot.standings.findIndex((player) => player.id === playerId);
  return index >= 0 ? index + 1 : null;
}

function renderPrediction(): PredictionState | null {
  if (!prediction) {
    return null;
  }
  if (!predictionRenderPrev || !rules) {
    return { ...prediction, yaw: aim.yaw, pitch: aim.pitch };
  }
  const fixedStep = 1 / Math.max(1, rules.tick_rate || 60);
  const alpha = clamp(predictionAccumulator / fixedStep, 0, 1);
  return {
    position: lerpVec3(predictionRenderPrev.position, prediction.position, alpha),
    velocity: prediction.velocity,
    yaw: aim.yaw,
    pitch: aim.pitch,
    onGround: prediction.onGround,
    alive: prediction.alive,
  };
}

// Aim arc for the grenade launcher only. Mirrors the server's muzzle: player feet +
// eye height, aimed along the current look angles.
function currentTrajectory() {
  if (!joined || !arena || !rules) {
    return null;
  }
  const def = weaponById(selectedWeapon);
  if (!def || def.view_model !== 'grenade') {
    return null;
  }
  const local = renderPrediction();
  if (!local || !local.alive) {
    return null;
  }
  return computeTrajectory(local.position, local.yaw, local.pitch, def, arena, rules, isScoped());
}

function weaponCatalog(): WeaponDef[] {
  return rules?.weapons ?? [];
}

function weaponById(id: number): WeaponDef | undefined {
  return weaponCatalog().find((weapon) => weapon.id === id);
}

function baseWeaponId(): number {
  const base = weaponCatalog().find((weapon) => weapon.unlock_streak === 0) ?? weaponCatalog()[0];
  return base?.id ?? 0;
}

function localStreak(): number {
  const local = snapshots.localPlayer(localPlayerId);
  return local?.alive ? local.streak : 0;
}

function availableWeapons(): WeaponDef[] {
  const streak = localStreak();
  return weaponCatalog()
    .filter((weapon) => weapon.unlock_streak <= streak)
    .sort((a, b) => a.unlock_streak - b.unlock_streak || a.id - b.id);
}

function commitWeaponSwitch(next: number) {
  if (next === selectedWeapon) {
    return;
  }
  previousWeapon = selectedWeapon;
  cancelCharge();
  selectedWeapon = next;
}

function swapToPreviousWeapon() {
  if (previousWeapon === null) {
    return;
  }
  if (!availableWeapons().some((weapon) => weapon.id === previousWeapon)) {
    return;
  }
  const current = selectedWeapon;
  cancelCharge();
  selectedWeapon = previousWeapon;
  previousWeapon = current;
}

function selectWeaponSlot(index: number) {
  const weapon = availableWeapons()[index];
  if (!weapon) {
    return;
  }
  commitWeaponSwitch(weapon.id);
}

function cycleWeapon(direction: number) {
  const ids = availableWeapons().map((weapon) => weapon.id);
  if (ids.length === 0) {
    return;
  }
  const currentIndex = Math.max(0, ids.indexOf(selectedWeapon));
  const next = ids[(currentIndex + direction + ids.length) % ids.length];
  commitWeaponSwitch(next);
}

function weaponLabel(weapon: number): string {
  return weaponById(weapon)?.name ?? 'Weapon';
}

function currentInput(inputSequence: number): PlayerInput {
  return {
    forward: keys.forward,
    back: keys.back,
    left: keys.left,
    right: keys.right,
    jump: keys.jump || nowSeconds() < jumpBufferedUntil,
    scoped: isScoped(),
    yaw: aim.yaw,
    pitch: aim.pitch,
    weapon: selectedWeapon,
    sequence: inputSequence,
  };
}

function rememberPendingInput(input: PlayerInput) {
  pendingInputs.push({ input });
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
    predictionRenderPrev = prediction;
    predictionAccumulator = 0;
    pendingInputs = [];
    return;
  }

  pendingInputs = pendingInputs.filter((pending) => pending.input.sequence > authoritative.sequence);
  const corrected = replayPendingInputs(authoritative, snapshotTime);
  prediction = prediction ? blendPredictionCorrection(prediction, corrected) : corrected;
  predictionRenderPrev = prediction;
}

function replayPendingInputs(authoritative: PlayerSnapshot, snapshotTime: number): PredictionState {
  if (!arena || !rules) {
    return predictionFromSnapshot(authoritative);
  }

  let replayed = predictionFromSnapshot(authoritative);
  const replayDuration = snapshotReplayDuration(snapshotTime);
  let replayedSeconds = 0;
  const inputStep = inputSendInterval();
  const inputs = pendingInputs.filter((pending) => pending.input.sequence > authoritative.sequence);

  for (const pending of inputs) {
    const duration = Math.min(inputStep, replayDuration - replayedSeconds);
    if (duration <= 0) {
      break;
    }
    replayed = stepPredictionForDuration(replayed, pending.input, duration);
    replayedSeconds += duration;
  }

  if (replayedSeconds < replayDuration) {
    replayed = stepPredictionForDuration(replayed, currentInput(sequence), replayDuration - replayedSeconds);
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

function snapshotReplayDuration(snapshotTime: number): number {
  const serverNow = connection.estimatedServerTime();
  if (serverNow !== null) {
    return clamp(serverNow - snapshotTime, 0, MAX_REPLAY_SECONDS);
  }
  return clamp(nowSeconds() - snapshots.latestReceivedAt(), 0, MAX_REPLAY_SECONDS);
}

function inputSendInterval(): number {
  return 1 / Math.min(60, rules?.snapshot_rate || 60);
}

function weaponRequiresCharge(def: WeaponDef | undefined): boolean {
  return Boolean(def && def.charge_seconds > 0);
}

function chargeFraction(): number {
  if (!shotHold) {
    return 0;
  }
  const def = weaponById(shotHold.weapon);
  if (!def || def.charge_seconds <= 0) {
    return 0;
  }
  return clamp((nowSeconds() - shotHold.startedAt) / def.charge_seconds, 0, 1);
}

function beginShootHold() {
  const def = weaponById(selectedWeapon);
  if (!weaponRequiresCharge(def)) {
    tryShoot();
    return;
  }
  if (shotHold) {
    return;
  }
  if (inIntermission()) {
    return;
  }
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
  shotHold = { weapon: selectedWeapon, startedAt: nowSeconds() };
  connection.beginCharge();
  audio.startCharge(def!.charge_seconds);
  hud.setCharge(true, 0);
}

function beginMobileShootHold() {
  if (weaponRequiresCharge(weaponById(selectedWeapon))) {
    beginShootHold();
  }
}

function endMobileShootHold() {
  if (shotHold) {
    endShootHold();
    return;
  }
  tryShoot();
}

function endShootHold() {
  if (!shotHold) {
    return;
  }
  const held = shotHold;
  shotHold = null;
  const def = weaponById(held.weapon);
  const fullyCharged = Boolean(def && def.charge_seconds > 0 && nowSeconds() - held.startedAt >= def.charge_seconds);
  const serverNow = connection.estimatedServerTime();
  connection.releaseCharge(serverNow ?? 0);
  audio.stopCharge();
  hud.setCharge(false);
  if (!fullyCharged) {
    return;
  }
  predictSelfLaunch();
}

function cancelCharge(sendCancel = true) {
  if (!shotHold) {
    return;
  }
  shotHold = null;
  audio.stopCharge();
  if (sendCancel) {
    connection.cancelCharge();
  }
  hud.setCharge(false);
}

function tryShoot() {
  if (inIntermission()) {
    return;
  }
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
  predictSelfLaunch();
}

// Mirror of the server's applySelfLaunch: grounded + aim within the weapon's downward
// cone launches the player opposite their aim. Predicted locally so the rocket-jump
// feels instant; the server applies the identical impulse.
function predictSelfLaunch() {
  if (!prediction || !prediction.onGround) {
    return;
  }
  const def = weaponById(selectedWeapon);
  if (!def || def.launch_impulse <= 0) {
    return;
  }
  const dir = directionFromAngles(aim.yaw, aim.pitch);
  const cosThreshold = Math.cos((def.launch_cone_deg * Math.PI) / 180);
  if (-dir.y < cosThreshold) {
    return;
  }
  prediction = {
    ...prediction,
    velocity: {
      x: prediction.velocity.x - dir.x * def.launch_impulse,
      y: prediction.velocity.y - dir.y * def.launch_impulse,
      z: prediction.velocity.z - dir.z * def.launch_impulse,
    },
    onGround: false,
  };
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

function sampleSnapshotMetrics(now: number) {
  if (now - lastSnapshotMetricAt < SNAPSHOT_METRIC_INTERVAL) {
    return;
  }
  const age = snapshotAge();
  lastSnapshotMetricAt = now;
  if (age === null) {
    return;
  }
  snapshotAgeSamples.push({ time: now, value: age });
  snapshotAgeSamples = snapshotAgeSamples.filter((sample) => now - sample.time <= SNAPSHOT_METRIC_WINDOW);
}

function snapshotAgeAverage(): number | null {
  if (snapshotAgeSamples.length === 0) {
    return null;
  }
  return snapshotAgeSamples.reduce((total, sample) => total + sample.value, 0) / snapshotAgeSamples.length;
}

function snapshotAgeMax(): number | null {
  if (snapshotAgeSamples.length === 0) {
    return null;
  }
  return Math.max(...snapshotAgeSamples.map((sample) => sample.value));
}

function updateHud(intermission = inIntermission()) {
  const snapshot = snapshots.latest();
  const localPlayer = snapshots.localPlayer(localPlayerId);
  if (shotHold && (intermission || !localPlayer?.alive)) {
    cancelCharge(false);
  }
  hud.update({
    connection: connection.status(),
    localPlayerId,
    localPlayer,
    snapshot,
    serverNow: estimatedServerNow(),
    snapshotAge: snapshotAge(),
    snapshotAgeAvg: snapshotAgeAverage(),
    snapshotAgeMax: snapshotAgeMax(),
    interpolationDelay,
  });
  hud.setWeapon(weaponLabel(selectedWeapon), selectedWeapon !== baseWeaponId());
  hud.setCharge(Boolean(shotHold), chargeFraction());
  hud.setIntermission(
    intermission,
    intermission
      ? {
          round: snapshot?.round ?? 0,
          timeRemaining: snapshot?.intermission_time ?? 0,
          placement: localPlacement(snapshot, localPlayerId),
        }
      : undefined,
  );
}

function nameFor(playerId: PlayerId | undefined): string {
  if (!playerId) {
    return 'Player';
  }
  const player = playerSnapshot(playerId);
  return player?.name ?? `Player ${playerId}`;
}

function playerLabel(playerId: PlayerId): string {
  const player = playerSnapshot(playerId);
  const name = player?.name ?? `Player ${playerId}`;
  return player?.is_bot ? `${name} [bot]` : name;
}

function playerSnapshot(playerId: PlayerId) {
  const snapshot = snapshots.latest();
  return (
    snapshot?.players.find((candidate) => candidate.id === playerId) ??
    snapshot?.standings.find((candidate) => candidate.id === playerId)
  );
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
  if (inIntermission()) {
    return false;
  }
  if (mobileControls.enabled && joined) {
    return true;
  }
  return pointerLocked || softFocused;
}

function enableSoftFocus() {
  softFocused = true;
  hud.setPointerLocked(true, joined);
}

function updateScopedAim() {
  aim.scoped = aim.scopeMouse || aim.scopeKey || aim.scopeTouch;
}

function scopeModeFor(weapon: number): string {
  return weaponById(weapon)?.scope_mode || 'sniper';
}

// Whether the player is effectively scoped right now. Weapons with scope_mode "none"
// (the club) never scope, regardless of the held aim key.
function isScoped(): boolean {
  return joined && inputFocused() && aim.scoped && scopeModeFor(selectedWeapon) !== 'none';
}

function clearScopedAim() {
  aim.scopeMouse = false;
  aim.scopeKey = false;
  aim.scopeTouch = false;
  aim.scoped = false;
  mobileControls.cancelScope();
}
