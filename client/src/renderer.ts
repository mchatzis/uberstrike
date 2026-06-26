import * as THREE from 'three';
import { GLTFLoader } from 'three/examples/jsm/loaders/GLTFLoader.js';
import type { Arena, PlayerId, PlayerSnapshot, Rules, ShotSnapshot, Vec3 } from './protocol';
import type { PredictionState } from './movement';
import type { Trajectory } from './trajectory';
import { aabbCenter, aabbSize, directionFromAngles } from './vector';
import { getPalette, loadPaletteId, type EnvironmentPalette } from './palettes';

interface PlayerVisual {
  group: THREE.Group;
  modelRoot: THREE.Group;
  modelKind: 'robot' | 'fallback';
  weaponRoot: THREE.Group;
  rifleWeapon: THREE.Group;
  laserWeapon: THREE.Group;
  clubWeapon: THREE.Group;
  cannonWeapon: THREE.Group;
  grenadeWeapon: THREE.Group;
  harpoonWeapon: THREE.Group;
  shotgunWeapon: THREE.Group;
  lanceWeapon: THREE.Group;
  xraySilhouette: THREE.Group;
  materials: THREE.Material[];
  mixer: THREE.AnimationMixer | null;
  idleAction: THREE.AnimationAction | null;
  walkingAction: THREE.AnimationAction | null;
  activeAction: THREE.AnimationAction | null;
  lastPosition: THREE.Vector3 | null;
  label: HTMLDivElement;
}

interface ShotVisual {
  group: THREE.Group;
  lineGeometry: THREE.BufferGeometry;
  lineMaterial: THREE.LineBasicMaterial;
  orbMaterial: THREE.MeshBasicMaterial;
}

interface ImpactVisual {
  mesh: THREE.Mesh;
  material: THREE.MeshBasicMaterial;
  bornAt: number;
  duration: number;
}

interface FlashVisual {
  line: THREE.Line;
  material: THREE.LineBasicMaterial;
  bornAt: number;
  duration: number;
}

interface BeamVisual {
  mesh: THREE.Mesh;
  core: THREE.Mesh;
  material: THREE.MeshBasicMaterial;
  coreMaterial: THREE.MeshBasicMaterial;
  bornAt: number;
  duration: number;
}

interface LocalBeamVisual {
  root: THREE.Object3D;
  mesh: THREE.Mesh;
  core: THREE.Mesh;
  material: THREE.MeshBasicMaterial;
  coreMaterial: THREE.MeshBasicMaterial;
  bornAt: number;
  duration: number;
}

interface ExplosionVisual {
  mesh: THREE.Mesh;
  material: THREE.MeshBasicMaterial;
  radius: number;
  bornAt: number;
  duration: number;
}

const LASER_COLOR = 0xb44cff;
const ROBOT_ACCENT = 0xaed7ff;
const TOY_ORANGE = 0xffb44b;
const PULSE_CYAN = 0x5fe8ff;

interface RobotTemplate {
  scene: THREE.Group;
  idleClip: THREE.AnimationClip | null;
  walkingClip: THREE.AnimationClip | null;
  nativeHeight: number;
}

const ROBOT_ANIMATION_SPEED = 0.45;
const VIEWMODEL_SCALE = 0.68;
const WEAPON_MESH_LENGTH = 0.42;
const WEAPON_LENGTH_RATIO = 0.38;
const ROBOT_NATIVE_HEIGHT_FALLBACK = 1.86;
const LOCAL_BEAM_MIN_LENGTH = 2.5;
const LOCAL_BEAM_DURATION = 0.26;
const TRAJECTORY_TUBE_RADIUS = 0.22;
const CHERRY = 0xde3163;
const CHERRY_DARK = 0x7a2438;
const CHERRY_MID = 0x9e2f45;
const CHERRY_LIGHT = 0xb83a52;
const CHERRY_GLOW = 0xff6b8a;

// Enemy name tags are revealed only when the aim ray crosses their body box (grown
// by this padding for aim slack), within line of sight, and inside range — far
// only when scoped.
const NAME_REVEAL_PADDING = 0.6;
const NAME_REVEAL_DIST = 80;
const NAME_REVEAL_DIST_SCOPED = 420;

// X-ray silhouette boxes mirror the server hitboxes (collision.go playerBodyAABB /
// playerHeadAABB) so the harpoon's scoped wall-reveal also shows where the headshot
// box sits. Drawn with depthTest off so they punch through occluding walls.
const XRAY_BODY_HALF_WIDTH = 0.9;
const XRAY_BODY_HALF_DEPTH = 0.75;
const XRAY_HEAD_MIN_Y = 2.6;
const XRAY_HEAD_MAX_Y = 4.6;
const XRAY_HEAD_HALF = 1.0;
const XRAY_BODY_COLOR = 0x29d4c4;
const XRAY_HEAD_COLOR = 0xffd36b;

interface PodiumSpot {
  rank: number;
  x: number;
  height: number;
  color: number;
}

const PODIUM_SPOTS: PodiumSpot[] = [
  { rank: 2, x: -5.5, height: 2.4, color: 0xc8d0d8 },
  { rank: 1, x: 0, height: 3.6, color: 0xffd36b },
  { rank: 3, x: 5.5, height: 1.8, color: 0xc87840 },
];

const PODIUM_WINNER_BOUNCE_AMPLITUDE = 0.5;
const PODIUM_WINNER_BOUNCE_SPEED = 1.35;
const PODIUM_PLATFORM_WIDTH = 4.2;
const PODIUM_PLATFORM_DEPTH = 3.2;
const PODIUM_CAMERA = {
  position: new THREE.Vector3(0, 12, -24),
  lookAt: new THREE.Vector3(0, 3.8, 0),
};

export interface IntermissionFrame {
  active: boolean;
  standings: PlayerSnapshot[];
  timeRemaining: number;
  round: number;
}

export interface RenderFrame {
  local: PredictionState | null;
  players: PlayerSnapshot[];
  shots: ShotSnapshot[];
  localPlayerId: PlayerId | undefined;
  serverNow: number;
  scoped: boolean;
  weapon: number;
  trajectory: Trajectory | null;
  intermission: IntermissionFrame | null;
}

export class GameRenderer {
  readonly domElement: HTMLCanvasElement;

  private readonly scene = new THREE.Scene();
  private readonly camera = new THREE.PerspectiveCamera(74, window.innerWidth / window.innerHeight, 0.05, 650);
  private readonly renderer = new THREE.WebGLRenderer({ antialias: true });
  private readonly arenaGroup = new THREE.Group();
  private readonly playersGroup = new THREE.Group();
  private readonly shotsGroup = new THREE.Group();
  private readonly effectsGroup = new THREE.Group();
  private readonly podiumGroup = new THREE.Group();
  private readonly podiumPlayerVisuals = new Map<PlayerId, PlayerVisual>();
  private readonly playerVisuals = new Map<PlayerId, PlayerVisual>();
  private readonly shotVisuals = new Map<number, ShotVisual>();
  private readonly impacts: ImpactVisual[] = [];
  private readonly flashes: FlashVisual[] = [];
  private readonly beams: BeamVisual[] = [];
  private readonly localBeams: LocalBeamVisual[] = [];
  private readonly explosions: ExplosionVisual[] = [];
  private readonly labelLayer: HTMLElement;
  private readonly viewModelRoot = new THREE.Group();
  private readonly rifleViewModel: THREE.Group;
  private readonly laserViewModel: THREE.Group;
  private readonly clubViewModel: THREE.Group;
  private readonly cannonViewModel: THREE.Group;
  private readonly grenadeViewModel: THREE.Group;
  private readonly harpoonViewModel: THREE.Group;
  private readonly shotgunViewModel: THREE.Group;
  private readonly lanceViewModel: THREE.Group;
  private readonly trajectoryGroup = new THREE.Group();
  private readonly trajectoryArcMaterial: THREE.MeshBasicMaterial;
  private readonly trajectoryArc: THREE.Mesh;
  private readonly trajectoryMarkerMaterial: THREE.MeshBasicMaterial;
  private readonly trajectoryMarker: THREE.Mesh;
  private robotTemplate: RobotTemplate | null = null;
  private arenaFog: Arena['fog'] | null = null;
  private rules: Rules | undefined;
  private scoped = false;
  private localWeapon = 0;
  private occluders: THREE.Object3D[] = [];
  private intermissionActive = false;
  private readonly raycaster = new THREE.Raycaster();
  private palette: EnvironmentPalette = getPalette(loadPaletteId());
  private floorMaterial: THREE.MeshStandardMaterial | undefined;
  private obstacleMaterials: THREE.MeshStandardMaterial[] = [];
  private obstacleEdgeMaterials: THREE.LineBasicMaterial[] = [];
  private boundsHelper: THREE.Box3Helper | undefined;

