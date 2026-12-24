package sim

import (
	"encoding/json"
	"math"

	"monke/data"
	"monke/internal/world"
)

// Species son multiplicadores sobre data/monkey.json.
type Species struct {
	Name     string  `json:"name"`
	HP       float64 `json:"hp"`
	Run      float64 `json:"run"`
	Jump     float64 `json:"jump"`
	Climb    float64 `json:"climb"`
	Swing    float64 `json:"swing"`
	Damage   float64 `json:"damage"`
	Knock    float64 `json:"knock"`    // cuánto lo empujan los golpes
	Momentum float64 `json:"momentum"` // daño extra según la velocidad
}

type Weapon struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Damage   float64 `json:"damage"`
	Cooldown float64 `json:"cooldown"`
	Range    float64 `json:"range"` // cuerpo a cuerpo
	Speed    float64 `json:"speed"` // proyectiles
	Gravity  float64 `json:"gravity"`
	Life     float64 `json:"life"`
	Blast    float64 `json:"blast"` // radio de explosión
	Level    int     `json:"level"` // nivel en el que se consigue seguro
	Ammo     bool    `json:"ammo"`  // gasta un coco por disparo
	Burst    int     `json:"burst"` // disparos seguidos antes de la pausa
	Pellets  int     `json:"pellets"`
	Spread   float64 `json:"spread"` // abanico de los perdigones, en radianes
	Recoil   float64 `json:"recoil"` // empujón hacia atrás a quien dispara
	Sound    string  `json:"sound"`
}

const (
	Stick = iota
	Blowgun
	Coconut
	CocoGun
	PeanutGun
	PineGun
	NumWeapons
)

var (
	AllSpecies = decode[map[string]Species]("species.json", data.Species)
	Weapons    = decode[[NumWeapons]Weapon]("weapons.json", data.Weapons)

	// Rarezas de arma: 0 = no la tienes.
	Rarities   = [4]string{"", "común", "rara", "legendaria"}
	rarityMult = [4]float64{0, 1, 1.5, 2.2}

	Upgrades = [3]string{"Fuerza", "Vida", "Agilidad"}
)

func decode[T any](file string, raw []byte) (v T) {
	if err := json.Unmarshal(raw, &v); err != nil {
		panic("data/" + file + ": " + err.Error())
	}
	return v
}

// Fighter es la parte de rol de un jugador.
type Fighter struct {
	Species  string
	HP       float64
	Level    int
	XP       int
	Points   int             // por gastar
	Upgrades [3]int          // ver Upgrades
	Weapons  [NumWeapons]int // rareza de cada una
	Weapon   int             // la que empuña

	Skills   [NumSkills]int // rangos aprendidos
	SkillCD  [NumActive]float64
	DashTime float64
	RageTime float64
	AirJump  bool // le queda el doble salto
	Kills    [NumEnemies]int
	Pet      string // animal adoptado, ver CritterKinds

	Inv      float64 // invulnerable
	Cooldown float64
	Rest     float64 // hasta empezar a curarse solo
	Aim      float64 // hacia dónde apunta, en radianes
	Shots    int     // disparos de la ráfaga en curso

	Down     bool    // derribado: un amigo puede revivirlo con una banana
	DownTime float64 // hasta reaparecer

	Note     string // aviso en pantalla
	NoteTime float64
}

const (
	downSeconds = 10.0
	giveUpAfter = 1.5 // antes de poder reaparecer con el salto
)

// NextLevel es la experiencia que pide el siguiente nivel.
func (p *Player) NextLevel() int { return 15 + 15*p.Level }

// Normalize completa lo que falte (monos nuevos o de partidas antiguas).
func (p *Player) Normalize() {
	fresh := p.Level == 0
	p.Level = max(1, p.Level)
	p.earnWeapons()
	for i, s := range Skills { // al cambiar de especie se devuelven los puntos de la otra
		if s.Species != "" && s.Species != p.Species {
			p.Skills[i] = 0
		}
	}
	p.Refresh()
	if fresh || p.HP > p.MaxHP {
		p.HP = p.MaxHP
	}
}

