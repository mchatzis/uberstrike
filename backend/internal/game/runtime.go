package game

import (
	"context"
	"time"
)

const recentEventLimit = 200

type Runtime struct {
	commands chan runtimeCommand
	done     chan struct{}
	arena    Arena
}

type runtimeCommand struct {
	kind runtimeCommandKind

	name     string
	avatarID AvatarID
	id       PlayerID
	reason   LeaveReason
	input    PlayerInput
	fireTime float64
	text     string
	streamID uint64
	stream   chan StreamMessage

	reply chan runtimeReply
}

type runtimeCommandKind int

const (
	commandJoin runtimeCommandKind = iota
	commandLeave
	commandInput
	commandShoot
	commandBeginCharge
	commandReleaseCharge
	commandCancelCharge
	commandChat
	commandSnapshot
	commandPlayer
	commandReset
	commandEvents
	commandSubscribe
	commandUnsubscribe
	commandStats
	commandTime
)

type runtimeReply struct {
	playerID   PlayerID
	join       JoinOutcome
	shotID     ShotID
	shoot      ShootOutcome
	input      InputOutcome
	ok         bool
	snapshot   Snapshot
	player     PlayerSnapshot
	events     []Event
	streamID   uint64
	stream     chan StreamMessage
	stats      RuntimeStats
	serverTime float64
}

func StartRuntime(ctx context.Context, room *Room) *Runtime {
	rt := &Runtime{
		commands: make(chan runtimeCommand, 256),
		done:     make(chan struct{}),
		arena:    room.Arena,
	}
	go rt.run(ctx, room)
	return rt
}

func (rt *Runtime) Arena() Arena {
	return rt.arena
}

func (rt *Runtime) Join(ctx context.Context, name string) (PlayerID, Snapshot, bool) {
	return rt.JoinWithAvatar(ctx, name, "")
}

func (rt *Runtime) JoinWithAvatar(ctx context.Context, name string, avatarID AvatarID) (PlayerID, Snapshot, bool) {
	outcome, snapshot, ok := rt.JoinDetailed(ctx, name, avatarID)
	return outcome.PlayerID, snapshot, ok && outcome.Accepted
}

func (rt *Runtime) JoinDetailed(ctx context.Context, name string, avatarID AvatarID) (JoinOutcome, Snapshot, bool) {
	reply, ok := rt.call(ctx, runtimeCommand{kind: commandJoin, name: name, avatarID: avatarID})
	return reply.join, reply.snapshot, ok && reply.ok
}

func (rt *Runtime) Leave(ctx context.Context, id PlayerID) bool {
	return rt.LeaveWithReason(ctx, id, LeaveReasonLeft)
}

func (rt *Runtime) LeaveWithReason(ctx context.Context, id PlayerID, reason LeaveReason) bool {
	reply, ok := rt.call(ctx, runtimeCommand{kind: commandLeave, id: id, reason: reason})
	return ok && reply.ok
}

func (rt *Runtime) SetInput(ctx context.Context, id PlayerID, input PlayerInput) bool {
	outcome, ok := rt.SetInputDetailed(ctx, id, input)
	return ok && outcome.Accepted
}

func (rt *Runtime) SetInputDetailed(ctx context.Context, id PlayerID, input PlayerInput) (InputOutcome, bool) {
	reply, ok := rt.call(ctx, runtimeCommand{kind: commandInput, id: id, input: input})
	return reply.input, ok && reply.ok
}

func (rt *Runtime) Shoot(ctx context.Context, id PlayerID, estimatedFireTime float64) (ShotID, bool) {
	outcome, ok := rt.ShootDetailed(ctx, id, estimatedFireTime)
	return outcome.ShotID, ok && outcome.Accepted
}

func (rt *Runtime) ShootDetailed(ctx context.Context, id PlayerID, estimatedFireTime float64) (ShootOutcome, bool) {
	reply, ok := rt.call(ctx, runtimeCommand{kind: commandShoot, id: id, fireTime: estimatedFireTime})
	return reply.shoot, ok && reply.ok
}

func (rt *Runtime) BeginCharge(ctx context.Context, id PlayerID) (ShootOutcome, bool) {
	reply, ok := rt.call(ctx, runtimeCommand{kind: commandBeginCharge, id: id})
	return reply.shoot, ok && reply.ok
}

func (rt *Runtime) ReleaseCharge(ctx context.Context, id PlayerID, estimatedFireTime float64) (ShootOutcome, bool) {
	reply, ok := rt.call(ctx, runtimeCommand{kind: commandReleaseCharge, id: id, fireTime: estimatedFireTime})
	return reply.shoot, ok && reply.ok
}

