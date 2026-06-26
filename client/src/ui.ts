import type { ConnectionDebug } from './network';
import type { PlayerId, PlayerSnapshot, Snapshot } from './protocol';
import { isMobileDevice } from './mobile-controls';
import { PALETTES, loadPaletteId } from './palettes';

export const MAX_PLAYER_NAME_LENGTH = 20;
export const MAX_CHAT_TEXT_LENGTH = 120;

interface HudData {
  connection: ConnectionDebug;
  localPlayerId: PlayerId | undefined;
  localPlayer: PlayerSnapshot | undefined;
  snapshot: Snapshot | undefined;
  serverNow: number | null;
  snapshotAge: number | null;
  snapshotAgeAvg: number | null;
  snapshotAgeMax: number | null;
  interpolationDelay: number;
}

export interface UiElements {
  viewport: HTMLElement;
  labelLayer: HTMLElement;
  joinOverlay: HTMLElement;
  joinForm: HTMLFormElement;
  nameInput: HTMLInputElement;
  serverInput: HTMLInputElement;
  avatarSelect: HTMLSelectElement;
  paletteSelect: HTMLSelectElement;
  joinStatus: HTMLElement;
  scopeOverlay: HTMLElement;
  crosshair: HTMLElement;
  pointerHint: HTMLElement;
  gameShell: HTMLElement;
  leftJoystickZone: HTMLElement;
  rightJoystickZone: HTMLElement;
  aimShootJoystickZone: HTMLElement;
  jumpButton: HTMLButtonElement;
  cancelScopeButton: HTMLButtonElement;
  fullscreenButton: HTMLButtonElement;
  chatInput: HTMLInputElement;
}

export interface KillFeedEntry {
  killerName: string;
  victimName: string;
  headshot: boolean;
  scoreAwarded: number;
  localInvolvement: 'killer' | 'victim' | 'none';
}

export class Hud {
  private readonly root: HTMLElement;
  private readonly healthValue: HTMLElement;
  private readonly healthFill: HTMLElement;
  private readonly roundTime: HTMLElement;
  private readonly reloadStatus: HTMLElement;
  private readonly respawnStatus: HTMLElement;
  private readonly weaponStatus: HTMLElement;
  private readonly chargeStatus: HTMLElement;
  private readonly chargeTrack: HTMLElement;
  private readonly chargeFill: HTMLElement;
  private readonly scoreboardBody: HTMLElement;
  private readonly messages: HTMLElement;
  private readonly announcements: HTMLElement;
  private readonly debugOverlay: HTMLElement;
  private readonly damageFlash: HTMLElement;
  private readonly deathOverlay: HTMLElement;
  private readonly scoreboard: HTMLElement;
  private readonly killFeed: HTMLElement;
  private readonly intermissionOverlay: HTMLElement;
  private readonly intermissionTitle: HTMLElement;
  private readonly intermissionCountdown: HTMLElement;
  private readonly intermissionPlacement: HTMLElement;
  private readonly toggleScoreButton: HTMLButtonElement;
  private readonly toggleDebugButton: HTMLButtonElement;
  private readonly helpOverlay: HTMLElement;
  private readonly helpHint: HTMLElement;
  private readonly debugHint: HTMLElement;
  private readonly chatLog: HTMLElement;
  private readonly chatBar: HTMLElement;
  private readonly chatInput: HTMLInputElement;
  private chatOpen = false;
  private debugOpen = false;
  private readonly mobileHud: boolean;
  private scorePanelVisible = false;
  private debugPanelVisible = false;
  private helpOpen = false;
  private joined = false;
  private damageFlashResetTimeout: number | undefined;

