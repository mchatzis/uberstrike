import type { PlayerId, PlayerSnapshot, Snapshot } from './protocol';
import { cloneVec3, lerp, lerpAngle, lerpVec3 } from './vector';

interface TimedSnapshot {
  snapshot: Snapshot;
  receivedAt: number;
}

export class SnapshotStore {
  private snapshots: TimedSnapshot[] = [];

  add(snapshot: Snapshot, receivedAt: number) {
    this.snapshots.push({ snapshot, receivedAt });
    if (this.snapshots.length > 90) {
      this.snapshots.splice(0, this.snapshots.length - 90);
    }
  }

  reset(snapshot?: Snapshot, receivedAt = performance.now() / 1000) {
    this.snapshots = [];
    if (snapshot) {
      this.add(snapshot, receivedAt);
    }
  }

  latest(): Snapshot | undefined {
    return this.snapshots.at(-1)?.snapshot;
  }

  latestReceivedAt(): number {
    return this.snapshots.at(-1)?.receivedAt ?? 0;
  }

  localPlayer(playerId: PlayerId | undefined): PlayerSnapshot | undefined {
    if (!playerId) {
      return undefined;
    }
    return this.latest()?.players.find((player) => player.id === playerId);
  }

  interpolatedPlayers(renderTime: number): PlayerSnapshot[] {
    const latest = this.latest();
    if (!latest) {
      return [];
    }

    let older = this.snapshots[0]?.snapshot;
    let newer = latest;
    for (let index = 0; index < this.snapshots.length; index += 1) {
      const current = this.snapshots[index].snapshot;
      if (current.time <= renderTime) {
        older = current;
      }
      if (current.time >= renderTime) {
        newer = current;
        break;
      }
    }

    if (!older || older.time === newer.time) {
      return latest.players.map(clonePlayer);
    }

    const alpha = Math.max(0, Math.min(1, (renderTime - older.time) / (newer.time - older.time)));
    return newer.players.map((nextPlayer) => {
      const prevPlayer = older.players.find((player) => player.id === nextPlayer.id);
      if (!prevPlayer) {
        return clonePlayer(nextPlayer);
      }
      return interpolatePlayer(prevPlayer, nextPlayer, alpha);
    });
  }
}

const clonePlayer = (player: PlayerSnapshot): PlayerSnapshot => ({
  ...player,
  position: cloneVec3(player.position),
  velocity: cloneVec3(player.velocity),
});

const interpolatePlayer = (from: PlayerSnapshot, to: PlayerSnapshot, alpha: number): PlayerSnapshot => ({
  ...to,
  position: lerpVec3(from.position, to.position, alpha),
  velocity: lerpVec3(from.velocity, to.velocity, alpha),
  yaw: lerpAngle(from.yaw, to.yaw, alpha),
  pitch: lerp(from.pitch, to.pitch, alpha),
});
