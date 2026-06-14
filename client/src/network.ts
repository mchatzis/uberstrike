import type { AvatarId, GameEvent, JoinedMessage, PlayerInput, ServerMessage, Snapshot } from './protocol';

export type ConnectionState = 'idle' | 'connecting' | 'open' | 'joined' | 'disconnected' | 'error';

export interface ConnectionDebug {
  state: ConnectionState;
  url: string;
  rttMs: number | null;
  rttAvgMs: number | null;
  rttMaxMs: number | null;
  rttJitterMs: number | null;
  clockOffset: number | null;
  calibrated: boolean;
  lastError: string;
  lastInputAck: number;
  lastShotAck: number;
}

export interface GameConnectionCallbacks {
  onJoined: (message: JoinedMessage) => void;
  onSnapshot: (snapshot: Snapshot) => void;
  onEvents: (events: GameEvent[]) => void;
  onError: (message: string) => void;
  onStateChange: () => void;
}

export const nowSeconds = () => performance.now() / 1000;

const PING_INTERVAL_MS = 1000;
const MAX_RTT_SAMPLES = 30;

export const defaultSocketUrl = (): string => {
  const query = new URLSearchParams(window.location.search);
  const queryUrl = query.get('server') || query.get('socket');
  const envUrl = import.meta.env.VITE_ROBOT_SNIPER_WS_URL as string | undefined;
  const storedUrl = window.localStorage.getItem('robot-sniper.socket-url') || undefined;
  const explicit = queryUrl || envUrl || storedUrl;
  if (explicit) {
    return normalizeSocketUrl(explicit);
  }

  const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
  return `${protocol}//${window.location.host}/socket`;
};

export const normalizeSocketUrl = (value: string): string => {
  const trimmed = value.trim();
  if (!trimmed) {
    return defaultSocketUrl();
  }
  if (trimmed.startsWith('http://')) {
    return `ws://${withSocketPath(trimmed.slice('http://'.length))}`;
  }
  if (trimmed.startsWith('https://')) {
    return `wss://${withSocketPath(trimmed.slice('https://'.length))}`;
  }
  if (trimmed.startsWith('ws://') || trimmed.startsWith('wss://')) {
    return withSocketPath(trimmed);
  }
  return `ws://${withSocketPath(trimmed)}`;
};

const withSocketPath = (value: string): string => (value.endsWith('/socket') ? value : `${value.replace(/\/$/, '')}/socket`);

export class GameConnection {
  private socket: WebSocket | undefined;
  private pingTimer = 0;
  private readonly rttSamples: number[] = [];
  private readonly callbacks: GameConnectionCallbacks;
  private debug: ConnectionDebug = {
    state: 'idle',
    url: '',
    rttMs: null,
    rttAvgMs: null,
    rttMaxMs: null,
    rttJitterMs: null,
    clockOffset: null,
    calibrated: false,
    lastError: '',
    lastInputAck: 0,
    lastShotAck: 0,
  };

  constructor(callbacks: GameConnectionCallbacks) {
    this.callbacks = callbacks;
  }

  status(): ConnectionDebug {
    return { ...this.debug };
  }

  join(url: string, name: string, avatarId: AvatarId) {
    this.disconnect();
    const normalizedUrl = normalizeSocketUrl(url);
    this.debug = {
      ...this.debug,
      state: 'connecting',
      url: normalizedUrl,
      lastError: '',
      rttMs: null,
      rttAvgMs: null,
      rttMaxMs: null,
      rttJitterMs: null,
      clockOffset: null,
      calibrated: false,
      lastInputAck: 0,
      lastShotAck: 0,
    };
    this.rttSamples.length = 0;
    this.callbacks.onStateChange();

    const socket = new WebSocket(normalizedUrl);
    this.socket = socket;

    socket.addEventListener('open', () => {
      this.debug.state = 'open';
      this.callbacks.onStateChange();
      this.send({ type: 'join', name, avatar_id: avatarId });
      this.sendPing();
      this.pingTimer = window.setInterval(() => this.sendPing(), PING_INTERVAL_MS);
    });

    socket.addEventListener('message', (event) => this.handleMessage(event.data));
    socket.addEventListener('error', () => {
      this.debug.state = 'error';
      this.debug.lastError = 'WebSocket connection error';
      this.callbacks.onError(this.debug.lastError);
      this.callbacks.onStateChange();
    });
    socket.addEventListener('close', () => {
      window.clearInterval(this.pingTimer);
      if (this.debug.state !== 'idle') {
        this.debug.state = 'disconnected';
      }
      this.callbacks.onStateChange();
    });
  }

