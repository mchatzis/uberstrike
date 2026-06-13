package main

import (
	"encoding/json"
	"fmt"
	"log"

	"shoot-backend/internal/game"
)

func main() {
	room := game.NewRoom(game.DefaultArena())
	playerID, ok := room.Join("Architect")
	if !ok {
		log.Fatal("join failed")
	}

	for i := 0; i < game.TickRate; i++ {
		room.SetInput(playerID, game.PlayerInput{Forward: true, Yaw: 0, Sequence: uint32(i)})
		room.Step(1.0 / game.TickRate)
	}
	room.Shoot(playerID, room.Snapshot().Time)
	for i := 0; i < game.TickRate; i++ {
		room.Step(1.0 / game.TickRate)
	}

	payload, err := json.MarshalIndent(room.Snapshot(), "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(payload))
	for _, event := range room.DrainEvents() {
		payload, err := json.Marshal(event)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(string(payload))
	}
}
