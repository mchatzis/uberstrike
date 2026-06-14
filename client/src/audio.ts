type SoundName = 'shot' | 'shotgun' | 'laser' | 'harpoon' | 'lance' | 'lance-charge' | 'baseball-hit' | 'explosion' | 'impact' | 'headshot' | 'success' | 'damage' | 'steps';

const soundFiles: Record<SoundName, string> = {
  shot: '/sounds/sniper.mp3',
  shotgun: '/sounds/shotgun.mp3',
  laser: '/sounds/laser.mp3',
  harpoon: '/sounds/harpoon.mp3',
  lance: '/sounds/lance.mp3',
  'lance-charge': '/sounds/yodguard-energy-charge-3-482498_zreVjUaw.mp3',
  'baseball-hit': '/sounds/baseball-hit.mp3',
  explosion: '/sounds/explosion.mp3',
  impact: '/sounds/impact.mp3',
  headshot: '/sounds/headshot.mp3',
  success: '/sounds/success.mp3',
  damage: '/sounds/damage.mp3',
  steps: '/sounds/steps.mp3',
};

const SFX_VOLUME_SCALE = 0.75;
const STEPS_VOLUME = 1;

const volumes: Record<SoundName, number> = {
  shot: 0.22 * SFX_VOLUME_SCALE,
  shotgun: 0.4 * SFX_VOLUME_SCALE,
  laser: 0.6 * SFX_VOLUME_SCALE,
  harpoon: 0.6 * SFX_VOLUME_SCALE,
  lance: 0.65 * SFX_VOLUME_SCALE,
  'lance-charge': 0.55 * SFX_VOLUME_SCALE,
  'baseball-hit': 0.6 * SFX_VOLUME_SCALE,
  explosion: 0.7 * SFX_VOLUME_SCALE,
  impact: 0.28 * SFX_VOLUME_SCALE,
  headshot: 0.45 * SFX_VOLUME_SCALE,
  success: 0.6 * SFX_VOLUME_SCALE,
  damage: 0.5 * SFX_VOLUME_SCALE,
  steps: STEPS_VOLUME,
};

export class AudioBus {
  private readonly cache = new Map<SoundName, HTMLAudioElement>();
  private steps: HTMLAudioElement | undefined;
  private charge: HTMLAudioElement | undefined;
  private chargeSoundDuration = 1.032;

  constructor() {
    (Object.keys(soundFiles) as SoundName[]).forEach((name) => {
      const audio = new Audio(soundFiles[name]);
      audio.preload = 'auto';
      audio.volume = volumes[name];
      this.cache.set(name, audio);
    });
    const chargeBase = this.cache.get('lance-charge');
    chargeBase?.addEventListener('loadedmetadata', () => {
      if (Number.isFinite(chargeBase.duration) && chargeBase.duration > 0) {
        this.chargeSoundDuration = chargeBase.duration;
      }
    });
  }

  play(name: string) {
    const base = this.cache.get(name as SoundName);
    if (!base) {
      return;
    }
    const audio = base.cloneNode(true) as HTMLAudioElement;
    audio.volume = volumes[name as SoundName] ?? 0.3;
    audio.play().catch(() => undefined);
  }

  playAfter(first: SoundName, second: SoundName) {
    const base = this.cache.get(first);
    if (!base) {
      this.play(second);
      return;
    }
    const audio = base.cloneNode(true) as HTMLAudioElement;
    audio.volume = volumes[first];
    const playSecond = () => {
      audio.removeEventListener('ended', playSecond);
      this.play(second);
    };
    audio.addEventListener('ended', playSecond);
    audio.play().catch(() => this.play(second));
  }

  startCharge(chargeSeconds: number) {
    if (chargeSeconds <= 0) {
      return;
    }
    if (!this.charge) {
      this.charge = this.cache.get('lance-charge')?.cloneNode(true) as HTMLAudioElement | undefined;
      if (this.charge) {
        this.charge.volume = volumes['lance-charge'];
      }
    }
    if (!this.charge) {
      return;
    }
    this.charge.playbackRate = this.chargeSoundDuration / chargeSeconds;
    this.charge.currentTime = 0;
    this.charge.play().catch(() => undefined);
  }

  stopCharge() {
    if (!this.charge) {
      return;
    }
    this.charge.pause();
    this.charge.currentTime = 0;
  }

  setSteps(active: boolean) {
    if (!active) {
      this.steps?.pause();
      return;
    }
    if (!this.steps) {
      this.steps = this.cache.get('steps')?.cloneNode(true) as HTMLAudioElement | undefined;
      if (this.steps) {
        this.steps.loop = true;
        this.steps.volume = volumes.steps;
      }
    }
    if (this.steps?.paused) {
      this.steps.play().catch(() => undefined);
    }
  }
}
