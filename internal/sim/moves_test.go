package sim

import (
	"math"
	"testing"

	"monke/internal/world"
)

// until avanza hasta que pase algo, como mucho esos segundos.
func (a *Arena) until(seconds float64, ok func() bool, ps ...*Player) bool {
	for i := 0; i < int(seconds*TickRate); i++ {
		if ok() {
			return true
		}
		a.Tick(ps)
	}
	return ok()
}

func (a *Arena) heard(kind string) bool {
	for _, e := range a.Events {
		if e.Kind == kind {
			return true
		}
	}
	return false
}

func TestBoarWarnsThenCharges(t *testing.T) {
	a, p := arena()
	e := a.foe(Boar, NoTrait, p, 120)
	if !a.until(1, func() bool { return e.Act == Windup }, p) || !a.heard("snort") {
		t.Fatal("no avisa")
	}
	x := e.X
	if !a.until(1.5, func() bool { return e.Act == Rush }, p) || math.Abs(e.X-x) > 12 {
		t.Fatalf("no embiste, o se mueve avisando: %v px", e.X-x)
	}
	p.Y -= 200 // el mono salta: pasa de largo sin girar
	if !a.until(1, func() bool { return e.X < p.X-20 }, p) {
		t.Error("no sigue recto")
	}
}

func TestBoarCrashesAndTramples(t *testing.T) {
	a, p := arena()
	p.X, p.Inv = 12*world.Size, 99
	for y := 16; y < 20; y++ {
		a.World.Set(9, y, world.Stone)
	}
	e := a.foe(Boar, NoTrait, p, 130)
	snake := a.foe(Snake, NoTrait, p, 60)
	if !a.until(4, func() bool { return e.Stun > 0 }, p) || !a.heard("stomp") {
		t.Fatal("no se aturde contra la pared")
	}
	if snake.HP == snake.MaxHP {
		t.Error("no atropella a la serpiente")
	}
	if a.blocked(e.X, e.Y, e.W, e.H) {
		t.Error("acaba dentro de la pared")
	}
}

func TestSnakeAmbushes(t *testing.T) {
	a, p := arena()
	e := a.foe(Snake, NoTrait, p, 95)
	for i := 0; i < 2*TickRate; i++ {
		a.Tick([]*Player{p})
	}
	if gap(e, p) < 80 || e.Act != Roam {
		t.Fatalf("no espera quieta: a %.0f px, hace %d", gap(e, p), e.Act)
	}
	hp := p.HP
	p.X += 30
	if !a.until(1, func() bool { return e.Act == Rush && !e.Grounded }, p) {
		t.Fatal("no salta al acercarse")
	}
	if !a.until(1, func() bool { return p.HP < hp }, p) {
		t.Error("el salto no acierta a un mono quieto")
	}
	if !a.until(2, func() bool { return e.Act == Rest }, p) {
		t.Error("no descansa")
	}
}

func TestBatSleepsDivesAndLeaves(t *testing.T) {
	a, p := arena()
	for x := 0; x < 40; x++ {
		a.World.Set(x, 13, world.Stone)
	}
	e := a.Spawn(Bat, p.X+95, 14*world.Size)
	e.do(Asleep, 0)
	hp := p.HP
	for i := 0; i < 2*TickRate; i++ {
		a.Tick([]*Player{p})
	}
	if e.Act != Asleep || e.Y != 14*world.Size {
		t.Fatal("no duerme quieto")
	}
	p.X += 70
	if !a.until(4, func() bool { return e.Act == Rush }, p) || !a.heard("squeak") {
		t.Fatal("no baja en picado")
	}
	if !a.until(8, func() bool { return p.HP < hp }, p) {
		t.Error("nunca acierta a un mono quieto")
	}
	if !a.until(3, func() bool { return e.Act == Rest }, p) {
		t.Fatal("no se aleja")
	}
	p.X = 0
	e.X = 30 * world.Size
	if !a.until(20, func() bool { return e.Act == Asleep }, p) {
		t.Errorf("sin nadie cerca no vuelve a dormir: y=%.1f", e.Y/world.Size)
	}
}

func TestShoutMatters(t *testing.T) {
	a, p := arena()
	a.World.Set(27, 11, world.Stone)
	bat := a.Spawn(Bat, 27*world.Size+2, 12*world.Size)
	bat.do(Asleep, 0)
	coward := a.foe(Snake, Coward, p, 100)
	boar := a.foe(Boar, NoTrait, p, -160)
	calm := a.foe(Snake, NoTrait, p, 105)
	a.round(Input{Shout: true}, p)
	if bat.Act == Asleep {
		t.Error("no despierta al murciélago")
	}
	if coward.Mood() != Fleeing || calm.Mood() != Calm {
		t.Error("solo espanta a los cobardes")
	}
	if boar.alert == 0 {
		t.Error("no atrae al jabalí")
	}
	yells := 0
	for i := 0; i < 2*TickRate; i++ { // con la tecla mantenida: un efecto por grito
		a.round(Input{Shout: true}, p)
	}
	for _, e := range a.Events {
		if e.Kind == "yell" {
			yells++
		}
	}
	if yells != 2 {
		t.Errorf("%d gritos en 2 s", yells)
	}
}

// Antes, una serpiente saltaba para siempre delante de un escalón.
func TestEnemiesClimbSteps(t *testing.T) {
	for _, kind := range []int{Snake, Boar} {
		a, p := arena()
		p.Inv = 999
		for x := 26; x < 40; x++ {
			a.World.Set(x, 19, world.Dirt)
		}
		p.X, p.Y = 35*world.Size, 19*world.Size-PlayerH
		e := a.Spawn(kind, 23*world.Size, 20*world.Size-EnemyKinds[kind].H)
		e.alert = 99
		if !a.until(8, func() bool { return e.Grounded && e.X > 28*world.Size }, p) {
			t.Errorf("%s no sube el escalón: x=%.1f", e.kind().Name, e.X/world.Size)
		}
	}
}

func TestBatsSpawnHanging(t *testing.T) {
	w := world.Generate(400, 200, 1)
	a, p := arena()
	a.World = w
	hung, bats := 0, 0
	for x := 40; x < 360; x += 12 {
		for y := w.Surface[x] + 12; y < 180; y += 9 {
			if w.Solid(x, y) {
				continue
			}
			p.X, p.Y = float64(x*world.Size), float64(y*world.Size)
			a.Enemies = nil
			a.spawnNear(p, []*Player{p})
			for _, e := range a.Enemies {
				if e.Kind != Bat {
					continue
				}
				bats++
				if e.Act == Asleep {
					hung++
					if !a.roofed(e) || a.blocked(e.X, e.Y, e.W, e.H) || gap(e, p) < 300 {
						t.Fatalf("mal colgado en %.1f, %.1f", e.X/world.Size, e.Y/world.Size)
					}
				}
			}
		}
	}
	if bats < 25 || hung < bats*2/3 {
		t.Errorf("%d de %d murciélagos colgados", hung, bats)
	}
}
