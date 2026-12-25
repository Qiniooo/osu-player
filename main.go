//go:build !js

package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"

	"osu-player/cli"
	"osu-player/player"
)

func main() {
	// Subcommands are handled by the CLI; anything else keeps the
	// original playback behaviour (no argument, or a .osz path).
	if len(os.Args) > 1 && cli.IsSubcommand(os.Args[1]) {
		os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
	}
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

	// --game starts in game mode; --config selects the settings file.
	gameMode := false
	cfgPath := ""
	var rest []string
	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--game" || args[i] == "-game":
			gameMode = true
		case args[i] == "--config" && i+1 < len(args):
			cfgPath = args[i+1]
			i++
		case strings.HasPrefix(args[i], "--config="):
			cfgPath = strings.TrimPrefix(args[i], "--config=")
		default:
			rest = append(rest, args[i])
		}
	}

	// Get .osz file path from the command line, or scan the current
	// directory when no argument is given.
	var oszPath string
	if len(rest) > 0 {
		oszPath = rest[0]
	} else {
		matches, err := filepath.Glob("*.osz")
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to scan for .osz files: %v\n", err)
			fmt.Fprintf(os.Stderr, "Usage: %s [file.osz]\n", os.Args[0])
			return 1
		}
		sort.Strings(matches)
		if len(matches) == 0 {
			fmt.Fprintf(os.Stderr, "No .osz files found in the current directory.\n")
			fmt.Fprintf(os.Stderr, "Usage: %s [file.osz]\n", os.Args[0])
			return 1
		}
		oszPath = matches[0]
		if len(matches) > 1 {
			log.Printf("Multiple .osz files found (%d); using first in sorted order: %s", len(matches), oszPath)
		}
	}

	log.Printf("OSZ path: %s", oszPath)

	// Check if file exists
	if _, err := os.Stat(oszPath); err != nil {
		fmt.Fprintf(os.Stderr, "File not found: %s\n", oszPath)
		return 1
	}

	log.Println("File exists, creating game...")

	// Create game instance
	game, err := player.NewApp(oszPath, cfgPath, gameMode)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create game: %v\n", err)
		return 1
	}

	log.Println("Game created, configuring window...")

	// Configure ebiten window
	ebiten.SetWindowSize(800, 600)
	ebiten.SetWindowTitle("osu!mania Player")
	// The window can be resized; Layout keeps the fixed 800x600 logical
	// screen and Ebitengine scales it uniformly (letterboxed when the
	// aspect ratio differs), so the playfield scales with the window.
	ebiten.SetWindowResizable(true)
	ebiten.SetWindowSizeLimits(320, 240, -1, -1)
	// Hide the mouse pointer over the window: the player is keyboard
	// driven, and the pointer was drawn on top of the settings text.
	ebiten.SetCursorMode(ebiten.CursorModeHidden)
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
