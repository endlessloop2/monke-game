// Package sim son las reglas del juego. No dibuja ni lee el teclado: recibe Input
// y avanza el estado, así que en la fase 2 el servidor podrá usar este mismo código.
package sim

import (
	"encoding/json"
	"math"

	"monke/data"
	"monke/internal/world"
)

const (
	TickRate = 60
	dt       = 1.0 / TickRate

	// Caja de colisión del mono, en píxeles.
	PlayerW = 12.0
	PlayerH = 22.0

	coyoteTime = 0.09 // aún puedes saltar justo después de dejar el borde
	jumpBuffer = 0.10 // y pulsar salto justo antes de tocar el suelo
	regrabTime = 0.22 // tras saltar de una liana, espera antes de volver a agarrarte
)

// Stats son los valores de movimiento, leídos de data/monkey.json.
type Stats struct {
	MaxHP       float64 `json:"hp"`
	RunSpeed    float64 `json:"run_speed"`
	GroundAccel float64 `json:"ground_accel"`
	AirAccel    float64 `json:"air_accel"`
	JumpSpeed   float64 `json:"jump_speed"`
	Gravity     float64 `json:"gravity"`
	MaxFall     float64 `json:"max_fall"`
	ClimbSpeed  float64 `json:"climb_speed"`
	Reach       float64 `json:"reach"` // distancia para romper y colocar
	SwingPush   float64 `json:"swing_push"`
	BuffSeconds float64 `json:"buff_seconds"`
	Turbo       float64 `json:"turbo"`        // multiplica la velocidad con banana roja
	MoonGravity float64 `json:"moon_gravity"` // multiplica la gravedad con banana azul
	SlipSpeed   float64 `json:"slip_speed"`
	SlipSeconds float64 `json:"slip_seconds"`
	ShoutRange  float64 `json:"shout_range"` // hasta dónde oyen los enemigos sus gritos

	// Salen de la especie y las mejoras, no del archivo.
	Damage, Knock, Momentum float64 `json:"-"`
}

// Monkey son los valores por defecto.
var Monkey = func() (s Stats) {
	if err := json.Unmarshal(data.Monkey, &s); err != nil {
		panic("data/monkey.json: " + err.Error())
	}
	return s
}()

// Input es lo que el jugador quiere hacer en un tick. Viaja por la red.
type Input struct {
	Left    bool       `json:"l,omitempty"`
	Right   bool       `json:"r,omitempty"`
	Up      bool       `json:"u,omitempty"`
	Down    bool       `json:"d,omitempty"`
	Jump    bool       `json:"j,omitempty"` // mantenido
	Break   bool       `json:"b,omitempty"`
	Place   bool       `json:"p,omitempty"`
	Eat     bool       `json:"e,omitempty"`
	Shout   bool       `json:"s,omitempty"`
	TargetX int        `json:"x"` // casilla apuntada
	TargetY int        `json:"y"`
	Block   world.Tile `json:"t"` // bloque que se colocaría o banana que se comería
	Attack  bool       `json:"a,omitempty"`
	AimX    int        `json:"ax,omitempty"` // punto del mundo al que se ataca, en píxeles
	AimY    int        `json:"ay,omitempty"`
	Weapon  int        `json:"w,omitempty"`
	Upgrade int        `json:"g,omitempty"` // 1 a 3: gasta un punto en esa mejora
	Skill   int        `json:"k,omitempty"` // 1 a 3: usa esa habilidad activa
	Learn   int        `json:"n,omitempty"` // índice en Skills más uno: sube un rango
	Forget  bool       `json:"o,omitempty"` // recupera todos los puntos de habilidad
}

// Player es un mono. X, Y es la esquina superior izquierda de su caja.
// Todo su estado es público porque se guarda y se envía por la red.
type Player struct {
	Stats        `json:"-"`
	X, Y, VX, VY float64
	FacingLeft   bool
	Grounded     bool
	Climbing     bool
	Blocks       [world.NumTiles]int // bloques y bananas que lleva encima

	// Balanceo: la liana cuelga de AnchorX, AnchorY (casilla) como un péndulo.
	Swinging         bool
	AnchorX, AnchorY int
	Rope             float64 // distancia del enganche al centro del mono
	Angle, Spin      float64 // radianes y radianes/s; 0 = colgando recto

	// Bloque que está rompiendo y cuánto lleva (0 a 1).
	BreakX, BreakY int
	BreakProgress  float64

	// Segundos que quedan de cada efecto.
	Red, Blue, Green, Slip, ShoutTime float64

	Fighter

	// La cáscara que acabas de soltar no te hace resbalar hasta que te apartas.
	SafePeel     bool
	SafeX, SafeY int

	Coyote, Buffer, Regrab float64
	JumpHeld, EatHeld      bool
}

