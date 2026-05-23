package main

import (
	"fmt"
	"log"
	"os"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"osu-player/player"
)

func main() {
	// Write log to file for debugging
	logFile, err := os.Create("osu-player.log")
	if err == nil {
		log.SetOutput(logFile)
		defer logFile.Close()
	}
	defer func() {
		if r := recover(); r != nil {
			log.Printf("PANIC: %v", r)
			fmt.Fprintf(logFile, "PANIC: %v\n", r)
		}
	}()

	log.Println("Starting osu!mania Player...")

	// Get .osz file path from command line or use default
	oszPath := "767294 saikoro - far in the blue sky.osz"
	if len(os.Args) > 1 {
		oszPath = os.Args[1]
	}

	log.Printf("OSZ path: %s", oszPath)

	// Check if file exists
	if _, err := os.Stat(oszPath); os.IsNotExist(err) {
		log.Fatalf("File not found: %s", oszPath)
	}

	log.Println("File exists, creating game...")

	// Create game instance
	game, err := player.NewGame(oszPath)
	if err != nil {
		log.Fatalf("Failed to create game: %v", err)
	}

	log.Println("Game created, configuring window...")

	// Configure ebiten window
	ebiten.SetWindowSize(800, 600)
	ebiten.SetWindowTitle("osu!mania Player")
	ebiten.SetWindowResizable(false)
	ebiten.SetTPS(60)

	log.Println("Starting ebiten game loop...")

	// Run the game
	if err := ebiten.RunGame(game); err != nil {
		log.Fatalf("Game error: %v", err)
	}

	log.Println("Game exited normally")
	time.Sleep(100 * time.Millisecond) // Give log time to flush
}
