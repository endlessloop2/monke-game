package client

import (
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"monke/internal/proto"
	"monke/internal/sim"
	"monke/internal/world"
)

func (g *Game) drawCritters(screen *ebiten.Image, camX, camY float64) {
	me := g.net.Me
	fruit := 0
	for _, t := range world.Bananas {
		fruit += me.Blocks[t]
	}
	for _, c := range g.net.Critters {
		if c.Kind >= sim.NumCritters {
			continue // de un servidor más nuevo
		}
		k, p := sim.CritterKinds[c.Kind], g.critters[c.ID]
		frame := int(p.anim/7) % 2
		if k.Fly && c.Air && !c.Down {
			frame = g.ticks / 6 % 2
		}
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(-k.W/2-4, -k.H/2-4)
		if c.Left {
			op.GeoM.Scale(-1, 1)
		}
		if c.Down {
			op.GeoM.Scale(1, -1)
		}
		x, y := math.Floor(p.x-camX), math.Floor(p.y-camY)
		op.GeoM.Translate(x+k.W/2, y+k.H/2)
		screen.DrawImage(g.sprites.critters[c.Kind][frame], op)
		g.drawCritterLabel(screen, c, x+k.W/2, y)

		cx, cy := me.Center()
		if near := math.Hypot(c.X+k.W/2-cx, c.Y+k.H/2-cy) < 34+k.W/2; near && fruit > 0 && (c.Friend == 0 || c.Down) && !me.Down {
			s := "¡Dale una banana!"
			label(screen, s, x+(k.W-textW(s))/2, y-27)
		}
	}
}

// drawCritterLabel pone un corazón a los que acompañan a alguien, dorado a las mascotas.
func (g *Game) drawCritterLabel(screen *ebiten.Image, c proto.CritterView, cx, y float64) {
	switch {
	case c.Down:
		s := "zzz"[:1+g.ticks/25%3]
		label(screen, s, cx-textW(s)/2, y-15)
	case c.Friend == 2:
		heart(screen, cx, y-8, hex("#ffd23f"))
	case c.Friend == 1:
		heart(screen, cx, y-8, hex("#ff7aa8"))
	case c.Scared:
		label(screen, "¡!", cx-textW("¡!")/2, y-15)
	}
	if c.Friend > 0 && c.HP < 1 && !c.Down {
		rect(screen, cx-9, y-2, 18, 2, color.Black)
		rect(screen, cx-9, y-2, 18*c.HP, 2, hex("#7fc843"))
	}
}

// heart dibuja un corazón pequeño centrado en x, y.
func heart(screen *ebiten.Image, x, y float64, c color.RGBA) {
	x, y = math.Floor(x)-3, math.Floor(y)-3
	draw := func(dx, dy float64, c color.Color) {
		rect(screen, x+dx+1, y+dy, 2, 1, c)
		rect(screen, x+dx+4, y+dy, 2, 1, c)
		rect(screen, x+dx, y+dy+1, 7, 2, c)
		rect(screen, x+dx+1, y+dy+3, 5, 1, c)
		rect(screen, x+dx+2, y+dy+4, 3, 1, c)
		rect(screen, x+dx+3, y+dy+5, 1, 1, c)
	}
	draw(1, 1, color.Black)
	draw(0, 0, c)
}

// paintCritter dibuja mirando a la derecha, del tamaño de su caja más 4 px por lado.
func paintCritter(kind, frame int) *image.RGBA {
	k := sim.CritterKinds[kind]
	w, h := int(k.W), int(k.H)
	img := image.NewRGBA(image.Rect(-4, -4, w+4, h+4))
	black, white := hex("#1d1410"), hex("#ffffff")
	switch kind {
	case sim.Capybara:
		fur, dark := hex("#a9764a"), hex("#7c5230")
		fill(img, 1, 2, w-6, h-5, fur)
		fill(img, 0, 4, 1, h-8, fur)
		fill(img, 2, 1, w-9, 1, dark)
		fill(img, w-8, 0, 8, 7, fur) // cabeza cuadrada
		fill(img, w-1, 1, 1, 5, dark)
		fill(img, w-8, -1, 2, 2, dark)
		fill(img, w-4, 2, 2, 1, black)
		a := 2 * frame
		for _, x := range []int{2 + a, 5 - a, w - 9 + a, w - 6 - a} {
			fill(img, x, h-3, 2, 3, dark)
		}
		disc(img, w-5, -3, 1, hex("#ff9a2e")) // su mandarina
		img.Set(w-5, -4, hex("#5fae3e"))
	case sim.Toucan:
		body := hex("#23212b")
		fill(img, 2, 2, 6, 6, body)
		fill(img, 0, 6, 3, 3, body) // cola
		fill(img, 5, 0, 5, 5, body)
		fill(img, 7, 3, 3, 4, white)
		img.Set(8, 1, hex("#4aa8ff"))
		fill(img, 10, 1, 5, 2, hex("#ff9a2e"))
		fill(img, 10, 3, 4, 1, hex("#e2483d"))
		img.Set(14, 2, black)
		if frame == 1 { // ala arriba o abajo
			fill(img, 2, -2, 4, 5, hex("#3b3a4a"))
		} else {
			fill(img, 2, 4, 4, 4, hex("#3b3a4a"))
		}
		fill(img, 5, h-2, 1, 2, hex("#ff9a2e"))
		fill(img, 7, h-2, 1, 2, hex("#ff9a2e"))
	}
	return img
}