  constructor(container: HTMLElement, labelLayer: HTMLElement) {
    this.labelLayer = labelLayer;
    this.domElement = this.renderer.domElement;
    this.renderer.setPixelRatio(Math.min(window.devicePixelRatio, 2));
    this.renderer.setSize(window.innerWidth, window.innerHeight);
    this.renderer.outputColorSpace = THREE.SRGBColorSpace;
    this.renderer.shadowMap.enabled = true;
    container.appendChild(this.domElement);

    this.scene.background = new THREE.Color(this.palette.sky);
    this.scene.fog = new THREE.Fog(this.palette.sky, 35, 150);
    this.scene.add(this.arenaGroup, this.playersGroup, this.shotsGroup, this.effectsGroup, this.podiumGroup);
    this.buildPodiumStands();
    this.podiumGroup.visible = false;

    const hemi = new THREE.HemisphereLight(0xe8f0ff, 0x34383b, 2.4);
    this.scene.add(hemi);

    const sun = new THREE.DirectionalLight(0xffffff, 2.2);
    sun.position.set(-40, 90, -30);
    sun.castShadow = true;
    sun.shadow.mapSize.set(1024, 1024);
    this.scene.add(sun);

    this.camera.position.set(0, 28, -55);
    this.camera.lookAt(0, 10, 0);
    this.rifleViewModel = this.createRifleViewModel();
    this.laserViewModel = this.createLaserViewModel();
    this.clubViewModel = this.createClubViewModel();
    this.cannonViewModel = this.createCannonViewModel();
    this.grenadeViewModel = this.createGrenadeViewModel();
    this.harpoonViewModel = this.createHarpoonViewModel();
    this.shotgunViewModel = this.createShotgunViewModel();
    this.lanceViewModel = this.createLanceViewModel();
    this.viewModelRoot.add(
      this.rifleViewModel,
      this.laserViewModel,
      this.clubViewModel,
      this.cannonViewModel,
      this.grenadeViewModel,
      this.harpoonViewModel,
      this.shotgunViewModel,
      this.lanceViewModel,
    );
    this.camera.add(this.viewModelRoot);
    this.scene.add(this.camera);

    this.trajectoryArcMaterial = new THREE.MeshBasicMaterial({
      color: CHERRY,
      transparent: true,
      opacity: 0.88,
      depthWrite: false,
    });
    this.trajectoryArc = new THREE.Mesh(new THREE.BufferGeometry(), this.trajectoryArcMaterial);
    this.trajectoryMarkerMaterial = new THREE.MeshBasicMaterial({
      color: CHERRY,
      transparent: true,
      opacity: 0.72,
      side: THREE.DoubleSide,
      depthWrite: false,
    });
    this.trajectoryMarker = new THREE.Mesh(new THREE.RingGeometry(0.72, 1.05, 48), this.trajectoryMarkerMaterial);
    this.trajectoryMarker.rotation.x = -Math.PI / 2;
    this.trajectoryGroup.add(this.trajectoryArc, this.trajectoryMarker);
    this.trajectoryGroup.visible = false;
    this.effectsGroup.add(this.trajectoryGroup);

    this.loadRobotTemplate();
    window.addEventListener('resize', this.resize);
  }

  setArena(arena: Arena, rules: Rules) {
    this.rules = rules;
    this.arenaFog = arena.fog;
    this.clearGroup(this.arenaGroup);
    this.occluders = [];
    this.obstacleMaterials = [];
    this.obstacleEdgeMaterials = [];
    this.scene.fog = new THREE.Fog(this.palette.sky, arena.fog.near, arena.fog.far);

    const boundsCenter = aabbCenter(arena.bounds);
    const boundsSize = aabbSize(arena.bounds);
    const floorGeometry = new THREE.PlaneGeometry(boundsSize.x, boundsSize.z, 24, 24);
    floorGeometry.rotateX(-Math.PI / 2);
    const floorMaterial = new THREE.MeshStandardMaterial({
      color: this.palette.floor,
      roughness: 0.86,
      metalness: 0.02,
    });
    this.floorMaterial = floorMaterial;
    const floor = new THREE.Mesh(floorGeometry, floorMaterial);
    floor.receiveShadow = true;
    floor.position.set(boundsCenter.x, arena.bounds.min.y, boundsCenter.z);
    this.arenaGroup.add(floor);

    const boundsHelper = new THREE.Box3Helper(
      new THREE.Box3(
        new THREE.Vector3(arena.bounds.min.x, arena.bounds.min.y, arena.bounds.min.z),
        new THREE.Vector3(arena.bounds.max.x, arena.bounds.max.y, arena.bounds.max.z),
      ),
      this.palette.bounds,
    );
    this.boundsHelper = boundsHelper;
    this.arenaGroup.add(boundsHelper);

    const obstaclePalette = this.palette.obstacles;
    arena.obstacles.forEach((box, index) => {
      const size = aabbSize(box);
      const center = aabbCenter(box);
      const material = new THREE.MeshStandardMaterial({
        color: obstaclePalette[index % obstaclePalette.length],
        roughness: 0.72,
        metalness: 0.08,
      });
      this.obstacleMaterials.push(material);
      const mesh = new THREE.Mesh(new THREE.BoxGeometry(size.x, size.y, size.z), material);
      mesh.position.set(center.x, center.y, center.z);
      mesh.castShadow = true;
      mesh.receiveShadow = true;
      this.arenaGroup.add(mesh);
      this.occluders.push(mesh);

      const edgeMaterial = new THREE.LineBasicMaterial({ color: this.palette.obstacleEdge, transparent: true, opacity: 0.25 });
      this.obstacleEdgeMaterials.push(edgeMaterial);
      const edges = new THREE.LineSegments(new THREE.EdgesGeometry(mesh.geometry), edgeMaterial);
      edges.position.copy(mesh.position);
      this.arenaGroup.add(edges);
    });

    arena.jump_pads?.forEach((pad) => {
      const radii = [pad.radius * 0.5, pad.radius * 0.75, pad.radius];
      const launch = pad.launch_velocity;
      const launchHorizontal = launch ? Math.hypot(launch.x, launch.z) : 0;
      const launchNormal =
        launch && launchHorizontal > 0
          ? new THREE.Vector3(
              (launch.x / launchHorizontal) * Math.sin(0.36),
              Math.cos(0.36),
              (launch.z / launchHorizontal) * Math.sin(0.36),
            ).normalize()
          : null;
      radii.forEach((radius, index) => {
        const ring = new THREE.Mesh(
          new THREE.RingGeometry(radius * 0.72, radius, 42),
          new THREE.MeshBasicMaterial({
            color: 0x41c7ff,
            transparent: true,
            opacity: 0.72 - index * 0.12,
            side: THREE.DoubleSide,
          }),
        );
        if (launchNormal) {
          ring.quaternion.setFromUnitVectors(new THREE.Vector3(0, 0, 1), launchNormal);
        } else {
          ring.rotation.x = -Math.PI / 2;
        }
        ring.position.set(pad.position.x, pad.position.y + 0.08 + index * 0.32, pad.position.z);
        this.arenaGroup.add(ring);
      });
    });

    // Portals: a standing vertical ellipse (tall ring + a glowing membrane) at each
    // ground trigger. The default torus lies in the XY plane, so it already stands
    // upright facing Z; scaling Y stretches it into a doorway-shaped ellipse.
    arena.portals?.forEach((portal) => {
      const PORTAL_COLOR = 0xc36bff;
      const radius = portal.radius;
      const verticalScale = 1.6;
      const centerY = portal.position.y + radius * verticalScale + 0.1;

      const frame = new THREE.Mesh(
        new THREE.TorusGeometry(radius, 0.2, 10, 48),
        new THREE.MeshBasicMaterial({ color: PORTAL_COLOR, transparent: true, opacity: 0.9 }),
      );
      frame.scale.set(1, verticalScale, 1);
      frame.position.set(portal.position.x, centerY, portal.position.z);
      this.arenaGroup.add(frame);

      const membrane = new THREE.Mesh(
        new THREE.CircleGeometry(radius, 40),
        new THREE.MeshBasicMaterial({
          color: PORTAL_COLOR,
          transparent: true,
          opacity: 0.28,
          side: THREE.DoubleSide,
          blending: THREE.AdditiveBlending,
          depthWrite: false,
        }),
      );
      membrane.scale.set(1, verticalScale, 1);
      membrane.position.set(portal.position.x, centerY, portal.position.z);
      this.arenaGroup.add(membrane);
    });
  }

  setPalette(palette: EnvironmentPalette) {
    this.palette = palette;
    (this.scene.background as THREE.Color | null)?.set(palette.sky);
    (this.scene.fog as THREE.Fog | null)?.color.set(palette.sky);
    this.floorMaterial?.color.set(palette.floor);
    this.obstacleMaterials.forEach((material, index) => {
      material.color.set(palette.obstacles[index % palette.obstacles.length]);
    });
    this.obstacleEdgeMaterials.forEach((material) => material.color.set(palette.obstacleEdge));
    (this.boundsHelper?.material as THREE.LineBasicMaterial | undefined)?.color.set(palette.bounds);
  }

  update(frame: RenderFrame) {
    this.scoped = frame.scoped;
    this.localWeapon = frame.weapon;
    this.intermissionActive = Boolean(frame.intermission?.active);

    if (this.intermissionActive && frame.intermission) {
      this.updatePodium(frame.intermission);
      this.updatePodiumCamera();
      this.playersGroup.visible = false;
      this.shotsGroup.visible = false;
      this.effectsGroup.visible = false;
      this.trajectoryGroup.visible = false;
      this.arenaGroup.visible = false;
      this.podiumGroup.visible = true;
      this.viewModelRoot.visible = false;
      this.playerVisuals.forEach((visual) => this.hideLabel(visual.label));
      this.updateEffects(frame.serverNow);
      this.renderer.render(this.scene, this.camera);
      return;
    }

    this.clearPodiumPlayers();
    this.podiumGroup.visible = false;
    this.playersGroup.visible = true;
    this.shotsGroup.visible = true;
    this.effectsGroup.visible = true;
    this.arenaGroup.visible = true;
    this.viewModelRoot.visible = true;

    this.updateCamera(frame.local, frame.scoped);
    this.updateViewModel(frame.local, frame.weapon);
    this.updatePlayers(frame.players, frame.localPlayerId);
    this.updateShots(frame.shots, frame.localPlayerId, frame.serverNow);
    this.updateTrajectory(frame.trajectory);
    this.updateEffects(frame.serverNow);
    this.renderer.render(this.scene, this.camera);
  }

  private buildPodiumStands() {
    const floor = new THREE.Mesh(
      new THREE.BoxGeometry(22, 0.35, 10),
      new THREE.MeshStandardMaterial({ color: 0x4a5258, roughness: 0.85, metalness: 0.05 }),
    );
    floor.position.set(0, -0.18, 0);
    floor.receiveShadow = true;
    this.podiumGroup.add(floor);

    PODIUM_SPOTS.forEach((spot) => {
      const stand = new THREE.Mesh(
        new THREE.BoxGeometry(PODIUM_PLATFORM_WIDTH, spot.height, PODIUM_PLATFORM_DEPTH),
        new THREE.MeshStandardMaterial({ color: spot.color, roughness: 0.55, metalness: 0.18 }),
      );
      stand.position.set(spot.x, spot.height / 2, 0);
      stand.castShadow = true;
      stand.receiveShadow = true;
      this.podiumGroup.add(stand);

      const rankBadge = new THREE.Mesh(
        new THREE.CylinderGeometry(0.55, 0.55, 0.12, 24),
        new THREE.MeshStandardMaterial({
          color: spot.rank === 1 ? 0xffe08a : spot.rank === 2 ? 0xdce4ec : 0xd4925a,
          roughness: 0.35,
          metalness: 0.45,
        }),
      );
      rankBadge.position.set(spot.x, spot.height + 0.06, PODIUM_PLATFORM_DEPTH * 0.28);
      this.podiumGroup.add(rankBadge);
    });
  }

