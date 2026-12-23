package sim

import (
	"math/rand"
	"testing"

	"monke/internal/world"
)

// flat es un mundo de 40x30 con suelo de piedra en y=20 y el mono encima, en x=20.
func flat() (*world.World, *Player) {
	w := world.New(40, 30)
	for x := 0; x < w.W; x++ {
		for y := 20; y < w.H; y++ {
			w.Set(x, y, world.Stone)
		}
	}
	p := NewPlayer(w, "")
	run(w, p, Input{}, 5)
	return w, p
}

func run(w *world.World, p *Player, in Input, ticks int) {
	for i := 0; i < ticks; i++ {
		p.Step(w, in)
	}
}

func feet(p *Player) float64 { return p.Y + PlayerH }

func TestStandsRunsAndStopsAtWall(t *testing.T) {
	w, p := flat()
	if !p.Grounded || feet(p) != 20*world.Size {
		t.Fatalf("no está de pie: %+v", p)
	}
	w.Set(25, 19, world.Stone)
	run(w, p, Input{Right: true}, 120)
	if p.X+PlayerW != 25*world.Size {
		t.Errorf("no paró en la pared: x=%v", p.X)
	}
}

func TestJumpHeight(t *testing.T) {
	peak := func(hold int) float64 {
		w, p := flat()
		best := feet(p)
		for i := 0; i < 60; i++ {
			p.Step(w, Input{Jump: i < hold})
			best = min(best, feet(p))
		}
		if !p.Grounded {
			t.Error("no volvió al suelo")
		}
		return 20*world.Size - best
	}
	long, short := peak(60), peak(3)
	if long < 2.5*world.Size || long > 4*world.Size {
		t.Errorf("salto largo de %v px", long)
	}
	if short >= long*0.7 {
		t.Errorf("el salto corto (%v) casi iguala al largo (%v)", short, long)
	}
}

func TestHoldingJumpDoesNotRepeat(t *testing.T) {
	w, p := flat()
	run(w, p, Input{Jump: true}, 100)
	if !p.Grounded {
		t.Error("sigue saltando con la tecla mantenida")
	}
}

func TestClimbTrunkAndStandOnTop(t *testing.T) {
	w, p := flat()
	for y := 10; y < 20; y++ {
		w.Set(20, y, world.Trunk)
	}
	run(w, p, Input{Up: true}, 30)
	if !p.Climbing {
		t.Fatal("no trepa")
	}
	y := p.Y
	run(w, p, Input{}, 30)
	if p.Y != y {
		t.Error("resbala al quedarse quieto")
	}
	run(w, p, Input{Up: true}, 200)
	if !p.Grounded || feet(p) != 10*world.Size {
		t.Fatalf("no quedó de pie arriba: pies=%v", feet(p))
	}
	run(w, p, Input{Down: true}, 200)
	if !p.Grounded || feet(p) != 20*world.Size {
		t.Errorf("no bajó hasta el suelo: pies=%v", feet(p))
	}
}

func TestJumpOffVine(t *testing.T) {
	w, p := flat()
	for y := 8; y < 20; y++ {
		w.Set(20, y, world.Vine)
	}
	run(w, p, Input{Up: true}, 60)
	x, y := p.X, p.Y
	run(w, p, Input{Up: true, Right: true, Jump: true}, 8)
	if p.Climbing || p.Y >= y || p.X <= x {
		t.Errorf("no saltó de la liana: %+v", p)
	}
}

func TestBreakThenPlace(t *testing.T) {
	w, p := flat()
	in := Input{Break: true, TargetX: 21, TargetY: 20}
	run(w, p, in, 10)
	if w.At(21, 20) != world.Stone || p.BreakProgress == 0 {
		t.Fatal("se rompió demasiado pronto o no avanza")
	}
	run(w, p, in, 60)
	if w.At(21, 20) != world.Air || p.Blocks[world.Stone] != 1 {
		t.Fatal("no se rompió o no entregó el bloque")
	}
	put := Input{Place: true, TargetX: 21, TargetY: 20, Block: world.Stone}
	run(w, p, put, 2)
	if w.At(21, 20) != world.Stone || p.Blocks[world.Stone] != 0 {
		t.Fatal("no se colocó o no se gastó")
	}
}

func TestInvalidActions(t *testing.T) {
	w, p := flat()
	w.Set(20, 21, world.Bedrock)
	run(w, p, Input{Break: true, TargetX: 20, TargetY: 21}, 600)
	run(w, p, Input{Break: true, TargetX: 35, TargetY: 20}, 600)
	if w.At(20, 21) != world.Bedrock || w.At(35, 20) != world.Stone {
		t.Error("rompió algo irrompible o lejano")
	}
	p.Blocks[world.Dirt] = 5
	for name, c := range map[string][2]int{
		"encima del mono": {20, 19}, "en el aire": {22, 16}, "ocupado": {21, 20}, "lejos": {30, 19},
	} {
		if p.CanPlace(w, c[0], c[1], world.Dirt) {
			t.Errorf("deja colocar %s", name)
		}
	}
	if p.CanPlace(w, 22, 19, world.Stone) {
		t.Error("deja colocar un bloque que no tiene")
	}
}

