package sim

import (
	"math"

	"monke/data"
	"monke/internal/world"
)

// Trait es la manía de un enemigo: lo que lo hace distinto de los demás de su especie.
// Los valores están en data/traits.json.
type Trait struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Color  string  `json:"color"`
	At     float64 `json:"at"`     // se le despierta al bajar de esta fracción de vida
	Speed  float64 `json:"speed"`  // multiplica su velocidad cuando huye o se enfurece
	Range  float64 `json:"range"`  // px que alcanza la explosión o la llamada
	Damage float64 `json:"damage"` // de la explosión, a nivel 1
	Every  float64 `json:"every"`  // segundos entre llamadas
}

const (
	NoTrait = iota
	Explosive
	Coward
	Furious
	Thief
	Double
	Bossy
	NumTraits
)

// Traits va en el orden de las constantes; la primera es no tener ninguna.
var Traits = append([]Trait{{}}, decode[[]Trait]("traits.json", data.Traits)...)

// TraitByID es NoTrait si no existe.
func TraitByID(id string) int {
	for i, t := range Traits {
		if i != NoTrait && t.ID == id {
			return i
		}
	}
	return NoTrait
}

// Humor de un enemigo, para moverlo y para dibujarlo.
const (
	Calm = iota
	Angry
	Fleeing
	Fused // muerto y a punto de reventar
	Alert // lo ha llamado un jefe
	Soothed
)

const (
	fuseTime   = 0.6 // da tiempo a apartarse, y a ver la reacción en cadena
	fleeMax    = 100 // px/s: algo menos que el mono más lento, para poder alcanzarlos
	alertTime  = 6.0
	alertSight = 400.0
	SmallScale = 0.6 // tamaño de las mitades de uno doble
)

func (e *Enemy) Mood() int {
	t := &Traits[e.Trait]
	switch {
	case e.fuse > 0:
		return Fused
	case e.soothed > 0:
		return Soothed
	case e.Loot != world.Air, e.scared > 0:
		return Fleeing
	case t.At > 0 && e.HP < e.MaxHP*t.At:
		if e.Trait == Coward {
			return Fleeing
		}
		return Angry
	case e.alert > 0:
		return Alert
	}
	return Calm
}

// pace es su velocidad según el humor.
func (e *Enemy) pace() float64 {
	v := e.kind().Speed
	switch e.Mood() {
	case Angry:
		return v * Traits[e.Trait].Speed
	case Fleeing:
		return math.Min(v*Traits[e.Trait].Speed, fleeMax)
	}
	return v
}

// place pone un enemigo completo: nivel, dificultad y manía. Los de élite siempre tienen una.
func (a *Arena) place(kind, level int, elite bool, trait int, x, y float64) *Enemy {
	e := a.Spawn(kind, x, y)
	e.promote(level, elite)
	tune := a.Difficulty.tuning()
	e.MaxHP = math.Max(1, math.Round(e.MaxHP*tune.HP))
	e.HP, e.damage = e.MaxHP, e.damage*tune.Damage
	if elite && trait == NoTrait {
		trait = a.randomTrait()
	}
	e.Trait = trait
	return e
}

func (a *Arena) randomTrait() int { return 1 + a.Rng.Intn(NumTraits-1) }

// die resuelve lo que pasa al caer un enemigo, una sola vez. by es nil si no fue un mono.
func (a *Arena) die(e *Enemy, by *Player) {
	if e.Loot != world.Air {
		if by != nil {
			by.Blocks[e.Loot]++
			by.note("¡Banana recuperada!")
		} else if cx, cy := e.center(); a.World.At(world.ToTile(cx), world.ToTile(cy)) == world.Air {
			a.World.Set(world.ToTile(cx), world.ToTile(cy), e.Loot)
		}
		e.Loot = world.Air
	}
	switch e.Trait {
	case Explosive:
		e.fuse, e.killer = fuseTime, by
	case Double:
		a.split(e)
	}
	if by != nil {
		a.Difficulty.won(a.crowd)
	}
}

// split saca dos mitades del hueco que ocupaba.
func (a *Arena) split(e *Enemy) {
	for _, side := range []float64{-1, 1} {
		h := a.place(e.Kind, e.Level, false, NoTrait, e.X, e.Y)
		h.Small, h.W, h.H = true, e.W*SmallScale, e.H*SmallScale
		h.X, h.Y = e.X+(e.W-h.W)*(1+side)/2, e.Y+e.H-h.H
		h.MaxHP = math.Max(1, math.Round(h.MaxHP*0.35))
		h.HP, h.damage, h.xp = h.MaxHP, h.damage*0.6, max(1, h.xp/4)
		h.VX, h.VY, h.Left = side*100, -160, side < 0
		h.Allied, h.ally = e.Allied, e.ally
	}
}