  constructor(root: HTMLElement, defaultSocketUrl: string) {
    this.root = root;
    this.mobileHud = isMobileDevice();
    this.root.innerHTML = `
      <div id="game-shell">
        <div id="game-viewport"></div>
        <div id="name-layer"></div>
        <div id="scope-overlay"></div>
        <div id="crosshair"><span></span></div>
        <div id="damage-flash"></div>
        <div id="death-overlay"></div>
        <section id="intermission-overlay" aria-live="polite">
          <div class="intermission-card">
            <div id="intermission-title">Round complete</div>
            <div id="intermission-countdown">Next round in --</div>
            <div id="intermission-placement"></div>
          </div>
        </section>
        <div id="pointer-hint">Click arena to focus</div>
        <div id="help-hint">Press &apos;H&apos; for help</div>
        <div id="debug-hint">Press &apos;I&apos; for debug info</div>

        <section id="help-overlay" aria-label="Controls help">
          <div class="help-card">
            <h2>Controls</h2>
            <dl class="help-list">
              <div><dt>Move</dt><dd>W A S D</dd></div>
              <div><dt>Jump</dt><dd>Space</dd></div>
              <div><dt>Aim</dt><dd>Mouse</dd></div>
              <div><dt>Shoot</dt><dd>Left click</dd></div>
              <div><dt>Scope</dt><dd>Shift or right click</dd></div>
              <div><dt>Cycle weapons</dt><dd>Q / E</dd></div>
              <div><dt>Previous weapon</dt><dd>F</dd></div>
              <div><dt>Weapon slots</dt><dd>1 – 9</dd></div>
              <div><dt>Chat</dt><dd>Enter</dd></div>
              <div><dt>Cycle theme</dt><dd>C</dd></div>
              <div><dt>Focus arena</dt><dd>Click game view</dd></div>
              <div><dt>Release focus</dt><dd>Esc</dd></div>
              <div><dt>Help</dt><dd>H</dd></div>
              <div><dt>Debug stats</dt><dd>I</dd></div>
            </dl>
            <h3>Weapons</h3>
            <dl class="help-list weapon-help-list">
              <div><dt>Rifle</dt><dd>Bullets drop.</dd></div>
              <div><dt>Club</dt><dd>Go faster. Higher gravity.</dd></div>
              <div><dt>Cannon</dt><dd>Shoot at ground to launch yourself.</dd></div>
              <div><dt>Harpoon</dt><dd>Reveals all enemies. Pierces walls. Very short range.</dd></div>
              <div><dt>Laser</dt><dd>No bullet drop.</dd></div>
              <div><dt>Lance Rifle</dt><dd>Pierces walls. Reveals enemy behind a wall when pointed at them.</dd></div>
              <div><dt>Shotgun</dt><dd>Walk through obstacles.</dd></div>
              <div><dt>Grenade Launcher</dt><dd>Curved path.</dd></div>
            </dl>
            <p class="help-footer">Press H to close</p>
          </div>
        </section>

        <div id="left-joystick-zone" class="joystick-zone"></div>
        <div id="right-joystick-zone" class="joystick-zone"></div>
        <div id="aim-shoot-joystick-zone" class="joystick-zone"></div>
        <button id="jump-button" class="touch-button" type="button">Jump</button>
        <button id="cancel-scope-button" type="button" aria-label="Cancel scope">⊗</button>
        <button id="fullscreen-button" type="button" title="Enter full screen" aria-label="Enter full screen">
          <img src="/fullscreen.svg" alt="" />
        </button>

        <div id="mobile-hud-controls">
          <button id="toggle-score-button" type="button">Score</button>
          <button id="toggle-debug-button" type="button">Debug</button>
        </div>

        <section id="join-overlay" aria-label="Join game">
          <form id="join-form" autocomplete="off">
            <div class="join-title">Robot Sniper</div>
            <label>
              <span>Name</span>
              <input id="player-name" name="playerName" maxlength="${MAX_PLAYER_NAME_LENGTH}" required />
            </label>
            <label>
              <span>Server</span>
              <input id="server-url" name="serverUrl" required />
            </label>
            <label>
              <span>Avatar</span>
              <select id="avatar-id" name="avatarId">
                <option value="robot_expressive">Robot Expressive</option>
                <option value="xbot">Xbot</option>
              </select>
            </label>
            <button id="join-button" type="submit">Join Arena</button>
            <div id="join-status" role="status"></div>
          </form>
        </section>

        <main id="hud" aria-live="polite">
          <div id="left-hud">
            <section id="scoreboard" class="hud-panel">
              <header><span>Name</span><span>Score</span><span>K</span><span>D</span><span>S</span></header>
              <div id="scoreboard-body"></div>
            </section>

            <section id="kill-feed" class="hud-panel" aria-label="Kill feed"></section>
          </div>

          <div id="right-hud">
            <section id="vitals" class="hud-panel">
              <div class="health-row">
                <span>Health</span>
                <strong id="health-value">--</strong>
              </div>
              <div id="health-track"><div id="health-fill"></div></div>
              <div class="status-line"><span>Reload</span><strong id="reload-status">--</strong></div>
              <div class="status-line"><span>Respawn</span><strong id="respawn-status">--</strong></div>
              <div class="status-line"><span>Weapon</span><strong id="weapon-status">Rifle</strong></div>
              <div id="charge-line" class="status-line"><span>Charge</span><strong id="charge-status">--</strong></div>
              <div id="charge-track"><div id="charge-fill"></div></div>
            </section>

            <div id="announcements" aria-live="polite"></div>

            <label id="theme-control" class="hud-panel">
              <span>Theme</span>
              <select id="palette-id" name="paletteId">
                ${Object.entries(PALETTES)
                  .map(([id, palette]) => `<option value="${id}">${palette.name}</option>`)
                  .join('')}
              </select>
            </label>
          </div>

          <section id="round-panel" class="hud-panel">
            <span>Round</span>
            <strong id="round-time">--:--</strong>
          </section>

          <section id="debug-overlay" class="hud-panel"></section>
          <div id="messages"></div>

          <div id="chat-log" aria-live="polite"></div>
          <div id="chat-bar">
            <span class="chat-prompt">Say</span>
            <input id="chat-input" maxlength="${MAX_CHAT_TEXT_LENGTH}" autocomplete="off" spellcheck="false" />
          </div>
        </main>
      </div>
    `;

    this.healthValue = this.required('health-value');
    this.healthFill = this.required('health-fill');
    this.roundTime = this.required('round-time');
    this.reloadStatus = this.required('reload-status');
    this.respawnStatus = this.required('respawn-status');
    this.weaponStatus = this.required('weapon-status');
    this.chargeStatus = this.required('charge-status');
    this.chargeTrack = this.required('charge-track');
    this.chargeFill = this.required('charge-fill');
    this.scoreboardBody = this.required('scoreboard-body');
    this.messages = this.required('messages');
    this.announcements = this.required('announcements');
    this.debugOverlay = this.required('debug-overlay');
    this.damageFlash = this.required('damage-flash');
    this.deathOverlay = this.required('death-overlay');
    this.scoreboard = this.required('scoreboard');
    this.killFeed = this.required('kill-feed');
    this.intermissionOverlay = this.required('intermission-overlay');
    this.intermissionTitle = this.required('intermission-title');
    this.intermissionCountdown = this.required('intermission-countdown');
    this.intermissionPlacement = this.required('intermission-placement');
    this.toggleScoreButton = this.required('toggle-score-button') as HTMLButtonElement;
    this.toggleDebugButton = this.required('toggle-debug-button') as HTMLButtonElement;
    this.helpOverlay = this.required('help-overlay');
    this.helpHint = this.required('help-hint');
    this.debugHint = this.required('debug-hint');
    this.chatLog = this.required('chat-log');
    this.chatBar = this.required('chat-bar');
    this.chatInput = this.required('chat-input') as HTMLInputElement;

    const elements = this.elements();
    elements.nameInput.value = (window.localStorage.getItem('robot-sniper.name') || randomName()).slice(0, MAX_PLAYER_NAME_LENGTH);
    elements.serverInput.value = defaultSocketUrl;
    elements.paletteSelect.value = loadPaletteId();

    if (this.mobileHud) {
      this.initializeMobileHudToggles();
    }
  }