func TestSwingBuildsMomentum(t *testing.T) {
	w, p := flat()
	for y := 2; y < 17; y++ {
		w.Set(20, y, world.Vine)
	}
	p.Y = 12 * world.Size
	run(w, p, Input{Up: true}, 2)
	x0 := p.X
	reach := 0.0
	for i := 0; i < 600; i++ { // empuja a favor del movimiento, como en un columpio
		p.Step(w, Input{Right: p.VX >= 0, Left: p.VX < 0})
		reach = max(reach, p.X-x0)
	}
	if !p.Swinging || reach < 4*world.Size {
		t.Fatalf("balanceo flojo: %v px, %+v", reach, p)
	}
	for i := 0; i < 600 && p.VX < 150; i++ {
		p.Step(w, Input{Right: p.VX >= 0, Left: p.VX < 0})
	}
	p.Step(w, Input{Right: true, Jump: true})
	if p.Swinging || p.VX < 150 || p.VY >= 0 {
		t.Errorf("al saltar pierde el impulso: %+v", p)
	}
}

func TestCutVineDropsMonkey(t *testing.T) {
	w, p := flat()
	for y := 2; y < 17; y++ {
		w.Set(20, y, world.Vine)
	}
	p.Y = 12 * world.Size
	run(w, p, Input{Up: true}, 2)
	run(w, p, Input{Right: true}, 10)
	w.Set(20, 4, world.Air)
	run(w, p, Input{}, 120)
	if p.Swinging || !p.Grounded {
		t.Errorf("sigue colgado: %+v", p)
	}
}

func TestBananaBuffAndPeel(t *testing.T) {
	w, p := flat()
	w.Set(20, 19, world.BananaGold)
	run(w, p, Input{}, 1)
	if p.Blocks[world.BananaGold] != 1 || w.At(20, 19) != world.Air {
		t.Fatal("no recogió la banana")
	}
	run(w, p, Input{Eat: true}, 30)
	if p.Red == 0 || p.Blue == 0 || p.Blocks[world.BananaGold] != 0 || w.At(20, 19) != world.Peel {
		t.Fatalf("mal al comer: %+v", p)
	}
	if p.Slip != 0 {
		t.Fatal("resbala con su propia cáscara sin apartarse")
	}
	friend := NewPlayer(w, "")
	friend.X -= 40
	run(w, friend, Input{Right: true}, 40)
	if friend.Slip == 0 || w.At(20, 19) != world.Air {
		t.Error("el amigo no resbaló")
	}
}

// Un mono con entradas al azar nunca debe acabar dentro de un bloque ni fuera del mapa.
func TestNeverInsideSolid(t *testing.T) {
	for seed := int64(0); seed < 20; seed++ {
		w := world.Generate(200, 120, seed)
		p := NewPlayer(w, "")
		rng := rand.New(rand.NewSource(seed))
		var in Input
		for i := 0; i < 6000; i++ {
			if i%15 == 0 {
				b := func() bool { return rng.Intn(2) == 0 }
				cx, cy := p.Center()
				in = Input{Left: b(), Right: b(), Up: b(), Down: b(), Jump: b(), Break: b(), Place: b(), Eat: b(),
					TargetX: world.ToTile(cx) + rng.Intn(7) - 3, TargetY: world.ToTile(cy) + rng.Intn(7) - 3,
					Block: world.Tile(rng.Intn(int(world.NumTiles)))}
			}
			p.Step(w, in)
			if p.Stuck(w) {
				t.Fatalf("semilla %d, tick %d: dentro de un bloque", seed, i)
			}
		}
	}
}

func TestPickWithoutCursor(t *testing.T) {
	const right, down = 1.0, 1.0
	w, p := flat()
	p.Blocks[world.Dirt] = 5
	check := func(what string, dx, dy float64, placing bool, wantX, wantY int, want bool) {
		t.Helper()
		x, y, ok := p.Pick(w, dx, dy, world.Dirt, placing)
		if ok != want || ok && (x != wantX || y != wantY) {
			t.Errorf("%s: %d,%d %v; quería %d,%d %v", what, x, y, ok, wantX, wantY, want)
		}
	}
	check("romper al aire", right, 0, false, 0, 0, false)
	check("romper el suelo", 0, down, false, 20, 20, true)
	check("poner al lado", right, 0, true, 21, 19, true)
	check("poner en el suelo macizo", 0, down, true, 0, 0, false)

	w.Set(23, 19, world.Stone)
	w.Set(24, 19, world.Stone)
	check("romper la primera pared", right, 0, false, 23, 19, true)
	w.Set(23, 19, world.Bedrock)
	check("raíz eterna", right, 0, false, 0, 0, false)
	w.Set(23, 19, world.Air)
	w.Set(24, 19, world.Air)
	w.Set(27, 19, world.Stone)
	check("pared lejana", right, 0, false, 0, 0, false)

	for y := 17; y < 20; y++ {
		w.Set(20, y, world.Trunk)
	}
	check("trepando, el tronco de arriba y no el propio", 0, -1, false, 20, 17, true)

	for x := 20; x < w.W; x++ { // sin tronco, y con el vacío a la derecha
		for y := 17; y < w.H; y++ {
			if x > 20 || y < 20 {
				w.Set(x, y, world.Air)
			}
		}
	}
	check("puente desde un borde", 0.707, 0.707, true, 21, 20, true)
}
