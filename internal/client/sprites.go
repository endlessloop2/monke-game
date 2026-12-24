package client

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"math/rand"

	"github.com/hajimehoshi/ebiten/v2"

	"monke/internal/sim"
	"monke/internal/world"
)

// Todo el arte se pinta aquí por código, píxel a píxel.

const variants = 4 // dibujos distintos por bloque, para que no se note la repetición

type pose int

const (
	poseIdle pose = iota
	poseRun1
	poseRun2
	poseJump
	poseClimb1
	poseClimb2
	numPoses
)

// Tamaño del dibujo del mono: algo mayor que su caja de colisión, por la cola.
const spriteW, spriteH = 28, 24

type sprites struct {
	tiles    [world.NumTiles][variants]*ebiten.Image
	monkey   map[string]*[numPoses]*ebiten.Image
	enemies  [sim.NumEnemies][2]*ebiten.Image
	weapons  [sim.NumWeapons]*ebiten.Image
	critters [sim.NumCritters][3]*ebiten.Image
}

func newSprites() *sprites {
	s := &sprites{}
	rng := rand.New(rand.NewSource(1))
	for t := world.Grass; t < world.NumTiles; t++ {
		for v := range s.tiles[t] {
			s.tiles[t][v] = ebiten.NewImageFromImage(paintTile(t, rng))
		}
	}
	s.monkey = map[string]*[numPoses]*ebiten.Image{}
	for id := range sim.AllSpecies {
		s.monkey[id] = new([numPoses]*ebiten.Image)
		for p := range s.monkey[id] {
			s.monkey[id][p] = ebiten.NewImageFromImage(paintMonkey(pose(p), id))
		}
	}
	for k := range s.enemies {
		for f := range s.enemies[k] {
			s.enemies[k][f] = ebiten.NewImageFromImage(paintEnemy(k, f))
		}
	}
	for k := range s.critters {
		for f := range s.critters[k] {
			s.critters[k][f] = ebiten.NewImageFromImage(paintCritter(k, f))
		}
	}
	for k := range s.weapons {
		s.weapons[k] = ebiten.NewImageFromImage(paintWeapon(k))
	}
	return s
}