  private updatePodiumCamera() {
    this.camera.fov += (52 - this.camera.fov) * 0.12;
    this.camera.updateProjectionMatrix();
    this.camera.position.lerp(PODIUM_CAMERA.position, 0.12);
    this.camera.lookAt(PODIUM_CAMERA.lookAt);
  }

  private updatePodium(intermission: IntermissionFrame) {
    const topThree = intermission.standings.slice(0, 3);
    const seen = new Set<PlayerId>();

    topThree.forEach((player, index) => {
      const rank = index + 1;
      const spot = PODIUM_SPOTS.find((candidate) => candidate.rank === rank);
      if (!spot) {
        return;
      }
      seen.add(player.id);
      const visual = this.ensurePodiumPlayer(player);
      if (this.robotTemplate && visual.modelKind !== 'robot') {
        this.replacePlayerModel(visual, player);
      }
      this.updatePlayerAnimation(visual, player);
      visual.weaponRoot.visible = false;
      visual.xraySilhouette.visible = false;
      visual.group.rotation.y = rank === 1 ? Math.PI : rank === 2 ? Math.PI - 0.35 : Math.PI + 0.35;
      const celebrateOffset =
        rank === 1 ? Math.abs(Math.sin((performance.now() / 1000) * PODIUM_WINNER_BOUNCE_SPEED)) * PODIUM_WINNER_BOUNCE_AMPLITUDE : 0;
      visual.group.position.set(spot.x, spot.height + celebrateOffset, 0);
      this.tintPlayer(visual, this.playerColor(player), 1);
      this.updatePodiumLabel(visual.label, player, rank, visual.group.position.y);
    });

    [...this.podiumPlayerVisuals.keys()].forEach((id) => {
      if (!seen.has(id)) {
        this.removePodiumPlayer(id);
      }
    });
  }

  private ensurePodiumPlayer(player: PlayerSnapshot): PlayerVisual {
    const existing = this.podiumPlayerVisuals.get(player.id);
    if (existing) {
      return existing;
    }

    const group = new THREE.Group();
    const model = this.createPlayerModel(player);
    group.add(model.root);
    const weapons = this.createWorldWeaponRoot(group, model.kind);
    const xraySilhouette = this.buildXraySilhouette();
    group.add(xraySilhouette);
    this.podiumGroup.add(group);

    const label = document.createElement('div');
    label.className = 'name-label podium-label';
    this.labelLayer.appendChild(label);

    const visual: PlayerVisual = {
      group,
      modelRoot: model.root,
      modelKind: model.kind,
      weaponRoot: weapons.weaponRoot,
      rifleWeapon: weapons.rifleWeapon,
      laserWeapon: weapons.laserWeapon,
      clubWeapon: weapons.clubWeapon,
      cannonWeapon: weapons.cannonWeapon,
      grenadeWeapon: weapons.grenadeWeapon,
      harpoonWeapon: weapons.harpoonWeapon,
      shotgunWeapon: weapons.shotgunWeapon,
      lanceWeapon: weapons.lanceWeapon,
      xraySilhouette,
      materials: this.collectMaterials(model.root),
      mixer: null,
      idleAction: null,
      walkingAction: null,
      activeAction: null,
      lastPosition: null,
      label,
    };
    this.configurePlayerAnimation(visual);
    this.tintPlayer(visual, this.playerColor(player), 1);
    this.podiumPlayerVisuals.set(player.id, visual);
    return visual;
  }

  private updatePodiumLabel(label: HTMLDivElement, player: PlayerSnapshot, rank: number, baseY: number) {
    if (!this.rules) {
      return;
    }
    const podiumSpot = PODIUM_SPOTS.find((spot) => spot.rank === rank);
    const head = new THREE.Vector3(
      podiumSpot?.x ?? player.position.x,
      baseY + this.rules.player_height + 1.1,
      0,
    );
    const projected = head.clone().project(this.camera);
    if (projected.z < -1 || projected.z > 1) {
      this.hideLabel(label);
      return;
    }
    const x = (projected.x * 0.5 + 0.5) * window.innerWidth;
    const y = (-projected.y * 0.5 + 0.5) * window.innerHeight;
    label.style.display = 'block';
    label.style.opacity = '1';
    label.style.transform = `translate(-50%, -100%) translate(${x.toFixed(1)}px, ${y.toFixed(1)}px)`;
    label.innerHTML = `<strong>#${rank} ${player.name}${player.is_bot ? ' [bot]' : ''}</strong><span>${player.score} pts</span>`;
  }

  private removePodiumPlayer(id: PlayerId) {
    const visual = this.podiumPlayerVisuals.get(id);
    if (!visual) {
      return;
    }
    this.podiumGroup.remove(visual.group);
    this.disposeObject(visual.group);
    visual.materials.forEach((material) => material.dispose());
    visual.label.remove();
    this.podiumPlayerVisuals.delete(id);
  }

  private clearPodiumPlayers() {
    [...this.podiumPlayerVisuals.keys()].forEach((id) => this.removePodiumPlayer(id));
  }

  private updateTrajectory(trajectory: Trajectory | null) {
    if (!trajectory || trajectory.points.length < 2) {
      this.trajectoryGroup.visible = false;
      return;
    }
    this.trajectoryGroup.visible = true;
    this.trajectoryArcMaterial.color.setHex(CHERRY);
    this.trajectoryMarkerMaterial.color.setHex(CHERRY);

    const points = trajectory.points.map((p) => new THREE.Vector3(p.x, p.y, p.z));
    const curve = new THREE.CatmullRomCurve3(points);
    const segments = Math.min(Math.max(points.length * 4, 32), 128);
    const arcGeometry = new THREE.TubeGeometry(curve, segments, TRAJECTORY_TUBE_RADIUS, 10, false);
    this.trajectoryArc.geometry.dispose();
    this.trajectoryArc.geometry = arcGeometry;

    const detonation = trajectory.detonation;
    this.trajectoryMarker.position.set(detonation.x, detonation.y + 0.05, detonation.z);
    this.trajectoryMarker.scale.setScalar(Math.max(0.55, trajectory.splashRadius));
  }

  addImpact(position: Vec3, kind: 'body' | 'head' | 'world' | 'death') {
    const color = kind === 'head' ? 0xfff06a : kind === 'death' ? 0xff4151 : kind === 'body' ? 0xff8b3d : 0xb8f3ff;
    const material = new THREE.MeshBasicMaterial({ color, transparent: true, opacity: 0.95 });
    const mesh = new THREE.Mesh(new THREE.IcosahedronGeometry(kind === 'world' ? 0.55 : 0.85, 1), material);
    mesh.position.set(position.x, position.y, position.z);
    this.effectsGroup.add(mesh);
    this.impacts.push({ mesh, material, bornAt: performance.now() / 1000, duration: kind === 'death' ? 0.75 : 0.45 });
  }

  addShotFlash(origin: Vec3, velocity: Vec3, local: boolean) {
    const direction = new THREE.Vector3(velocity.x, velocity.y, velocity.z).normalize();
    const start = new THREE.Vector3(origin.x, origin.y, origin.z);
    const end = start.clone().add(direction.multiplyScalar(local ? 18 : 10));
    const geometry = new THREE.BufferGeometry().setFromPoints([start, end]);
    const material = new THREE.LineBasicMaterial({
      color: local ? 0xd9fbff : 0xffd36b,
      transparent: true,
      opacity: local ? 0.9 : 0.55,
    });
    const line = new THREE.Line(geometry, material);
    this.effectsGroup.add(line);
    this.flashes.push({ line, material, bornAt: performance.now() / 1000, duration: 0.16 });
  }

  addLaserBeam(origin: Vec3, end: Vec3, color: number = LASER_COLOR) {
    const beam = this.buildBeamCylinder(
      new THREE.Vector3(origin.x, origin.y, origin.z),
      new THREE.Vector3(end.x, end.y, end.z),
      color,
    );
    if (beam) {
      this.beams.push(beam);
    }
  }

  addLocalLaserBeam(end: Vec3, color: number = LASER_COLOR) {
    this.camera.updateMatrixWorld(true);
    const startLocal = this.hitscanMuzzleCameraLocal();
    const endLocal = new THREE.Vector3(end.x, end.y, end.z).applyMatrix4(this.camera.matrixWorldInverse);
    const delta = endLocal.clone().sub(startLocal);
    let length = delta.length();
    if (length < 0.001) {
      delta.set(0, 0, -1);
      length = LOCAL_BEAM_MIN_LENGTH;
    } else if (length < LOCAL_BEAM_MIN_LENGTH) {
      delta.multiplyScalar(LOCAL_BEAM_MIN_LENGTH / length);
      length = LOCAL_BEAM_MIN_LENGTH;
    }
    const direction = delta.clone().normalize();
    const orientation = new THREE.Quaternion().setFromUnitVectors(new THREE.Vector3(0, 1, 0), direction);
    const midpoint = startLocal.clone().addScaledVector(direction, length / 2);

    const material = new THREE.MeshBasicMaterial({
      color,
      transparent: true,
      opacity: 0.55,
      blending: THREE.AdditiveBlending,
      depthWrite: false,
      depthTest: false,
    });
    const glow = new THREE.Mesh(new THREE.CylinderGeometry(0.22, 0.22, length, 10, 1, true), material);
    const coreMaterial = new THREE.MeshBasicMaterial({
      color: 0xf3e6ff,
      transparent: true,
      opacity: 0.98,
      blending: THREE.AdditiveBlending,
      depthWrite: false,
      depthTest: false,
    });
    const core = new THREE.Mesh(new THREE.CylinderGeometry(0.07, 0.07, length, 8), coreMaterial);

    const root = new THREE.Group();
    root.position.copy(midpoint);
    root.quaternion.copy(orientation);
    root.add(glow, core);
    this.camera.add(root);
    this.localBeams.push({
      root,
      mesh: glow,
      core,
      material,
      coreMaterial,
      bornAt: performance.now() / 1000,
      duration: LOCAL_BEAM_DURATION,
    });
  }