// NewPlayer crea un mono de esa especie en el punto de aparición.
func NewPlayer(w *world.World, species string) *Player {
	p := &Player{}
	p.Species = species
	p.Normalize()
	p.Respawn(w)
	return p
}

// Respawn lo lleva al punto de aparición con toda la vida.
func (p *Player) Respawn(w *world.World) {
	p.Teleport(w.SpawnPixel(PlayerW, PlayerH))
	p.Heal()
}

// Teleport lo coloca ahí, quieto y un momento a salvo.
func (p *Player) Teleport(x, y float64) {
	p.X, p.Y, p.VX, p.VY = x, y, 0, 0
	p.Swinging, p.Climbing, p.SafePeel = false, false, false
	p.DashTime, p.Slip, p.Inv = 0, 0, 2
}

// Heal le devuelve toda la vida y lo levanta si estaba derribado.
func (p *Player) Heal() { p.HP, p.Down, p.DownTime = p.MaxHP, false, 0 }

// Center es el centro del mono en píxeles.
func (p *Player) Center() (x, y float64) { return p.X + PlayerW/2, p.Y + PlayerH/2 }

// Step avanza un tick (1/60 s).
func (p *Player) Step(w *world.World, in Input) {
	p.Move(w, in)
	if p.Down {
		return
	}
	p.collect(w)
	p.eat(w, in)
	if in.Shout && p.ShoutTime == 0 {
		p.ShoutTime = 1.5
	}
	p.dig(w, in)
	p.place(w, in)
}

// Move es solo el movimiento: no cambia el mundo. El cliente lo repite por su cuenta
// para que el mono responda al instante, sin esperar al servidor.
func (p *Player) Move(w *world.World, in Input) {
	for _, t := range []*float64{&p.Red, &p.Blue, &p.Green, &p.Slip, &p.Inv, &p.Cooldown, &p.DownTime, &p.NoteTime, &p.Rest,
		&p.DashTime, &p.RageTime, &p.SkillCD[0], &p.SkillCD[1], &p.SkillCD[2], &p.ShoutTime, &p.Coyote, &p.Buffer, &p.Regrab} {
		*t = math.Max(0, *t-dt)
	}
	if p.Slip > 0 || p.Down { // resbalando o derribado no hay control
		in = Input{}
	}
	speed, climb, gravity := p.RunSpeed, p.ClimbSpeed, p.Gravity
	if p.Red > 0 {
		speed, climb = speed*p.Turbo, climb*p.Turbo
	}
	if p.Blue > 0 {
		gravity *= p.MoonGravity
	}

	dir := 0.0
	if in.Left {
		dir--
	}
	if in.Right {
		dir++
	}
	if dir != 0 {
		p.FacingLeft = dir < 0
	}

	// Temporizadores del salto.
	if p.Grounded {
		p.Coyote = coyoteTime
	}
	if in.Jump && !p.JumpHeld {
		p.Buffer = jumpBuffer
	}
	released := !in.Jump && p.JumpHeld
	p.JumpHeld = in.Jump

	if p.DashTime > 0 { // lanzado: en línea recta y sin control
		p.moveX(w, p.VX*dt)
		p.moveY(w, p.VY*dt, true)
		return
	}
	if p.Grounded || p.Climbing || p.Swinging {
		p.AirJump = p.Skills[DoubleJump] > 0
	}
	if p.Swinging {
		p.swing(w, in, dir, climb)
		return
	}

	// Agarrarse y soltarse.
	if !p.canClimb(w) {
		p.Climbing = false
	} else if p.Regrab == 0 && (in.Up || in.Down && !p.Grounded) {
		p.Climbing = true
	}
	// En una liana, moverse de lado (o llegar con impulso) es balancearse.
	if p.Climbing && (dir != 0 || math.Abs(p.VX) > 60) && p.startSwing(w) {
		p.swing(w, in, dir, climb)
		return
	}

	if p.Climbing {
		p.VX = dir * climb * 0.8
		p.VY = 0
		if in.Up {
			p.VY -= climb
		}
		if in.Down {
			p.VY += climb
		}
	} else {
		accel := p.AirAccel
		if p.Grounded {
			accel = p.GroundAccel
		} else if math.Abs(p.VX) > speed && dir*p.VX >= 0 {
			accel = 90 // en el aire se conserva el impulso de una liana
		}
		if p.Slip > 0 {
			accel = 150
		}
		p.VX = approach(p.VX, dir*speed, accel*dt)
		p.VY = math.Min(p.VY+gravity*dt, p.MaxFall)
	}

	if p.Buffer > 0 && (p.Climbing || p.Coyote > 0) {
		if p.Climbing {
			p.Regrab = regrabTime
			p.VX = dir * speed // salto de liana en liana con impulso completo
		}
		p.VY = -p.JumpSpeed
		p.Climbing = false
		p.Buffer, p.Coyote = 0, 0
	} else if p.Buffer > 0 && p.AirJump && p.Slip == 0 && !p.Down {
		p.VY = -p.JumpSpeed * 0.9
		p.AirJump, p.Buffer = false, 0
	} else if released && p.VY < 0 && !p.Climbing {
		p.VY *= 0.45 // soltar pronto = salto corto
	}

	p.moveX(w, p.VX*dt)
	p.moveY(w, p.VY*dt, in.Down || p.Climbing)
	if p.Grounded {
		p.Climbing = false
	}
}

