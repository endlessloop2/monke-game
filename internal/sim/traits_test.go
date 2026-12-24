package sim

import (
	"strings"
	"testing"

	"monke/internal/world"
)

// foe pone un enemigo de nivel 1 con esa manía, de pie en el suelo de flat y a dx píxeles del mono.
func (a *Arena) foe(kind, trait int, p *Player, dx float64) *Enemy {
	return a.place(kind, 1, false, trait, p.X+dx, 20*world.Size-EnemyKinds[kind].H)
}

func gap(e *Enemy, p *Player) float64 {
	x, y := e.center()
	return dist(p, x, y)
}

func TestTraitData(t *testing.T) {
	if len(Traits) != NumTraits {
		t.Fatalf("hay %d manías en traits.json y %d en el código", len(Traits)-1, NumTraits-1)
	}
	for i, tr := range Traits[1:] {
		if tr.ID == "" || tr.Name == "" || len(tr.Color) != 7 || TraitByID(tr.ID) != i+1 {
			t.Errorf("manía incompleta: %+v", tr)
		}
	}
	if TraitByID("") != NoTrait || TraitByID("tranquilo") != NoTrait {
		t.Error("una manía desconocida no es ninguna")
	}
}

func TestExplosiveChain(t *testing.T) {
	a, p := arena()
	p.HP = p.MaxHP
	first := a.foe(Snake, Explosive, p, 60)
	second := a.foe(Snake, Explosive, p, 95)
	third := a.foe(Snake, NoTrait, p, 130)
	second.Stun, third.Stun = 9, 9 // quietas, para medir la cadena y no el paseo
	a.hit(first, p, 1000, 0)
	a.Tick([]*Player{p})
	if first.Mood() != Fused || second.HP <= 0 {
		t.Fatal("debe tardar un momento en reventar")
	}
	for i := 0; i < 3*TickRate; i++ {
		a.Tick([]*Player{p})
	}
	if second.HP > 0 || third.HP == third.MaxHP {
		t.Errorf("no hay reacción en cadena: segundo %v, tercero %v", second.HP, third.HP)
	}
	if a.World.At(world.ToTile(first.X+9), 20) != world.Air {
		t.Error("no abre cráter")
	}
	if p.HP != p.MaxHP || p.Kills[Snake] < 2 {
		t.Errorf("el mono no recibe daño y se apunta las dos: vida %v, bajas %d", p.HP, p.Kills[Snake])
	}
}

func TestCowardAndThiefFlee(t *testing.T) {
	for kind := range EnemyKinds {
		a, p := arena()
		e := a.foe(kind, Coward, p, 60)
		for i := 0; i < 30; i++ {
			a.Tick([]*Player{p})
		}
		if e.Mood() != Calm {
			t.Errorf("%s cobarde huye sin motivo", e.kind().Name)
		}
		e.HP, e.Stun, p.Inv = e.MaxHP*0.3, 0, 100
		before := gap(e, p)
		for i := 0; i < 3*TickRate/2; i++ { // puede estar en pleno salto
			a.Tick([]*Player{p})
		}
		if e.Mood() != Fleeing || gap(e, p) < before+25 {
			t.Errorf("%s cobarde no huye: de %.0f a %.0f px", e.kind().Name, before, gap(e, p))
		}
	}

	a, p := arena()
	p.Blocks[world.BananaBlue] = 2
	e := a.foe(Snake, Thief, p, 4)
	a.Tick([]*Player{p})
	if e.Loot != world.BananaBlue || p.Blocks[world.BananaBlue] != 1 {
		t.Fatalf("no roba: lleva %v, quedan %d", e.Loot, p.Blocks[world.BananaBlue])
	}
	p.Inv = 0
	e.steal(p)
	if p.Blocks[world.BananaBlue] != 1 {
		t.Error("roba más de una")
	}
	if e.pace() >= p.RunSpeed {
		t.Error("nadie podría alcanzarlo")
	}
	a.hit(e, p, 1000, 0)
	if p.Blocks[world.BananaBlue] != 2 || e.Loot != world.Air {
		t.Error("no devuelve la banana")
	}
}

func TestFuriousHitsItsOwn(t *testing.T) {
	a, p := arena()
	p.X -= 200
	boar, snake := a.foe(Boar, Furious, p, 220), a.foe(Snake, NoTrait, p, 222)
	a.Tick([]*Player{p})
	if snake.HP != snake.MaxHP {
		t.Fatal("sin estar herido no ataca a los suyos")
	}
	calm := boar.pace()
	boar.HP = boar.MaxHP * 0.5
	a.Tick([]*Player{p})
	hurt := snake.HP
	if hurt == snake.MaxHP || boar.pace() <= calm {
		t.Errorf("furioso flojo: serpiente %v de %v, velocidad %v", hurt, snake.MaxHP, boar.pace())
	}
	a.Tick([]*Player{p})
	if snake.HP != hurt {
		t.Error("no puede golpear en cada tick")
	}
}

