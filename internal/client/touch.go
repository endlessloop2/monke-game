package client

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"monke/internal/sim"
	"monke/internal/world"
)

// Mandos para tablet: palanca a la izquierda, botones a la derecha, y tocar el
// mundo rompe o coloca según el botón de modo. Aparecen con el primer toque.

type role int

const (
	roleWorld role = iota
	roleStick
	roleJump
	roleEat
	roleShout
	roleAttack
	roleMode
	roleSkill1
	roleSkill2
	roleSkill3
	roleNone // ya hizo su efecto al pulsar
)

type finger struct {
	role   role
	x0, y0 float64
}

type touch struct {
	on      bool
	placing bool
	fingers map[ebiten.TouchID]finger
}

const stickR = 28.0

type button struct {
	role  role
	x, y  float64
	r     float64
	label string
}

func (g *Game) buttons() []button {
	x, h := float64(g.w)-30, float64(ScreenH)
	mode := "Romper"
	if g.touch.placing {
		mode = "Poner"
	}
	out := []button{
		{roleJump, x, h - 32, 26, "Saltar"},
		{roleEat, x, h - 82, 20, "Comer"},
		{roleMode, x, h - 125, 20, mode},
		{roleAttack, x - 58, h - 64, 24, "Atacar"},
		{roleShout, x, h - 164, 16, "¡Uh!"},
	}
	for i, pos := range [][2]float64{{x - 52, h - 112}, {x - 98, h - 96}, {x - 112, h - 50}} {
		if s, _, ok := g.skillSlot(i); ok {
			out = append(out, button{roleSkill1 + role(i), pos[0], pos[1], 19, s.Short})
		}
	}
	return out
}

// readTouch añade a la entrada lo que hagan los dedos.
func (g *Game) readTouch(in *sim.Input) {
	t := &g.touch
	if t.fingers == nil {
		t.fingers = map[ebiten.TouchID]finger{}
	}
	for _, id := range inpututil.AppendJustPressedTouchIDs(nil) {
		t.on = true
		x, y := ebiten.TouchPosition(id)
		t.fingers[id] = g.classify(float64(x), float64(y))
	}
	if !t.on {
		return
	}
	in.AimX, in.AimY = g.autoAim()
	in.TargetX, in.TargetY = -1, -1 // sin dedo en el mundo no se apunta a nada
	held := map[ebiten.TouchID]bool{}
	for _, id := range ebiten.AppendTouchIDs(nil) {
		held[id] = true
		f, ok := t.fingers[id]
		if !ok {
			continue
		}
		tx, ty := ebiten.TouchPosition(id)
		x, y := float64(tx), float64(ty)
		switch f.role {
		case roleStick:
			dx, dy := x-f.x0, y-f.y0
			in.Left = in.Left || dx < -stickR*0.3
			in.Right = in.Right || dx > stickR*0.3
			in.Up = in.Up || dy < -stickR*0.5
			in.Down = in.Down || dy > stickR*0.5
		case roleJump:
			in.Jump = true
		case roleEat:
			in.Eat = true
		case roleShout:
			in.Shout = true
		case roleAttack:
			in.Attack = true
			in.AimX, in.AimY = g.autoAim()
		case roleSkill1, roleSkill2, roleSkill3:
			in.Skill = int(f.role-roleSkill1) + 1
			in.AimX, in.AimY = g.autoAim()
		case roleWorld:
			in.TargetX, in.TargetY = g.tileAt(x, y)
			in.Place = in.Place || t.placing
			in.Break = in.Break || !t.placing
		}
	}
	for id := range t.fingers {
		if !held[id] {
			delete(t.fingers, id)
		}
	}
}

// autoAim apunta al enemigo más cercano o, si no hay, hacia delante.
func (g *Game) autoAim() (x, y int) {
	if g.net.Me == nil {
		return 0, 0
	}
	if x, y, d := g.nearestFoe(); d < math.Inf(1) {
		return int(x), int(y)
	}
	cx, cy := g.net.Me.Center()
	if g.net.Me.FacingLeft {
		return int(cx - 60), int(cy)
	}
	return int(cx + 60), int(cy)
}

// nearestFoe es el centro del enemigo a la vista más cercano y su distancia, infinita si no hay.
func (g *Game) nearestFoe() (x, y, dist float64) {
	const sight = 170
	dist = math.Inf(1)
	cx, cy := g.net.Me.Center()
	for _, e := range g.net.Enemies {
		if e.Mood == sim.Fused || e.Ally {
			continue // ya está vencido, o de nuestro lado
		}
		w, h := e.Size()
		ex, ey := e.X+w/2, e.Y+h/2
		if d := math.Hypot(ex-cx, ey-cy); d < min(dist, sight) && g.net.World.Clear(cx, cy, ex, e.Y+1) {
			x, y, dist = ex, ey, d
		}
	}
	return x, y, dist
}

func (g *Game) classify(x, y float64) finger {
	if g.panel && g.press(x, y) { // el panel tapa los botones
		return finger{role: roleNone}
	}
	for _, b := range g.buttons() {
		if math.Hypot(x-b.x, y-b.y) <= b.r+3 {
			if b.role == roleMode {
				g.touch.placing = !g.touch.placing
			}
			return finger{role: b.role}
		}
	}
	if g.press(x, y) {
		return finger{role: roleNone}
	}
	if x < float64(g.w)*0.3 && y > ScreenH*0.45 {
		return finger{roleStick, x, y}
	}
	return finger{role: roleWorld}
}

func (g *Game) drawTouch(screen *ebiten.Image) {
	if !g.touch.on || g.panel {
		return
	}
	soft, line := color.RGBA{0, 0, 0, 90}, color.RGBA{200, 200, 200, 200}
	circle := func(x, y, r float64) {
		vector.FillCircle(screen, float32(x), float32(y), float32(r), soft, true)
		vector.StrokeCircle(screen, float32(x), float32(y), float32(r), 1, line, true)
	}
	x, y, kx, ky := 40.0, ScreenH-42.0, 0.0, 0.0
	for id, f := range g.touch.fingers {
		if f.role == roleStick {
			tx, ty := ebiten.TouchPosition(id)
			x, y = f.x0, f.y0
			kx, ky = float64(tx)-x, float64(ty)-y
			if d := math.Hypot(kx, ky); d > stickR {
				kx, ky = kx*stickR/d, ky*stickR/d
			}
		}
	}
	circle(x, y, stickR)
	circle(x+kx, y+ky, 11)
	for _, b := range g.buttons() {
		circle(b.x, b.y, b.r)
		if b.role >= roleSkill1 && b.role <= roleSkill3 {
			_, ready, _ := g.skillSlot(int(b.role - roleSkill1))
			rect(screen, b.x-14, b.y+8, 28*ready, 2, hex("#ffd23f"))
		}
		label(screen, b.label, b.x-textW(b.label)/2, b.y-8)
	}
}

func (g *Game) tileAt(x, y float64) (tx, ty int) {
	return world.ToTile(x + math.Floor(g.camX)), world.ToTile(y + math.Floor(g.camY))
}