// Refresh recalcula los valores según especie, nivel y mejoras.
func (p *Player) Refresh() {
	sp, ok := AllSpecies[p.Species]
	if !ok {
		sp = Species{HP: 1, Run: 1, Jump: 1, Climb: 1, Swing: 1, Damage: 1, Knock: 1}
	}
	agility := 1 + 0.04*float64(p.Upgrades[2])
	s := Monkey
	s.MaxHP = math.Round(s.MaxHP*sp.HP) + 4*float64(p.Level-1) + 15*float64(p.Upgrades[1])
	s.RunSpeed *= sp.Run * agility
	s.ClimbSpeed *= sp.Climb * agility
	s.SwingPush *= sp.Swing * agility
	s.JumpSpeed *= sp.Jump
	s.Damage = sp.Damage * (1 + 0.12*float64(p.Upgrades[0]))
	s.Knock, s.Momentum = sp.Knock, sp.Momentum
	p.Stats = s
}

// Tell le muestra un aviso.
func (p *Player) Tell(s string) { p.note(s) }

// SetLevel cambia el nivel a mano y devuelve todos los puntos para repartirlos.
func (p *Player) SetLevel(n int) {
	p.Level, p.XP, p.Points = n, 0, n-1
	p.Upgrades, p.Skills = [3]int{}, [NumSkills]int{}
	p.earnWeapons()
	p.Refresh()
	p.HP = p.MaxHP
}

func (p *Player) note(s string) { p.Note, p.NoteTime = s, 4 }

func (p *Player) gainXP(n int) {
	p.XP += n
	for p.XP >= p.NextLevel() {
		p.XP -= p.NextLevel()
		p.Level++
		p.Points++
		p.Refresh()
		p.HP = p.MaxHP
		p.note("¡Nivel " + itoa(p.Level) + "! Un punto de mejora y otro de habilidad")
		for _, i := range SkillsOf(p.Species) {
			if Skills[i].Level == p.Level && Skills[i].Active {
				p.note("¡Nivel " + itoa(p.Level) + "! Puedes aprender " + Skills[i].Name)
			}
		}
		if name := p.earnWeapons(); name != "" {
			p.note("¡Nivel " + itoa(p.Level) + "! Arma nueva: " + name)
		}
	}
}

// earnWeapons da las armas que tocan por nivel; devuelve el nombre de la última nueva.
func (p *Player) earnWeapons() (name string) {
	for i, wp := range Weapons {
		if p.Weapons[i] == 0 && p.Level >= wp.Level {
			p.Weapons[i], name = 1, wp.Name
		}
	}
	return name
}

func (p *Player) upgrade(n int) {
	if n < 1 || n > len(p.Upgrades) || p.Points == 0 {
		return
	}
	p.Points--
	p.Upgrades[n-1]++
	old := p.MaxHP
	p.Refresh()
	p.HP += p.MaxHP - old
}

// findWeapon se queda con el arma si mejora la que tenía.
func (p *Player) findWeapon(kind, rarity int) {
	if rarity <= p.Weapons[kind] {
		p.gainXP(3 * rarity)
		return
	}
	p.Weapons[kind] = rarity
	p.note("¡" + Weapons[kind].Name + ": ahora es " + Rarities[rarity] + "!")
}

// hurt quita vida y empuja lejos de fromX. Devuelve el daño real.
func (p *Player) hurt(dmg, fromX float64) float64 {
	if p.Inv > 0 || p.Down {
		return 0
	}
	if p.Green > 0 {
		dmg *= 0.25
	}
	dmg *= 1 - p.passive(Tough)
	dmg = math.Max(1, math.Round(dmg))
	p.HP -= dmg
	p.Inv, p.Rest = 0.8, 6
	cx, _ := p.Center()
	if p.RageTime == 0 {
		p.push(math.Copysign(190, cx-fromX)*p.Knock, -150*p.Knock)
	}
	if p.HP <= 0 {
		p.HP, p.Down, p.DownTime = 0, true, downSeconds
		p.Red, p.Blue, p.Green = 0, 0, 0
		for _, t := range world.Bananas { // al morir solo se pierden las bananas
			p.Blocks[t] = 0
		}
	}
	return dmg
}

// push lo lanza, soltándolo de donde esté agarrado.
func (p *Player) push(vx, vy float64) {
	p.VX, p.VY = vx, vy
	p.Swinging, p.Climbing, p.Grounded = false, false, false
	p.Regrab = regrabTime
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
