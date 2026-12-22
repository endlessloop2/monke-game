package sim

import (
	"math"
	"testing"

	"monke/internal/world"
)

// hero es un mono de esa especie y nivel, con un rango en todo lo que pueda.
func hero(species string, level int) (*Arena, *Player) {
	a, _ := arena()
	p := NewPlayer(a.World, species)
	p.Level, p.Inv = level, 0
	p.earnWeapons()
	for i := range Skills {
		p.learn(i)
	}
	p.Refresh()
	p.HP = p.MaxHP
	for i := 0; i < 5; i++ {
		a.round(Input{}, p)
	}
	p.Inv = 0
	return a, p
}

func TestSkillData(t *testing.T) {
	for sp := range AllSpecies {
		list := SkillsOf(sp)
		for i, id := range list {
			if Skills[id].Active != (i < NumActive) {
				t.Errorf("%s: las %d primeras deben ser las activas", sp, NumActive)
			}
		}
	}
	for _, s := range Skills {
		if s.Name == "" || s.Desc == "" || s.Max < 1 || s.Rank <= 0 || s.Active && s.Cooldown <= 0 {
			t.Errorf("datos incompletos: %+v", s)
		}
	}
}

func TestLearningRules(t *testing.T) {
	w, _ := flat()
	p := NewPlayer(w, "gibon")
	p.learn(Dash)
	if p.Skills[Dash] != 0 {
		t.Fatal("aprende sin puntos")
	}
	p.Level = 4
	p.learn(Stomp)      // de otra especie
	p.learn(DoubleJump) // pide nivel 5
	if p.FreeSkillPoints() != 3 {
		t.Fatal("aprendió algo prohibido")
	}
	for i := 0; i < 5; i++ {
		p.learn(Dash)
	}
	if p.Skills[Dash] != 3 || p.FreeSkillPoints() != 0 {
		t.Fatalf("rangos %v, libres %d", p.Skills, p.FreeSkillPoints())
	}
	p.Species = "gorila"
	p.Normalize()
	if p.FreeSkillPoints() != 3 {
		t.Error("cambiar de especie no devuelve los puntos")
	}
}

func TestDashHitsOnceAndCoolsDown(t *testing.T) {
	a, p := hero("gibon", 13)
	e := a.Spawn(Boar, p.X+45, p.Y+PlayerH-14)
	p.Skills[Crit] = 0
	x := p.X
	in := aim(e, Input{Skill: 1})
	in.Attack = false
	for i := 0; i < 25; i++ {
		a.round(in, p)
	}
	want := math.Round(p.power(Dash) * p.Damage)
	if e.MaxHP-e.HP != want {
		t.Errorf("quita %v, esperaba %v", e.MaxHP-e.HP, want)
	}
	if p.X < x+50 || p.SkillCD[0] <= 0 || p.HP != p.MaxHP {
		t.Errorf("avance %v, espera %v, vida %v", p.X-x, p.SkillCD[0], p.HP)
	}
}

func TestFanAndDawn(t *testing.T) {
	a, p := hero("gibon", 13)
	a.round(Input{Skill: 2, AimX: int(p.X) + 100, AimY: int(p.Y)}, p)
	if len(a.Shots) != 5 {
		t.Errorf("%d dardos", len(a.Shots))
	}
	f := NewPlayer(a.World, "gorila")
	f.HP = 10
	a.round(Input{Skill: 3}, p, f)
	if f.HP < 29 || f.Red == 0 {
		t.Errorf("no cura al amigo: %v", f.HP)
	}
}

func TestGorillaSkills(t *testing.T) {
	a, p := hero("gorila", 13)
	p.Skills[Crit] = 0
	e := a.Spawn(Boar, p.X+30, p.Y+PlayerH-14)
	a.round(Input{Skill: 1}, p)
	if e.HP == e.MaxHP || e.Stun == 0 {
		t.Error("el pisotón no hace nada")
	}
	normal := p.strength()
	a.round(Input{Skill: 2}, p)
	a.round(Input{Skill: 3}, p)
	if p.Green == 0 || p.strength() < normal*1.5 {
		t.Error("faltan escudo o furia")
	}
	p.VX = 0
	p.hurt(5, p.X-10)
	if p.VX != 0 {
		t.Error("en furia no debería moverse por un golpe")
	}
}

func TestDoubleJump(t *testing.T) {
	peak := func(learned bool) float64 {
		w, p := flat()
		if learned {
			p.Skills[DoubleJump] = 1
		}
		best := p.Y
		for i := 0; i < 90; i++ {
			p.Step(w, Input{Jump: i < 15 || i > 20 && i < 40 || i > 45 && i < 60})
			best = math.Min(best, p.Y)
		}
		return 20*world.Size - PlayerH - best
	}
	one, two := peak(false), peak(true)
	if two < one*1.4 || two > one*2.2 {
		t.Errorf("salto %v, doble %v", one, two)
	}
}

func TestEnemyLevelsAndBestiary(t *testing.T) {
	a, p := arena()
	weak, strong := a.Spawn(Snake, 0, 0), a.Spawn(Snake, 0, 0)
	strong.promote(5, true)
	if strong.HP < weak.HP*4 || strong.damage <= weak.damage || strong.xp < weak.xp*6 {
		t.Errorf("élite flojo: %+v", strong)
	}
	w := world.Generate(400, 200, 1)
	if l := enemyLevel(w, 200, w.Surface[200]); l != 1 {
		t.Errorf("nivel %d en casa", l)
	}
	if far, deep := enemyLevel(w, 390, w.Surface[390]), enemyLevel(w, 200, 190); far < 6 || deep < 6 {
		t.Errorf("lejos %d, hondo %d", far, deep)
	}
	for i := 0; i < 10; i++ {
		p.countKill(Snake)
	}
	if p.KillTier(Snake) != 1 || p.XP == 0 && p.Level == 1 {
		t.Error("el bestiario no premia")
	}
}
