package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"time"

	"shoot-backend/internal/game"
)

func main() {
	playerCount := flag.Int("players", 6, "number of fake human players")
	duration := flag.Duration("duration", 5*time.Second, "simulation duration")
	shootEvery := flag.Duration("shoot-every", 900*time.Millisecond, "shoot interval per player")
	flag.Parse()

	if *playerCount < 1 {
		log.Fatal("players must be at least 1")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	runtime := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	players := make([]game.PlayerID, 0, *playerCount)
	for i := 0; i < *playerCount; i++ {
		id, _, ok := runtime.Join(ctx, fmt.Sprintf("Fake %02d", i+1))
		if !ok {
			log.Fatalf("join failed for fake player %d", i+1)
		}
		players = append(players, id)
	}

	start := time.Now()
	tick := time.NewTicker(time.Second / game.TickRate)
	defer tick.Stop()
	nextShotAt := make(map[game.PlayerID]time.Time, len(players))
	for _, id := range players {
		nextShotAt[id] = start.Add(*shootEvery)
	}

	var sequence uint32
	for time.Since(start) < *duration {
		<-tick.C
		elapsed := time.Since(start).Seconds()
		for index, id := range players {
			yaw := float32(elapsed*0.8 + float64(index)*math.Pi*2/float64(len(players)))
			jump := (int(elapsed*2)+index)%7 == 0
			input := game.PlayerInput{
				Forward:  true,
				Jump:     jump,
				Scoped:   true,
				Yaw:      yaw,
				Pitch:    -0.02,
				Sequence: sequence,
			}
			runtime.SetInput(ctx, id, input)
			if time.Now().After(nextShotAt[id]) {
				runtime.Shoot(ctx, id, 0)
				nextShotAt[id] = time.Now().Add(*shootEvery)
			}
		}
		sequence++
	}

	stats, ok := runtime.Stats(ctx)
	if !ok {
		log.Fatal("failed to read runtime stats")
	}
	payload, err := json.MarshalIndent(stats, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(payload))
}