func TestDoubleSplitsOnce(t *testing.T) {
	a, p := arena()
	e := a.foe(Boar, Double, p, 60)
	a.hit(e, p, 1000, 0)
	a.Tick([]*Player{p})
	if len(a.Enemies) != 2 || p.Kills[Boar] != 1 {
		t.Fatalf("%d mitades, %d bajas", len(a.Enemies), p.Kills[Boar])
	}
	for _, h := range a.Enemies {
		if !h.Small || h.Trait != NoTrait || h.MaxHP >= e.MaxHP/2 || h.W >= e.W || a.blocked(h.X, h.Y, h.W, h.H) {
			t.Errorf("mitad rara: %+v", h)
		}
	}
	for _, h := range a.Enemies {
		a.hit(h, p, 1000, 0)
	}
	a.Tick([]*Player{p})
	if len(a.Enemies) != 0 || p.Kills[Boar] != 1 {
		t.Errorf("quedan %d, y las mitades cuentan aparte: %d", len(a.Enemies), p.Kills[Boar])
	}
}

func TestBossyCallsFriends(t *testing.T) {
	for _, trait := range []int{NoTrait, Bossy} {
		a, p := arena()
		p.Inv = 1000
		a.foe(Snake, trait, p, -100)
		far := a.foe(Snake, NoTrait, p, 180) // no ve tan lejos por su cuenta
		far.Left = false
		before := gap(far, p)
		for i := 0; i < TickRate; i++ {
			a.Tick([]*Player{p})
		}
		if comes := gap(far, p) < before-15; comes != (trait == Bossy) {
			t.Errorf("manía %d: la otra pasa de %.0f a %.0f px", trait, before, gap(far, p))
		}
	}
}

func TestDifficulty(t *testing.T) {
	a, p := arena()
	stats := func(level float64) (hp, dmg float64) {
		a.Difficulty = Difficulty{Level: level}
		e := a.foe(Boar, NoTrait, p, 60)
		return e.MaxHP, e.damage
	}
	hp, dmg := stats(0)
	if k := EnemyKinds[Boar]; hp != k.HP || dmg != k.Damage {
		t.Errorf("la normal cambia los valores: %v y %v", hp, dmg)
	}
	easyHP, easyDmg := stats(-1)
	midHP, _ := stats(0.5)
	hardHP, hardDmg := stats(1)
	if easyHP >= hp || easyDmg >= dmg || midHP <= hp || hardHP <= midHP || hardDmg <= dmg {
		t.Errorf("no va de menos a más: %v %v %v %v", easyHP, hp, midHP, hardHP)
	}

	fall := func() {
		p.HP, p.Inv, p.Down = 1, 0, false
		a.Enemies = nil
		a.foe(Boar, NoTrait, p, 0)
		a.Tick([]*Player{p})
	}
	a.Difficulty = Difficulty{}
	a.hit(a.foe(Snake, NoTrait, p, 60), p, 1000, 0)
	fall()
	if a.Difficulty.Level != 0 || !p.Down {
		t.Errorf("fija, no se mueve: %v", a.Difficulty)
	}
	a.Difficulty.Auto = true
	for i := 0; i < 10; i++ {
		a.hit(a.foe(Snake, NoTrait, p, 60), p, 1000, 0)
	}
	up := a.Difficulty.Level
	fall()
	if up <= 0 || a.Difficulty.Level >= up {
		t.Errorf("en auto sube a %v y baja a %v", up, a.Difficulty.Level)
	}
	for i := 0; i < 500; i++ {
		a.Difficulty.won(1)
	}
	if s := a.Difficulty.String(); a.Difficulty.Level != 1 || !strings.Contains(s, "auto") || !strings.Contains(s, "difícil") {
		t.Errorf("tope: %v, %q", a.Difficulty.Level, s)
	}
}

func TestSpawnsHaveTraits(t *testing.T) {
	a, p := arena()
	for i := 0; i < 100; i++ {
		if e := a.place(Bat, 3, true, NoTrait, 0, 0); e.Trait == NoTrait {
			t.Fatal("élite sin manía")
		}
	}
	a.World = world.Generate(400, 200, 1)
	p.Respawn(a.World)
	with, all := 0, 0
	for i := 0; i < 2000; i++ {
		a.Enemies = nil
		a.spawnNear(p, []*Player{p})
		for _, e := range a.Enemies {
			if all++; e.Trait != NoTrait {
				with++
			}
		}
	}
	// Algunos son de élite, así que sale algo más que la cuarta parte.
	if f := float64(with) / float64(all); all < 500 || f < 0.2 || f > 0.4 {
		t.Errorf("%d de %d con manía", with, all)
	}
}