// startSwing engancha al mono a la liana que tiene en el centro del cuerpo.
func (p *Player) startSwing(w *world.World) bool {
	cx, cy := p.Center()
	x, y := world.ToTile(cx), world.ToTile(cy)
	if w.At(x, y) != world.Vine {
		return false
	}
	for w.At(x, y-1) == world.Vine {
		y--
	}
	ax, ay := anchor(x, y)
	rope := math.Hypot(cx-ax, cy-ay)
	if rope < 1.5*world.Size { // demasiado arriba para columpiarse
		return false
	}
	p.Swinging, p.Climbing, p.Grounded = true, false, false
	p.AnchorX, p.AnchorY, p.Rope = x, y, rope
	p.Angle = math.Atan2(cx-ax, cy-ay)
	p.Spin = p.VX * math.Cos(p.Angle) / rope
	return true
}

func anchor(x, y int) (ax, ay float64) {
	return (float64(x) + 0.5) * world.Size, float64(y) * world.Size
}

// swing es un péndulo: la gravedad lo centra y las teclas de lado lo impulsan.
func (p *Player) swing(w *world.World, in Input, dir, climb float64) {
	const maxAngle = 1.35
	length := 0
	for w.At(p.AnchorX, p.AnchorY+length) == world.Vine {
		length++
	}
	ropeMax := float64(length * world.Size)
	if length == 0 || p.Rope > ropeMax+world.Size { // alguien ha cortado la liana
		p.letGo(0)
		return
	}
	if p.Buffer > 0 {
		p.Buffer = 0
		p.letGo(p.JumpSpeed * 0.75)
		return
	}

	rope := p.Rope
	if in.Up {
		rope = math.Max(1.5*world.Size, rope-climb*dt)
	}
	if in.Down {
		if rope >= ropeMax {
			p.letGo(0)
			return
		}
		rope = math.Min(ropeMax, rope+climb*dt)
	}
	p.Spin += (dir*p.SwingPush*math.Cos(p.Angle) - p.Gravity*math.Sin(p.Angle)) / rope * dt
	p.Spin *= 1 - 0.35*dt
	angle := p.Angle + p.Spin*dt
	if math.Abs(angle) > maxAngle {
		angle, p.Spin = math.Copysign(maxAngle, angle), 0
	}

	ax, ay := anchor(p.AnchorX, p.AnchorY)
	oldX, oldY := p.X, p.Y
	p.X = ax + rope*math.Sin(angle) - PlayerW/2
	p.Y = ay + rope*math.Cos(angle) - PlayerH/2
	if p.Stuck(w) {
		p.X, p.Y, p.Spin = oldX, oldY, -p.Spin*0.4 // rebota sin alargar la liana
	} else {
		p.Rope, p.Angle = rope, angle
	}
	p.VX, p.VY = p.Rope*p.Spin*math.Cos(p.Angle), -p.Rope*p.Spin*math.Sin(p.Angle)

	// Casi parado: vuelve a trepar normal.
	if dir == 0 && math.Abs(p.Angle)*p.Rope < 3 && math.Abs(p.Spin)*p.Rope < 12 {
		p.Swinging, p.Climbing, p.VX, p.VY = false, true, 0, 0
	}
}