  private hitscanMuzzleCameraLocal(): THREE.Vector3 {
    const viewModel = this.laserViewModel.visible
      ? this.laserViewModel
      : this.harpoonViewModel.visible
        ? this.harpoonViewModel
        : this.lanceViewModel.visible
          ? this.lanceViewModel
          : null;
    const world = new THREE.Vector3();
    if (viewModel) {
      viewModel.updateMatrixWorld(true);
      const emitterLocal =
        viewModel === this.laserViewModel
          ? new THREE.Vector3(0, 0.01, -0.31)
          : viewModel === this.harpoonViewModel
            ? new THREE.Vector3(0, 0.015, -0.6)
            : new THREE.Vector3(0, 0.02, -0.56);
      world.copy(emitterLocal).applyMatrix4(viewModel.matrixWorld);
    } else {
      world.copy(new THREE.Vector3(0.14, -0.12, -0.52)).applyMatrix4(this.camera.matrixWorld);
    }
    return world.applyMatrix4(this.camera.matrixWorldInverse);
  }

  private buildBeamCylinder(start: THREE.Vector3, finish: THREE.Vector3, color: number): BeamVisual | null {
    const delta = finish.clone().sub(start);
    const length = delta.length();
    if (length < 0.001) {
      return null;
    }
    const direction = delta.clone().normalize();
    const orientation = new THREE.Quaternion().setFromUnitVectors(new THREE.Vector3(0, 1, 0), direction);
    const midpoint = start.clone().addScaledVector(direction, length / 2);

    const material = new THREE.MeshBasicMaterial({
      color,
      transparent: true,
      opacity: 0.45,
      blending: THREE.AdditiveBlending,
      depthWrite: false,
    });
    const glow = new THREE.Mesh(new THREE.CylinderGeometry(0.32, 0.32, length, 12, 1, true), material);
    glow.position.copy(midpoint);
    glow.quaternion.copy(orientation);

    const coreMaterial = new THREE.MeshBasicMaterial({
      color: 0xf3e6ff,
      transparent: true,
      opacity: 0.95,
      blending: THREE.AdditiveBlending,
      depthWrite: false,
    });
    const core = new THREE.Mesh(new THREE.CylinderGeometry(0.1, 0.1, length, 8), coreMaterial);
    core.position.copy(midpoint);
    core.quaternion.copy(orientation);

    this.effectsGroup.add(glow, core);
    return { mesh: glow, core, material, coreMaterial, bornAt: performance.now() / 1000, duration: LOCAL_BEAM_DURATION };
  }

  addExplosion(position: Vec3, radius: number, color: number) {
    const material = new THREE.MeshBasicMaterial({
      color,
      transparent: true,
      opacity: 0.5,
      blending: THREE.AdditiveBlending,
      depthWrite: false,
    });
    const mesh = new THREE.Mesh(new THREE.SphereGeometry(radius, 16, 12), material);
    mesh.position.set(position.x, position.y, position.z);
    this.effectsGroup.add(mesh);
    this.explosions.push({ mesh, material, radius, bornAt: performance.now() / 1000, duration: 0.45 });
  }

  private updateCamera(local: PredictionState | null, scoped: boolean) {
    const targetFov = scoped ? 27 : 74;
    if (Math.abs(this.camera.fov - targetFov) > 0.1) {
      this.camera.fov += (targetFov - this.camera.fov) * 0.22;
      this.camera.updateProjectionMatrix();
    }
    this.updateScopedFog(scoped);

    if (!local || !this.rules) {
      return;
    }
    const eye = this.rules.eye_height;
    const direction = directionFromAngles(local.yaw, local.pitch);
    this.camera.position.set(local.position.x, local.position.y + eye, local.position.z);
    this.camera.lookAt(
      local.position.x + direction.x,
      local.position.y + eye + direction.y,
      local.position.z + direction.z,
    );
  }

  private weaponViewModel(weapon: number): string {
    return this.rules?.weapons.find((w) => w.id === weapon)?.view_model ?? 'rifle';
  }

  private updateViewModel(local: PredictionState | null, weapon: number) {
    const alive = Boolean(local?.alive);
    const view = this.weaponViewModel(weapon);
    this.viewModelRoot.visible = alive;
    this.rifleViewModel.visible = alive && view === 'rifle';
    this.laserViewModel.visible = alive && view === 'laser';
    this.clubViewModel.visible = alive && view === 'club';
    this.cannonViewModel.visible = alive && view === 'cannon';
    this.grenadeViewModel.visible = alive && view === 'grenade';
    this.harpoonViewModel.visible = alive && view === 'harpoon';
    this.shotgunViewModel.visible = alive && view === 'shotgun';
    this.lanceViewModel.visible = alive && view === 'lance';
  }

  private buildRifleWeapon(): THREE.Group {
    const group = new THREE.Group();
    const toy = (color: number, emissive = 0, emissiveIntensity = 0) =>
      new THREE.MeshStandardMaterial({ color, roughness: 0.68, metalness: 0.08, emissive, emissiveIntensity });
    const glow = (color: number, opacity = 0.92) =>
      new THREE.MeshBasicMaterial({ color, transparent: true, opacity });

    const grip = new THREE.Mesh(new THREE.BoxGeometry(0.07, 0.11, 0.12), toy(0x6f8791));
    grip.position.set(0, -0.03, 0.08);
    grip.rotation.x = 0.18;
    group.add(grip);

    const body = new THREE.Mesh(new THREE.BoxGeometry(0.11, 0.1, 0.26), toy(0x8ea6b0));
    body.position.set(0, 0.01, -0.02);
    group.add(body);

    const podLeft = new THREE.Mesh(new THREE.BoxGeometry(0.05, 0.07, 0.09), toy(TOY_ORANGE, TOY_ORANGE, 0.35));
    podLeft.position.set(-0.08, -0.01, 0.01);
    podLeft.rotation.z = 0.22;
    group.add(podLeft);

    const podRight = new THREE.Mesh(new THREE.BoxGeometry(0.05, 0.07, 0.09), toy(ROBOT_ACCENT, ROBOT_ACCENT, 0.28));
    podRight.position.set(0.08, -0.01, 0.01);
    podRight.rotation.z = -0.22;
    group.add(podRight);

    const muzzle = new THREE.Mesh(new THREE.CylinderGeometry(0.045, 0.055, 0.16, 6), toy(0x4f6670));
    muzzle.rotation.x = Math.PI / 2;
    muzzle.position.set(0, 0.015, -0.24);
    group.add(muzzle);

    const orb = new THREE.Mesh(new THREE.IcosahedronGeometry(0.035, 0), glow(PULSE_CYAN, 0.95));
    orb.position.set(0, 0.015, -0.34);
    group.add(orb);

    const orbRing = new THREE.Mesh(
      new THREE.TorusGeometry(0.05, 0.008, 6, 10),
      glow(PULSE_CYAN, 0.55),
    );
    orbRing.position.set(0, 0.015, -0.34);
    group.add(orbRing);

    const opticBase = new THREE.Mesh(new THREE.BoxGeometry(0.08, 0.05, 0.08), toy(0x5f737c));
    opticBase.position.set(0, 0.075, -0.08);
    group.add(opticBase);

    const opticEye = new THREE.Mesh(new THREE.OctahedronGeometry(0.034, 0), glow(0xffef8f, 0.88));
    opticEye.position.set(0, 0.11, -0.08);
    group.add(opticEye);

    const fin = new THREE.Mesh(new THREE.BoxGeometry(0.025, 0.09, 0.14), toy(PULSE_CYAN, PULSE_CYAN, 0.45));
    fin.position.set(0, 0.04, 0.12);
    fin.rotation.x = -0.35;
    group.add(fin);

    return group;
  }

  private createRifleViewModel(): THREE.Group {
    const group = this.buildRifleWeapon();
    group.position.set(0.22, -0.22, -0.34);
    group.rotation.set(-0.06, 0.08, 0.02);
    group.scale.setScalar(VIEWMODEL_SCALE);
    return group;
  }

  private buildLaserWeapon(): THREE.Group {
    const group = new THREE.Group();
    const toy = (color: number, emissive = 0, emissiveIntensity = 0) =>
      new THREE.MeshStandardMaterial({ color, roughness: 0.64, metalness: 0.1, emissive, emissiveIntensity });
    const glow = (color: number, opacity = 0.9) =>
      new THREE.MeshBasicMaterial({ color, transparent: true, opacity });

    const core = new THREE.Mesh(new THREE.BoxGeometry(0.09, 0.12, 0.22), toy(0x5f4a78));
    core.position.set(0, 0, -0.03);
    group.add(core);

    const spine = new THREE.Mesh(new THREE.BoxGeometry(0.04, 0.16, 0.08), toy(0x7a6294, LASER_COLOR, 0.22));
    spine.position.set(0, 0.04, 0.04);
    spine.rotation.x = -0.28;
    group.add(spine);

    [-0.05, 0.05].forEach((x) => {
      const fin = new THREE.Mesh(new THREE.BoxGeometry(0.025, 0.11, 0.07), toy(TOY_ORANGE, TOY_ORANGE, 0.4));
      fin.position.set(x, 0.06, 0.02);
      fin.rotation.set(-0.55, x > 0 ? 0.35 : -0.35, 0);
      group.add(fin);
    });

    const dish = new THREE.Mesh(new THREE.CylinderGeometry(0.07, 0.09, 0.05, 8), toy(0x46365d));
    dish.rotation.x = Math.PI / 2;
    dish.position.set(0, 0.01, -0.2);
    group.add(dish);

    const dishGlow = new THREE.Mesh(new THREE.TorusGeometry(0.075, 0.01, 6, 12), glow(LASER_COLOR, 0.7));
    dishGlow.position.set(0, 0.01, -0.23);
    group.add(dishGlow);

    [-0.028, 0.028].forEach((x) => {
      const tube = new THREE.Mesh(new THREE.CylinderGeometry(0.012, 0.012, 0.14, 6), glow(LASER_COLOR, 0.82));
      tube.rotation.x = Math.PI / 2;
      tube.position.set(x, 0.01, -0.18);
      group.add(tube);
    });

    const emitter = new THREE.Mesh(
      new THREE.OctahedronGeometry(0.03, 0),
      new THREE.MeshStandardMaterial({
        color: LASER_COLOR,
        emissive: LASER_COLOR,
        emissiveIntensity: 2,
        roughness: 0.18,
        metalness: 0.05,
      }),
    );
    emitter.position.set(0, 0.01, -0.28);
    group.add(emitter);

    const spark = new THREE.Mesh(new THREE.SphereGeometry(0.016, 6, 6), glow(0xf3e6ff, 0.95));
    spark.position.set(0, 0.01, -0.31);
    group.add(spark);

    return group;
  }

