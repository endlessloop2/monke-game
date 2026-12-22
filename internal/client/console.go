package client

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// console es la línea de órdenes dentro del juego. Las órdenes las cumple el servidor.
type console struct {
	open bool
	text []rune
	last string // orden anterior, con la flecha arriba
}

// updateConsole lee el teclado mientras está abierta; en ese caso devuelve true.
func (g *Game) updateConsole() bool {
	c := &g.console
	enter := inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter)
	if !c.open {
		if enter && g.net.Admin && g.net.Online {
			c.open = true
			if len(g.net.Console) == 0 {
				g.net.Command("ayuda")
			}
			return true
		}
		return false
	}
	c.text = ebiten.AppendInputChars(c.text)
	if len(c.text) > 80 {
		c.text = c.text[:80]
	}
	back := inpututil.KeyPressDuration(ebiten.KeyBackspace)
	if len(c.text) > 0 && (back == 1 || back > 25 && back%3 == 0) {
		c.text = c.text[:len(c.text)-1]
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) {
		c.text = []rune(c.last)
	}
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape), enter && len(c.text) == 0:
		c.open, c.text = false, nil
	case enter:
		c.last = string(c.text)
		g.net.Console = append(g.net.Console, "> "+c.last)
		g.net.Command(c.last)
		c.text = nil
	}
	return true
}

func (g *Game) drawConsole(screen *ebiten.Image) {
	if !g.console.open {
		return
	}
	const rows, lineH = 15, 14
	rect(screen, 0, 0, float64(g.w), rows*lineH+22, color.RGBA{0, 0, 0, 215})
	var lines []string
	for _, l := range g.net.Console[max(0, len(g.net.Console)-rows):] {
		lines = append(lines, wrap(l, float64(g.w-12))...)
	}
	lines = lines[max(0, len(lines)-rows):]
	for i, l := range lines {
		label(screen, l, 6, 2+float64(i)*lineH)
	}
	cursor := ""
	if g.ticks/30%2 == 0 {
		cursor = "_"
	}
	colored(screen, "> "+string(g.console.text)+cursor, 6, rows*lineH+4, hex("#ffd23f"))
}