  elements(): UiElements {
    return {
      viewport: this.required('game-viewport'),
      labelLayer: this.required('name-layer'),
      joinOverlay: this.required('join-overlay'),
      joinForm: this.required('join-form') as HTMLFormElement,
      nameInput: this.required('player-name') as HTMLInputElement,
      serverInput: this.required('server-url') as HTMLInputElement,
      avatarSelect: this.required('avatar-id') as HTMLSelectElement,
      paletteSelect: this.required('palette-id') as HTMLSelectElement,
      joinStatus: this.required('join-status'),
      scopeOverlay: this.required('scope-overlay'),
      crosshair: this.required('crosshair'),
      pointerHint: this.required('pointer-hint'),
      gameShell: this.required('game-shell'),
      leftJoystickZone: this.required('left-joystick-zone'),
      rightJoystickZone: this.required('right-joystick-zone'),
      aimShootJoystickZone: this.required('aim-shoot-joystick-zone'),
      jumpButton: this.required('jump-button') as HTMLButtonElement,
      cancelScopeButton: this.required('cancel-scope-button') as HTMLButtonElement,
      fullscreenButton: this.required('fullscreen-button') as HTMLButtonElement,
      chatInput: this.required('chat-input') as HTMLInputElement,
    };
  }

  setJoined(joined: boolean) {
    this.joined = joined;
    this.elements().joinOverlay.classList.toggle('hidden', joined);
    if (!joined) {
      this.clearKillFeed();
      this.chatLog.replaceChildren();
      this.closeChat();
      this.setMobilePanelVisibility(false, false);
      this.setHelpOpen(false);
      this.setDebugOpen(false);
    }
    this.updateCornerHints();
  }

