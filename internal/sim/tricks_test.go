package sim

import (
	"testing"

	"monke/internal/world"
)

func TestArmadilloBowls(t *testing.T) {
	a, p := arena()
	c := a.critter(Armadillo, p, 24)
	one, two := a.foe(Snake, NoTrait, p, 90), a.foe(Boar, NoTrait, p, 130)
	one.Stun, two.Stun = 0.5, 0.5 // quietos
	x, y := c.center()
	a.round(Input{Attack: true, AimX: int(x), AimY: int(y)}, p)
	if c.Pose() != Rolling || c.dir != 1 {
		t.Fatal("no sale rodando al pegarle")
	}
	if !a.until(1.5, func() bool { return one.HP < one.MaxHP && two.HP < two.MaxHP && two.Stun > 0.6 }, p) {
		t.Errorf("no los tumba: %v y %v", one.HP, two.HP)
	}
	if !a.until(3, func() bool { return c.Pose() == Plain }, p) || c.HP != c.kind().HP {
		t.Error("no deja de rodar, o se hace daño")
	}

	// De amigo, rueda por su cuenta contra quien tenga delante.
	a, p = arena()
	c = a.critter(Armadillo, p, 10)
	c.Owner, c.friend, c.next = p, 99, 0
	e := a.foe(Snake, NoTrait, p, 100)
	if !a.until(3, func() bool { return e.HP < e.MaxHP }, p) {
		t.Error("no ayuda a su amigo")
	}
}

func TestParrotRepeatsShouts(t *testing.T) {
	a, p := arena()
	c := a.critter(Parrot, p, 40)
	far := a.critter(Parrot, p, -260)
	coward := a.foe(Snake, Coward, p, 90)
	a.round(Input{Shout: true}, p)
	first := coward.scared
	for i := 0; i < 3*TickRate; i++ {
		a.round(Input{}, p)
		if c.Pose() == Shouting && coward.scared > first {
			first = 99
		}
	}
	yells := 0
	for _, e := range a.Events {
		if e.Kind == "yell" {
			yells++
		}
	}
	if yells != 2 || first != 99 {
		t.Errorf("%d gritos (uno tuyo y uno del loro); más miedo: %v", yells, first == 99)
	}
	if far.shout > 0 || far.echo > 0 {
		t.Error("el que está lejos no debía oírlo")
	}
}

func TestFrogEatsBats(t *testing.T) {
	a, p := arena()
	c := a.critter(Frog, p, 40)
	c.next = 0
	snake := a.foe(Snake, NoTrait, p, 70)
	bat := a.Spawn(Bat, p.X+80, 15*world.Size)
	elite := a.Spawn(Bat, p.X+20, 14*world.Size)
	elite.promote(3, true)
	a.Tick([]*Player{p})
	if bat.HP > 0 || c.Pose() != Licking || snake.HP != snake.MaxHP {
		t.Fatalf("murciélago %v, postura %d, serpiente %v", bat.HP, c.Pose(), snake.HP)
	}
	c.next, elite.X = 0, p.X+40
	a.Tick([]*Player{p})
	if elite.HP <= 0 || elite.HP == elite.MaxHP {
		t.Errorf("al de élite solo lo hiere: %v de %v", elite.HP, elite.MaxHP)
	}
}

func TestSlothFallsWhenVineIsCut(t *testing.T) {
	setup := func() (*Arena, *Player, *Critter) {
		a, p := arena()
		a.World.Set(25, 9, world.Leaves)
		for y := 10; y < 15; y++ {
			a.World.Set(25, y, world.Vine)
		}
		if !a.SummonCritter(Sloth, p) {
			t.Fatal("no aparece")
		}
		c := a.Critters[0]
		if c.Pose() != Hanging {
			t.Fatal("no cuelga de la liana")
		}
		return a, p, c
	}
	a, p, c := setup()
	y := c.Y
	a.until(2, func() bool { return false }, p)
	if c.Y != y {
		t.Fatal("no se queda quieto")
	}
	e := a.foe(Boar, NoTrait, p, 0)
	e.X, e.soothed = 25*world.Size, 99
	for y := 10; y < 15; y++ {
		a.World.Set(25, y, world.Air)
	}
	if !a.until(2, func() bool { return e.Stun > 0 }, p) || e.HP == e.MaxHP {
		t.Error("no aturde al que está debajo")
	}

	a, p, c = setup()
	p.X = 25 * world.Size
	c.startle(p.X, p) // de un golpe también se cae
	if !a.until(2, func() bool { return p.Slip > 0 }, p) || p.HP != p.MaxHP {
		t.Error("al mono lo hace resbalar, sin daño")
	}

	// De amigo va a la espalda y aturde a los que se acercan.
	a, p, c = setup()
	c.X, c.Y = p.X, p.Y
	p.Blocks[world.BananaRed] = 1
	a.give(p)
	p.X += 50
	e = a.foe(Boar, NoTrait, p, 30)
	c.next = 0
	a.Tick([]*Player{p})
	if c.Pose() != Riding || c.X != p.X || e.Stun == 0 {
		t.Errorf("postura %d, a %v px, aturdido %v", c.Pose(), c.X-p.X, e.Stun)
	}
}

func TestCrittersKnowTheirPlace(t *testing.T) {
	a, p := arena()
	a.World = world.Generate(400, 200, 3)
	where := map[bool]map[int]int{true: {}, false: {}}
	for i := 0; i < 1500; i++ {
		x := 40 + i%320
		y := a.World.Surface[x] - 2
		if i%2 == 0 {
			y += 40
		}
		p.X, p.Y = float64(x*world.Size), float64(y*world.Size)
		a.Critters = nil
		a.spawnCritter(p, []*Player{p})
		for _, c := range a.Critters {
			cx, cy := c.center()
			cave := world.ToTile(cy) > a.World.Surface[world.ToTile(cx)]+3
			where[cave][c.Kind]++
			if c.Kind == Sloth && !c.hang {
				t.Fatal("un perezoso suelto debe aparecer colgado")
			}
		}
	}
	for kind, k := range CritterKinds {
		if k.Cave != (where[true][kind] > 0) || k.Surface != (where[false][kind] > 0) {
			t.Errorf("%s: %d en cuevas, %d arriba", k.Name, where[true][kind], where[false][kind])
		}
	}
}
