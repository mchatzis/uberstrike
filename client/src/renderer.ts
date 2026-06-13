import * as THREE from 'three';
import { GLTFLoader } from 'three/examples/jsm/loaders/GLTFLoader.js';
import type { Arena, PlayerId, PlayerSnapshot, Rules, ShotSnapshot, Vec3 } from './protocol';
import type { PredictionState } from './movement';
import { aabbCenter, aabbSize, directionFromAngles } from './vector';

interface PlayerVisual {
  group: THREE.Group;
  modelRoot: THREE.Group;
  modelKind: 'robot' | 'fallback';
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

const LASER_COLOR = 0xb44cff;

interface RobotTemplate {
  scene: THREE.Group;
  idleClip: THREE.AnimationClip | null;
  walkingClip: THREE.AnimationClip | null;
}

const ROBOT_ANIMATION_SPEED = 0.45;

export interface RenderFrame {
  local: PredictionState | null;
  players: PlayerSnapshot[];
  shots: ShotSnapshot[];
  localPlayerId: PlayerId | undefined;
  serverNow: number;
  scoped: boolean;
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
  private readonly playerVisuals = new Map<PlayerId, PlayerVisual>();
  private readonly shotVisuals = new Map<number, ShotVisual>();
  private readonly impacts: ImpactVisual[] = [];
  private readonly flashes: FlashVisual[] = [];
  private readonly beams: BeamVisual[] = [];
  private readonly labelLayer: HTMLElement;
  private robotTemplate: RobotTemplate | null = null;
  private arenaFog: Arena['fog'] | null = null;
  private rules: Rules | undefined;

  constructor(container: HTMLElement, labelLayer: HTMLElement) {
    this.labelLayer = labelLayer;
    this.domElement = this.renderer.domElement;
    this.renderer.setPixelRatio(Math.min(window.devicePixelRatio, 2));
    this.renderer.setSize(window.innerWidth, window.innerHeight);
    this.renderer.outputColorSpace = THREE.SRGBColorSpace;
    this.renderer.shadowMap.enabled = true;
    container.appendChild(this.domElement);

    this.scene.background = new THREE.Color(0xb8bec2);
    this.scene.fog = new THREE.Fog(0xb8bec2, 35, 150);
    this.scene.add(this.arenaGroup, this.playersGroup, this.shotsGroup, this.effectsGroup);

    const hemi = new THREE.HemisphereLight(0xe8f0ff, 0x34383b, 2.4);
    this.scene.add(hemi);

    const sun = new THREE.DirectionalLight(0xffffff, 2.2);
    sun.position.set(-40, 90, -30);
    sun.castShadow = true;
    sun.shadow.mapSize.set(1024, 1024);
    this.scene.add(sun);

    this.camera.position.set(0, 28, -55);
    this.camera.lookAt(0, 10, 0);
    this.loadRobotTemplate();
    window.addEventListener('resize', this.resize);
  }

