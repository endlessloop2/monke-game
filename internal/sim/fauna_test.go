package sim

import (
	"math/rand"
	"testing"

	"monke/internal/world"
)

// critter pone un animal de pie en el suelo de flat, a dx píxeles del mono.
func (a *Arena) critter(kind int, p *Player, dx float64) *Critter {
	return a.addCritter(kind, p.X+dx, 20*world.Size-CritterKinds[kind].H)
}

func away(c *Critter, p *Player) float64 {
	x, y := c.center()
	return dist(p, x, y)
}

// give pulsa y suelta la tecla de comer.
func (a *Arena) give(p *Player) {
	a.round(Input{Eat: true}, p)
	a.round(Input{}, p)
}

func TestFaunaData(t *testing.T) {
	for i, k := range CritterKinds {
		if k.ID == "" || k.Name == "" || k.HP <= 0 || k.Speed <= 0 || k.W <= 0 || k.H <= 0 || k.Every <= 0 || CritterByID(k.ID) != i {
			t.Errorf("animal incompleto: %+v", k)
		}
	}
	if CritterByID("") != -1 || CritterByID("gato") != -1 {
		t.Error("un animal desconocido no es ninguno")
	}
}

func TestCrittersFleeButNeverDie(t *testing.T) {
	for kind := range CritterKinds {
		a, p := arena()
		c := a.critter(kind, p, 22)
		x, y := c.center()
		for i := 0; i < 2*TickRate; i++ {
			a.round(Input{Attack: i < 30, AimX: int(x), AimY: int(y)}, p)
		}
		if len(a.Critters) != 1 || c.HP != c.kind().HP {
			t.Errorf("%s: le ha hecho daño", c.kind().Name)
		}
		if kind != Armadillo && away(c, p) < 60 { // el armadillo rueda y rebota
			t.Errorf("%s no huye: a %.0f px", c.kind().Name, away(c, p))
		}
	}
}

func TestBananaMakesFriendsAndPets(t *testing.T) {
	for kind, k := range CritterKinds {
		a, p := arena()
		c := a.critter(kind, p, 15)
		a.give(p)
		if c.Owner != nil {
			t.Fatal("amigo sin banana")
		}
		p.HP, p.Blocks[world.BananaRed] = 50, 4
		a.give(p)
		if c.Friend() != 1 || p.Blocks[world.BananaRed] != 3 || p.HP > 51 {
			t.Fatalf("%s: amistad %d, bananas %d, vida %v", k.Name, c.Friend(), p.Blocks[world.BananaRed], p.HP)
		}
		p.X += 180 // te sigue
		if !a.until(4, func() bool { return away(c, p) < 60 }, p) {
			t.Errorf("%s no sigue a su amigo: a %.0f px", k.Name, away(c, p))
		}
		c.X, c.Y, p.HP, p.Blocks[world.BananaRed] = p.X, p.Y, 50, 4
		a.give(p) // herido, te la comes tú
		if p.HP < 70 || c.fed != 1 {
			t.Fatalf("%s te quita la banana estando herido: vida %v", k.Name, p.HP)
		}
		c.X, c.Y, p.HP = p.X, p.Y, p.MaxHP
		a.give(p)
		c.X, c.Y = p.X, p.Y
		a.give(p)
		if c.Friend() != 2 || p.Pet != k.ID || p.Blocks[world.BananaRed] != 1 {
			t.Fatalf("%s no se adopta con tres: %d, %q", k.Name, c.Friend(), p.Pet)
		}
		c.X, c.Y, p.HP = p.X, p.Y, 50
		a.give(p) // la cuarta es para ti
		if p.HP < 70 {
			t.Error("con tu mascota al lado no puedes comer")
		}
	}
}

func TestFriendshipEnds(t *testing.T) {
	a, p := arena()
	c := a.critter(Capybara, p, 15)
	p.Blocks[world.BananaRed] = 1
	a.give(p)
	c.friend = 0.5
	a.until(1, func() bool { return false }, p)
	if c.Owner != nil || len(a.Critters) != 1 {
		t.Error("no vuelve a la selva")
	}
}

func TestPetFollowsAcrossSessions(t *testing.T) {
	a, p := arena()
	p.Pet = CritterKinds[Toucan].ID
	a.until(1.1, func() bool { return false }, p)
	if len(a.Critters) != 1 || !a.Critters[0].Pet || a.Critters[0].Owner != p {
		t.Fatalf("no aparece: %+v", a.Critters)
	}
	a.Tick(nil) // su mono se ha ido
	if len(a.Critters) != 0 {
		t.Error("la mascota se queda sin dueño")
	}
	// Adoptar otro libera al primero.
	a.until(1.1, func() bool { return false }, p)
	old := a.Critters[0]
	c := a.critter(Capybara, p, 10)
	c.fed, c.fedBy = 2, p
	old.X = p.X + 100
	p.Blocks[world.BananaRed] = 1
	a.give(p)
	if p.Pet != CritterKinds[Capybara].ID || old.Friend() != 0 || c.Friend() != 2 {
		t.Errorf("mascota %q, la vieja %d, la nueva %d", p.Pet, old.Friend(), c.Friend())
	}
}

