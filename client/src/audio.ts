type SoundName = 'shot' | 'laser' | 'impact' | 'headshot' | 'damage' | 'steps';

const soundFiles: Record<SoundName, string> = {
  shot: '/sounds/sniper.mp3',
  laser: '/sounds/laser.mp3',
  impact: '/sounds/impact.mp3',
  headshot: '/sounds/headshot.mp3',
  damage: '/sounds/damage.mp3',
  steps: '/sounds/steps.mp3',
};

const volumes: Record<SoundName, number> = {
  shot: 0.22,
  laser: 0.3,
  impact: 0.28,
  headshot: 0.55,
  damage: 0.5,
  steps: 0.16,
};

export class AudioBus {
  private readonly cache = new Map<SoundName, HTMLAudioElement>();
  private steps: HTMLAudioElement | undefined;

  constructor() {
    (Object.keys(soundFiles) as SoundName[]).forEach((name) => {
      const audio = new Audio(soundFiles[name]);
      audio.preload = 'auto';
      audio.volume = volumes[name];
      this.cache.set(name, audio);
    });
  }

  play(name: SoundName) {
    const base = this.cache.get(name);
    if (!base) {
      return;
    }
    const audio = base.cloneNode(true) as HTMLAudioElement;
    audio.volume = volumes[name];
    audio.play().catch(() => undefined);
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