  disconnect() {
    window.clearInterval(this.pingTimer);
    if (this.socket && this.socket.readyState <= WebSocket.OPEN) {
      this.send({ type: 'leave' });
      this.socket.close();
    }
    this.socket = undefined;
    this.debug.state = 'idle';
  }

  sendInput(input: PlayerInput) {
    this.send({ type: 'input', input });
  }

  shoot(estimatedFireTime: number) {
    this.send({ type: 'shoot', estimated_fire_time: estimatedFireTime });
  }

  beginCharge() {
    this.send({ type: 'shoot_begin' });
  }

  releaseCharge(estimatedFireTime: number) {
    this.send({ type: 'shoot_release', estimated_fire_time: estimatedFireTime });
  }

  cancelCharge() {
    this.send({ type: 'shoot_cancel' });
  }

  sendChat(text: string) {
    this.send({ type: 'chat', text });
  }

  estimatedServerTime(): number | null {
    if (!this.debug.calibrated || this.debug.clockOffset === null) {
      return null;
    }
    return nowSeconds() + this.debug.clockOffset;
  }

  private handleMessage(payload: string) {
    let message: ServerMessage;
    try {
      message = JSON.parse(payload) as ServerMessage;
    } catch {
      this.debug.lastError = 'Invalid JSON from server';
      this.callbacks.onError(this.debug.lastError);
      this.callbacks.onStateChange();
      return;
    }

    switch (message.type) {
      case 'joined':
        if (isJoinedMessage(message)) {
          this.debug.state = 'joined';
          if (typeof message.server_time === 'number') {
            this.debug.clockOffset = message.server_time - nowSeconds();
            this.debug.calibrated = false;
          }
          this.callbacks.onJoined(message);
          this.callbacks.onStateChange();
        }
        break;
      case 'pong':
        this.handlePong(message);
        break;
      case 'input_ack':
        this.debug.lastInputAck = message.sequence ?? this.debug.lastInputAck;
        this.callbacks.onStateChange();
        break;
      case 'shoot_ack':
        this.debug.lastShotAck = message.shot_id ?? this.debug.lastShotAck;
        this.callbacks.onStateChange();
        break;
      case 'snapshot':
        if (message.snapshot) {
          this.callbacks.onSnapshot(message.snapshot);
        }
        break;
      case 'events':
        this.callbacks.onEvents(message.events ?? []);
        break;
      case 'error': {
        const detail = message.reject_reason ? `${message.error || message.code}: ${message.reject_reason}` : message.error || message.code || 'Server error';
        this.debug.lastError = detail;
        this.callbacks.onError(detail);
        this.callbacks.onStateChange();
        break;
      }
      case 'left':
        this.debug.state = 'idle';
        this.callbacks.onStateChange();
        break;
      default:
        break;
    }
  }

  private handlePong(message: ServerMessage) {
    if (typeof message.client_time !== 'number' || typeof message.server_time !== 'number') {
      return;
    }
    const receivedAt = nowSeconds();
    const rtt = Math.max(0, receivedAt - message.client_time);
    this.debug.rttMs = rtt * 1000;
    this.recordRtt(this.debug.rttMs);
    this.debug.clockOffset = message.server_time - (message.client_time + rtt * 0.5);
    this.debug.calibrated = true;
    this.callbacks.onStateChange();
  }

  private recordRtt(rttMs: number) {
    this.rttSamples.push(rttMs);
    if (this.rttSamples.length > MAX_RTT_SAMPLES) {
      this.rttSamples.splice(0, this.rttSamples.length - MAX_RTT_SAMPLES);
    }
    const sum = this.rttSamples.reduce((total, sample) => total + sample, 0);
    const average = sum / this.rttSamples.length;
    const max = Math.max(...this.rttSamples);
    const variance =
      this.rttSamples.reduce((total, sample) => total + (sample - average) * (sample - average), 0) /
      this.rttSamples.length;
    this.debug.rttAvgMs = average;
    this.debug.rttMaxMs = max;
    this.debug.rttJitterMs = Math.sqrt(variance);
  }

  private sendPing() {
    this.send({ type: 'ping', client_time: nowSeconds() });
  }

  private send(payload: unknown) {
    if (!this.socket || this.socket.readyState !== WebSocket.OPEN) {
      return;
    }
    this.socket.send(JSON.stringify(payload));
  }
}

const isJoinedMessage = (message: ServerMessage): message is JoinedMessage =>
  typeof message.player_id === 'number' && Boolean(message.snapshot) && Boolean(message.arena) && Boolean(message.rules);