  private createLaserViewModel(): THREE.Group {
    const group = this.buildLaserWeapon();
    group.position.set(0.16, -0.18, -0.3);
    group.rotation.set(-0.04, 0.04, 0);
    group.scale.setScalar(VIEWMODEL_SCALE);
    return group;
  }

  private buildClubWeapon(): THREE.Group {
    const group = new THREE.Group();
    const wood = (color: number) => new THREE.MeshStandardMaterial({ color, roughness: 0.6, metalness: 0.04 });

    const handle = new THREE.Mesh(new THREE.CylinderGeometry(0.022, 0.03, 0.16, 8), wood(0x6b4a2f));
    handle.rotation.x = Math.PI / 2;
    handle.position.set(0, 0, 0.09);
    group.add(handle);

    const knob = new THREE.Mesh(new THREE.SphereGeometry(0.035, 8, 8), wood(0x5a3d27));
    knob.position.set(0, 0, 0.18);
    group.add(knob);

    const barrel = new THREE.Mesh(new THREE.CylinderGeometry(0.035, 0.06, 0.3, 10), wood(0xc78a4b));
    barrel.rotation.x = Math.PI / 2;
    barrel.position.set(0, 0, -0.12);
    group.add(barrel);

    return group;
  }

  private createClubViewModel(): THREE.Group {
    const group = this.buildClubWeapon();
    group.position.set(0.2, -0.2, -0.32);
    group.rotation.set(-0.5, 0.12, 0.22);
    group.scale.setScalar(VIEWMODEL_SCALE);
    return group;
  }

  private buildCannonWeapon(): THREE.Group {
    const group = new THREE.Group();
    const metal = (color: number) => new THREE.MeshStandardMaterial({ color, roughness: 0.5, metalness: 0.45 });

    const body = new THREE.Mesh(new THREE.BoxGeometry(0.13, 0.13, 0.18), metal(0x4a4f55));
    body.position.set(0, 0, 0.06);
    group.add(body);

    const barrel = new THREE.Mesh(new THREE.CylinderGeometry(0.1, 0.11, 0.34, 12), metal(0x6a7078));
    barrel.rotation.x = Math.PI / 2;
    barrel.position.set(0, 0.01, -0.14);
    group.add(barrel);

    const muzzle = new THREE.Mesh(new THREE.CylinderGeometry(0.13, 0.13, 0.05, 12, 1, true), metal(0x2f3338));
    muzzle.rotation.x = Math.PI / 2;
    muzzle.position.set(0, 0.01, -0.31);
    group.add(muzzle);

    return group;
  }

  private createCannonViewModel(): THREE.Group {
    const group = this.buildCannonWeapon();
    group.position.set(0.2, -0.22, -0.34);
    group.rotation.set(-0.05, 0.05, 0);
    group.scale.setScalar(VIEWMODEL_SCALE);
    return group;
  }

  private buildGrenadeWeapon(): THREE.Group {
    const group = new THREE.Group();
    const metal = (color: number) => new THREE.MeshStandardMaterial({ color, roughness: 0.55, metalness: 0.3 });
    const glow = (color: number, opacity = 0.9) =>
      new THREE.MeshBasicMaterial({ color, transparent: true, opacity });

    const body = new THREE.Mesh(new THREE.BoxGeometry(0.12, 0.12, 0.16), metal(CHERRY_DARK));
    body.position.set(0, 0, 0.05);
    group.add(body);

    const barrel = new THREE.Mesh(new THREE.CylinderGeometry(0.085, 0.095, 0.26, 12), metal(CHERRY_MID));
    barrel.rotation.x = Math.PI / 2;
    barrel.position.set(0, 0.01, -0.13);
    group.add(barrel);

    const drum = new THREE.Mesh(new THREE.CylinderGeometry(0.07, 0.07, 0.06, 10), metal(CHERRY_LIGHT));
    drum.rotation.z = Math.PI / 2;
    drum.position.set(0, -0.02, 0.04);
    group.add(drum);

    const grenade = new THREE.Mesh(new THREE.IcosahedronGeometry(0.04, 0), glow(CHERRY_GLOW, 0.95));
    grenade.position.set(0, 0.01, -0.27);
    group.add(grenade);

    return group;
  }

  private createGrenadeViewModel(): THREE.Group {
    const group = this.buildGrenadeWeapon();
    group.position.set(0.2, -0.22, -0.34);
    group.rotation.set(-0.05, 0.05, 0);
    group.scale.setScalar(VIEWMODEL_SCALE);
    return group;
  }

  private buildHarpoonWeapon(): THREE.Group {
    const group = new THREE.Group();
    const HARPOON_TEAL = 0x29d4c4;
    const metal = (color: number, emissive = 0, emissiveIntensity = 0) =>
      new THREE.MeshStandardMaterial({ color, roughness: 0.45, metalness: 0.55, emissive, emissiveIntensity });
    const glow = (color: number, opacity = 0.9) =>
      new THREE.MeshBasicMaterial({ color, transparent: true, opacity });

    const stock = new THREE.Mesh(new THREE.BoxGeometry(0.07, 0.1, 0.16), metal(0x2c5a5f));
    stock.position.set(0, -0.02, 0.12);
    group.add(stock);

    const launcher = new THREE.Mesh(new THREE.BoxGeometry(0.08, 0.08, 0.22), metal(0x3f7d80, HARPOON_TEAL, 0.18));
    launcher.position.set(0, 0.01, -0.02);
    group.add(launcher);

    // Trident shaft running forward to the prongs.
    const shaft = new THREE.Mesh(new THREE.CylinderGeometry(0.018, 0.018, 0.4, 8), metal(0xcfe9e6));
    shaft.rotation.x = Math.PI / 2;
    shaft.position.set(0, 0.015, -0.28);
    group.add(shaft);

    // Triaina: a center prong flanked by two barbed side prongs.
    const prong = (x: number, tilt: number) => {
      const tine = new THREE.Mesh(new THREE.ConeGeometry(0.022, 0.16, 6), metal(0xe6f7f4, HARPOON_TEAL, 0.4));
      tine.rotation.x = -Math.PI / 2;
      tine.rotation.z = tilt;
      tine.position.set(x, 0.015, -0.52);
      group.add(tine);
    };
    prong(0, 0);
    prong(-0.045, 0.16);
    prong(0.045, -0.16);

    const collar = new THREE.Mesh(new THREE.TorusGeometry(0.05, 0.01, 6, 12), glow(HARPOON_TEAL, 0.75));
    collar.position.set(0, 0.015, -0.42);
    group.add(collar);

    const spark = new THREE.Mesh(new THREE.SphereGeometry(0.018, 6, 6), glow(0xd6fffb, 0.95));
    spark.position.set(0, 0.015, -0.6);
    group.add(spark);

    return group;
  }

  private createHarpoonViewModel(): THREE.Group {
    const group = this.buildHarpoonWeapon();
    group.position.set(0.18, -0.2, -0.32);
    group.rotation.set(-0.04, 0.04, 0);
    group.scale.setScalar(VIEWMODEL_SCALE);
    return group;
  }

  private buildShotgunWeapon(): THREE.Group {
    const group = new THREE.Group();
    const metal = (color: number) => new THREE.MeshStandardMaterial({ color, roughness: 0.5, metalness: 0.4 });
    const wood = (color: number) => new THREE.MeshStandardMaterial({ color, roughness: 0.66, metalness: 0.05 });

    const stock = new THREE.Mesh(new THREE.BoxGeometry(0.07, 0.09, 0.16), wood(0x7a4a2c));
    stock.position.set(0, -0.02, 0.12);
    group.add(stock);

    const receiver = new THREE.Mesh(new THREE.BoxGeometry(0.1, 0.1, 0.14), metal(0x4a4f55));
    receiver.position.set(0, 0, -0.02);
    group.add(receiver);

    // Side-by-side double barrels.
    [-0.03, 0.03].forEach((x) => {
      const barrel = new THREE.Mesh(new THREE.CylinderGeometry(0.032, 0.032, 0.34, 10), metal(0x6a7078));
      barrel.rotation.x = Math.PI / 2;
      barrel.position.set(x, 0.015, -0.22);
      group.add(barrel);
    });

    const muzzle = new THREE.Mesh(new THREE.BoxGeometry(0.1, 0.05, 0.04), metal(0x2f3338));
    muzzle.position.set(0, 0.015, -0.39);
    group.add(muzzle);

    return group;
  }

  private createShotgunViewModel(): THREE.Group {
    const group = this.buildShotgunWeapon();
    group.position.set(0.2, -0.22, -0.34);
    group.rotation.set(-0.05, 0.05, 0);
    group.scale.setScalar(VIEWMODEL_SCALE);
    return group;
  }