func (rt *Runtime) CancelCharge(ctx context.Context, id PlayerID) (ShootOutcome, bool) {
	reply, ok := rt.call(ctx, runtimeCommand{kind: commandCancelCharge, id: id})
	return reply.shoot, ok && reply.ok
}

func (rt *Runtime) Chat(ctx context.Context, id PlayerID, text string) bool {
	reply, ok := rt.call(ctx, runtimeCommand{kind: commandChat, id: id, text: text})
	return ok && reply.ok
}

func (rt *Runtime) Snapshot(ctx context.Context) (Snapshot, bool) {
	reply, ok := rt.call(ctx, runtimeCommand{kind: commandSnapshot})
	return reply.snapshot, ok
}

func (rt *Runtime) Player(ctx context.Context, id PlayerID) (PlayerSnapshot, bool) {
	reply, ok := rt.call(ctx, runtimeCommand{kind: commandPlayer, id: id})
	return reply.player, ok && reply.ok
}

func (rt *Runtime) ResetMatch(ctx context.Context) (Snapshot, bool) {
	reply, ok := rt.call(ctx, runtimeCommand{kind: commandReset})
	return reply.snapshot, ok && reply.ok
}

func (rt *Runtime) RecentEvents(ctx context.Context) ([]Event, bool) {
	reply, ok := rt.call(ctx, runtimeCommand{kind: commandEvents})
	return reply.events, ok
}

func (rt *Runtime) Stats(ctx context.Context) (RuntimeStats, bool) {
	reply, ok := rt.call(ctx, runtimeCommand{kind: commandStats})
	return reply.stats, ok
}

func (rt *Runtime) ServerTime(ctx context.Context) float64 {
	reply, ok := rt.call(ctx, runtimeCommand{kind: commandTime})
	if !ok {
		return 0
	}
	return reply.serverTime
}

func (rt *Runtime) Subscribe(ctx context.Context) (uint64, <-chan StreamMessage, bool) {
	reply, ok := rt.call(ctx, runtimeCommand{kind: commandSubscribe})
	return reply.streamID, reply.stream, ok && reply.ok
}

func (rt *Runtime) Unsubscribe(ctx context.Context, streamID uint64) bool {
	reply, ok := rt.call(ctx, runtimeCommand{kind: commandUnsubscribe, streamID: streamID})
	return ok && reply.ok
}

func (rt *Runtime) Done() <-chan struct{} {
	return rt.done
}

func (rt *Runtime) call(ctx context.Context, command runtimeCommand) (runtimeReply, bool) {
	command.reply = make(chan runtimeReply, 1)
	select {
	case rt.commands <- command:
	case <-ctx.Done():
		return runtimeReply{}, false
	case <-rt.done:
		return runtimeReply{}, false
	}

	select {
	case reply := <-command.reply:
		return reply, true
	case <-ctx.Done():
		return runtimeReply{}, false
	case <-rt.done:
		return runtimeReply{}, false
	}
}

func (rt *Runtime) run(ctx context.Context, room *Room) {
	defer close(rt.done)

	ticker := time.NewTicker(time.Second / TickRate)
	defer ticker.Stop()

	subscribers := make(map[uint64]chan StreamMessage)
	var nextSubscriber uint64 = 1
	var snapshotElapsed float64
	var stats RuntimeStats
	recentEvents := make([]Event, 0, recentEventLimit)
	last := time.Now()
	for {
		select {
		case <-ctx.Done():
			for _, subscriber := range subscribers {
				close(subscriber)
			}
			return
		case command := <-rt.commands:
			nextSubscriber = rt.handle(room, command, subscribers, nextSubscriber, &stats, recentEvents)
			if command.kind == commandReset {
				recentEvents = recentEvents[:0]
			}
			recentEvents = rt.publishEvents(room, subscribers, &stats, recentEvents)
		case now := <-ticker.C:
			dt := now.Sub(last).Seconds()
			last = now
			if dt > 0.1 {
				dt = 0.1
			}
			tickStart := time.Now()
			room.Step(dt)
			stats.Ticks++
			stats.LastTickSeconds = time.Since(tickStart).Seconds()
			if stats.LastTickSeconds > stats.MaxTickSeconds {
				stats.MaxTickSeconds = stats.LastTickSeconds
			}
			snapshotElapsed += dt
			recentEvents = rt.publishEvents(room, subscribers, &stats, recentEvents)
			if snapshotElapsed >= 1.0/float64(SnapshotRate) {
				snapshotElapsed = 0
				rt.publishSnapshot(room, subscribers, &stats)
			}
			nextSubscriber, recentEvents = rt.drainQueued(room, subscribers, nextSubscriber, &stats, recentEvents)
		}
	}
}

