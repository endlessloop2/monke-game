package client

import (
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"monke/internal/sim"
	"monke/internal/world"
)

// Mando de tipo Xbox, con los botones de pelea como en Brawlhalla: A salta, X ataca e Y, B
// y LB lanzan las habilidades. Los gatillos son solo para los bloques. Toma el relevo del
// teclado al usarlo y se lo devuelve al tocar una tecla, el ratón o la pantalla.

const (
	padA     = ebiten.StandardGamepadButtonRightBottom
	padB     = ebiten.StandardGamepadButtonRightRight
	padX     = ebiten.StandardGamepadButtonRightLeft
	padY     = ebiten.StandardGamepadButtonRightTop
	padLB    = ebiten.StandardGamepadButtonFrontTopLeft
	padRB    = ebiten.StandardGamepadButtonFrontTopRight
	padLT    = ebiten.StandardGamepadButtonFrontBottomLeft
	padRT    = ebiten.StandardGamepadButtonFrontBottomRight
	padL3    = ebiten.StandardGamepadButtonLeftStick // pulsar la palanca
	padR3    = ebiten.StandardGamepadButtonRightStick
	padBack  = ebiten.StandardGamepadButtonCenterLeft
	padStart = ebiten.StandardGamepadButtonCenterRight
	padUp    = ebiten.StandardGamepadButtonLeftTop
	padDown  = ebiten.StandardGamepadButtonLeftBottom
	padLeft  = ebiten.StandardGamepadButtonLeftLeft
	padRight = ebiten.StandardGamepadButtonLeftRight
)

const deadZone = 0.3 // las palancas gastadas no vuelven del todo al centro

var padHelp = []string{
	"Palanca izq.: moverse y trepar    A: saltar",
	"X: atacar    Y, B, LB: habilidades (ver Start)",
	"RT: romper    LT: colocar",
	"Palanca der.: apuntar (RB ataca sin soltarla)",
	"Cruceta a los lados: elegir    Arriba: arma",
	"Cruceta abajo: comer banana, o dársela a un animal",
	"Pulsa una palanca hacia dentro: ¡UH UH AH AH!",
	"Start: tu mono    Back: ocultar",
}

type pad struct {
	on     bool
	aiming bool // con la palanca derecha
	mx, my int  // dónde estaba el ratón, para notar si se mueve

	focus     int // acción señalada en el panel
	dir, wait int // hacia dónde se recorre el panel y ticks hasta el siguiente paso

	note      string // aviso de mando conectado
	noteUntil int
}

// padState es lo que hace un mando en este tick.
type padState struct {
	lx, ly, rx, ry float64 // palancas; 0 dentro de la zona muerta
	held, hit      [ebiten.StandardGamepadButtonMax + 1]bool
}

func (s *padState) used() bool {
	for _, h := range s.held {
		if h {
			return true
		}
	}
	return s.lx != 0 || s.ly != 0 || s.rx != 0 || s.ry != 0
}

// readPad añade a la entrada lo que haga el mando.
func (g *Game) readPad(in *sim.Input) {
	g.greetPads()
	s := pollPad()
	mx, my := ebiten.CursorPosition()
	moved := mx != g.pad.mx || my != g.pad.my
	g.pad.mx, g.pad.my = mx, my
	switch {
	case s.used():
		g.pad.on, g.touch.on = true, false
	case moved, len(inpututil.AppendPressedKeys(nil)) > 0, len(ebiten.AppendTouchIDs(nil)) > 0,
		ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft), ebiten.IsMouseButtonPressed(ebiten.MouseButtonRight):
		g.pad.on = false
	}
	if g.pad.on {
		g.applyPad(s, in)
	}
}

// pollPad lee el primer mando que se esté usando.
func pollPad() padState {
	for _, id := range ebiten.AppendGamepadIDs(nil) {
		if !ebiten.IsStandardGamepadLayoutAvailable(id) {
			continue
		}
		stick := func(h, v ebiten.StandardGamepadAxis) (x, y float64) {
			x, y = ebiten.StandardGamepadAxisValue(id, h), ebiten.StandardGamepadAxisValue(id, v)
			if math.Hypot(x, y) < deadZone {
				return 0, 0
			}
			return x, y
		}
		var s padState
		s.lx, s.ly = stick(ebiten.StandardGamepadAxisLeftStickHorizontal, ebiten.StandardGamepadAxisLeftStickVertical)
		s.rx, s.ry = stick(ebiten.StandardGamepadAxisRightStickHorizontal, ebiten.StandardGamepadAxisRightStickVertical)
		for b := range s.held {
			s.held[b] = ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButton(b))
			s.hit[b] = inpututil.IsStandardGamepadButtonJustPressed(id, ebiten.StandardGamepadButton(b))
		}
		if s.used() {
			return s
		}
	}
	return padState{}
}

// greetPads avisa al conectar un mando, y también si no se sabe qué botón es cada cual.
func (g *Game) greetPads() {
	for _, id := range inpututil.AppendJustConnectedGamepadIDs(nil) {
		name := []rune(ebiten.GamepadName(id))
		short := string(name[:min(len(name), 32)])
		switch {
		case ebiten.IsStandardGamepadLayoutAvailable(id):
			g.pad.note = "Mando conectado: " + short
		case ebiten.GamepadButtonCount(id) >= 10: // con menos será un panel táctil o similar
			g.pad.note = "No reconozco este mando: " + short
		default:
			continue
		}
		g.pad.noteUntil = g.ticks + 5*sim.TickRate
	}
}