  private buildLanceWeapon(): THREE.Group {
    const group = new THREE.Group();
    const LANCE_CYAN = 0x66f2ff;
    const metal = (color: number, emissive = 0, emissiveIntensity = 0) =>
      new THREE.MeshStandardMaterial({ color, roughness: 0.42, metalness: 0.5, emissive, emissiveIntensity });
    const glow = (color: number, opacity = 0.9) =>
      new THREE.MeshBasicMaterial({ color, transparent: true, opacity });

    const stock = new THREE.Mesh(new THREE.BoxGeometry(0.07, 0.1, 0.18), metal(0x263238));
    stock.position.set(0, -0.02, 0.13);
    group.add(stock);

    const receiver = new THREE.Mesh(new THREE.BoxGeometry(0.1, 0.1, 0.2), metal(0x3a4b52, LANCE_CYAN, 0.12));
    receiver.position.set(0, 0.005, -0.04);
    group.add(receiver);

    const barrel = new THREE.Mesh(new THREE.CylinderGeometry(0.024, 0.024, 0.54, 10), metal(0xbceff2, LANCE_CYAN, 0.22));
    barrel.rotation.x = Math.PI / 2;
    barrel.position.set(0, 0.02, -0.34);
    group.add(barrel);

    const rail = new THREE.Mesh(new THREE.BoxGeometry(0.03, 0.035, 0.48), glow(LANCE_CYAN, 0.72));
    rail.position.set(0, 0.055, -0.3);
    group.add(rail);

    const scope = new THREE.Mesh(new THREE.CylinderGeometry(0.035, 0.035, 0.18, 12), metal(0x15262c, LANCE_CYAN, 0.18));
    scope.rotation.z = Math.PI / 2;
    scope.position.set(0, 0.1, -0.08);
    group.add(scope);

    const muzzle = new THREE.Mesh(new THREE.SphereGeometry(0.026, 8, 8), glow(0xd9fdff, 0.96));
    muzzle.position.set(0, 0.02, -0.62);
    group.add(muzzle);

    return group;
  }

  private createLanceViewModel(): THREE.Group {
    const group = this.buildLanceWeapon();
    group.position.set(0.19, -0.21, -0.34);
    group.rotation.set(-0.04, 0.04, 0);
    group.scale.setScalar(VIEWMODEL_SCALE);
    return group;
  }

  // A quick cone of muzzle tracers for the shotgun blast. Purely cosmetic — the actual
  // hits arrive as per-target shot_resolved events (impact sparks + damage).
  addShotgunBlast(origin: Vec3, velocity: Vec3, local: boolean, pelletCount: number, spreadDeg: number, color: number) {
    const dir = new THREE.Vector3(velocity.x, velocity.y, velocity.z);
    if (dir.lengthSq() < 1e-6) {
      dir.set(0, 0, 1);
    }
    dir.normalize();
    let right = new THREE.Vector3(0, 1, 0).cross(dir);
    if (right.lengthSq() < 1e-4) {
      right = new THREE.Vector3(1, 0, 0).cross(dir);
    }
    right.normalize();
    const up = dir.clone().cross(right).normalize();
    const spread = (spreadDeg * Math.PI) / 180;
    const start = new THREE.Vector3(origin.x, origin.y, origin.z);
    const length = local ? 13 : 8;

    for (let i = 0; i < pelletCount; i += 1) {
      const radius = spread * Math.sqrt((i + 0.5) / pelletCount);
      const theta = i * 2.399963;
      const pellet = dir
        .clone()
        .addScaledVector(right, radius * Math.cos(theta))
        .addScaledVector(up, radius * Math.sin(theta))
        .normalize();
      const end = start.clone().addScaledVector(pellet, length);
      const geometry = new THREE.BufferGeometry().setFromPoints([start, end]);
      const material = new THREE.LineBasicMaterial({ color, transparent: true, opacity: local ? 0.85 : 0.5 });
      const line = new THREE.Line(geometry, material);
      this.effectsGroup.add(line);
      this.flashes.push({ line, material, bornAt: performance.now() / 1000, duration: 0.14 });
    }
  }

  private buildXraySilhouette(): THREE.Group {
    const group = new THREE.Group();
    const height = this.rules?.player_height ?? 4.5;
    const panel = (color: number, opacity: number) =>
      new THREE.MeshBasicMaterial({ color, transparent: true, opacity, depthTest: false, depthWrite: false });

    const body = new THREE.Mesh(
      new THREE.BoxGeometry(XRAY_BODY_HALF_WIDTH * 2, height, XRAY_BODY_HALF_DEPTH * 2),
      panel(XRAY_BODY_COLOR, 0.22),
    );
    body.position.y = height / 2;
    body.renderOrder = 999;
    group.add(body);

    const head = new THREE.Mesh(
      new THREE.BoxGeometry(XRAY_HEAD_HALF * 2, XRAY_HEAD_MAX_Y - XRAY_HEAD_MIN_Y, XRAY_HEAD_HALF * 2),
      panel(XRAY_HEAD_COLOR, 0.42),
    );
    head.position.y = (XRAY_HEAD_MIN_Y + XRAY_HEAD_MAX_Y) / 2;
    head.renderOrder = 1000;
    group.add(head);

    group.visible = false;
    return group;
  }

  private createWorldWeaponRoot(
    anchor: THREE.Object3D,
    modelKind: PlayerVisual['modelKind'],
  ): {
    weaponRoot: THREE.Group;
    rifleWeapon: THREE.Group;
    laserWeapon: THREE.Group;
    clubWeapon: THREE.Group;
    cannonWeapon: THREE.Group;
    grenadeWeapon: THREE.Group;
    harpoonWeapon: THREE.Group;
    shotgunWeapon: THREE.Group;
    lanceWeapon: THREE.Group;
  } {
    const weaponRoot = new THREE.Group();
    const rifleWeapon = this.buildRifleWeapon();
    const laserWeapon = this.buildLaserWeapon();
    const clubWeapon = this.buildClubWeapon();
    const cannonWeapon = this.buildCannonWeapon();
    const grenadeWeapon = this.buildGrenadeWeapon();
    const harpoonWeapon = this.buildHarpoonWeapon();
    const shotgunWeapon = this.buildShotgunWeapon();
    const lanceWeapon = this.buildLanceWeapon();
    const scale = this.computeWorldWeaponScale();
    rifleWeapon.scale.setScalar(scale);
    laserWeapon.scale.setScalar(scale);
    clubWeapon.scale.setScalar(scale);
    cannonWeapon.scale.setScalar(scale);
    grenadeWeapon.scale.setScalar(scale);
    harpoonWeapon.scale.setScalar(scale);
    shotgunWeapon.scale.setScalar(scale);
    lanceWeapon.scale.setScalar(scale);
    rifleWeapon.rotation.set(-0.06, 0, 0.02);
    laserWeapon.rotation.set(-0.04, 0, 0);
    clubWeapon.rotation.set(-0.04, 0, 0);
    cannonWeapon.rotation.set(-0.04, 0, 0);
    grenadeWeapon.rotation.set(-0.04, 0, 0);
    harpoonWeapon.rotation.set(-0.04, 0, 0);
    shotgunWeapon.rotation.set(-0.04, 0, 0);
    lanceWeapon.rotation.set(-0.04, 0, 0);
    weaponRoot.add(rifleWeapon, laserWeapon, clubWeapon, cannonWeapon, grenadeWeapon, harpoonWeapon, shotgunWeapon, lanceWeapon);
    weaponRoot.rotation.y = Math.PI;
    weaponRoot.position.copy(this.worldWeaponOffset(modelKind));
    anchor.add(weaponRoot);
    weaponRoot.traverse((object) => {
      if (object instanceof THREE.Mesh) {
        object.castShadow = true;
      }
    });
    return { weaponRoot, rifleWeapon, laserWeapon, clubWeapon, cannonWeapon, grenadeWeapon, harpoonWeapon, shotgunWeapon, lanceWeapon };
  }

  private computeWorldWeaponScale(): number {
    const height = this.rules?.player_height ?? 4.5;
    const desiredLength = height * WEAPON_LENGTH_RATIO;
    return desiredLength / WEAPON_MESH_LENGTH;
  }

  private worldWeaponOffset(modelKind: PlayerVisual['modelKind']): THREE.Vector3 {
    const height = this.rules?.player_height ?? 4.5;
    const halfWidth = this.rules?.player_half_width ?? 0.75;
    if (modelKind === 'robot') {
      return new THREE.Vector3(-halfWidth * 0.58, height * 0.46, halfWidth * 0.58);
    }
    return new THREE.Vector3(halfWidth * 0.55, height * 0.52, halfWidth * 0.85);
  }

  private updatePlayerWeapon(visual: PlayerVisual, player: PlayerSnapshot) {
    visual.weaponRoot.position.copy(this.worldWeaponOffset(visual.modelKind));
    visual.weaponRoot.rotation.x = 0;
    visual.weaponRoot.rotation.y = Math.PI;
    visual.weaponRoot.visible = player.alive;
    const view = this.weaponViewModel(player.weapon);
    visual.rifleWeapon.visible = player.alive && view === 'rifle';
    visual.laserWeapon.visible = player.alive && view === 'laser';
    visual.clubWeapon.visible = player.alive && view === 'club';
    visual.cannonWeapon.visible = player.alive && view === 'cannon';
    visual.grenadeWeapon.visible = player.alive && view === 'grenade';
    visual.harpoonWeapon.visible = player.alive && view === 'harpoon';
    visual.shotgunWeapon.visible = player.alive && view === 'shotgun';
    visual.lanceWeapon.visible = player.alive && view === 'lance';
  }

  private updateScopedFog(scoped: boolean) {
    if (!this.arenaFog || !(this.scene.fog instanceof THREE.Fog)) {
      return;
    }
    const targetFar = scoped ? this.arenaFog.far * 2 : this.arenaFog.far;
    this.scene.fog.far += (targetFar - this.scene.fog.far) * 0.22;
    this.scene.fog.near += (this.arenaFog.near - this.scene.fog.near) * 0.22;
  }

