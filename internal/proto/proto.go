// Package proto son los mensajes JSON entre cliente y servidor.
// Es deliberadamente sencillo: cualquier programa con WebSocket y JSON puede jugar.
package proto

import (
	"math"

	"monke/internal/sim"
	"monke/internal/world"
)

const MaxName = 12 // letras

// ClientMsg lleva los últimos ticks de entrada; Seq es el número del último.
type ClientMsg struct {
	Seq     int         `json:"seq"`
	Inputs  []sim.Input `json:"in"`
	Command string      `json:"cmd,omitempty"` // orden de consola
}

// ServerMsg lleva una de estas cosas.
type ServerMsg struct {
	Welcome *Welcome `json:"welcome,omitempty"`
	Snap    *Snap    `json:"snap,omitempty"`
	// Refused es por qué no puedes entrar. Va como mensaje porque en el navegador
	// se pierde el motivo de cierre del WebSocket.
	Refused string `json:"refused,omitempty"`
	Console string `json:"console,omitempty"` // respuesta a una orden
}

// Welcome es lo primero que recibe quien entra.
type Welcome struct {
	ID    int        `json:"id"`
	Admin bool       `json:"admin,omitempty"` // puede usar la consola
	World world.Dump `json:"world"`
}

// Snap es el estado de la partida, unas 30 veces por segundo.
type Snap struct {
	Ack    int          `json:"ack"` // última entrada tuya ya aplicada
	You    sim.Player   `json:"you"`
	Others []View       `json:"others,omitempty"`
	Tiles  []TileChange `json:"tiles,omitempty"`

	Enemies  []EnemyView   `json:"enemies,omitempty"`
	Shots    []ShotView    `json:"shots,omitempty"`
	Critters []CritterView `json:"critters,omitempty"`
	Events   []sim.Event   `json:"events,omitempty"`
}

type TileChange struct {
	X int        `json:"x"`
	Y int        `json:"y"`
	T world.Tile `json:"t"`
}

// View es lo que hace falta para dibujar un mono.
type View struct {
	ID       int     `json:"id"`
	Name     string  `json:"n"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	VX       float64 `json:"vx,omitempty"`
	VY       float64 `json:"vy,omitempty"`
	Left     bool    `json:"l,omitempty"`
	Grounded bool    `json:"g,omitempty"`
	Climbing bool    `json:"c,omitempty"`
	Swinging bool    `json:"s,omitempty"`
	AnchorX  int     `json:"ax,omitempty"`
	AnchorY  int     `json:"ay,omitempty"`
	BreakX   int     `json:"bx,omitempty"`
	BreakY   int     `json:"by,omitempty"`
	Break    float64 `json:"b,omitempty"`
	Red      bool    `json:"red,omitempty"`
	Blue     bool    `json:"blue,omitempty"`
	Slip     bool    `json:"slip,omitempty"`
	Shout    bool    `json:"shout,omitempty"`
	Green    bool    `json:"green,omitempty"`
	Rage     bool    `json:"rage,omitempty"`
	Dash     bool    `json:"dash,omitempty"`
	Species  string  `json:"sp,omitempty"`
	Level    int     `json:"lv"`
	HP       float64 `json:"hp"` // de 0 a 1
	Hurt     bool    `json:"hurt,omitempty"`
	Down     bool    `json:"down,omitempty"`
	Weapon   int     `json:"w,omitempty"`
	Rarity   int     `json:"wr,omitempty"`
	Attack   float64 `json:"at,omitempty"` // 1 al empezar el golpe, 0 al acabar
	Aim      float64 `json:"am,omitempty"` // radianes
}

type EnemyView struct {
	ID    int     `json:"id"`
	Kind  int     `json:"k,omitempty"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	HP    float64 `json:"hp"` // de 0 a 1
	Left  bool    `json:"l,omitempty"`
	Stun  bool    `json:"s,omitempty"`
	Level int     `json:"lv"`
	Elite bool    `json:"e,omitempty"`

	Trait int        `json:"t,omitempty"` // manía, ver sim.Traits
	Mood  int        `json:"m,omitempty"`
	Small bool       `json:"sm,omitempty"`
	Loot  world.Tile `json:"b,omitempty"` // banana que lleva robada
	Act   int        `json:"a,omitempty"` // qué hace, ver sim.Roam
	Ally  bool       `json:"al,omitempty"`
}

