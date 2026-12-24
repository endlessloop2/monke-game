// Package client dibuja el juego y lee teclado, ratón, dedos y mando. Las reglas están en sim.
package client

import (
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"monke/internal/netplay"
	"monke/internal/proto"
	"monke/internal/sim"
	"monke/internal/world"
)

// ScreenH es la altura interna en píxeles; la ventana la amplía. El ancho se adapta
// a la forma de la pantalla, para llenar tanto un monitor como una tablet.
const ScreenH = 270

// hotbar es lo que se puede elegir con 1-9 y 0. El primer hueco es el arma (Air).
var hotbar = []world.Tile{
	world.Air, world.Dirt, world.Stone, world.Trunk, world.Leaves, world.Vine,
	world.BananaRed, world.BananaBlue, world.BananaGreen, world.BananaGold,
}

// Game implementa ebiten.Game.
type Game struct {
	net        *netplay.Client
	seen       *world.World // para centrar la cámara al entrar en un mundo
	sprites    *sprites
	w          int
	camX, camY float64
	errX, errY float64 // corrección de la red que aún se está disimulando
	smooth     map[int]smoothed
	selected   int
	wheel      float64
	hideHelp   bool
	console    console
	uiClick    bool
	ticks      int
	touchStart int
	input      sim.Input
	touch      touch
	pad        pad

	audio     *speaker
	ears      ears
	sparks    []spark
	enemies   map[int]smoothed
	critters  map[int]smoothed
	signs     []sign // letreros de enemigos de este fotograma
	panel     bool
	fight     int // ticks que quedan de música de combate
	weapon    int
	tab       int
	skillInfo int // la que se explica en el panel

	// Pedidos desde el panel, por enviar.
	upgrade, learn int
	forget         bool
}

// smoothed es la posición dibujada de un mono y el avance de su animación.
type smoothed struct{ x, y, anim float64 }

func New(net *netplay.Client) *Game {
	return &Game{net: net, sprites: newSprites(), w: 480, smooth: map[int]smoothed{}, audio: newSpeaker()}
}

func (g *Game) Layout(outW, outH int) (int, int) {
	if outW > 0 && outH > 0 {
		g.w = max(360, min(640, outW*ScreenH/outH))
	}
	return g.w, ScreenH
}

var digits = []ebiten.Key{ebiten.KeyDigit1, ebiten.KeyDigit2, ebiten.KeyDigit3, ebiten.KeyDigit4, ebiten.KeyDigit5,
	ebiten.KeyDigit6, ebiten.KeyDigit7, ebiten.KeyDigit8, ebiten.KeyDigit9, ebiten.KeyDigit0}

func (g *Game) Update() error {
	g.ticks++
	if g.updateConsole() {
		return g.advance(sim.Input{Weapon: g.weapon, TargetX: -1, TargetY: -1})
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF11) {
		ebiten.SetFullscreen(!ebiten.IsFullscreen())
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyH) {
		g.hideHelp = !g.hideHelp
	}
	for i := range hotbar {
		if inpututil.IsKeyJustPressed(digits[i]) {
			g.selected = i
		}
	}
	for key, do := range map[ebiten.Key]func(){
		ebiten.KeyM: g.audio.toggleMusic, ebiten.KeyN: g.audio.toggleEffects,
		ebiten.KeyR: g.nextWeapon, ebiten.KeyTab: func() { g.panel = !g.panel },
	} {
		if inpututil.IsKeyJustPressed(key) {
			do()
		}
	}
	// La rueda llega en fracciones con algunos ratones: se acumula hasta un paso.
	_, dy := ebiten.Wheel()
	g.wheel += dy
	if math.Abs(g.wheel) >= 1 {
		step := -int(math.Copysign(1, g.wheel))
		g.selected = (g.selected + step + len(hotbar)) % len(hotbar)
		g.wheel = 0
	}

	wasTouch := g.touch.on
	in := g.readInput()
	if g.touch.on && !wasTouch {
		g.touchStart = g.ticks
	}
	return g.advance(in)
}

// advance juega un tick con esa entrada y actualiza cámara, sonidos y efectos.
func (g *Game) advance(in sim.Input) error {
	g.input = in
	g.net.Tick(in)
	if g.net.World == nil || g.net.Me == nil {
		return nil
	}

	// Las correcciones pequeñas se reparten en varios fotogramas; las grandes, de golpe.
	g.errX, g.errY = (g.errX+g.net.ErrX)*0.85, (g.errY+g.net.ErrY)*0.85
	if math.Hypot(g.errX, g.errY) > 64 {
		g.errX, g.errY = 0, 0
	}
	g.smoothMonkeys()
	g.listen(g.monkeys())
	g.updateSparks()
	g.audio.update(g.mood())

	tx, ty := g.cameraTarget()
	follow := 0.12
	if g.seen != g.net.World {
		g.seen, follow = g.net.World, 1
	}
	g.camX += (tx - g.camX) * follow
	g.camY += (ty - g.camY) * follow
	return nil
}