// burn cuenta atrás hasta la explosión de un explosivo ya vencido.
func (a *Arena) burn(e *Enemy, players []*Player) {
	if e.fuse -= dt; e.fuse > 0 {
		return
	}
	e.fuse = 0
	t := &Traits[e.Trait]
	cx, cy := e.center()
	a.explode(&Shot{X: cx, Y: cy, damage: t.Damage * (1 + 0.22*float64(e.Level-1)), owner: e.killer}, t.Range, players)
}

// call pone en guardia a los enemigos cercanos cuando un jefe ve a un mono.
func (a *Arena) call(e *Enemy, dx, dy, d float64) {
	if e.callIn = math.Max(0, e.callIn-dt); e.callIn > 0 || d > 190 || e.Allied > 0 {
		return
	}
	cx, cy := e.center()
	if !a.World.Clear(cx, cy, cx+dx, cy+dy) {
		return
	}
	t := &Traits[e.Trait]
	e.callIn = t.Every
	for _, o := range a.Enemies {
		if ox, oy := o.center(); math.Hypot(ox-cx, oy-cy) < t.Range {
			o.alert = alertTime
			o.wake()
		}
	}
	a.Events = append(a.Events, Event{Kind: "roar", X: math.Round(cx), Y: math.Round(cy)})
}

// brawl hace que un furioso, un aliado o un jabalí que embiste golpee a los enemigos que toca.
// A un aliado se la devuelven.
func (a *Arena) brawl(e *Enemy) {
	for _, o := range a.Enemies {
		if o == e || o.HP <= 0 || o.bitten > 0 || e.Allied > 0 && o.Allied > 0 || !e.touches(&o.Body) {
			continue
		}
		o.bitten = 0.6
		away := math.Copysign(170, o.X+o.W/2-e.X-e.W/2)
		if e.Allied > 0 && e.bitten == 0 && !o.harmless() {
			e.bitten = 0.9
			a.hit(e, nil, o.damage/2, -away)
		}
		a.hit(o, e.ally, e.damage, away)
	}
}

// steal se lleva una banana del mono al que acaba de morder.
func (e *Enemy) steal(p *Player) {
	if e.Trait != Thief || e.Loot != world.Air {
		return
	}
	if e.Loot = p.takeBanana(world.Air); e.Loot != world.Air {
		p.note("¡Te ha robado una banana! ¡A por él!")
	}
}

// Difficulty es lo duros que salen los enemigos: -1 fácil, 0 normal y 1 difícil, con
// valores intermedios. En automático sube al ganar y baja cuando tumban a alguien.
type Difficulty struct {
	Level float64 `json:"level"`
	Auto  bool    `json:"auto"`
}

type tuning struct {
	Name   string  `json:"name"`
	HP     float64 `json:"hp"`
	Damage float64 `json:"damage"`
	Traits float64 `json:"traits"` // probabilidad de tener una manía
}

var difficulty = decode[struct {
	Levels [3]tuning `json:"levels"`
	Win    float64   `json:"win"`  // cuánto sube por enemigo, entre los que juegan
	Lose   float64   `json:"lose"` // cuánto baja por mono tumbado
}]("difficulty.json", data.Difficulty)

// between son los dos escalones entre los que está y cuánto se acerca al segundo.
func (d Difficulty) between() (lo, hi tuning, f float64) {
	x := math.Max(-1, math.Min(1, d.Level)) + 1
	i := min(int(x), 1)
	return difficulty.Levels[i], difficulty.Levels[i+1], x - float64(i)
}

func (d Difficulty) tuning() tuning {
	lo, hi, f := d.between()
	mix := func(a, b float64) float64 { return a + (b-a)*f }
	return tuning{HP: mix(lo.HP, hi.HP), Damage: mix(lo.Damage, hi.Damage), Traits: mix(lo.Traits, hi.Traits)}
}

func (d Difficulty) String() string {
	lo, hi, f := d.between()
	now := "entre " + lo.Name + " y " + hi.Name
	if f < 0.05 {
		now = lo.Name
	} else if f > 0.95 {
		now = hi.Name
	}
	if d.Auto {
		return "auto (ahora, " + now + ")"
	}
	return now
}

func (d *Difficulty) won(players int) {
	if d.Auto {
		d.Level = math.Min(1, d.Level+difficulty.Win/float64(max(1, players)))
	}
}

func (d *Difficulty) lost() {
	if d.Auto {
		d.Level = math.Max(-1, d.Level-difficulty.Lose)
	}
}