// applyPad traduce el mando a las mismas órdenes que dan teclado y ratón.
func (g *Game) applyPad(s padState, in *sim.Input) {
	g.pad.aiming = false
	in.TargetX, in.TargetY = -1, -1
	me := g.net.Me
	if me == nil || g.net.World == nil {
		return
	}
	if s.hit[padStart] {
		g.panel = !g.panel
		return
	}
	if g.panel {
		g.padPanel(s)
		return
	}
	if s.hit[padBack] {
		g.hideHelp = !g.hideHelp
	}
	if s.hit[padLeft] {
		g.selected = (g.selected + len(hotbar) - 1) % len(hotbar)
	}
	if s.hit[padRight] {
		g.selected = (g.selected + 1) % len(hotbar)
	}
	if s.hit[padUp] {
		g.nextWeapon()
	}

	in.Left = in.Left || s.lx < -deadZone
	in.Right = in.Right || s.lx > deadZone
	in.Up = in.Up || s.ly < -0.5
	in.Down = in.Down || s.ly > 0.5
	in.Jump = in.Jump || s.held[padA]
	in.Eat = in.Eat || s.held[padDown]
	in.Shout = in.Shout || s.held[padL3] || s.held[padR3]
	for i, b := range []ebiten.StandardGamepadButton{padY, padB, padLB} {
		if s.hit[b] {
			in.Skill = i + 1
		}
	}

	// Se mira hacia la palanca derecha; si está suelta, hacia donde se camina.
	dx, dy := 1.0, 0.0
	switch {
	case s.rx != 0 || s.ry != 0:
		g.pad.aiming = true
		d := math.Hypot(s.rx, s.ry)
		dx, dy = s.rx/d, s.ry/d
	case s.lx != 0 || s.ly != 0: // en ocho direcciones, para que el pulso no cambie de casilla
		a := math.Round(math.Atan2(s.ly, s.lx)/(math.Pi/4)) * math.Pi / 4
		dx, dy = math.Cos(a), math.Sin(a)
	case me.FacingLeft:
		dx = -1
	}
	cx, cy := me.Center()
	in.AimX, in.AimY = int(math.Round(cx+dx*100)), int(math.Round(cy+dy*100))
	if fx, fy, dist := g.nearestFoe(); !g.pad.aiming && !math.IsInf(dist, 1) {
		in.AimX, in.AimY = int(fx), int(fy)
	}

	// Atacar y romper van por separado: con cualquier arma, y sin importar el hueco elegido.
	in.Attack = in.Attack || s.held[padX] || s.held[padRB]
	in.Break = s.held[padRT]
	in.Place = s.hit[padLT] // uno por pulsación: el hueco elegido cambia al llenarlo

	block := hotbar[g.selected]
	placing := block != world.Air && !block.Info().Item && (in.Place || !in.Break)
	if x, y, ok := me.Pick(g.net.World, dx, dy, block, placing); ok {
		in.TargetX, in.TargetY, in.Block = x, y, block
	}
}

// padPanel recorre el panel: LB y RB cambian de pestaña, A elige y B cierra.
func (g *Game) padPanel(s padState) {
	switch {
	case s.hit[padB]:
		g.panel = false
		return
	case s.hit[padLB]:
		g.openTab((g.tab + len(tabs) - 1) % len(tabs))
	case s.hit[padRB]:
		g.openTab((g.tab + 1) % len(tabs))
	}
	dir := 0
	if s.held[padUp] || s.ly < -0.5 {
		dir = -1
	} else if s.held[padDown] || s.ly > 0.5 {
		dir = 1
	}
	step := 0
	if g.pad.wait--; dir != g.pad.dir { // el primer paso es inmediato; mantener, repite
		step, g.pad.dir, g.pad.wait = dir, dir, 20
	} else if g.pad.wait <= 0 {
		step, g.pad.wait = dir, 6
	}
	items := g.items()
	if len(items) == 0 {
		return
	}
	g.pad.focus = max(0, min(len(items)-1, g.pad.focus+step))
	if g.tab == tabSkills && g.pad.focus > 0 {
		g.skillInfo = sim.SkillsOf(g.net.Me.Species)[g.pad.focus-1]
	}
	if s.hit[padA] {
		items[g.pad.focus].do()
	}
}

// drawPadFocus señala la acción elegida y recuerda los botones, bajo el panel en x, y.
func (g *Game) drawPadFocus(screen *ebiten.Image, x, y float64) {
	if !g.pad.on {
		return
	}
	if items := g.items(); g.pad.focus < len(items) {
		b := items[g.pad.focus]
		if g.tab == tabSkills && g.pad.focus > 0 {
			b.x, b.w = x, panelW // la fila entera, no solo su botón
		}
		vector.StrokeRect(screen, float32(b.x)+1.5, float32(b.y)+0.5, float32(b.w)-3, float32(b.h)-1, 1, hex("#ffd23f"), false)
	}
	s := "Arriba, abajo: mover    A: elegir    LB, RB: pestaña    B: cerrar"
	label(screen, s, x+(panelW-textW(s))/2, y+panelH-1)
}

// drawPadAim pinta una mira mientras se apunta con la palanca derecha.
func (g *Game) drawPadAim(screen *ebiten.Image, camX, camY float64) {
	if !g.pad.on || !g.pad.aiming {
		return
	}
	cx, cy := g.net.Me.Center()
	a := math.Atan2(float64(g.input.AimY)-cy, float64(g.input.AimX)-cx)
	x, y := cx+g.errX-camX+math.Cos(a)*44, cy+g.errY-camY+math.Sin(a)*44
	vector.StrokeCircle(screen, float32(x), float32(y), 3.5, 1.5, hex("#ffd23f"), true)
}