func TestPetRestsAndReturns(t *testing.T) {
	a, p := arena()
	p.Pet = CritterKinds[Capybara].ID
	a.until(1.1, func() bool { return false }, p)
	c := a.Critters[0]
	c.HP, c.next = 1, 99
	e := a.Spawn(Boar, c.X, c.Y)
	a.Tick([]*Player{p})
	if c.Down == 0 || len(a.Critters) != 1 {
		t.Fatal("no se tumba")
	}
	a.Enemies = nil
	if !a.until(napTime+1, func() bool { return c.Down == 0 && c.Frac() == 1 }, p) {
		t.Error("no se recupera sola")
	}
	c.HP, c.inv = 1, 0
	e.X, e.Y = c.X, c.Y
	a.Enemies = []*Enemy{e}
	a.Tick([]*Player{p})
	a.Enemies = nil
	c.X, p.Blocks[world.BananaBlue] = p.X, 1
	a.give(p)
	if c.Down > 0 || p.Blocks[world.BananaBlue] != 0 {
		t.Error("una banana debería animarla")
	}
}

func TestCapybaraCalms(t *testing.T) {
	a, p := arena()
	c := a.critter(Capybara, p, 10)
	c.next = 0
	boar := a.foe(Boar, NoTrait, p, 60)
	elite := a.place(Boar, 2, true, Furious, p.X-60, boar.Y)
	hp := p.HP
	a.Tick([]*Player{p})
	if boar.Mood() != Soothed || elite.Mood() == Soothed {
		t.Fatal("calma a todos menos a los de élite")
	}
	a.Enemies = a.Enemies[:1]
	boar.X = p.X
	a.Tick([]*Player{p})
	if p.HP != hp {
		t.Error("calmado, no debe hacer daño")
	}
	a.hit(boar, p, 1, 0)
	if boar.Mood() == Soothed {
		t.Error("si le pegas, se le pasa la calma")
	}
}

func TestToucanDropsFruit(t *testing.T) {
	a, p := arena()
	c := a.critter(Toucan, p, 60)
	c.Y, c.next = 14*world.Size, 0
	a.Tick([]*Player{p})
	x, _ := c.center()
	if !a.World.At(world.ToTile(x), 19).Fruit() {
		t.Error("no suelta fruta")
	}
	c.next = 0
	a.Tick([]*Player{p})
	n := 0
	for tx := 0; tx < 40; tx++ {
		if a.World.At(tx, 19).Fruit() {
			n++
		}
	}
	if n != 1 {
		t.Errorf("amontona la fruta: %d", n)
	}
}

func TestGoldenBananaRecruits(t *testing.T) {
	a, p := arena()
	e, foe := a.foe(Boar, NoTrait, p, 20), a.foe(Snake, NoTrait, p, 120)
	p.Inv, p.Blocks[world.BananaGold] = 99, 2
	a.recruit(p)
	if e.Allied > 0 {
		t.Fatal("sin aturdir no acepta")
	}
	e.Stun = 2
	a.give(p)
	if e.Allied == 0 || p.Blocks[world.BananaGold] != 1 {
		t.Fatal("no se pone de tu lado")
	}
	p.Inv = 0
	hp, life := p.HP, e.HP
	a.hit(e, p, 50, 0)
	if e.HP != life {
		t.Error("no deberías poder herir a tu aliado")
	}
	if !a.until(8, func() bool { return foe.HP <= 0 }, p) {
		t.Errorf("no pelea por ti: la otra tiene %v", foe.HP)
	}
	e.X = p.X
	a.Tick([]*Player{p})
	if p.HP != hp {
		t.Error("te hace daño")
	}
	e.Allied = 0.01
	a.Tick([]*Player{p})
	if e.ally != nil || e.harmless() {
		t.Error("la alianza no termina")
	}
}

// Los animales no atraviesan bloques, no se amontonan y salen de vez en cuando.
func TestFaunaSoak(t *testing.T) {
	kinds := map[int]bool{}
	for seed := int64(0); seed < 6; seed++ {
		w := world.Generate(400, 200, seed)
		rng := rand.New(rand.NewSource(seed))
		a := &Arena{World: w, Rng: rng}
		p := NewPlayer(w, "gibon")
		p.Pet = CritterKinds[int(seed)%NumCritters].ID
		var in Input
		for i := 0; i < 9000; i++ {
			if i%25 == 0 {
				p.HP, p.Down = p.MaxHP, false
				in = Input{Right: rng.Intn(4) > 0, Left: rng.Intn(5) == 0, Up: rng.Intn(2) == 0, Jump: rng.Intn(2) == 0, Shout: rng.Intn(9) == 0}
			}
			a.round(in, p)
			wild := 0
			for _, c := range a.Critters {
				if a.blocked(c.X, c.Y, c.W, c.H) {
					t.Fatalf("semilla %d, tick %d: %s dentro de un bloque", seed, i, c.kind().Name)
				}
				if c.Owner == nil {
					wild++
					kinds[c.Kind] = true
				}
			}
			if wild > maxWild+1 {
				t.Fatalf("semilla %d: %d animales sueltos", seed, wild)
			}
		}
	}
	if len(kinds) != NumCritters {
		t.Errorf("solo aparecen %d de %d especies", len(kinds), NumCritters)
	}
}
