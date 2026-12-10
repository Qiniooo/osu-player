package player

import (
	"fmt"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text"
	"golang.org/x/image/font"
)

// Adobe-style dark top menu bar (self-drawn; ebiten has no native menus).
const (
	menuBarHeight   = 28
	menuTitleWidth  = 68
	menuItemRowH    = 26
	menuSepRowH     = 9
	menuPanelWidth  = 264
	menuPanelPadY   = 4
	helpPanelWidth  = 480
	helpPanelHeight = 384
)

var menuTitles = []string{"文件", "编辑", "视图", "帮助"}

const (
	menuFile           = 0
	menuEdit           = 1
	menuView           = 2
	menuHelp           = 3
	helpTopicShortcuts = "shortcuts"
	helpTopicAbout     = "about"
)

var (
	clrMenuBar     = color.RGBA{0x1e, 0x1b, 0x2e, 0xff}
	clrMenuPanel   = color.RGBA{0x18, 0x15, 0x25, 0xff}
	clrMenuHover   = color.RGBA{0x2b, 0x25, 0x45, 0xff}
	clrMenuOpen    = color.RGBA{0x3b, 0x28, 0x4c, 0xff}
	clrMenuBorder  = color.RGBA{0x35, 0x2a, 0x48, 0xff}
	clrMenuSep     = color.RGBA{0x45, 0x36, 0x59, 0xff}
	clrMenuTextDim = color.RGBA{0x9a, 0x8b, 0xb0, 0xff}
	clrMenuTextOff = color.RGBA{0x6d, 0x61, 0x7a, 0xff}
	clrMenuOverlay = color.RGBA{0x00, 0x00, 0x00, 0x99}
)

type menuItem struct {
	Label     string
	Shortcut  string
	ID        string
	Disabled  bool
	Checked   bool
	Separator bool
	DiffIdx   int
}

// --- Pure hit-test helpers (no ebiten state) ---

func pointInRect(x, y, rx, ry, rw, rh int) bool {
	return x >= rx && x < rx+rw && y >= ry && y < ry+rh
}

func menuBarIndexAt(x, y int) int {
	if x < 0 || y < 0 || y >= menuBarHeight {
		return -1
	}
	idx := x / menuTitleWidth
	if idx < 0 || idx >= len(menuTitles) {
		return -1
	}
	return idx
}

func menuTitleX(idx int) int {
	return idx * menuTitleWidth
}

func menuPanelX(idx int) int {
	x := menuTitleX(idx)
	if x+menuPanelWidth > screenWidth {
		x = screenWidth - menuPanelWidth
	}
	if x < 0 {
		x = 0
	}
	return x
}

func menuItemRowHeight(item menuItem) int {
	if item.Separator {
		return menuSepRowH
	}
	return menuItemRowH
}

func menuPanelHeight(items []menuItem) int {
	h := menuPanelPadY * 2
	for _, it := range items {
		h += menuItemRowHeight(it)
	}
	return h
}

func menuItemIndexAt(x, y, panelX, panelY int, items []menuItem) int {
	if !pointInRect(x, y, panelX, panelY, menuPanelWidth, menuPanelHeight(items)) {
		return -1
	}
	curY := panelY + menuPanelPadY
	for i, it := range items {
		h := menuItemRowHeight(it)
		if y >= curY && y < curY+h {
			if it.Separator {
				return -1
			}
			return i
		}
		curY += h
	}
	return -1
}

// --- Dynamic menu construction ---