  setArena(arena: Arena, rules: Rules) {
    this.rules = rules;
    this.arenaFog = arena.fog;
    this.clearGroup(this.arenaGroup);
    this.scene.fog = new THREE.Fog(0xb8bec2, arena.fog.near, arena.fog.far);

    const boundsCenter = aabbCenter(arena.bounds);
    const boundsSize = aabbSize(arena.bounds);
    const floorGeometry = new THREE.PlaneGeometry(boundsSize.x, boundsSize.z, 24, 24);
    floorGeometry.rotateX(-Math.PI / 2);
    const floorMaterial = new THREE.MeshStandardMaterial({
      color: 0x8c9699,
      roughness: 0.86,
      metalness: 0.02,
    });
    const floor = new THREE.Mesh(floorGeometry, floorMaterial);
    floor.receiveShadow = true;
    floor.position.set(boundsCenter.x, arena.bounds.min.y, boundsCenter.z);
    this.arenaGroup.add(floor);

    const boundsHelper = new THREE.Box3Helper(
      new THREE.Box3(
        new THREE.Vector3(arena.bounds.min.x, arena.bounds.min.y, arena.bounds.min.z),
        new THREE.Vector3(arena.bounds.max.x, arena.bounds.max.y, arena.bounds.max.z),
      ),
      0x40515a,
    );
    this.arenaGroup.add(boundsHelper);

    const obstaclePalette = [0x5d666b, 0x747d82, 0x4f5a5f, 0x69767a, 0x566066];
    arena.obstacles.forEach((box, index) => {
      const size = aabbSize(box);
      const center = aabbCenter(box);
      const material = new THREE.MeshStandardMaterial({
        color: obstaclePalette[index % obstaclePalette.length],
        roughness: 0.72,
        metalness: 0.08,
      });
      const mesh = new THREE.Mesh(new THREE.BoxGeometry(size.x, size.y, size.z), material);
      mesh.position.set(center.x, center.y, center.z);
      mesh.castShadow = true;
      mesh.receiveShadow = true;
      this.arenaGroup.add(mesh);

      const edges = new THREE.LineSegments(
        new THREE.EdgesGeometry(mesh.geometry),
        new THREE.LineBasicMaterial({ color: 0xc5d0d3, transparent: true, opacity: 0.25 }),
      );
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

  }

  update(frame: RenderFrame) {
    this.updateCamera(frame.local, frame.scoped);
    this.updatePlayers(frame.players, frame.localPlayerId);
    this.updateShots(frame.shots, frame.localPlayerId, frame.serverNow);
    this.updateEffects(frame.serverNow);
    this.renderer.render(this.scene, this.camera);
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

  addLaserBeam(origin: Vec3, end: Vec3) {
    const start = new THREE.Vector3(origin.x, origin.y, origin.z);
    const finish = new THREE.Vector3(end.x, end.y, end.z);
    const delta = finish.clone().sub(start);
    const length = delta.length();
    if (length < 0.001) {
      return;
    }
    const orientation = new THREE.Quaternion().setFromUnitVectors(
      new THREE.Vector3(0, 1, 0),
      delta.clone().normalize(),
    );
    const midpoint = start.clone().addScaledVector(delta, 0.5);

    const material = new THREE.MeshBasicMaterial({
      color: LASER_COLOR,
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
    this.beams.push({ mesh: glow, core, material, coreMaterial, bornAt: performance.now() / 1000, duration: 0.26 });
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

      const botTint = player.is_bot ? 0xffb44b : 0xaed7ff;
      this.tintPlayer(visual, player.health < 45 ? 0xff786b : botTint, player.alive ? 1 : 0.2);
      this.updateLabel(visual.label, player);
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

    this.playersGroup.add(group);

    const label = document.createElement('div');
    label.className = 'name-label';
    this.labelLayer.appendChild(label);

    const visual = {
      group,
      modelRoot: model.root,
      modelKind: model.kind,
      materials: this.collectMaterials(model.root),
      mixer: null,
      idleAction: null,
      walkingAction: null,
      activeAction: null,
      lastPosition: null,
      label,
    };
    this.configurePlayerAnimation(visual);
    this.tintPlayer(visual, player.is_bot ? 0xffb44b : 0xaed7ff, 1);
    this.playerVisuals.set(player.id, visual);
    return visual;
  }

  private loadRobotTemplate() {
    const loader = new GLTFLoader();
    loader.load(
      '/three/models/RobotExpressive.glb',
      (gltf) => {
        this.robotTemplate = {
          scene: gltf.scene,
          idleClip: gltf.animations.find((clip) => clip.name === 'Idle') ?? null,
          walkingClip: gltf.animations.find((clip) => clip.name === 'Walking') ?? null,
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

  private createRobotModel(): THREE.Group {
    const model = this.robotTemplate?.scene.clone(true) ?? new THREE.Group();
    model.scale.setScalar(1);
    model.traverse((object) => {
      if (object instanceof THREE.Mesh) {
        object.castShadow = true;
        object.receiveShadow = true;
        object.geometry = object.geometry.clone();
        object.material = cloneMaterial(object.material);
      }
    });
    return model;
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

    const barrel = new THREE.Mesh(
      new THREE.CylinderGeometry(0.06, 0.08, 1.8, 8),
      new THREE.MeshBasicMaterial({ color: 0x1f2528 }),
    );
    barrel.rotation.x = Math.PI / 2;
    barrel.position.set(0, height * 0.73, halfWidth + 0.8);
    group.add(barrel);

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
    this.tintPlayer(visual, player.is_bot ? 0xffb44b : 0xaed7ff, player.alive ? 1 : 0.2);
  }

  private configurePlayerAnimation(visual: PlayerVisual) {
    if (visual.modelKind !== 'robot' || !this.robotTemplate) {
      return;
    }
    const mixer = new THREE.AnimationMixer(visual.modelRoot);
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

  private tintPlayer(visual: PlayerVisual, color: number, opacity: number) {
    visual.materials.forEach((material) => {
      if (material instanceof THREE.MeshStandardMaterial || material instanceof THREE.MeshBasicMaterial) {
        material.color.setHex(color);
        material.opacity = opacity;
      }
    });
  }

  private updateLabel(label: HTMLDivElement, player: PlayerSnapshot) {
    if (!this.rules || !player.alive) {
      label.style.display = 'none';
      return;
    }
    const world = new THREE.Vector3(player.position.x, player.position.y + this.rules.player_height + 0.55, player.position.z);
    const projected = world.clone().project(this.camera);
    if (projected.z < -1 || projected.z > 1) {
      label.style.display = 'none';
      return;
    }
    const x = (projected.x * 0.5 + 0.5) * window.innerWidth;
    const y = (-projected.y * 0.5 + 0.5) * window.innerHeight;
    label.style.display = 'block';
    label.style.transform = `translate(-50%, -100%) translate(${x.toFixed(1)}px, ${y.toFixed(1)}px)`;
    label.textContent = `${player.name}${player.is_bot ? ' [bot]' : ''} · ${Math.max(0, player.health)}`;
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

    if (!Number.isFinite(serverNow)) {
      this.scene.background = new THREE.Color(0xb8bec2);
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
