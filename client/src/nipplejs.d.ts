declare module 'nipplejs' {
  export interface JoystickOutputData {
    direction?: { x: string; y: string };
    vector?: { x: number; y: number };
    force?: number;
  }

  export interface JoystickManager {
    on(event: 'move' | 'start' | 'end', handler: (evt: Event, data: JoystickOutputData) => void): JoystickManager;
    destroy(): void;
  }

  export interface JoystickCreateOptions {
    zone: HTMLElement;
    mode?: 'static' | 'semi' | 'dynamic';
    position?: { left?: string; right?: string; top?: string; bottom?: string };
    color?: string;
  }

  export function create(options: JoystickCreateOptions): JoystickManager;

  const nipplejs: { create: typeof create };
  export default nipplejs;
}