  toggleHelp(): boolean {
    this.setHelpOpen(!this.helpOpen);
    return this.helpOpen;
  }

  toggleDebug(): boolean {
    this.setDebugOpen(!this.debugOpen);
    return this.debugOpen;
  }

  setDebugOpen(open: boolean) {
    this.debugOpen = open;
    this.debugOverlay.classList.toggle('visible', open);
    this.updateCornerHints();
  }

  setHelpOpen(open: boolean) {
    this.helpOpen = open;
    this.helpOverlay.classList.toggle('visible', open);
    this.updateCornerHints();
  }

  private updateCornerHints() {
    const showHints = !this.mobileHud && this.joined && !this.helpOpen;
    this.helpHint.classList.toggle('visible', showHints);
    this.debugHint.classList.toggle('visible', showHints && !this.debugOpen);
  }

  setJoinStatus(message: string) {
    this.elements().joinStatus.textContent = message;
  }

  setPointerLocked(locked: boolean, joined: boolean) {
    const hint = this.elements().pointerHint;
    hint.classList.toggle('visible', joined && !locked);
  }

  setScoped(scoped: boolean) {
    this.elements().scopeOverlay.classList.toggle('visible', scoped);
    this.elements().crosshair.classList.toggle('scoped', scoped);
  }

  setWeapon(label: string, highlight: boolean) {
    this.weaponStatus.textContent = label;
    this.weaponStatus.classList.toggle('laser', highlight);
  }

  setCharge(visible: boolean, fraction = 0) {
    this.chargeTrack.classList.toggle('visible', visible);
    this.chargeStatus.parentElement?.classList.toggle('visible', visible);
    if (!visible) {
      this.chargeStatus.textContent = '--';
      this.chargeFill.style.width = '0%';
      return;
    }
    const clamped = Math.max(0, Math.min(1, fraction));
    this.chargeStatus.textContent = clamped >= 1 ? 'Ready' : `${Math.round(clamped * 100)}%`;
    this.chargeFill.style.width = `${(clamped * 100).toFixed(0)}%`;
  }

  flashDamage() {
    if (this.damageFlashResetTimeout !== undefined) {
      window.clearTimeout(this.damageFlashResetTimeout);
    }
    this.damageFlash.classList.remove('flash');
    void this.damageFlash.offsetWidth;
    this.damageFlash.classList.add('flash');
    this.damageFlashResetTimeout = window.setTimeout(() => {
      this.damageFlash.classList.remove('flash');
      this.damageFlashResetTimeout = undefined;
    }, 480);
  }

  message(text: string, tone: 'info' | 'good' | 'bad' | 'kill' = 'info') {
    const item = document.createElement('div');
    item.className = `message ${tone}`;
    item.textContent = text;
    const target = tone === 'kill' ? this.messages : this.announcements;
    target.prepend(item);
    window.setTimeout(() => item.remove(), 3200);
  }

  addKillFeedEntry(entry: KillFeedEntry) {
    const row = document.createElement('div');
    row.className = `kill-feed-row ${entry.localInvolvement}`;

    const names = document.createElement('span');
    names.className = 'kill-feed-names';

    const killer = document.createElement('span');
    killer.className = 'kill-feed-killer';
    killer.textContent = entry.killerName;

    const arrow = document.createElement('span');
    arrow.className = 'kill-feed-arrow';
    arrow.textContent = '→';

    const victim = document.createElement('span');
    victim.className = 'kill-feed-victim';
    victim.textContent = entry.victimName;

    names.append(killer, arrow, victim);

    const meta = document.createElement('span');
    meta.className = 'kill-feed-meta';

    if (entry.headshot) {
      const headshot = document.createElement('span');
      headshot.className = 'kill-feed-hs';
      headshot.textContent = 'HS';
      meta.append(headshot);
    }

    const score = document.createElement('span');
    score.className = 'kill-feed-score';
    score.textContent = `+${entry.scoreAwarded}`;
    meta.append(score);

    row.append(names, meta);
    this.killFeed.prepend(row);

    while (this.killFeed.children.length > 6) {
      this.killFeed.lastElementChild?.remove();
    }
  }

