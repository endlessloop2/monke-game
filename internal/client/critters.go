package client

import (
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"monke/internal/proto"
	"monke/internal/sim"
	"monke/internal/world"
)

func (g *Game) drawCritters(screen *ebiten.Image, camX, camY float64, monkeys []proto.View) {
	me := g.net.Me
	fruit := 0
	for _, t := range world.Bananas {
		fruit += me.Blocks[t]
	}
	cx, cy := me.Center()
	hint, best, hx, hy := "", math.Inf(1), 0.0, 0.0
	for _, c := range g.net.Critters {
		if c.Kind >= sim.NumCritters {
			continue // de un servidor más nuevo
		}
		k, p := sim.CritterKinds[c.Kind], g.critters[c.ID]
		frame := int(p.anim/7) % 2
		if k.Fly && c.Air && !c.Down {
			frame = g.ticks / 6 % 2
		}
		if c.Pose != sim.Plain {
			frame = 2
		}
		if c.Pose == sim.Riding { // pegado a la espalda de su dueño, no a donde estaba hace un momento
			for _, m := range monkeys {
				if m.ID == c.Owner {
					c.Left = m.Left
					p.x, p.y = m.X+6, m.Y+1
					if !m.Left {
						p.x = m.X + sim.PlayerW - 6 - k.W
					}
				}
			}
		}
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(-k.W/2-4, -k.H/2-4)
		if c.Pose == sim.Rolling {
			op.GeoM.Rotate(p.anim / 5)
		}
		if c.Left {
			op.GeoM.Scale(-1, 1)
		}
		if c.Down {
			op.GeoM.Scale(1, -1)
		}
		x, y := math.Floor(p.x-camX), math.Floor(p.y-camY)
		op.GeoM.Translate(x+k.W/2, y+k.H/2)
		if c.Pose == sim.Licking {
			mx := x + k.W - 2
			if c.Left {
				mx = x + 2
			}
			tx, ty := float32(c.TX-camX), float32(c.TY-camY)
			vector.StrokeLine(screen, float32(mx), float32(y+3), tx, ty, 2, hex("#ff6f91"), false)
			vector.DrawFilledCircle(screen, tx, ty, 2.5, hex("#ff6f91"), false)
		}
		screen.DrawImage(g.sprites.critters[c.Kind][frame], op)
		g.drawCritterLabel(screen, c, x+k.W/2, y)

		d := math.Hypot(c.X+k.W/2-cx, c.Y+k.H/2-cy)
		if d < 34+k.W/2 && d < best && fruit > 0 && (c.Friend == 0 || c.Down) && !me.Down {
			hint, best, hx, hy = "¡Dale una banana!", d, x+k.W/2, y-27 // solo al más cercano
		}
	}
	label(screen, hint, hx-textW(hint)/2, hy)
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

// paintCritter dibuja mirando a la derecha, del tamaño de su caja más 4 px por lado. El
// fotograma 2 es su pose especial: hecho bola, colgado, gritando o con la boca abierta.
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
	case sim.Armadillo:
		shell, band, skin := hex("#8d8579"), hex("#5f584f"), hex("#d8a58c")
		if frame == 2 {
			disc(img, 7, 5, 6, band)
			disc(img, 7, 5, 5, shell)
			fill(img, 6, 0, 2, 11, band)
			fill(img, 2, 4, 11, 2, band)
			break
		}
		fill(img, 2, 1, 9, 7, shell)
		fill(img, 1, 3, 11, 5, shell)
		for x := 3; x < 11; x += 3 {
			fill(img, x, 1, 1, 7, band)
		}
		fill(img, -3, 6, 4, 1, skin) // cola
		fill(img, 11, 3, 3, 4, skin)
		fill(img, 14, 5, 2, 2, skin)
		fill(img, 11, 1, 1, 2, skin)
		img.Set(13, 4, black)
		fill(img, 3+frame, h-2, 2, 2, skin)
		fill(img, 9-frame, h-2, 2, 2, skin)
	case sim.Parrot:
		red, blue := hex("#e23b3b"), hex("#2f7de0")
		fill(img, 2, 2, 5, 6, red)
		fill(img, -1, 6, 4, 2, blue) // cola
		fill(img, -3, 7, 3, 1, hex("#ffd23f"))
		fill(img, 4, -1, 5, 5, red)
		fill(img, 6, 0, 2, 2, white)
		img.Set(7, 0, black)
		fill(img, 9, 0, 2, 2, hex("#3a3230"))
		if frame == 2 { // pico abierto
			fill(img, 9, -1, 2, 1, hex("#3a3230"))
			fill(img, 9, 1, 1, 1, hex("#ff9aa8"))
			fill(img, 9, 3, 2, 1, hex("#3a3230"))
		} else {
			img.Set(9, 2, hex("#3a3230"))
		}
		if frame == 1 {
			fill(img, 1, -2, 4, 3, blue)
			fill(img, 2, 1, 4, 2, hex("#ffd23f"))
		} else {
			fill(img, 1, 3, 4, 2, hex("#ffd23f"))
			fill(img, 1, 5, 4, 2, blue)
		}
		fill(img, 3, h-2, 1, 2, black)
		fill(img, 5, h-2, 1, 2, black)
	case sim.Frog:
		green, dark, belly := hex("#4fc04a"), hex("#2f8a35"), hex("#d9f2a0")
		fill(img, 1, 2, w-2, h-4, green)
		fill(img, 0, 4, w, h-6, green)
		fill(img, 5, 5, w-6, 2, belly)
		fill(img, 6, 0, 4, 3, green)
		fill(img, 7, 0, 2, 2, hex("#ffd23f"))
		img.Set(8, 1, black)
		fill(img, 0, h-3, 4, 3, dark)
		fill(img, 8, h-2, 3, 2, dark)
		if frame == 1 { // estirada en el salto
			fill(img, -2, h-2, 4, 2, dark)
		}
		if frame == 2 {
			fill(img, 8, 3, 3, 2, hex("#b8324f"))
		}
	case sim.Sloth:
		fur, dark, face := hex("#a08a6c"), hex("#6f5c44"), hex("#e8d6b0")
		fill(img, 2, 5, w-4, h-6, fur)
		fill(img, 1, 7, w-2, h-9, fur)
		fill(img, 3, 0, 8, 6, fur) // cabeza
		fill(img, 5, 1, 6, 4, face)
		fill(img, 5, 2, 2, 1, dark) // antifaz
		fill(img, 9, 2, 2, 1, dark)
		img.Set(6, 2, black)
		img.Set(9, 2, black)
		fill(img, 7, 3, 2, 1, black)
		if frame == 2 { // agarrado con los brazos en alto
			fill(img, 1, -3, 2, 9, dark)
			fill(img, 9, -3, 2, 4, dark)
			fill(img, 3, h-2, 2, 2, dark)
			fill(img, 7, h-2, 2, 2, dark)
			break
		}
		fill(img, 1, 7, 2, 6+frame, dark)
		fill(img, 9, 7, 2, 7-frame, dark)
		fill(img, 3, h-1, 2, 1, dark)
		fill(img, 7, h-1, 2, 1, dark)
	}
	return img
}