func (rt *Runtime) drainQueued(room *Room, subscribers map[uint64]chan StreamMessage, nextSubscriber uint64, stats *RuntimeStats, recentEvents []Event) (uint64, []Event) {
	for {
		select {
		case command := <-rt.commands:
			nextSubscriber = rt.handle(room, command, subscribers, nextSubscriber, stats, recentEvents)
			if command.kind == commandReset {
				recentEvents = recentEvents[:0]
			}
			recentEvents = rt.publishEvents(room, subscribers, stats, recentEvents)
		default:
			return nextSubscriber, recentEvents
		}
	}
}

func (rt *Runtime) handle(room *Room, command runtimeCommand, subscribers map[uint64]chan StreamMessage, nextSubscriber uint64, stats *RuntimeStats, recentEvents []Event) uint64 {
	reply := runtimeReply{ok: true}
	stats.CommandsHandled++
	switch command.kind {
	case commandJoin:
		reply.join = room.JoinDetailed(command.name, command.avatarID)
		reply.playerID = reply.join.PlayerID
		if reply.join.Accepted {
			reply.snapshot = room.Snapshot()
		}
	case commandLeave:
		reply.ok = room.LeaveWithReason(command.id, command.reason)
	case commandInput:
		reply.input = room.SetInputDetailed(command.id, command.input)
	case commandShoot:
		reply.shoot = room.ShootDetailed(command.id, command.fireTime)
		reply.shotID = reply.shoot.ShotID
	case commandBeginCharge:
		reply.shoot = room.BeginCharge(command.id)
		reply.shotID = reply.shoot.ShotID
	case commandReleaseCharge:
		reply.shoot = room.ReleaseCharge(command.id, command.fireTime)
		reply.shotID = reply.shoot.ShotID
	case commandCancelCharge:
		reply.shoot = room.CancelCharge(command.id)
		reply.shotID = reply.shoot.ShotID
	case commandChat:
		reply.ok = room.Chat(command.id, command.text)
	case commandSnapshot:
		reply.snapshot = room.Snapshot()
	case commandPlayer:
		reply.player, reply.ok = room.Player(command.id)
	case commandReset:
		reply.snapshot = room.ResetMatch()
	case commandEvents:
		reply.events = cloneEvents(recentEvents)
	case commandSubscribe:
		stream := make(chan StreamMessage, 64)
		reply.streamID = nextSubscriber
		reply.stream = stream
		subscribers[nextSubscriber] = stream
		nextSubscriber++
	case commandUnsubscribe:
		if stream := subscribers[command.streamID]; stream != nil {
			delete(subscribers, command.streamID)
			close(stream)
		}
	case commandStats:
		stats.Room = room.Stats()
		stats.Subscribers = len(subscribers)
		stats.CommandQueue = len(rt.commands)
		stats.RecentEvents = len(recentEvents)
		stats.DroppedStreamMessages = stats.DroppedSnapshotMessages + stats.DroppedEventMessages
		reply.stats = *stats
	case commandTime:
		reply.serverTime = room.Time
	}
	command.reply <- reply
	return nextSubscriber
}

func (rt *Runtime) publishEvents(room *Room, subscribers map[uint64]chan StreamMessage, stats *RuntimeStats, recentEvents []Event) []Event {
	events := room.DrainEvents()
	if len(events) == 0 {
		return recentEvents
	}
	message := StreamMessage{Type: "events", Events: events}
	stats.EventBatchesPublished++
	stats.EventsPublished += uint64(len(events))
	recentEvents = appendRecentEvents(recentEvents, events)
	for _, subscriber := range subscribers {
		select {
		case subscriber <- message:
		default:
			stats.DroppedEventMessages++
		}
	}
	return recentEvents
}

func appendRecentEvents(recentEvents []Event, events []Event) []Event {
	recentEvents = append(recentEvents, events...)
	if len(recentEvents) > recentEventLimit {
		recentEvents = recentEvents[len(recentEvents)-recentEventLimit:]
	}
	return recentEvents
}

func cloneEvents(events []Event) []Event {
	out := make([]Event, len(events))
	copy(out, events)
	return out
}

func (rt *Runtime) publishSnapshot(room *Room, subscribers map[uint64]chan StreamMessage, stats *RuntimeStats) {
	message := StreamMessage{Type: "snapshot", Snapshot: room.Snapshot()}
	stats.SnapshotsPublished++
	for _, subscriber := range subscribers {
		select {
		case subscriber <- message:
		default:
			stats.DroppedSnapshotMessages++
		}
	}
}
