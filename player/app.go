package player

import (
	"osu-player/settings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// App hosts the original playback mode and the new game mode in one
// window. Tab switches between them.
type App struct {
	play    *Game
	game    *GameMode
	inGame  bool
	chart   string
	cfgPath string
	gameErr error
}

// NewApp creates the app. startInGame selects game mode at launch.
func NewApp(chartPath, cfgPath string, startInGame bool) (*App, error) {
	a := &App{chart: chartPath, cfgPath: cfgPath}
	cp := cfgPath
	if cp == "" {
		cp = settings.DefaultPath()
	}
	if cfg, err := settings.Load(cp); err == nil {
		ApplySkinSettings(cfg)
	} else {
		ApplySkinSettings(cfg)
	}
	if startInGame {
		g, err := NewGameMode(chartPath, cfgPath)
		if err != nil {
			return nil, err
		}
		a.game = g
		a.inGame = true
		return a, nil
	}
	p, err := NewGame(chartPath)
	if err != nil {
		return nil, err
	}
	a.play = p
	return a, nil
}

func (a *App) toggle() {
	if a.inGame {
		if a.play == nil {
			p, err := NewGame(a.chart)
			if err != nil {
				a.gameErr = err
				return
			}
			a.play = p
		}
		a.game.pause()
		a.inGame = false
		return
	}
	if a.game == nil {
		g, err := NewGameMode(a.chart, a.cfgPath)
		if err != nil {
			a.gameErr = err
			return
		}
		a.game = g
	}
	_ = a.play.Pause()
	a.inGame = true
}

// Update implements ebiten.Game.
func (a *App) Update() error {
	if inpututil.IsKeyJustPressed(ebiten.KeyTab) {
		a.toggle()
	}
	if a.inGame {
		if a.game.ExitRequested() {
			// Esc on the difficulty select leaves game mode: back to
			// playback if it was loaded, otherwise quit.
			if a.play != nil {
				a.game.exit = false
				a.inGame = false
				return nil
			}
			return ebiten.Termination
		}
		return a.game.Update()
	}
	return a.play.Update()
}

// Draw implements ebiten.Game.
func (a *App) Draw(screen *ebiten.Image) {
	if a.inGame {
		a.game.Draw(screen)
		return
	}
	a.play.Draw(screen)
	if a.play.fontSmall != nil {
		a.play.drawHint(screen)
	}
}

// Layout implements ebiten.Game.
func (a *App) Layout(w, h int) (int, int) { return screenWidth, screenHeight }

// Close releases both modes.
func (a *App) Close() {
	if a.play != nil {
		a.play.Close()
	}
	if a.game != nil {
		a.game.Close()
	}
}
