package sim

import (
	"math"
	"math/rand"
	"slices"
	"testing"

	"monke/internal/world"
)

func arena() (*Arena, *Player) {
	w, p := flat()
	p.Inv = 0
	return &Arena{World: w, Rng: rand.New(rand.NewSource(1))}, p
}

// round avanza todo un tick, como el servidor.
func (a *Arena) round(in Input, ps ...*Player) {
	for i, p := range ps {
		if i > 0 {
			in = Input{}
		}
		a.Act(p, in, ps)
		p.Step(a.World, in)
	}
	a.Tick(ps)
}

func aim(e *Enemy, in Input) Input {
	x, y := e.center()
	in.Attack, in.AimX, in.AimY = true, int(x), int(y)
	return in
}

func TestStickKillsSnakeAndGivesXP(t *testing.T) {
	a, p := arena()
	e := a.Spawn(Snake, p.X+20, p.Y+PlayerH-8)
	for i := 0; i < 400 && e.HP > 0; i++ {
		a.round(aim(e, Input{}), p)
	}
	if e.HP > 0 || slices.Contains(a.Enemies, e) || p.XP != EnemyKinds[Snake].XP {
		t.Errorf("vida %v, xp %d", e.HP, p.XP)
	}
}

func TestDartNeedsBlowgun(t *testing.T) {
	a, p := arena()
	e := a.Spawn(Snake, p.X+90, p.Y+PlayerH-8)
	in := aim(e, Input{Weapon: Blowgun})
	a.round(in, p)
	if len(a.Shots) != 0 {
		t.Fatal("dispara sin tener cerbatana")
	}
	p.gainXP(p.NextLevel())
	if p.Level != 2 || p.Points != 1 || p.Weapons[Blowgun] == 0 {
		t.Fatalf("mal subida de nivel: %+v", p.Fighter)
	}
	p.Cooldown = 0
	for i := 0; i < 60 && e.HP == EnemyKinds[Snake].HP; i++ {
		a.round(aim(e, Input{Weapon: Blowgun}), p)
	}
	if e.HP == EnemyKinds[Snake].HP {
		t.Error("el dardo no acierta")
	}
}

func TestCoconutCraterAndLaunch(t *testing.T) {
	a, p := arena()
	x, y := 21, 20
	in := Input{Attack: true, Weapon: Coconut, AimX: x*world.Size + 4, AimY: y*world.Size + 8}
	a.round(in, p)
	if len(a.Shots) != 0 {
		t.Fatal("lanza cocos sin tener")
	}
	p.Blocks[world.Coconut] = 1
	hp, top := p.HP, p.Y
	for i := 0; i < 60; i++ {
		a.round(in, p)
		top = math.Min(top, p.Y)
	}
	if a.World.Solid(x, y) || p.Blocks[world.Coconut] != 0 {
		t.Error("no abrió cráter o no gastó el coco")
	}
	if top > 20*world.Size-PlayerH-30 || p.HP != hp {
		t.Errorf("no voló o se hizo daño: y=%v vida=%v", top, p.HP)
	}
}

func TestDownLosesOnlyBananasAndFriendRevives(t *testing.T) {
	a, p := arena()
	f := NewPlayer(a.World, "gorila")
	f.X = p.X + 10
	p.Blocks[world.BananaRed], p.Blocks[world.Dirt], p.Level = 3, 7, 4
	p.hurt(9999, 0)
	if !p.Down || p.Blocks[world.BananaRed] != 0 || p.Blocks[world.Dirt] != 7 || p.Level != 4 {
		t.Fatalf("mal al caer: %+v", p)
	}
	f.Blocks[world.BananaBlue] = 1
	a.round(Input{Eat: true}, f, p)
	if p.Down {
		t.Fatal("no revivió")
	}
	if f.Blue > 0 || f.Blocks[world.BananaBlue] != 0 {
		t.Error("la banana debía ser para el amigo")
	}
	p.Inv = 0
	p.hurt(9999, 0)
	for i := 0; i < 11*TickRate; i++ {
		a.round(Input{}, p)
	}
	if p.Down || p.HP != p.MaxHP {
		t.Error("no reapareció solo")
	}
}

func TestPeelStunsBoar(t *testing.T) {
	a, p := arena()
	e := a.Spawn(Boar, p.X+130, p.Y+PlayerH-14)
	a.World.Set(23, 19, world.Peel)
	for i := 0; i < 200 && e.Stun == 0; i++ {
		a.round(Input{}, p)
	}
	if e.Stun == 0 || a.World.At(23, 19) != world.Air {
		t.Error("el jabalí no resbaló")
	}
}

func TestSpeciesAndMomentum(t *testing.T) {
	w, _ := flat()
	gibon, gorila := NewPlayer(w, "gibon"), NewPlayer(w, "gorila")
	if gibon.MaxHP >= gorila.MaxHP || gibon.SwingPush <= gorila.SwingPush || gibon.Damage >= gorila.Damage {
		t.Error("las especies no se distinguen")
	}
	damage := func(vx float64) float64 {
		a := &Arena{World: w, Rng: rand.New(rand.NewSource(1))}
		e := a.Spawn(Boar, gibon.X+15, gibon.Y)
		gibon.VX, gibon.Cooldown = vx, 0
		a.attack(gibon, aim(e, Input{}))
		return EnemyKinds[Boar].HP - e.HP
	}
	if slow, fast := damage(0), damage(250); fast < slow*1.7 {
		t.Errorf("parado %v, rápido %v", slow, fast)
	}
}

func TestShieldAndUpgrade(t *testing.T) {
	_, p := arena()
	p.Green = 5
	if n := p.hurt(20, 0); n != 5 {
		t.Errorf("con escudo quita %v", n)
	}
	p.upgrade(2)
	if p.Upgrades[1] != 0 {
		t.Error("mejora sin puntos")
	}
	p.Points = 1
	hp := p.MaxHP
	p.upgrade(2)
	if p.MaxHP != hp+15 || p.Points != 0 {
		t.Error("la mejora de vida no cuenta")
	}
}

// Partida larga al azar: nada atraviesa bloques, ni se acumulan enemigos.
func TestArenaSoak(t *testing.T) {
	for seed := int64(0); seed < 8; seed++ {
		w := world.Generate(400, 200, seed)
		rng := rand.New(rand.NewSource(seed))
		a := &Arena{World: w, Rng: rng}
		p := NewPlayer(w, "gorila")
		p.Blocks[world.Coconut] = 1000
		var in Input
		seen := 0
		for i := 0; i < 9000; i++ {
			if i%20 == 0 {
				b := func() bool { return rng.Intn(2) == 0 }
				cx, cy := p.Center()
				in = Input{Left: b(), Right: b(), Up: b(), Jump: b(), Attack: b(), Weapon: rng.Intn(3),
					AimX: int(cx) + rng.Intn(200) - 100, AimY: int(cy) + rng.Intn(200) - 100}
			}
			a.round(in, p)
			seen = max(seen, len(a.Enemies))
			if p.Stuck(w) {
				t.Fatalf("semilla %d, tick %d: mono dentro de un bloque", seed, i)
			}
			for _, e := range a.Enemies {
				if a.blocked(e.X, e.Y, e.W, e.H) {
					t.Fatalf("semilla %d, tick %d: %s dentro de un bloque", seed, i, e.kind().Name)
				}
			}
		}
		if seen == 0 || seen > 2*maxNear { // los dobles se parten al morir
			t.Errorf("semilla %d: hasta %d enemigos", seed, seen)
		}
	}
}