func paintTile(t world.Tile, rng *rand.Rand) *image.RGBA {
	const n = world.Size
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	base := hex(t.Info().Color)
	speckled := func(x, y int, c color.RGBA) {
		img.Set(x, y, shade(c, 0.9+0.2*rng.Float64()))
	}
	switch t {
	case world.Trunk:
		for y := 0; y < n; y++ {
			for x := 2; x < n-2; x++ {
				c := base
				if x == 2 || x == n-3 {
					c = shade(base, 0.7)
				} else if (x*5+y/5)%7 == 0 {
					c = shade(base, 0.82)
				}
				speckled(x, y, c)
			}
		}
	case world.Leaves:
		for y := 0; y < n; y++ {
			for x := 0; x < n; x++ {
				img.Set(x, y, shade(base, 0.72+0.5*rng.Float64()))
			}
		}
	case world.Vine:
		phase := rng.Float64() * 6
		for y := 0; y < n; y++ {
			x := 7 + int(math.Round(1.4*math.Sin(float64(y)/n*2*math.Pi)))
			speckled(x, y, base)
			speckled(x+1, y, shade(base, 0.75))
			if (y+int(phase))%6 == 0 {
				speckled(x-2, y, shade(base, 1.2))
				speckled(x-1, y, shade(base, 1.2))
			} else if (y+int(phase))%6 == 3 {
				speckled(x+2, y, shade(base, 1.1))
				speckled(x+3, y, shade(base, 1.1))
			}
		}
	case world.BananaRed, world.BananaBlue, world.BananaGold, world.BananaGreen:
		// Un arco: grueso en el centro y con las puntas oscuras.
		for i := 0; i <= 30; i++ {
			a := float64(i)/30*2 - 1
			x, y := 8+6*a, 11-6*a*a
			c, thick := base, 4
			if math.Abs(a) > 0.85 {
				c, thick = hex("#4a3320"), 2
			}
			for d := 0; d < thick; d++ {
				cc := c
				if d == 0 {
					cc = shade(c, 1.3)
				} else if d == thick-1 {
					cc = shade(c, 0.75)
				}
				img.Set(int(x), int(y)+d-1, cc)
			}
		}
	case world.Coconut:
		disc(img, 8, 6, 5, base)
		disc(img, 7, 4, 2, shade(base, 1.35))
		for _, p := range [][2]int{{7, 8}, {10, 8}, {8, 10}} {
			img.Set(p[0], p[1], shade(base, 0.4))
		}
	case world.Peel:
		for i := 0; i <= 12; i++ {
			a := float64(i)/6 - 1
			y := 12 + int(3*a*a)
			img.Set(8+int(6*a), y, base)
			img.Set(8+int(6*a), y-1, shade(base, 1.2))
		}
		for y := 9; y < 16; y++ {
			img.Set(7, y, base)
			img.Set(8, y, shade(base, 0.8))
		}
		img.Set(8, 8, hex("#4a3320"))
	default:
		for y := 0; y < n; y++ {
			for x := 0; x < n; x++ {
				speckled(x, y, base)
			}
		}
		for i := 0; i < 5; i++ { // piedrecitas y grietas
			x, y := rng.Intn(n-3), rng.Intn(n-2)
			for dx := 0; dx < 3; dx++ {
				img.Set(x+dx, y, shade(base, 1.2))
				img.Set(x+dx, y+1, shade(base, 0.75))
			}
		}
		if t == world.Grass {
			green := hex("#5fae3e")
			for x := 0; x < n; x++ {
				for y := 0; y < 4+rng.Intn(3); y++ {
					speckled(x, y, green)
				}
				img.Set(x, 0, shade(green, 1.25))
			}
		}
	}
	return img
}

func disc(img *image.RGBA, cx, cy, r int, c color.RGBA) {
	for y := -r; y <= r; y++ {
		for x := -r; x <= r; x++ {
			if x*x+y*y <= r*r {
				img.Set(cx+x, cy+y, c)
			}
		}
	}
}

func fill(img *image.RGBA, x, y, w, h int, c color.RGBA) {
	draw.Draw(img, image.Rect(x, y, x+w, y+h), image.NewUniform(c), image.Point{}, draw.Src)
}

// paintEnemy dibuja mirando a la derecha, del tamaño de su caja más 4 px por lado.
func paintEnemy(kind, frame int) *image.RGBA {
	k := sim.EnemyKinds[kind]
	w, h := int(k.W), int(k.H)
	img := image.NewRGBA(image.Rect(-4, -4, w+4, h+4))
	eye := hex("#ffef7a")
	switch kind {
	case sim.Snake:
		body, belly := hex("#c9852c"), hex("#7a3d1a")
		for x := 0; x < w-3; x++ {
			y := h - 4 + int(math.Round(1.5*math.Sin(float64(x)/2.4+float64(frame)*math.Pi)))
			c := body
			if x/3%2 == 0 {
				c = belly
			}
			fill(img, x, y, 1, 3, c)
		}
		fill(img, w-6, 0, 6, 5, body)
		fill(img, w-7, 3, 3, h-4, body)
		img.Set(w-3, 1, eye)
		img.Set(w-3, 2, hex("#000000"))
		if frame == 1 {
			fill(img, w, 3, 3, 1, hex("#e23b3b"))
		}
	case sim.Bat:
		body, wing := hex("#5b4470"), hex("#8566a3")
		dy := 0
		if frame == 1 {
			dy = 5
		}
		for i := 0; i < 6; i++ {
			fill(img, 2-i, 3+dy-i*(5-2*dy)/5/2, 1, 4, wing)
			fill(img, w-3+i, 3+dy-i*(5-2*dy)/5/2, 1, 4, wing)
		}
		disc(img, w/2, h/2, 4, body)
		fill(img, w/2-3, -1, 2, 3, body)
		fill(img, w/2+2, -1, 2, 3, body)
		fill(img, w/2-2, h/2-2, 1, 2, eye)
		fill(img, w/2+2, h/2-2, 1, 2, eye)
		img.Set(w/2-1, h/2+2, hex("#ffffff"))
		img.Set(w/2+1, h/2+2, hex("#ffffff"))
	case sim.Boar:
		body, dark := hex("#6a4a3c"), hex("#3f2a22")
		fill(img, 1, 1, w-6, h-4, body)
		fill(img, 2, 0, w-8, 1, dark)
		fill(img, 4, -2, w-13, 2, dark)
		fill(img, w-8, 3, 8, 8, body)
		fill(img, w-1, 6, 3, 4, hex("#d39a86"))
		fill(img, w-7, 0, 2, 3, dark)
		fill(img, w-4, 4, 2, 2, eye)
		fill(img, w-3, 8, 1, 4, hex("#fff4dc"))
		a := 2 * frame
		fill(img, 2+a, h-3, 3, 3, dark)
		fill(img, 8-a, h-3, 3, 3, dark)
		fill(img, 13+a, h-3, 3, 3, dark)
	}
	return img
}