func (g *Game) smoothMonkeys() {
	glide := func(old map[int]smoothed, id int, x, y float64) smoothed {
		p, ok := old[id]
		if !ok || math.Hypot(x-p.x, y-p.y) > 100 {
			p.x, p.y = x, y
		}
		p.anim += math.Abs(x - p.x)
		p.x += (x - p.x) * 0.35
		p.y += (y - p.y) * 0.35
		return p
	}
	foes, critters := map[int]smoothed{}, map[int]smoothed{}
	for _, e := range g.net.Enemies {
		foes[e.ID] = glide(g.enemies, e.ID, e.X, e.Y)
	}
	for _, c := range g.net.Critters {
		critters[c.ID] = glide(g.critters, c.ID, c.X, c.Y)
	}
	g.enemies, g.critters = foes, critters

	next := map[int]smoothed{}
	walk := func(anim float64, v proto.View) float64 {
		d := math.Abs(v.VX)
		if v.Climbing {
			d += math.Abs(v.VY)
		}
		return anim + d/sim.TickRate
	}
	for _, o := range g.net.Others {
		p, ok := g.smooth[o.ID]
		if !ok || math.Hypot(o.X-p.x, o.Y-p.y) > 100 {
			p.x, p.y = o.X, o.Y
		}
		p.x += (o.X - p.x) * 0.35
		p.y += (o.Y - p.y) * 0.35
		p.anim = walk(p.anim, o)
		next[o.ID] = p
	}
	id := g.net.ID
	next[id] = smoothed{anim: walk(g.smooth[id].anim, proto.ViewOf(id, "", g.net.Me))}
	g.smooth = next
}

func (g *Game) readInput() sim.Input {
	any := func(keys ...ebiten.Key) bool {
		for _, k := range keys {
			if ebiten.IsKeyPressed(k) {
				return true
			}
		}
		return false
	}
	mx, my := ebiten.CursorPosition()
	x, y := g.tileAt(float64(mx), float64(my))
	left := ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		g.uiClick = g.press(float64(mx), float64(my))
	}
	left = left && !g.uiClick // un clic en un botón no rompe lo que haya detrás
	in := sim.Input{
		Left:    any(ebiten.KeyA, ebiten.KeyArrowLeft),
		Right:   any(ebiten.KeyD, ebiten.KeyArrowRight),
		Up:      any(ebiten.KeyW, ebiten.KeyArrowUp),
		Down:    any(ebiten.KeyS, ebiten.KeyArrowDown),
		Jump:    any(ebiten.KeySpace),
		Break:   left && (g.selected != 0 || g.weapon == sim.Stick),
		Attack:  any(ebiten.KeyF) || left && g.selected == 0,
		AimX:    mx + int(math.Floor(g.camX)),
		AimY:    my + int(math.Floor(g.camY)),
		Weapon:  g.weapon,
		Upgrade: g.upgrade,
		Learn:   g.learn,
		Forget:  g.forget,
		Place:   ebiten.IsMouseButtonPressed(ebiten.MouseButtonRight),
		Eat:     any(ebiten.KeyE),
		Shout:   any(ebiten.KeyQ),
		TargetX: x,
		TargetY: y,
		Block:   hotbar[g.selected],
	}
	if in.Left || in.Right || in.Up || in.Down || in.Jump {
		g.touch.on = false // hay teclado: esconde los mandos táctiles
	}
	for i, key := range []ebiten.Key{ebiten.KeyZ, ebiten.KeyX, ebiten.KeyC} {
		if ebiten.IsKeyPressed(key) {
			in.Skill = i + 1
		}
	}
	g.upgrade, g.learn, g.forget = 0, 0, false
	g.readTouch(&in)
	g.readPad(&in)
	return in
}

// cameraTarget centra al mono sin enseñar los bordes laterales ni el fondo del mapa.
func (g *Game) cameraTarget() (x, y float64) {
	w := float64(g.w)
	cx, cy := g.net.Me.Center()
	x = math.Max(0, math.Min(cx-w/2, float64(g.net.World.W*world.Size)-w))
	y = math.Min(cy-ScreenH/2, float64(g.net.World.H*world.Size-ScreenH))
	return x, y
}