// Size es el tamaño de su caja en píxeles.
func (e EnemyView) Size() (w, h float64) {
	k := sim.EnemyKinds[e.Kind]
	if e.Small {
		return k.W * sim.SmallScale, k.H * sim.SmallScale
	}
	return k.W, k.H
}

// CritterView es un animal pacífico.
type CritterView struct {
	ID     int     `json:"id"`
	Kind   int     `json:"k,omitempty"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Left   bool    `json:"l,omitempty"`
	Air    bool    `json:"a,omitempty"`
	Friend int     `json:"f,omitempty"`  // 1 = acompaña a alguien, 2 = es su mascota
	HP     float64 `json:"hp,omitempty"` // de 0 a 1, si acompaña a alguien
	Down   bool    `json:"d,omitempty"`
	Scared bool    `json:"s,omitempty"`
	Owner  int     `json:"w,omitempty"`  // el jugador al que acompaña
	Pose   int     `json:"p,omitempty"`  // ver sim.Plain
	TX     float64 `json:"tx,omitempty"` // hasta dónde llega la lengua
	TY     float64 `json:"ty,omitempty"`
}

type ShotView struct {
	Weapon int     `json:"w"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	VX     float64 `json:"vx"`
	VY     float64 `json:"vy"`
}

func round(v, scale float64) float64 { return math.Round(v*scale) / scale }

func EnemyOf(e *sim.Enemy) EnemyView {
	return EnemyView{e.ID, e.Kind, round(e.X, 10), round(e.Y, 10),
		round(max(0, e.HP)/e.MaxHP, 100), e.Left, e.Stun > 0, e.Level, e.Elite,
		e.Trait, e.Mood(), e.Small, e.Loot, e.Act, e.Allied > 0}
}

func CritterOf(c *sim.Critter, owner int) CritterView {
	v := CritterView{ID: c.ID, Kind: c.Kind, X: round(c.X, 10), Y: round(c.Y, 10), Left: c.Left,
		Air: !c.Grounded, Friend: c.Friend(), Down: c.Down > 0, Scared: c.Scared(), Owner: owner, Pose: c.Pose()}
	if v.Pose == sim.Licking {
		v.TX, v.TY = round(c.TongueX, 1), round(c.TongueY, 1)
	}
	if v.Friend > 0 {
		v.HP = round(c.Frac(), 100)
	}
	return v
}

func ShotOf(s *sim.Shot) ShotView {
	return ShotView{s.Weapon, round(s.X, 10), round(s.Y, 10), round(s.VX, 1), round(s.VY, 1)}
}

// ViewOf resume un jugador.
func ViewOf(id int, name string, p *sim.Player) View {
	r := func(v float64) float64 { return round(v, 10) }
	return View{
		ID: id, Name: name, X: r(p.X), Y: r(p.Y), VX: r(p.VX), VY: r(p.VY),
		Left: p.FacingLeft, Grounded: p.Grounded, Climbing: p.Climbing,
		Swinging: p.Swinging, AnchorX: p.AnchorX, AnchorY: p.AnchorY,
		BreakX: p.BreakX, BreakY: p.BreakY, Break: round(p.BreakProgress, 100),
		Red: p.Red > 0, Blue: p.Blue > 0, Slip: p.Slip > 0, Shout: p.ShoutTime > 0,
		Rage: p.RageTime > 0, Dash: p.DashTime > 0,
		Green: p.Green > 0, Species: p.Species, Level: p.Level, HP: round(p.HP/p.MaxHP, 100),
		Hurt: p.Inv > 0 && !p.Down, Down: p.Down, Weapon: p.Weapon, Rarity: p.Weapons[p.Weapon],
		Attack: round(p.Cooldown/sim.Weapons[p.Weapon].Cooldown, 100), Aim: round(p.Aim, 100),
	}
}