func (g *Game) buildMenuItems(idx int) []menuItem {
	hasMap := g.beatmap != nil
	switch idx {
	case menuFile:
		return []menuItem{
			{ID: "open", Label: "打开谱面…", Shortcut: "拖入 .osz", Disabled: true, DiffIdx: -1},
			{ID: "reload", Label: "重新载入当前谱面", Disabled: g.oszPath == "", DiffIdx: -1},
			{Separator: true, DiffIdx: -1},
			{ID: "quit", Label: "退出", DiffIdx: -1},
		}
	case menuEdit:
		playLabel := "播放"
		if g.IsPlaying() {
			playLabel = "暂停"
		}
		return []menuItem{
			{ID: "togglePlay", Label: playLabel, Shortcut: "Space", Disabled: !hasMap, DiffIdx: -1},
			{ID: "rewind", Label: "回到开头", Shortcut: "Esc", Disabled: !hasMap, DiffIdx: -1},
			{ID: "seekFwd", Label: "前进 5 秒", Shortcut: "↑", Disabled: !hasMap, DiffIdx: -1},
			{ID: "seekBack", Label: "后退 5 秒", Shortcut: "↓", Disabled: !hasMap, DiffIdx: -1},
		}
	case menuView:
		items := []menuItem{
			{ID: "speedUp", Label: "流速加快", Shortcut: "]", DiffIdx: -1},
			{ID: "speedDown", Label: "流速减慢", Shortcut: "[", DiffIdx: -1},
			{Separator: true, DiffIdx: -1},
		}
		for i, bm := range g.beatmaps {
			label := bm.Version
			if label == "" {
				label = fmt.Sprintf("难度 %d", i+1)
			} else {
				label = fmt.Sprintf("[%s]", label)
			}
			label = fmt.Sprintf("%s %dK", label, bm.GetKeyCount())
			items = append(items, menuItem{
				ID: "diff", Label: label, Checked: i == g.selIdx, DiffIdx: i,
			})
		}
		if len(g.beatmaps) > 0 {
			items = append(items, menuItem{Separator: true, DiffIdx: -1})
		}
		items = append(items, menuItem{
			ID: "debug", Label: "调试信息", Shortcut: "F1", Checked: g.showDbg, DiffIdx: -1,
		})
		return items
	case menuHelp:
		return []menuItem{
			{ID: "helpShortcuts", Label: "快捷键与拖拽说明", DiffIdx: -1},
			{ID: "about", Label: "关于", DiffIdx: -1},
		}
	}
	return nil
}

func (g *Game) executeMenuItem(item menuItem) {
	switch item.ID {
	case "quit":
		g.quitRequested = true
	case "reload":
		g.reloadCurrent()
	case "togglePlay":
		if g.beatmap == nil {
			return
		}
		if g.IsPlaying() {
			_ = g.Pause()
		} else {
			_ = g.Play()
		}
	case "rewind":
		if g.beatmap != nil {
			_ = g.Rewind()
		}
	case "seekFwd":
		if g.beatmap != nil {
			_ = g.Seek(g.GetPosition() + 5)
		}
	case "seekBack":
		if g.beatmap != nil {
			_ = g.Seek(g.GetPosition() - 5)
		}
	case "speedUp":
		g.adjustScrollTier(1)
	case "speedDown":
		g.adjustScrollTier(-1)
	case "diff":
		g.selectBeatmap(item.DiffIdx)
	case "debug":
		g.showDbg = !g.showDbg
	case "helpShortcuts":
		g.helpTopic = helpTopicShortcuts
		g.showHelp = true
	case "about":
		g.helpTopic = helpTopicAbout
		g.showHelp = true
	}
}

// --- Mouse handling ---

func (g *Game) handleMenuMouse() {
	x, y := ebiten.CursorPosition()
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		if idx := menuBarIndexAt(x, y); idx >= 0 {
			if g.openMenu == idx {
				g.openMenu = -1
			} else {
				g.openMenu = idx
			}
			return
		}
		if g.openMenu >= 0 {
			items := g.buildMenuItems(g.openMenu)
			if idx := menuItemIndexAt(x, y, menuPanelX(g.openMenu), menuBarHeight, items); idx >= 0 {
				item := items[idx]
				if item.Disabled {
					// Disabled items are not clickable; keep the menu open.
					return
				}
				g.openMenu = -1
				g.executeMenuItem(item)
				return
			}
			// Click outside the dropdown closes it.
			g.openMenu = -1
		}
		return
	}
	// Hovering another top-bar title while a menu is open switches menus.
	if g.openMenu >= 0 && y < menuBarHeight {
		if idx := menuBarIndexAt(x, y); idx >= 0 && idx != g.openMenu {
			g.openMenu = idx
		}
	}
}

// --- Drawing (allocates no new images; solidImg stretched via drawSolid) ---

func textWidth(face font.Face, s string) int {
	if face == nil {
		return len(s) * 8
	}
	return text.BoundString(face, s).Dx()
}

func (g *Game) drawMenuBar(screen *ebiten.Image) {
	g.drawSolid(screen, clrMenuBar, 0, 0, float64(screenWidth), float64(menuBarHeight))
	g.drawSolid(screen, clrMenuBorder, 0, float64(menuBarHeight-1), float64(screenWidth), 1)

	mx, my := ebiten.CursorPosition()
	hoverBar := menuBarIndexAt(mx, my)
	for i, title := range menuTitles {
		x := menuTitleX(i)
		if i == g.openMenu {
			g.drawSolid(screen, clrMenuOpen, float64(x), 0, float64(menuTitleWidth), float64(menuBarHeight))
		} else if i == hoverBar {
			g.drawSolid(screen, clrMenuHover, float64(x), 0, float64(menuTitleWidth), float64(menuBarHeight))
		}
		if g.font != nil {
			text.Draw(screen, title, g.font, x+14, menuBarHeight-7, clrText)
		}
	}

	if g.openMenu >= 0 {
		g.drawMenuPanel(screen, g.openMenu)
	}
}