// paintWeapon dibuja en claro: el color de la rareza lo tiñe.
func paintWeapon(kind int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	wood, edge := hex("#e8c79a"), hex("#9c7a50")
	switch kind {
	case sim.Stick:
		for i := 0; i < 12; i++ {
			fill(img, 2+i, 13-i, 2, 2, wood)
			img.Set(3+i, 14-i, edge)
		}
		fill(img, 11, 1, 4, 4, wood)
	case sim.Blowgun:
		fill(img, 1, 7, 14, 3, wood)
		fill(img, 1, 9, 14, 1, edge)
		fill(img, 5, 7, 1, 3, edge)
		fill(img, 10, 7, 1, 3, edge)
		fill(img, 14, 6, 1, 5, wood)
	case sim.CocoGun: // un coco con cañón de bambú
		fill(img, 6, 5, 9, 4, hex("#9fc46a"))
		fill(img, 10, 5, 1, 4, hex("#6f9443"))
		fill(img, 14, 4, 1, 6, hex("#6f9443"))
		disc(img, 5, 7, 4, hex("#a8744a"))
		fill(img, 3, 10, 3, 5, edge)
	case sim.PeanutGun:
		fill(img, 5, 5, 11, 2, hex("#d8b06a"))
		fill(img, 5, 8, 11, 2, hex("#d8b06a"))
		fill(img, 5, 7, 10, 1, edge)
		fill(img, 0, 7, 6, 4, wood)
		fill(img, 0, 9, 3, 4, edge)
	case sim.PineGun:
		fill(img, 1, 5, 14, 6, hex("#f0c040"))
		for i := 2; i < 14; i += 3 {
			fill(img, i, 5, 1, 6, hex("#c08a28"))
		}
		fill(img, 0, 4, 2, 8, hex("#5da23c"))
		fill(img, 14, 4, 2, 8, hex("#c08a28"))
		fill(img, 5, 11, 2, 4, edge)
	case sim.Coconut:
		disc(img, 8, 9, 5, hex("#a8744a"))
		disc(img, 6, 7, 1, hex("#e0b080"))
		fill(img, 8, 1, 1, 3, wood)
		fill(img, 9, 0, 3, 2, hex("#ff7a30"))
	}
	return img
}

