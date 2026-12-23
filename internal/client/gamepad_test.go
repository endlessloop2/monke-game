package client

import (
	"math"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"monke/internal/netplay"
	"monke/internal/proto"
	"monke/internal/sim"
	"monke/internal/world"
)

// padGame es una partida sin pantalla ni red: suelo de piedra en y=20 y el mono encima, en x=20.
func padGame() *Game {
	w := world.New(40, 30)
	for x := 0; x < w.W; x++ {
		for y := 20; y < w.H; y++ {
			w.Set(x, y, world.Stone)
		}
	}
	g := &Game{net: &netplay.Client{World: w, Me: sim.NewPlayer(w, "gibon")}, w: 480}
	for i := 0; i < 5; i++ {
		g.net.Me.Step(w, sim.Input{})
	}
	g.pad.on = true
	return g
}

// press es un mando con esos botones recién pulsados.
func press(buttons ...ebiten.StandardGamepadButton) (s padState) {
	for _, b := range buttons {
		s.held[b], s.hit[b] = true, true
	}
	return s
}

func (g *Game) try(s padState) (in sim.Input) {
	g.applyPad(s, &in)
	return in
}

func TestPadMovesAndActs(t *testing.T) {
	g := padGame()
	if in := g.try(padState{lx: -1, ly: -0.8}); !in.Left || !in.Up || in.Right || in.Down {
		t.Errorf("palanca arriba a la izquierda: %+v", in)
	}
	if in := g.try(press(padA, padDown, padUp)); !in.Jump || !in.Eat || !in.Shout {
		t.Errorf("saltar, comer y gritar: %+v", in)
	}
	for i, b := range []ebiten.StandardGamepadButton{padX, padY, padB} {
		if in := g.try(press(b)); in.Skill != i+1 {
			t.Errorf("habilidad %d: %+v", i+1, in)
		}
	}
	// Mantener B tras cerrar el panel con él no debe lanzar la tercera habilidad.
	var held padState
	held.held[padB] = true
	if in := g.try(held); in.Skill != 0 {
		t.Errorf("habilidad sin pulsar: %+v", in)
	}
}

func TestPadHotbarAndWeapons(t *testing.T) {
	g := padGame()
	g.try(press(padLB))
	if g.selected != len(hotbar)-1 {
		t.Errorf("LB desde el primero: %d", g.selected)
	}
	g.try(press(padRB))
	if g.selected != 0 {
		t.Errorf("RB desde el último: %d", g.selected)
	}
	g.net.Me.Weapons = [sim.NumWeapons]int{1, 0, 1, 0, 0, 1}
	g.selected = 3
	for _, step := range []struct {
		b    ebiten.StandardGamepadButton
		want int
	}{{padRight, 2}, {padRight, 5}, {padRight, 0}, {padLeft, 5}, {padLeft, 2}} {
		if g.try(press(step.b)); g.weapon != step.want || g.selected != 0 {
			t.Errorf("arma %d y hueco %d; quería el arma %d", g.weapon, g.selected, step.want)
		}
	}
}

func TestPadAims(t *testing.T) {
	g := padGame()
	cx, cy := g.net.Me.Center()
	angle := func(in sim.Input) float64 { return math.Atan2(float64(in.AimY)-cy, float64(in.AimX)-cx) }
	near := func(a, b float64) bool { return math.Abs(a-b) < 0.02 }

	if a := angle(g.try(padState{lx: 1, rx: 0.5, ry: -0.5})); !near(a, -math.Pi/4) {
		t.Errorf("la palanca derecha manda: %v", a)
	}
	if a := angle(g.try(padState{lx: 0.2, ly: 0.95})); !near(a, math.Pi/2) {
		t.Errorf("sin ella, hacia donde se camina, en ocho direcciones: %v", a)
	}
	g.net.Me.FacingLeft = true
	if a := angle(g.try(press(padRT))); !near(math.Abs(a), math.Pi) {
		t.Errorf("quieto, hacia donde se mira: %v", a)
	}

	g.net.Enemies = []proto.EnemyView{{Kind: sim.Boar, X: cx + 100, Y: cy - 7, HP: 1}}
	if a := angle(g.try(press(padRT))); !near(a, 0) {
		t.Errorf("con un enemigo a la vista, hacia él: %v", a)
	}
	if a := angle(g.try(padState{ry: -1})); !near(a, -math.Pi/2) {
		t.Errorf("apuntar a mano gana al enemigo: %v", a)
	}
}

func TestPadDigsPlacesAndFights(t *testing.T) {
	g := padGame()
	g.net.World.Set(22, 19, world.Dirt)
	in := g.try(press(padRT))
	if !in.Break || !in.Attack || in.TargetX != 22 || in.TargetY != 19 {
		t.Errorf("con el palo, RT pega y rompe: %+v", in)
	}

	g.selected = 1 // tierra
	g.net.Me.Blocks[world.Dirt] = 3
	in = g.try(press(padLT))
	if !in.Place || in.Block != world.Dirt || in.TargetX != 21 || in.TargetY != 19 {
		t.Errorf("LT coloca en el primer hueco: %+v", in)
	}
	var held padState
	held.held[padLT] = true
	if in = g.try(held); in.Place {
		t.Error("mantener LT no debe seguir colocando")
	}
	if in = g.try(press(padRT)); !in.Break || in.Attack {
		t.Errorf("con un bloque elegido, RT solo rompe: %+v", in)
	}

	cx, cy := g.net.Me.Center()
	g.net.Enemies = []proto.EnemyView{{Kind: sim.Snake, X: cx - 40, Y: cy, HP: 1}}
	if in = g.try(press(padRT)); in.Break || !in.Attack || in.AimX >= int(cx) {
		t.Errorf("con un enemigo encima, RT pelea: %+v", in)
	}

	g.net.Enemies, g.selected, g.weapon = nil, 0, sim.CocoGun
	if in = g.try(press(padRT)); in.Break || !in.Attack || in.TargetX != -1 {
		t.Errorf("un arma de disparo no rompe: %+v", in)
	}
}

func TestPadPanel(t *testing.T) {
	g := padGame()
	g.try(press(padStart))
	if !g.panel {
		t.Fatal("Start no abre el panel")
	}
	in := g.try(press(padA))
	if g.upgrade != 1 || in.Jump {
		t.Errorf("A elige la primera mejora y no salta: mejora %d, %+v", g.upgrade, in)
	}

	// Mantener la palanca avanza un paso, espera y repite; no se sale de la lista.
	down := padState{ly: 1}
	g.try(down)
	g.try(down)
	if g.pad.focus != 1 {
		t.Errorf("un paso y luego espera: %d", g.pad.focus)
	}
	for i := 0; i < 300; i++ {
		g.try(down)
	}
	if last := len(g.items()) - 1; g.pad.focus != last {
		t.Errorf("no llega al final: %d de %d", g.pad.focus, last)
	}

	g.try(press(padRB))
	list := sim.SkillsOf("gibon")
	if g.tab != tabSkills || g.pad.focus != 1 {
		t.Fatalf("pestaña %d, foco %d", g.tab, g.pad.focus)
	}
	g.try(press(padDown, padA))
	if g.skillInfo != list[1] || g.learn != list[1]+1 || g.forget {
		t.Errorf("aprender la segunda: info %d, aprende %d, olvida %v", g.skillInfo, g.learn, g.forget)
	}
	g.try(press(padRB))
	if g.try(press(padA)); g.tab != tabBeasts {
		t.Errorf("pestaña %d", g.tab)
	}
	if g.try(press(padB)); g.panel {
		t.Error("B no cierra el panel")
	}
}
