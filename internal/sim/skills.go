package sim

import (
	"math"

	"monke/data"
	"monke/internal/world"
)

// Skill son los valores de data/skills.json. Su fuerza es Base + Rank por cada
// rango después del primero; en las pasivas, solo Rank por rango.
type Skill struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Short    string  `json:"short"`
	Desc     string  `json:"desc"`
	Species  string  `json:"species"` // vacío = todas
	Active   bool    `json:"active"`
	Level    int     `json:"level"` // nivel mínimo
	Max      int     `json:"max"`
	Cooldown float64 `json:"cooldown"`
	Base     float64 `json:"base"`
	Rank     float64 `json:"rank"`
}

// El orden es el del archivo y el de las partidas guardadas: añade al final.
const (
	Dash = iota
	Fan
	Dawn
	Stomp
	Chest
	Rage
	Tough
	Crit
	Luck
	Belly
	DoubleJump
	Regen
	NumSkills
)

var Skills = decode[[NumSkills]Skill]("skills.json", data.Skills)

const (
	NumActive = 3
	auraRange = 130.0
)

// SkillsOf son las habilidades de una especie: primero las activas, en orden de tecla.
func SkillsOf(species string) (out []int) {
	for i, s := range Skills {
		if s.Species == species || s.Species == "" {
			out = append(out, i)
		}
	}
	return out
}

// FreeSkillPoints son los puntos de habilidad sin gastar: uno por nivel.
func (p *Player) FreeSkillPoints() int {
	n := p.Level - 1
	for _, r := range p.Skills {
		n -= r
	}
	return n
}

// CanLearn indica si puede subir un rango de esa habilidad.
func (p *Player) CanLearn(i int) bool {
	if i < 0 || i >= NumSkills {
		return false
	}
	s := Skills[i]
	return p.FreeSkillPoints() > 0 && p.Level >= s.Level && p.Skills[i] < s.Max &&
		(s.Species == "" || s.Species == p.Species)
}

func (p *Player) learn(i int) {
	if p.CanLearn(i) {
		p.Skills[i]++
	}
}

// passive es el efecto total de una pasiva.
func (p *Player) passive(i int) float64 { return Skills[i].Rank * float64(p.Skills[i]) }

func (p *Player) power(i int) float64 {
	return Skills[i].Base + Skills[i].Rank*float64(p.Skills[i]-1)
}

// strength multiplica todo el daño que hace.
func (p *Player) strength() float64 {
	if p.RageTime > 0 {
		return p.Damage * 1.6
	}
	return p.Damage
}

// cast usa la habilidad activa de la tecla slot (0 a 2).
func (a *Arena) cast(p *Player, slot int, in Input, all []*Player) {
	if slot < 0 || slot >= NumActive || p.SkillCD[slot] > 0 || p.Slip > 0 {
		return
	}
	i := SkillsOf(p.Species)
	if len(i) <= slot || p.Skills[i[slot]] == 0 {
		return
	}
	id := i[slot]
	pow := p.power(id)
	cx, cy := p.Center()
	dx, dy := direction(p, in)
	event := func(kind string) {
		a.Events = append(a.Events, Event{Kind: kind, X: math.Round(cx), Y: math.Round(cy)})
	}
	near := func(do func(*Player)) {
		for _, f := range all {
			if !f.Down && dist(f, cx, cy) < auraRange {
				do(f)
			}
		}
	}
	switch id {
	case Dash:
		p.push(dx*430, dy*430)
		p.DashTime, p.Inv = 0.28, math.Max(p.Inv, 0.35)
		event("dash")
	case Fan:
		n := 3 + 2*p.Skills[id]
		for k := 0; k < n; k++ {
			ang := math.Atan2(dy, dx) + (float64(k)-float64(n-1)/2)*0.13
			a.shoot(p, Blowgun, math.Cos(ang), math.Sin(ang), pow*p.strength())
		}
		event("dash")
	case Dawn:
		near(func(f *Player) {
			f.HP = math.Min(f.MaxHP, f.HP+pow)
			f.Red = math.Max(f.Red, 6)
		})
		event("roar")
	case Stomp:
		for _, e := range a.Enemies {
			ex, ey := e.center()
			if e.Allied == 0 && math.Hypot(ex-cx, ey-cy) < 80 && a.sees(cx, cy, &e.Body) {
				a.hit(e, p, pow*p.strength(), math.Copysign(120, ex-cx))
				e.Stun = math.Max(e.Stun, 1.2+0.3*float64(p.Skills[id]))
			}
		}
		event("stomp")
	case Chest:
		near(func(f *Player) { f.Green = math.Max(f.Green, pow) })
		event("roar")
	case Rage:
		p.RageTime = pow
		event("roar")
	}
	p.SkillCD[slot] = Skills[id].Cooldown
}

// dashHits golpea a quien se cruce en el lanzamiento, una vez a cada uno.
func (a *Arena) dashHits(p *Player) {
	if p.DashTime == 0 {
		return
	}
	cx, cy := p.Center()
	for _, e := range a.Enemies {
		ex, ey := e.center()
		if e.dashed == 0 && math.Hypot(ex-cx, ey-cy) < 24 && a.sees(cx, cy, &e.Body) {
			e.dashed = 0.4
			a.hit(e, p, p.power(Dash)*p.strength(), math.Copysign(160, p.VX))
		}
	}
}

// KillTiers son las victorias que piden los tres rangos del bestiario.
// Cada rango da experiencia y un 5 % más de daño contra ese enemigo.
var KillTiers = [3]int{10, 50, 200}

// KillTier es cuántos rangos lleva con ese enemigo.
func (p *Player) KillTier(kind int) (n int) {
	for _, k := range KillTiers {
		if p.Kills[kind] >= k {
			n++
		}
	}
	return n
}

func (p *Player) countKill(kind int) {
	old := p.KillTier(kind)
	p.Kills[kind]++
	if t := p.KillTier(kind); t > old {
		p.gainXP(25 * t * t)
		p.note("Bestiario: " + EnemyKinds[kind].Name + " de rango " + itoa(t) + ". ¡Le haces más daño!")
	}
}

// enemyLevel crece al alejarse del punto de aparición y al bajar a las cuevas.
func enemyLevel(w *world.World, x, y int) int {
	away := math.Abs(float64(x-w.W/2)) / 22
	deep := math.Max(0, float64(y-w.Surface[x])) / 14
	return 1 + int(away+deep)
}
