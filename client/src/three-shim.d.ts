declare module 'three' {
  export const SRGBColorSpace: string;
  export const DoubleSide: number;

  export class Color {
    constructor(value?: number | string);
    setHex(value: number): this;
  }

  export class Vector3 {
    x: number;
    y: number;
    z: number;
    constructor(x?: number, y?: number, z?: number);
    set(x: number, y: number, z: number): this;
    copy(v: Vector3): this;
    clone(): Vector3;
    add(v: Vector3): this;
    sub(v: Vector3): this;
    length(): number;
    normalize(): this;
    multiplyScalar(scalar: number): this;
    project(camera: PerspectiveCamera): this;
  }

  export class Quaternion {
    setFromUnitVectors(from: Vector3, to: Vector3): this;
  }

  export class Object3D {
    position: Vector3;
    quaternion: Quaternion;
    rotation: { x: number; y: number; z: number };
    scale: { setScalar(value: number): void };
    visible: boolean;
    children: Object3D[];
    add(...objects: Object3D[]): this;
    remove(...objects: Object3D[]): this;
    clone(recursive?: boolean): this;
    traverse(callback: (object: Object3D) => void): void;
  }

  export class Scene extends Object3D {
    background: Color;
    fog: Fog | undefined;
  }

  export class PerspectiveCamera extends Object3D {
    aspect: number;
    fov: number;
    constructor(fov?: number, aspect?: number, near?: number, far?: number);
    lookAt(x: number, y: number, z: number): void;
    updateProjectionMatrix(): void;
  }

  export class WebGLRenderer {
    domElement: HTMLCanvasElement;
    outputColorSpace: string;
    shadowMap: { enabled: boolean };
    constructor(options?: Record<string, unknown>);
    setPixelRatio(value: number): void;
    setSize(width: number, height: number): void;
    render(scene: Scene, camera: PerspectiveCamera): void;
  }

  export class Fog {
    near: number;
    far: number;
    constructor(color: number, near?: number, far?: number);
  }

  export class HemisphereLight extends Object3D {
    constructor(skyColor?: number, groundColor?: number, intensity?: number);
  }

  export class DirectionalLight extends Object3D {
    castShadow: boolean;
    shadow: { mapSize: { set(width: number, height: number): void } };
    constructor(color?: number, intensity?: number);
  }

  export class Box3 {
    constructor(min?: Vector3, max?: Vector3);
  }

  export class Material {
    clone(): this;
    dispose(): void;
  }

  export class MeshBasicMaterial extends Material {
    opacity: number;
    color: Color;
    constructor(options?: Record<string, unknown>);
  }

  export class MeshStandardMaterial extends Material {
    opacity: number;
    color: Color;
    constructor(options?: Record<string, unknown>);
  }

  export class LineBasicMaterial extends Material {
    opacity: number;
    constructor(options?: Record<string, unknown>);
  }

  export class BufferAttribute {
    needsUpdate: boolean;
    constructor(array: Float32Array, itemSize: number);
    setXYZ(index: number, x: number, y: number, z: number): this;
  }

  export class BufferGeometry {
    clone(): this;
    dispose(): void;
    setAttribute(name: string, attribute: BufferAttribute): this;
    getAttribute(name: string): BufferAttribute;
    setFromPoints(points: Vector3[]): this;
    computeBoundingSphere(): void;
  }

  export class PlaneGeometry extends BufferGeometry {
    constructor(width?: number, height?: number, widthSegments?: number, heightSegments?: number);
    rotateX(angle: number): this;
  }

  export class BoxGeometry extends BufferGeometry {
    constructor(width?: number, height?: number, depth?: number);
  }

  export class EdgesGeometry extends BufferGeometry {
    constructor(geometry: BufferGeometry);
  }

  export class RingGeometry extends BufferGeometry {
    constructor(innerRadius?: number, outerRadius?: number, thetaSegments?: number);
  }

  export class IcosahedronGeometry extends BufferGeometry {
    constructor(radius?: number, detail?: number);
  }

  export class CapsuleGeometry extends BufferGeometry {
    constructor(radius?: number, length?: number, capSegments?: number, radialSegments?: number);
  }

  export class CylinderGeometry extends BufferGeometry {
    constructor(radiusTop?: number, radiusBottom?: number, height?: number, radialSegments?: number);
  }

  export class SphereGeometry extends BufferGeometry {
    constructor(radius?: number, widthSegments?: number, heightSegments?: number);
  }

  export class Mesh extends Object3D {
    geometry: BufferGeometry;
    material: Material | Material[];
    castShadow: boolean;
    receiveShadow: boolean;
    constructor(geometry?: BufferGeometry, material?: Material | Material[]);
  }

  export class Line extends Object3D {
    geometry: BufferGeometry;
    material: Material;
    constructor(geometry?: BufferGeometry, material?: Material);
  }

  export class LineSegments extends Line {}

  export class Group extends Object3D {}

  export class GridHelper extends Object3D {
    constructor(size?: number, divisions?: number, color1?: number, color2?: number);
  }

  export class Box3Helper extends Object3D {
    constructor(box: Box3, color?: number);
  }

  export class AnimationClip {
    name: string;
  }

  export class AnimationAction {
    play(): this;
    stop(): this;
  }

  export class AnimationMixer {
    timeScale: number;
    constructor(root: Object3D);
    clipAction(clip: AnimationClip): AnimationAction;
    update(deltaTime: number): void;
  }
}

declare module 'three/examples/jsm/loaders/GLTFLoader.js' {
  import { AnimationClip, Group } from 'three';

  export interface GLTF {
    scene: Group;
    animations: AnimationClip[];
  }

  export class GLTFLoader {
    load(
      url: string,
      onLoad: (gltf: GLTF) => void,
      onProgress?: (event: ProgressEvent) => void,
      onError?: (event: unknown) => void,
    ): void;
  }
}