  private updatePlayers(players: PlayerSnapshot[], localPlayerId: PlayerId | undefined) {
    const seen = new Set<PlayerId>();
    players.forEach((player) => {
      seen.add(player.id);
      if (player.id === localPlayerId) {
        this.removePlayer(player.id);
        return;
      }
      const visual = this.ensurePlayer(player);
      if (this.robotTemplate && visual.modelKind !== 'robot') {
        this.replacePlayerModel(visual, player);
      }
      this.updatePlayerAnimation(visual, player);
      visual.group.position.set(player.position.x, player.position.y, player.position.z);
      visual.group.rotation.y = player.yaw;
      visual.group.visible = player.alive;

      this.tintPlayer(visual, this.playerColor(player), player.alive ? 1 : 0.2);
      this.updatePlayerWeapon(visual, player);
      const reveal = this.revealState(player);
      this.updateLabel(visual.label, player, reveal.revealed);
      visual.xraySilhouette.visible = player.alive && reveal.throughWall;
    });

    [...this.playerVisuals.keys()].forEach((id) => {
      if (!seen.has(id) || id === localPlayerId) {
        this.removePlayer(id);
      }
    });
  }

  private ensurePlayer(player: PlayerSnapshot): PlayerVisual {
    const existing = this.playerVisuals.get(player.id);
    if (existing) {
      return existing;
    }

    const group = new THREE.Group();
    const model = this.createPlayerModel(player);
    group.add(model.root);
    const weapons = this.createWorldWeaponRoot(group, model.kind);
    const xraySilhouette = this.buildXraySilhouette();
    group.add(xraySilhouette);

    this.playersGroup.add(group);

    const label = document.createElement('div');
    label.className = 'name-label';
    this.labelLayer.appendChild(label);

    const visual = {
      group,
      modelRoot: model.root,
      modelKind: model.kind,
      weaponRoot: weapons.weaponRoot,
      rifleWeapon: weapons.rifleWeapon,
      laserWeapon: weapons.laserWeapon,
      clubWeapon: weapons.clubWeapon,
      cannonWeapon: weapons.cannonWeapon,
      grenadeWeapon: weapons.grenadeWeapon,
      harpoonWeapon: weapons.harpoonWeapon,
      shotgunWeapon: weapons.shotgunWeapon,
      lanceWeapon: weapons.lanceWeapon,
      xraySilhouette,
      materials: this.collectMaterials(model.root),
      mixer: null,
      idleAction: null,
      walkingAction: null,
      activeAction: null,
      lastPosition: null,
      label,
    };
    this.configurePlayerAnimation(visual);
    this.tintPlayer(visual, this.playerColor(player), 1);
    this.playerVisuals.set(player.id, visual);
    return visual;
  }

  private loadRobotTemplate() {
    const loader = new GLTFLoader();
    loader.load(
      '/three/models/RobotExpressive.glb',
      (gltf) => {
        const armature = gltf.scene.getObjectByName('RobotArmature') ?? gltf.scene;
        const bounds = new THREE.Box3().setFromObject(armature);
        const measuredHeight = bounds.getSize(new THREE.Vector3()).y;
        this.robotTemplate = {
          scene: gltf.scene,
          idleClip: gltf.animations.find((clip) => clip.name === 'Idle') ?? null,
          walkingClip: gltf.animations.find((clip) => clip.name === 'Walking') ?? null,
          nativeHeight: measuredHeight > 0.5 ? measuredHeight : ROBOT_NATIVE_HEIGHT_FALLBACK,
        };
      },
      undefined,
      () => {
        this.robotTemplate = null;
      },
    );
  }

  private createPlayerModel(player: PlayerSnapshot): { root: THREE.Group; kind: PlayerVisual['modelKind'] } {
    if (this.robotTemplate) {
      return { root: this.createRobotModel(), kind: 'robot' };
    }
    return { root: this.createFallbackModel(player), kind: 'fallback' };
  }

  private sanitizeRobotModel(model: THREE.Group) {
    model.traverse((object) => {
      if (object.name === 'Hand.R' || object.name === 'Hand.L') {
        object.visible = false;
      }
    });
  }

  private createRobotModel(): THREE.Group {
    const model = this.robotTemplate?.scene.clone(true) ?? new THREE.Group();
    this.sanitizeRobotModel(model);
    model.traverse((object) => {
      if (object instanceof THREE.Mesh) {
        object.castShadow = true;
        object.receiveShadow = true;
        object.geometry = object.geometry.clone();
        object.material = cloneMaterial(object.material);
      }
    });
    this.fitRobotToPlayerHeight(model);
    return model;
  }

  private fitRobotToPlayerHeight(model: THREE.Group) {
    const targetHeight = this.rules?.player_height ?? 4.5;
    const nativeHeight = this.robotTemplate?.nativeHeight ?? ROBOT_NATIVE_HEIGHT_FALLBACK;
    const scale = targetHeight / Math.max(nativeHeight, 0.001);
    model.scale.setScalar(scale);
    model.updateMatrixWorld(true);
    const armature = model.getObjectByName('RobotArmature') ?? model;
    const bounds = new THREE.Box3().setFromObject(armature);
    model.position.y -= bounds.min.y;
  }

  private createFallbackModel(player: PlayerSnapshot): THREE.Group {
    const group = new THREE.Group();
    const height = this.rules?.player_height ?? 4.5;
    const halfWidth = this.rules?.player_half_width ?? 0.75;
    const bodyMaterial = new THREE.MeshStandardMaterial({
      color: player.is_bot ? 0xffb44b : 0xaed7ff,
      roughness: 0.48,
      metalness: 0.18,
      transparent: true,
    });
    const headMaterial = new THREE.MeshStandardMaterial({
      color: 0xf1f5f2,
      roughness: 0.38,
      metalness: 0.1,
      transparent: true,
    });

    const body = new THREE.Mesh(new THREE.CapsuleGeometry(halfWidth * 0.72, height * 0.34, 4, 10), bodyMaterial);
    body.position.y = height * 0.43;
    body.castShadow = true;
    group.add(body);

    const head = new THREE.Mesh(new THREE.BoxGeometry(halfWidth * 1.35, 0.9, halfWidth * 1.2), headMaterial);
    head.position.y = height - 0.42;
    head.castShadow = true;
    group.add(head);

    const feet = new THREE.Mesh(
      new THREE.BoxGeometry(halfWidth * 2.1, 0.15, halfWidth * 1.7),
      new THREE.MeshBasicMaterial({ color: 0x263036 }),
    );
    feet.position.y = 0.08;
    group.add(feet);
    return group;
  }

  private replacePlayerModel(visual: PlayerVisual, player: PlayerSnapshot) {
    visual.group.remove(visual.modelRoot);
    this.disposeObject(visual.modelRoot);
    visual.materials.forEach((material) => material.dispose());
    const model = this.createPlayerModel(player);
    visual.modelRoot = model.root;
    visual.modelKind = model.kind;
    visual.materials = this.collectMaterials(visual.modelRoot);
    visual.mixer = null;
    visual.idleAction = null;
    visual.walkingAction = null;
    visual.activeAction = null;
    visual.lastPosition = null;
    visual.group.add(visual.modelRoot);
    this.configurePlayerAnimation(visual);
    this.tintPlayer(visual, this.playerColor(player), player.alive ? 1 : 0.2);
  }

  private configurePlayerAnimation(visual: PlayerVisual) {
    if (visual.modelKind !== 'robot' || !this.robotTemplate) {
      return;
    }
    const animationRoot = visual.modelRoot.getObjectByName('RobotArmature') ?? visual.modelRoot;
    const mixer = new THREE.AnimationMixer(animationRoot);
    mixer.timeScale = ROBOT_ANIMATION_SPEED;
    const idleAction = this.robotTemplate.idleClip ? mixer.clipAction(this.robotTemplate.idleClip) : null;
    const walkingAction = this.robotTemplate.walkingClip ? mixer.clipAction(this.robotTemplate.walkingClip) : null;
    visual.mixer = mixer;
    visual.idleAction = idleAction;
    visual.walkingAction = walkingAction;
    visual.activeAction = idleAction ?? walkingAction;
    visual.activeAction?.play();
  }

  private updatePlayerAnimation(visual: PlayerVisual, player: PlayerSnapshot) {
    if (!visual.mixer) {
      return;
    }
    const currentPosition = new THREE.Vector3(player.position.x, player.position.y, player.position.z);
    const speed = visual.lastPosition
      ? currentPosition.clone().sub(visual.lastPosition).length() * Math.max(1, this.rules?.snapshot_rate ?? 30)
      : 0;
    visual.lastPosition = currentPosition;

    const nextAction = player.alive && speed > 1 ? visual.walkingAction : visual.idleAction;
    if (nextAction && visual.activeAction !== nextAction) {
      visual.activeAction?.stop();
      visual.activeAction = nextAction;
      visual.activeAction.play();
    }
    visual.mixer.update(1 / Math.max(1, this.rules?.snapshot_rate ?? 30));
  }

  private collectMaterials(root: THREE.Object3D): THREE.Material[] {
    const materials = new Set<THREE.Material>();
    root.traverse((object) => {
      if (object instanceof THREE.Mesh) {
        const meshMaterials = Array.isArray(object.material) ? object.material : [object.material];
        meshMaterials.forEach((material) => materials.add(material));
      }
    });
    return [...materials];
  }

  private playerColor(player: PlayerSnapshot): number {
    const hue = (player.id * 0.61803398875) % 1;
    return new THREE.Color().setHSL(hue, 0.62, 0.6).getHex();
  }

  private tintPlayer(visual: PlayerVisual, color: number, opacity: number) {
    visual.materials.forEach((material) => {
      if (material instanceof THREE.MeshStandardMaterial || material instanceof THREE.MeshBasicMaterial) {
        material.color.setHex(color);
        material.opacity = opacity;
      }
    });
  }

  private updateLabel(label: HTMLDivElement, player: PlayerSnapshot, revealed: boolean) {
    if (!this.rules || !player.alive) {
      this.hideLabel(label);
      return;
    }
    const head = new THREE.Vector3(player.position.x, player.position.y + this.rules.player_height + 0.55, player.position.z);
    const projected = head.clone().project(this.camera);
    if (projected.z < -1 || projected.z > 1) {
      this.hideLabel(label);
      return;
    }
    const x = (projected.x * 0.5 + 0.5) * window.innerWidth;
    const y = (-projected.y * 0.5 + 0.5) * window.innerHeight;
    label.style.display = 'block';
    label.style.transform = `translate(-50%, -100%) translate(${x.toFixed(1)}px, ${y.toFixed(1)}px)`;
    label.textContent = `${player.name}${player.is_bot ? ' [bot]' : ''}`;
    label.style.opacity = revealed ? '1' : '0';
  }