  clearKillFeed() {
    this.killFeed.replaceChildren();
  }

  addChatMessage(name: string, text: string, isLocal: boolean) {
    const row = document.createElement('div');
    row.className = isLocal ? 'chat-row local' : 'chat-row';

    const who = document.createElement('span');
    who.className = 'chat-name';
    who.textContent = name;

    const body = document.createElement('span');
    body.className = 'chat-text';
    body.textContent = text;

    row.append(who, body);
    this.chatLog.append(row);

    while (this.chatLog.children.length > 6) {
      this.chatLog.firstElementChild?.remove();
    }

    window.setTimeout(() => row.remove(), 9000);
  }

  isChatOpen(): boolean {
    return this.chatOpen;
  }

  openChat() {
    if (!this.joined || this.chatOpen) {
      return;
    }
    this.chatOpen = true;
    this.chatBar.classList.add('visible');
    this.chatInput.value = '';
    this.chatInput.focus();
  }

  closeChat() {
    if (!this.chatOpen) {
      return;
    }
    this.chatOpen = false;
    this.chatBar.classList.remove('visible');
    this.chatInput.value = '';
    this.chatInput.blur();
  }

  setIntermission(active: boolean, data?: { round: number; timeRemaining: number; placement: number | null }) {
    this.root.classList.toggle('intermission-active', active);
    this.intermissionOverlay.classList.toggle('visible', active);
    if (!active) {
      this.intermissionTitle.textContent = 'Round complete';
      this.intermissionCountdown.textContent = 'Next round in --';
      this.intermissionPlacement.textContent = '';
      return;
    }
    this.intermissionTitle.textContent = `Round ${data?.round ?? ''} complete`;
    const seconds = Math.max(0, Math.ceil(data?.timeRemaining ?? 0));
    this.intermissionCountdown.textContent = `Next round in ${seconds}s`;
    if (data?.placement && data.placement <= 3) {
      this.intermissionPlacement.textContent = `You placed ${ordinal(data.placement)}!`;
    } else if (data?.placement) {
      this.intermissionPlacement.textContent = `You placed ${ordinal(data.placement)}`;
    } else {
      this.intermissionPlacement.textContent = '';
    }
  }

  update(data: HudData) {
    const local = data.localPlayer;
    const maxHealth = 100;
    const health = local?.health ?? 0;
    const healthPercent = Math.max(0, Math.min(100, (health / maxHealth) * 100));
    this.healthValue.textContent = local ? `${Math.max(0, health)}` : '--';
    this.healthFill.style.width = `${healthPercent}%`;

    this.roundTime.textContent =
      data.snapshot?.phase === 'intermission'
        ? formatTime(data.snapshot.intermission_time)
        : formatTime(data.snapshot?.round_time ?? 0);
    this.reloadStatus.textContent = reloadText(local, data.serverNow);
    this.respawnStatus.textContent = respawnText(local, data.serverNow);
    const showDeathOverlay = Boolean(local && !local.alive && data.snapshot?.phase !== 'intermission');
    this.deathOverlay.classList.toggle('visible', showDeathOverlay);
    this.renderScoreboard(data.snapshot, data.localPlayerId);
    this.renderDebug(data);
  }

  private renderScoreboard(snapshot: Snapshot | undefined, localPlayerId: PlayerId | undefined) {
    this.scoreboardBody.replaceChildren();
    const standings = snapshot?.standings ?? [];
    standings.slice(0, 10).forEach((player) => {
      const row = document.createElement('div');
      row.className = player.id === localPlayerId ? 'score-row local' : 'score-row';

      const name = document.createElement('span');
      name.className = 'score-name';
      name.textContent = `${player.name}${player.is_bot ? ' [bot]' : ''}`;

      const score = document.createElement('strong');
      score.textContent = String(player.score);

      const kills = document.createElement('span');
      kills.textContent = String(player.kills);

      const deaths = document.createElement('span');
      deaths.textContent = String(player.deaths);

      const streak = document.createElement('span');
      streak.textContent = String(player.streak);

      row.append(name, score, kills, deaths, streak);
      this.scoreboardBody.append(row);
    });
  }

  private initializeMobileHudToggles() {
    this.bindMobileToggle(this.toggleScoreButton, () => {
      this.setMobilePanelVisibility(!this.scorePanelVisible, false);
    });
    this.bindMobileToggle(this.toggleDebugButton, () => {
      this.setMobilePanelVisibility(false, !this.debugPanelVisible);
    });
  }

