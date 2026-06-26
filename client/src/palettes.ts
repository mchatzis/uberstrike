export interface EnvironmentPalette {
  name: string;
  sky: number;
  floor: number;
  obstacles: number[];
  obstacleEdge: number;
  bounds: number;
}

export const PALETTES: Record<string, EnvironmentPalette> = {
  slate: {
    name: 'Slate',
    sky: 0xb8bec2,
    floor: 0x8c9699,
    obstacles: [0x5d666b, 0x747d82, 0x4f5a5f, 0x69767a, 0x566066],
    obstacleEdge: 0xc5d0d3,
    bounds: 0x40515a,
  },
  midnight: {
    name: 'Midnight',
    sky: 0x10141f,
    floor: 0x1c2230,
    obstacles: [0x2a3450, 0x323d5c, 0x232c44, 0x3a4768, 0x2d3852],
    obstacleEdge: 0x7e8db5,
    bounds: 0x4a5a82,
  },
  sandstorm: {
    name: 'Sandstorm',
    sky: 0xe6d2a8,
    floor: 0xcdb188,
    obstacles: [0xb89b6a, 0xc7aa78, 0xa98e5e, 0xd0b582, 0xb59866],
    obstacleEdge: 0xefe1c2,
    bounds: 0x8a7045,
  },
  verdant: {
    name: 'Verdant',
    sky: 0xc7e0c2,
    floor: 0x5f7d54,
    obstacles: [0x4a6b3f, 0x577a49, 0x3f5c36, 0x638651, 0x4d6d42],
    obstacleEdge: 0xd6eccf,
    bounds: 0x2f4528,
  },
  lightblue: {
    name: 'Light blue',
    sky: 0x8fc2ec,
    floor: 0xa9d2f2,
    obstacles: [0x3f6fa6, 0x4f80b8, 0x355f93, 0x5a8cc4, 0x2e5485],
    obstacleEdge: 0x9cc4e8,
    bounds: 0x274b76,
  },
  neon: {
    name: 'Neon',
    sky: 0x0c0f16,
    floor: 0x161b26,
    obstacles: [0xff3b6b, 0x3bf0ff, 0xb44cff, 0x5fe8ff, 0xffb44b],
    obstacleEdge: 0xffffff,
    bounds: 0x2a3040,
  },
};

export const DEFAULT_PALETTE_ID = 'lightblue';

const STORAGE_KEY = 'robot-sniper.palette';

export function getPalette(id: string): EnvironmentPalette {
  return PALETTES[id] ?? PALETTES[DEFAULT_PALETTE_ID];
}

export function loadPaletteId(): string {
  const stored = window.localStorage.getItem(STORAGE_KEY);
  return stored && PALETTES[stored] ? stored : DEFAULT_PALETTE_ID;
}

export function storePaletteId(id: string): void {
  window.localStorage.setItem(STORAGE_KEY, id);
}