// letGo suelta la liana conservando la velocidad del balanceo.
func (p *Player) letGo(jump float64) {
	p.Swinging, p.Climbing = false, false
	p.VY = math.Min(p.VY-jump, p.MaxFall)
	p.Regrab = regrabTime
}

// Stuck indica si el mono está metido en un bloque sólido.
func (p *Player) Stuck(w *world.World) bool {
	x0, x1, y0, y1 := p.tiles()
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			if w.Solid(x, y) {
				return true
			}
		}
	}
	return false
}

// Covers indica si el mono ocupa la casilla.
func (p *Player) Covers(x, y int) bool {
	x0, x1, y0, y1 := p.tiles()
	return x >= x0 && x <= x1 && y >= y0 && y <= y1
}

// collect recoge bananas al tocarlas y resbala con las cáscaras.
func (p *Player) collect(w *world.World) {
	x0, x1, y0, y1 := p.tiles()
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			if t := w.At(x, y); t.Fruit() {
				w.Set(x, y, world.Air)
				p.Blocks[t]++
			}
		}
	}
	x, y := p.feet()
	if p.SafePeel && !p.Covers(p.SafeX, p.SafeY) {
		p.SafePeel = false
	}
	if p.Grounded && w.At(x, y) == world.Peel && !(p.SafePeel && x == p.SafeX && y == p.SafeY) {
		w.Set(x, y, world.Air)
		p.Slip = p.SlipSeconds
		p.VX = p.SlipSpeed
		if p.FacingLeft {
			p.VX = -p.VX
		}
		p.VY = -120
	}
}

// feet es la casilla donde están los pies.
func (p *Player) feet() (x, y int) {
	return world.ToTile(p.X + PlayerW/2), world.ToTile(p.Y + PlayerH - 0.01)
}

// eat come la banana elegida (o la primera que tenga) y deja la cáscara en el suelo.
func (p *Player) eat(w *world.World, in Input) {
	pressed := in.Eat && !p.EatHeld
	p.EatHeld = in.Eat
	if !pressed || p.Slip > 0 {
		return
	}
	t := p.takeBanana(in.Block)
	if t == world.Air {
		return
	}
	bonus := 1 + p.passive(Belly)
	p.HP = math.Min(p.MaxHP, p.HP+25*bonus)
	if t == world.BananaRed || t == world.BananaGold {
		p.Red = p.BuffSeconds * bonus
	}
	if t == world.BananaBlue || t == world.BananaGold {
		p.Blue = p.BuffSeconds * bonus
	}
	if t == world.BananaGreen || t == world.BananaGold {
		p.Green = p.BuffSeconds * bonus
	}
	if x, y := p.feet(); p.Grounded && w.At(x, y) == world.Air {
		w.Set(x, y, world.Peel)
		p.SafePeel, p.SafeX, p.SafeY = true, x, y
	}
}

// takeBanana gasta la banana pedida o, si no tiene, la primera que encuentre.
func (p *Player) takeBanana(want world.Tile) world.Tile {
	if want < world.NumTiles && want.Banana() && p.Blocks[want] > 0 {
		p.Blocks[want]--
		return want
	}
	for _, t := range world.Bananas {
		if p.Blocks[t] > 0 {
			p.Blocks[t]--
			return t
		}
	}
	return world.Air
}

// canClimb mira el centro del cuerpo y los pies.
func (p *Player) canClimb(w *world.World) bool {
	cx := world.ToTile(p.X + PlayerW/2)
	return w.Climbable(cx, world.ToTile(p.Y+PlayerH/2)) ||
		w.Climbable(cx, world.ToTile(p.Y+PlayerH-0.01))
}

func (p *Player) moveX(w *world.World, d float64) {
	p.X += d
	x0, x1, y0, y1 := p.tiles()
	for y := y0; y <= y1; y++ {
		if d > 0 && w.Solid(x1, y) {
			p.X, p.VX = float64(x1*world.Size)-PlayerW, 0
			return
		}
		if d < 0 && w.Solid(x0, y) {
			p.X, p.VX = float64((x0+1)*world.Size), 0
			return
		}
	}
}

