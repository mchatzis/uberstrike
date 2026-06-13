import nipplejs from 'nipplejs';

export function isMobileDevice(): boolean {
  if (window.matchMedia('(pointer: coarse)').matches) {
    return true;
  }
  if (window.matchMedia('(hover: none)').matches && !window.matchMedia('(hover: hover)').matches) {
    return true;
  }
  const navigatorWithUserAgentData = navigator as Navigator & { userAgentData?: { mobile?: boolean } };
  if (navigatorWithUserAgentData.userAgentData?.mobile) {
    return true;
  }
  return (
    'ontouchstart' in window ||
    navigator.maxTouchPoints > 0 ||
    /Android|iPhone|iPad|iPod|Mobile|BlackBerry|IEMobile|Opera Mini/i.test(navigator.userAgent)
  );
}

export interface MobileControlElements {
  shell: HTMLElement;
  leftJoystickZone: HTMLElement;
  rightJoystickZone: HTMLElement;
  aimShootJoystickZone: HTMLElement;
  jumpButton: HTMLButtonElement;
  cancelScopeButton: HTMLButtonElement;
  fullscreenButton: HTMLButtonElement;
  onCancelScope?: () => void;
}

interface Direction2 {
  x: number;
  y: number;
}

export class MobileControls {
  readonly enabled: boolean;

  private moveDirection: Direction2 = { x: 0, y: 0 };
  private lookDirection: Direction2 = { x: 0, y: 0 };
  private aimDirection: Direction2 = { x: 0, y: 0 };
  private aiming = false;
  private jumpPressed = false;
  private pendingShoot = false;
  private initialized = false;
  private readonly elements: MobileControlElements;

  constructor(elements: MobileControlElements) {
    this.elements = elements;
    this.enabled = isMobileDevice();
    if (!this.enabled) {
      return;
    }

    document.body.classList.add('mobile-device');
    this.initializeButtons();
    this.setVisible(false);
  }

  setActive(active: boolean) {
    if (!this.enabled) {
      return;
    }
    if (active && !this.initialized) {
      this.initializeJoysticks();
      this.initialized = true;
    }
    this.setVisible(active);
    if (!active) {
      this.reset();
    }
  }

  private setVisible(visible: boolean) {
    this.elements.shell.classList.toggle('mobile-controls-visible', visible);
    const controls = [
      this.elements.leftJoystickZone,
      this.elements.rightJoystickZone,
      this.elements.aimShootJoystickZone,
      this.elements.jumpButton,
      this.elements.cancelScopeButton,
      this.elements.fullscreenButton,
    ];
    controls.forEach((element) => {
      element.style.display = visible ? 'block' : 'none';
    });
  }

  applyFrame(
    keys: { forward: boolean; back: boolean; left: boolean; right: boolean; jump: boolean },
    aim: { yaw: number; pitch: number; scopeTouch: boolean },
    dt: number,
  ) {
    if (!this.enabled) {
      return;
    }

    keys.forward = this.moveDirection.y > 0;
    keys.back = this.moveDirection.y < 0;
    keys.left = this.moveDirection.x < 0;
    keys.right = this.moveDirection.x > 0;
    keys.jump = this.jumpPressed;

    aim.scopeTouch = this.aiming;
    const look = this.aiming ? this.aimDirection : this.lookDirection;
    const lookSpeed = this.aiming ? 0.3 : 2;
    aim.yaw -= look.x * lookSpeed * dt;
    aim.pitch -= look.y * lookSpeed * dt;
    aim.pitch = Math.max(-Math.PI * 0.49, Math.min(Math.PI * 0.49, aim.pitch));
  }

  consumeShoot(): boolean {
    if (!this.pendingShoot) {
      return false;
    }
    this.pendingShoot = false;
    return true;
  }

  reset() {
    this.moveDirection = { x: 0, y: 0 };
    this.lookDirection = { x: 0, y: 0 };
    this.aimDirection = { x: 0, y: 0 };
    this.aiming = false;
    this.jumpPressed = false;
    this.pendingShoot = false;
  }

  cancelScope() {
    if (!this.enabled) {
      return;
    }
    this.aiming = false;
    this.aimDirection = { x: 0, y: 0 };
  }

  private initializeJoysticks() {
    const joystickOptions = {
      mode: 'dynamic' as const,
      color: 'blue',
    };

    const leftJoystick = nipplejs.create({
      zone: this.elements.leftJoystickZone,
      ...joystickOptions,
      position: { left: '50%', top: '50%' },
    });

    const rightJoystick = nipplejs.create({
      zone: this.elements.rightJoystickZone,
      ...joystickOptions,
      position: { right: '50%', top: '50%' },
    });

    const aimShootJoystick = nipplejs.create({
      zone: this.elements.aimShootJoystickZone,
      ...joystickOptions,
      position: { right: '50%', top: '50%' },
    });

    leftJoystick
      .on('move', (_evt, data) => {
        this.moveDirection = {
          x: data.direction?.x === 'left' ? -1 : data.direction?.x === 'right' ? 1 : 0,
          y: data.direction?.y === 'up' ? 1 : data.direction?.y === 'down' ? -1 : 0,
        };
      })
      .on('end', () => {
        this.moveDirection = { x: 0, y: 0 };
      });

    rightJoystick
      .on('move', (_evt, data) => {
        this.lookDirection = {
          x: data.vector?.x ?? 0,
          y: -(data.vector?.y ?? 0),
        };
      })
      .on('end', () => {
        this.lookDirection = { x: 0, y: 0 };
      });

    aimShootJoystick
      .on('start', () => {
        this.aiming = true;
      })
      .on('move', (_evt, data) => {
        if (!this.aiming) {
          return;
        }
        const sensitivityMultiplier = 1.5;
        this.aimDirection = {
          x: (data.vector?.x ?? 0) * sensitivityMultiplier,
          y: -(data.vector?.y ?? 0) * sensitivityMultiplier,
        };
      })
      .on('end', () => {
        if (!this.aiming) {
          return;
        }
        this.aiming = false;
        this.pendingShoot = true;
        this.aimDirection = { x: 0, y: 0 };
      });
  }

  private initializeButtons() {
    this.bindTouchButton(this.elements.jumpButton, () => {
      this.jumpPressed = true;
    }, () => {
      this.jumpPressed = false;
    });

    this.elements.cancelScopeButton.addEventListener('touchstart', (event) => {
      event.preventDefault();
      this.cancelScope();
      this.elements.onCancelScope?.();
    });

    this.elements.fullscreenButton.addEventListener('touchstart', (event) => {
      event.preventDefault();
      this.toggleFullscreen();
    });
  }

  private bindTouchButton(button: HTMLButtonElement, onStart: () => void, onEnd: () => void) {
    button.addEventListener('touchstart', (event) => {
      event.preventDefault();
      onStart();
    });
    button.addEventListener('touchend', () => {
      onEnd();
    });
    button.addEventListener('touchcancel', () => {
      onEnd();
    });
  }

  private toggleFullscreen() {
    if (document.fullscreenElement) {
      document.exitFullscreen().catch(() => undefined);
      return;
    }

    document.documentElement
      .requestFullscreen()
      .then(() => {
        const orientation = screen.orientation as ScreenOrientation & { lock?: (mode: string) => Promise<void> };
        orientation.lock?.('landscape').catch(() => undefined);
      })
      .catch(() => undefined);
  }
}
