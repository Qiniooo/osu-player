package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"

	"github.com/hajimehoshi/ebiten/v2"

	"osu-player/player"
)

func main() {
	os.Exit(run())
}

func run() (exitCode int) {
	// Write log to file for debugging
	var logFile *os.File
	if f, err := os.Create("osu-player.log"); err == nil {
		logFile = f
		log.SetOutput(logFile)
		defer logFile.Close()
	} else {
		fmt.Fprintf(os.Stderr, "Warning: cannot create log file: %v\n", err)
	}
	defer func() {
		if r := recover(); r != nil {
			if logFile != nil {
				log.Printf("PANIC: %v", r)
			} else {
				fmt.Fprintf(os.Stderr, "PANIC: %v\n", r)
			}
			exitCode = 1
		}
	}()

	log.Println("Starting osu!mania Player...")

	// Get .osz file path from the command line, or scan the current
	// directory when no argument is given.
	var oszPath string
	if len(os.Args) > 1 {
		oszPath = os.Args[1]
	} else {
		matches, err := filepath.Glob("*.osz")
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to scan for .osz files: %v\n", err)
			fmt.Fprintf(os.Stderr, "Usage: %s [file.osz]\n", os.Args[0])
			return 1
		}
		sort.Strings(matches)
		if len(matches) == 0 {
			// Start empty and wait for the user to drop a .osz file
			// onto the window instead of exiting.
			log.Printf("No .osz files found in the current directory; starting empty, drag a .osz file onto the window")
			oszPath = ""
		} else {
			oszPath = matches[0]
			if len(matches) > 1 {
				log.Printf("Multiple .osz files found (%d); using first in sorted order: %s", len(matches), oszPath)
			}
		}
	}

	log.Printf("OSZ path: %s", oszPath)

	// Check if file exists (skipped for an empty start)
	if oszPath != "" {
		if _, err := os.Stat(oszPath); err != nil {
			fmt.Fprintf(os.Stderr, "File not found: %s\n", oszPath)
			return 1
		}
	}

	log.Println("File exists, creating game...")

	// Create game instance
	game, err := player.NewGame(oszPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create game: %v\n", err)
		return 1
	}

	log.Println("Game created, configuring window...")

	// Configure ebiten window
	ebiten.SetWindowSize(800, 600)
	ebiten.SetWindowTitle("osu!mania Player")
	ebiten.SetWindowResizable(false)
	ebiten.SetTPS(60)

	log.Println("Starting ebiten game loop...")

	// Run the game
	runErr := ebiten.RunGame(game)

	// Release game resources (implemented by the player package).
	game.Close()

	if runErr != nil {
		fmt.Fprintf(os.Stderr, "Game error: %v\n", runErr)
		return 1
	}

	log.Println("Game exited normally")
	return 0
}