  private bindMobileToggle(button: HTMLButtonElement, onToggle: () => void) {
    button.addEventListener('touchstart', (event) => {
      event.preventDefault();
      onToggle();
    });
    button.addEventListener('click', (event) => {
      event.preventDefault();
      onToggle();
    });
  }

  private setMobilePanelVisibility(scoreVisible: boolean, debugVisible: boolean) {
    if (!this.mobileHud) {
      return;
    }
    this.scorePanelVisible = scoreVisible;
    this.debugPanelVisible = debugVisible;
    this.scoreboard.classList.toggle('mobile-panel-visible', scoreVisible);
    this.debugOverlay.classList.toggle('mobile-panel-visible', debugVisible);
    this.toggleScoreButton.classList.toggle('active', scoreVisible);
    this.toggleDebugButton.classList.toggle('active', debugVisible);
  }

  private renderDebug(data: HudData) {
    const debug = data.connection;
    const players = data.snapshot?.players.length ?? 0;
    const activeShots = data.snapshot?.active_shots ?? 0;
    const offset = debug.clockOffset === null ? '--' : `${debug.clockOffset.toFixed(3)}s`;
    const rtt = formatMs(debug.rttMs);
    const rttAvg = formatMs(debug.rttAvgMs);
    const rttMax = formatMs(debug.rttMaxMs);
    const jitter = formatMs(debug.rttJitterMs);
    const age = formatSecondsAsMs(data.snapshotAge, 5);
    const ageAvg = formatSecondsAsMs(data.snapshotAgeAvg, 5);
    const ageMax = formatSecondsAsMs(data.snapshotAgeMax, 5);
    const interpolation = formatSecondsAsMs(data.interpolationDelay);
    this.debugOverlay.textContent = [
      `conn ${debug.state}`,
      `rtt ${rtt} avg ${rttAvg}`,
      `rtt max ${rttMax} jitter ${jitter}`,
      `offset ${offset}`,
      `snapshot     ${age}`,
      `snapshot avg ${ageAvg}`,
      `snapshot max ${ageMax}`,
      `render delay ${interpolation}`,
      `local ${data.localPlayerId ?? '--'}`,
      `players ${players}`,
      `shots ${activeShots}`,
      `last ${debug.lastError || '--'}`,
    ].join('\n');
  }

  private required<T extends HTMLElement = HTMLElement>(id: string): T {
    const element = document.getElementById(id);
    if (!element) {
      throw new Error(`Missing #${id}`);
    }
    return element as T;
  }
}

const reloadText = (player: PlayerSnapshot | undefined, serverNow: number | null): string => {
  if (!player || !player.alive) {
    return '--';
  }
  const now = serverNow ?? 0;
  const remaining = player.reload_ready_at - now;
  return remaining > 0 ? `${remaining.toFixed(1)}s` : 'ready';
};

const respawnText = (player: PlayerSnapshot | undefined, serverNow: number | null): string => {
  if (!player) {
    return '--';
  }
  if (player.alive) {
    return 'alive';
  }
  const remaining = player.respawn_at - (serverNow ?? 0);
  return remaining > 0 ? `${remaining.toFixed(1)}s` : 'waiting';
};

const formatTime = (seconds: number): string => {
  const safe = Math.max(0, Math.ceil(seconds));
  const minutes = Math.floor(safe / 60);
  const remainder = safe % 60;
  return `${minutes}:${remainder.toString().padStart(2, '0')}`;
};

const formatMs = (milliseconds: number | null): string => (milliseconds === null ? '--' : `${Math.round(milliseconds)}ms`);

const formatSecondsAsMs = (seconds: number | null, width = 0): string => {
  const value = seconds === null ? '--' : `${Math.max(0, seconds * 1000).toFixed(0)}ms`;
  return width > 0 ? value.padStart(width, ' ') : value;
};

const ordinal = (value: number): string => {
  const mod100 = value % 100;
  if (mod100 >= 11 && mod100 <= 13) {
    return `${value}th`;
  }
  switch (value % 10) {
    case 1:
      return `${value}st`;
    case 2:
      return `${value}nd`;
    case 3:
      return `${value}rd`;
    default:
      return `${value}th`;
  }
};

const randomName = () => `Sniper${Math.floor(100 + Math.random() * 900)}`;