  private hideLabel(label: HTMLDivElement) {
    label.style.opacity = '0';
    label.style.display = 'none';
  }

  // The harpoon's recon X-ray: simply holding a reveal-enabled weapon reveals every
  // living enemy as a silhouette, anywhere on the map, through walls. No aim or
  // line-of-sight gate — it is a scouting tool you swap to, then swap away to commit.
  private xrayActive(): boolean {
    const def = this.rules?.weapons.find((weapon) => weapon.id === this.localWeapon);
    return def?.reveal_mode === 'xray_all';
  }

  // revealed: show the name tag. throughWall: additionally draw the X-ray silhouette.
  // With the harpoon, every enemy is revealed. With the Lance Rifle, the name tag can
  // reveal through walls only while the aim ray crosses an in-range target.
  private revealState(player: PlayerSnapshot): { revealed: boolean; throughWall: boolean } {
    const hidden = { revealed: false, throughWall: false };
    if (!this.rules || !player.alive) {
      return hidden;
    }
    if (this.xrayActive()) {
      return { revealed: true, throughWall: true };
    }
    const hw = this.rules.player_half_width + NAME_REVEAL_PADDING;
    const hd = this.rules.player_half_depth + NAME_REVEAL_PADDING;
    const box = new THREE.Box3(
      new THREE.Vector3(player.position.x - hw, player.position.y, player.position.z - hd),
      new THREE.Vector3(player.position.x + hw, player.position.y + this.rules.player_height, player.position.z + hd),
    );
    const center = box.getCenter(new THREE.Vector3());
    const distance = this.camera.position.distanceTo(center);
    const def = this.rules.weapons.find((weapon) => weapon.id === this.localWeapon);
    const maxRevealDistance =
      def?.reveal_mode === 'aim_tag_through_walls' && def.range > 0
        ? def.range
        : this.scoped
          ? NAME_REVEAL_DIST_SCOPED
          : NAME_REVEAL_DIST;
    if (distance > maxRevealDistance) {
      return hidden;
    }
    const forward = this.camera.getWorldDirection(new THREE.Vector3());
    this.raycaster.set(this.camera.position, forward);
    if (!this.raycaster.ray.intersectsBox(box)) {
      return hidden;
    }
    if (def?.reveal_mode === 'aim_tag_through_walls') {
      return { revealed: true, throughWall: false };
    }
    return { revealed: this.hasLineOfSight(center, distance), throughWall: false };
  }

  private hasLineOfSight(target: THREE.Vector3, distance: number): boolean {
    if (this.occluders.length === 0) {
      return true;
    }
    const direction = target.clone().sub(this.camera.position).normalize();
    this.raycaster.set(this.camera.position, direction);
    this.raycaster.far = distance - 0.5;
    return this.raycaster.intersectObjects(this.occluders, false).length === 0;
  }

  private removePlayer(id: PlayerId) {
    const visual = this.playerVisuals.get(id);
    if (!visual) {
      return;
    }
    this.playersGroup.remove(visual.group);
    this.disposeObject(visual.group);
    visual.materials.forEach((material) => material.dispose());
    visual.label.remove();
    this.playerVisuals.delete(id);
  }

  private updateShots(shots: ShotSnapshot[], localPlayerId: PlayerId | undefined, serverNow: number) {
    const seen = new Set<number>();
    shots.forEach((shot) => {
      seen.add(shot.shot_id);
      const visual = this.ensureShot(shot, shot.shooter === localPlayerId);
      const positions = visual.lineGeometry.getAttribute('position') as THREE.BufferAttribute;
      positions.setXYZ(0, shot.origin.x, shot.origin.y, shot.origin.z);
      positions.setXYZ(1, shot.position.x, shot.position.y, shot.position.z);
      positions.needsUpdate = true;
      visual.lineGeometry.computeBoundingSphere();
      visual.group.position.set(0, 0, 0);
      const orb = visual.group.children[1];
      orb.position.set(shot.position.x, shot.position.y, shot.position.z);

      const age = Math.max(0, serverNow - shot.fired_at);
      const life = 1 - Math.min(1, age / Math.max(0.1, shot.max_age));
      visual.lineMaterial.opacity = 0.2 + life * 0.55;
      visual.orbMaterial.opacity = 0.35 + life * 0.55;
    });

    [...this.shotVisuals.keys()].forEach((id) => {
      if (!seen.has(id)) {
        this.removeShot(id);
      }
    });
  }

  private ensureShot(shot: ShotSnapshot, local: boolean): ShotVisual {
    const existing = this.shotVisuals.get(shot.shot_id);
    if (existing) {
      return existing;
    }
    const group = new THREE.Group();
    const lineGeometry = new THREE.BufferGeometry();
    lineGeometry.setAttribute('position', new THREE.BufferAttribute(new Float32Array(6), 3));
    const lineMaterial = new THREE.LineBasicMaterial({
      color: local ? 0xe9fdff : 0xffd979,
      transparent: true,
      opacity: 0.75,
    });
    const line = new THREE.Line(lineGeometry, lineMaterial);
    group.add(line);

    const orbMaterial = new THREE.MeshBasicMaterial({
      color: local ? 0xe9fdff : 0xffc85a,
      transparent: true,
      opacity: 0.85,
    });
    const orb = new THREE.Mesh(new THREE.SphereGeometry(0.22, 10, 10), orbMaterial);
    group.add(orb);
    this.shotsGroup.add(group);

    const visual = { group, lineGeometry, lineMaterial, orbMaterial };
    this.shotVisuals.set(shot.shot_id, visual);
    return visual;
  }

  private removeShot(id: number) {
    const visual = this.shotVisuals.get(id);
    if (!visual) {
      return;
    }
    this.shotsGroup.remove(visual.group);
    visual.lineGeometry.dispose();
    visual.lineMaterial.dispose();
    visual.orbMaterial.dispose();
    const orb = visual.group.children[1];
    if (orb instanceof THREE.Mesh) {
      orb.geometry.dispose();
    }
    this.shotVisuals.delete(id);
  }

  private updateEffects(serverNow: number) {
    const localNow = performance.now() / 1000;
    for (let index = this.impacts.length - 1; index >= 0; index -= 1) {
      const impact = this.impacts[index];
      const age = localNow - impact.bornAt;
      const alpha = Math.max(0, 1 - age / impact.duration);
      impact.material.opacity = alpha;
      impact.mesh.scale.setScalar(1 + (1 - alpha) * 4);
      if (alpha <= 0) {
        this.effectsGroup.remove(impact.mesh);
        impact.mesh.geometry.dispose();
        impact.material.dispose();
        this.impacts.splice(index, 1);
      }
    }

    for (let index = this.flashes.length - 1; index >= 0; index -= 1) {
      const flash = this.flashes[index];
      const alpha = Math.max(0, 1 - (localNow - flash.bornAt) / flash.duration);
      flash.material.opacity = alpha;
      if (alpha <= 0) {
        this.effectsGroup.remove(flash.line);
        flash.line.geometry.dispose();
        flash.material.dispose();
        this.flashes.splice(index, 1);
      }
    }

    for (let index = this.beams.length - 1; index >= 0; index -= 1) {
      const beam = this.beams[index];
      const alpha = Math.max(0, 1 - (localNow - beam.bornAt) / beam.duration);
      beam.material.opacity = alpha * 0.45;
      beam.coreMaterial.opacity = alpha * 0.95;
      if (alpha <= 0) {
        this.effectsGroup.remove(beam.mesh, beam.core);
        beam.mesh.geometry.dispose();
        beam.core.geometry.dispose();
        beam.material.dispose();
        beam.coreMaterial.dispose();
        this.beams.splice(index, 1);
      }
    }

    for (let index = this.localBeams.length - 1; index >= 0; index -= 1) {
      const beam = this.localBeams[index];
      const alpha = Math.max(0, 1 - (localNow - beam.bornAt) / beam.duration);
      beam.material.opacity = alpha * 0.55;
      beam.coreMaterial.opacity = alpha * 0.98;
      if (alpha <= 0) {
        this.camera.remove(beam.root);
        beam.mesh.geometry.dispose();
        beam.core.geometry.dispose();
        beam.material.dispose();
        beam.coreMaterial.dispose();
        this.localBeams.splice(index, 1);
      }
    }

    for (let index = this.explosions.length - 1; index >= 0; index -= 1) {
      const explosion = this.explosions[index];
      const life = (localNow - explosion.bornAt) / explosion.duration;
      const alpha = Math.max(0, 1 - life);
      explosion.material.opacity = alpha * 0.5;
      explosion.mesh.scale.setScalar(0.45 + Math.min(1, life) * 0.55);
      if (alpha <= 0) {
        this.effectsGroup.remove(explosion.mesh);
        explosion.mesh.geometry.dispose();
        explosion.material.dispose();
        this.explosions.splice(index, 1);
      }
    }

    if (!Number.isFinite(serverNow)) {
      this.scene.background = new THREE.Color(this.palette.sky);
    }
  }

  private clearGroup(group: THREE.Group) {
    while (group.children.length > 0) {
      const child = group.children.pop();
      if (child) {
        this.disposeObject(child);
      }
    }
  }

  private disposeObject(object: THREE.Object3D) {
    object.traverse((child) => {
      if (child instanceof THREE.Mesh || child instanceof THREE.LineSegments || child instanceof THREE.Line) {
        child.geometry.dispose();
      }
    });
  }

  private resize = () => {
    this.camera.aspect = window.innerWidth / window.innerHeight;
    this.camera.updateProjectionMatrix();
    this.renderer.setSize(window.innerWidth, window.innerHeight);
  };
}

const cloneMaterial = (material: THREE.Material | THREE.Material[]): THREE.Material | THREE.Material[] =>
  Array.isArray(material) ? material.map((item) => item.clone()) : material.clone();