func (p *Player) moveY(w *world.World, d float64, through bool) {
	oldFeet := p.Y + PlayerH
	p.Y += d
	p.Grounded = false
	x0, x1, y0, y1 := p.tiles()
	for x := x0; x <= x1; x++ {
		if d < 0 && w.Solid(x, y0) {
			p.Y, p.VY = float64((y0+1)*world.Size), 0
			return
		}
		if d > 0 {
			edge := float64(y1 * world.Size)
			// Una plataforma solo sostiene si los pies venían de arriba.
			platform := !through && w.Platform(x, y1) && oldFeet <= edge+0.01
			if w.Solid(x, y1) || platform {
				p.Y, p.VY = edge-PlayerH, 0
				p.Grounded = true
				return
			}
		}
	}
}

// tiles son las casillas que ocupa la caja del mono.
func (p *Player) tiles() (x0, x1, y0, y1 int) {
	const e = 0.001 // tocar un borde no es ocupar la casilla
	return world.ToTile(p.X + e), world.ToTile(p.X + PlayerW - e),
		world.ToTile(p.Y + e), world.ToTile(p.Y + PlayerH - e)
}

// InReach indica si la casilla está al alcance de la mano.
func (p *Player) InReach(x, y int) bool {
	cx, cy := p.Center()
	return math.Hypot((float64(x)+0.5)*world.Size-cx, (float64(y)+0.5)*world.Size-cy) <= p.Reach
}

func (p *Player) dig(w *world.World, in Input) {
	x, y := in.TargetX, in.TargetY
	t := w.At(x, y)
	hard := t.Info().Hardness
	if !in.Break || t == world.Air || hard < 0 || !w.In(x, y) || !p.InReach(x, y) {
		p.BreakProgress = 0
		return
	}
	if x != p.BreakX || y != p.BreakY {
		p.BreakX, p.BreakY, p.BreakProgress = x, y, 0
	}
	p.BreakProgress += dt / math.Max(hard, dt)
	if p.BreakProgress >= 1 {
		w.Set(x, y, world.Air)
		if d := t.Drop(); d != world.Air {
			p.Blocks[d]++
		}
		p.BreakProgress = 0
	}
}

// CanPlace indica si el mono puede poner ese bloque ahí.
func (p *Player) CanPlace(w *world.World, x, y int, t world.Tile) bool {
	if t == world.Air || t >= world.NumTiles || t.Info().Item || p.Blocks[t] == 0 ||
		!w.In(x, y) || w.At(x, y) != world.Air || !p.InReach(x, y) {
		return false
	}
	// Tiene que apoyarse en otro bloque.
	if w.At(x-1, y) == world.Air && w.At(x+1, y) == world.Air &&
		w.At(x, y-1) == world.Air && w.At(x, y+1) == world.Air {
		return false
	}
	return !(t.Info().Solid && p.Covers(x, y)) // no te encierres dentro de un bloque
}

// Pick elige la casilla en la dirección dx, dy (unitaria) para quien juega sin cursor:
// para romper, la primera con algo; para poner t, el primer hueco donde quepa. Se salta
// las que ocupa el mono, o trepando cortaría su propio tronco.
func (p *Player) Pick(w *world.World, dx, dy float64, t world.Tile, placing bool) (x, y int, ok bool) {
	cx, cy := p.Center()
	for d := 0.0; d <= p.Reach; d += 2 {
		x, y = world.ToTile(cx+dx*d), world.ToTile(cy+dy*d)
		if p.Covers(x, y) {
			continue
		}
		if placing && p.CanPlace(w, x, y, t) {
			return x, y, true
		}
		if here := w.At(x, y); here != world.Air {
			return x, y, !placing && here.Info().Hardness >= 0 && w.In(x, y) && p.InReach(x, y)
		}
	}
	return x, y, false
}

func (p *Player) place(w *world.World, in Input) {
	if in.Place && p.CanPlace(w, in.TargetX, in.TargetY, in.Block) {
		w.Set(in.TargetX, in.TargetY, in.Block)
		p.Blocks[in.Block]--
	}
}

func approach(v, target, step float64) float64 {
	if v < target {
		return math.Min(v+step, target)
	}
	return math.Max(v-step, target)
}