func (g *Game) drawMenuPanel(screen *ebiten.Image, idx int) {
	items := g.buildMenuItems(idx)
	panelX := menuPanelX(idx)
	panelY := menuBarHeight
	panelH := menuPanelHeight(items)

	g.drawSolid(screen, clrMenuPanel, float64(panelX), float64(panelY), float64(menuPanelWidth), float64(panelH))
	// Border.
	g.drawSolid(screen, clrMenuBorder, float64(panelX), float64(panelY+panelH-1), float64(menuPanelWidth), 1)
	g.drawSolid(screen, clrMenuBorder, float64(panelX), float64(panelY), 1, float64(panelH))
	g.drawSolid(screen, clrMenuBorder, float64(panelX+menuPanelWidth-1), float64(panelY), 1, float64(panelH))

	mx, my := ebiten.CursorPosition()
	hoverIdx := menuItemIndexAt(mx, my, panelX, panelY, items)

	curY := panelY + menuPanelPadY
	for i, item := range items {
		h := menuItemRowHeight(item)
		if item.Separator {
			g.drawSolid(screen, clrMenuSep, float64(panelX+8), float64(curY+h/2), float64(menuPanelWidth-16), 1)
			curY += h
			continue
		}
		if i == hoverIdx && !item.Disabled {
			g.drawSolid(screen, clrMenuHover, float64(panelX+1), float64(curY), float64(menuPanelWidth-2), float64(h))
		}
		lblClr := clrText
		if item.Disabled {
			lblClr = clrMenuTextOff
		}
		if g.font != nil {
			if item.Checked {
				text.Draw(screen, "✓", g.font, panelX+7, curY+18, clrText)
			}
			text.Draw(screen, item.Label, g.font, panelX+28, curY+18, lblClr)
		}
		if item.Shortcut != "" && g.fontSmall != nil {
			sw := textWidth(g.fontSmall, item.Shortcut)
			scClr := clrMenuTextDim
			if item.Disabled {
				scClr = clrMenuTextOff
			}
			text.Draw(screen, item.Shortcut, g.fontSmall, panelX+menuPanelWidth-sw-10, curY+18, scClr)
		}
		curY += h
	}
}

func (g *Game) drawHelpPanel(screen *ebiten.Image) {
	g.drawSolid(screen, clrMenuOverlay, 0, 0, float64(screenWidth), float64(screenHeight))

	x := (screenWidth - helpPanelWidth) / 2
	y := (screenHeight - helpPanelHeight) / 2
	g.drawSolid(screen, clrMenuPanel, float64(x), float64(y), float64(helpPanelWidth), float64(helpPanelHeight))
	g.drawSolid(screen, clrMenuBorder, float64(x), float64(y), float64(helpPanelWidth), 1)
	g.drawSolid(screen, clrMenuBorder, float64(x), float64(y+helpPanelHeight-1), float64(helpPanelWidth), 1)
	g.drawSolid(screen, clrMenuBorder, float64(x), float64(y), 1, float64(helpPanelHeight))
	g.drawSolid(screen, clrMenuBorder, float64(x+helpPanelWidth-1), float64(y), 1, float64(helpPanelHeight))

	var title string
	var lines []string
	if g.helpTopic == helpTopicAbout {
		title = "关于"
		lines = []string{
			"osu!mania Player v0.6",
			"",
			"基于 Go 与 Ebitengine 的 osu!mania 播放器。",
			"支持拖拽 .osz 加载、多难度切换、流速调节与进度显示。",
			"",
			"点击任意处或按 Esc 关闭。",
		}
	} else {
		title = "快捷键与拖拽说明"
		lines = []string{
			"拖入 .osz：将文件拖到窗口上即可加载并自动播放；",
			"多个文件时只处理第一个 .osz，失败时旧谱面继续播放。",
			"",
			"Space        播放 / 暂停",
			"[ / ]        流速减慢 / 加快",
			"↑ / ↓        前进 / 后退 5 秒",
			"← / →        切换难度",
			"Esc          回到开头（菜单或本面板打开时先关闭它们）",
			"F1           调试信息",
			"",
			"点击任意处或按 Esc 关闭。",
		}
	}

	if g.fontLarge != nil {
		text.Draw(screen, title, g.fontLarge, x+24, y+44, clrText)
	}
	if g.font != nil {
		for i, ln := range lines {
			text.Draw(screen, ln, g.font, x+24, y+84+i*26, clrTextDim)
		}
	}
}