func paintMonkey(p pose, species string) *image.RGBA {
	gorilla := species == "gorila"
	img := image.NewRGBA(image.Rect(0, 0, spriteW, spriteH))
	fur, dark := color.RGBA{}, color.RGBA{}
	if gorilla {
		fur, dark = hex("#4c4f5a"), hex("#30323a")
	} else {
		fur, dark = hex("#d9b27a"), hex("#a67c46")
	}
	skin, black, white := hex("#e8b98a"), hex("#1d1410"), hex("#ffffff")
	rect := func(x, y, w, h int, c color.RGBA) {
		for j := y; j < y+h; j++ {
			for i := x; i < x+w; i++ {
				img.Set(i, j, c)
			}
		}
	}

	// Ni el gibón ni el gorila tienen cola: son simios. La del mono araña llegará con él.

	// Piernas y brazo trasero según la postura.
	switch p {
	case poseRun1:
		rect(9, 19, 3, 3, dark)
		rect(7, 21, 4, 2, skin)
		rect(16, 19, 3, 3, fur)
		rect(17, 21, 4, 2, skin)
	case poseRun2:
		rect(12, 19, 3, 4, dark)
		rect(14, 19, 3, 4, fur)
		rect(13, 22, 5, 1, skin)
	case poseJump:
		rect(9, 19, 3, 2, dark)
		rect(8, 20, 3, 2, skin)
		rect(15, 19, 4, 2, fur)
		rect(18, 19, 3, 2, skin)
	default:
		rect(10, 19, 3, 3, dark)
		rect(15, 19, 3, 3, fur)
		rect(10, 22, 4, 1, skin)
		rect(15, 22, 4, 1, skin)
	}

	// Cuerpo y barriga.
	if gorilla { // ancho y de espalda plateada
		rect(7, 11, 13, 9, fur)
		rect(7, 11, 4, 7, hex("#8d929e"))
		rect(14, 13, 5, 5, dark)
	} else {
		rect(10, 12, 8, 8, fur)
		rect(13, 14, 4, 5, skin)
	}

	// Cabeza: orejas, pelo, cara y ojo.
	rect(7, 4, 3, 4, skin)
	rect(7, 4, 1, 1, dark)
	rect(9, 1, 11, 11, fur)
	rect(10, 0, 8, 1, fur)
	rect(13, 3, 7, 5, skin)
	rect(12, 7, 9, 4, skin)
	rect(14, 4, 2, 3, white)
	rect(18, 4, 2, 3, white)
	rect(15, 5, 1, 2, black)
	rect(19, 5, 1, 2, black)
	rect(15, 9, 5, 1, black)

	if gorilla { // cresta y ceño
		rect(10, 0, 7, 2, dark)
		rect(13, 3, 7, 1, dark)
	} else { // ceja blanca del gibón
		rect(13, 2, 7, 1, white)
	}

	// Brazo delantero.
	switch p {
	case poseClimb1:
		rect(18, 5, 3, 9, dark)
		rect(18, 3, 3, 3, skin)
		rect(8, 13, 3, 5, dark)
	case poseClimb2:
		rect(18, 11, 3, 5, dark)
		rect(20, 10, 3, 3, skin)
		rect(7, 6, 3, 8, dark)
		rect(7, 4, 3, 3, skin)
	case poseJump:
		rect(18, 10, 4, 3, dark)
		rect(21, 8, 3, 3, skin)
	case poseRun1:
		rect(17, 13, 4, 3, dark)
		rect(20, 13, 2, 3, skin)
	default:
		if gorilla { // apoya los nudillos
			rect(18, 13, 4, 8, dark)
			rect(18, 20, 4, 3, skin)
		} else { // brazos larguísimos
			rect(8, 13, 3, 8, dark)
			rect(8, 20, 3, 3, skin)
		}
	}
	return img
}

func hex(s string) color.RGBA {
	c := color.RGBA{A: 255}
	if _, err := fmt.Sscanf(s, "#%02x%02x%02x", &c.R, &c.G, &c.B); err != nil {
		panic(fmt.Sprintf("color %q: se espera #rrggbb", s))
	}
	return c
}

func shade(c color.RGBA, f float64) color.RGBA {
	m := func(v uint8) uint8 { return uint8(math.Min(255, float64(v)*f)) }
	return color.RGBA{m(c.R), m(c.G), m(c.B), c.A}
}

func mix(a, b color.RGBA, t float64) color.RGBA {
	t = math.Max(0, math.Min(1, t))
	m := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t) }
	return color.RGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), 255}
}
