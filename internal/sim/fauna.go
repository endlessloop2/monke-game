package sim

import (
	"math"
	"slices"

	"monke/data"
	"monke/internal/world"
)

// CritterKind son los valores de data/fauna.json.
type CritterKind struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	HP    float64 `json:"hp"` // solo cuenta mientras acompaña a alguien
	Speed float64 `json:"speed"`
	W     float64 `json:"w"`
	H     float64 `json:"h"`
	Fly   bool    `json:"fly"`

	Surface bool `json:"surface"` // dónde aparece
	Cave    bool `json:"cave"`

	Every float64 `json:"every"` // segundos entre ayudas
	Range float64 `json:"range"` // px a los que alcanza su ayuda
	Power float64 `json:"power"` // segundos o daño, según el animal
}

// El orden es el del archivo.
const (
	Capybara = iota
	Toucan
	Armadillo
	Parrot
	Frog
	Sloth
	NumCritters
)

var CritterKinds = decode[[NumCritters]CritterKind]("fauna.json", data.Fauna)

// CritterByID es -1 si no existe.
func CritterByID(id string) int {
	return slices.IndexFunc(CritterKinds[:], func(k CritterKind) bool { return k.ID == id })
}

// Critter es un animal pacífico. No se puede matar: si le pegan, huye. Con una banana
// acompaña un rato a quien se la dio, y con tres se queda para siempre.
type Critter struct {
	ID, Kind int
	Body
	Owner *Player // a quién acompaña, o nil
	Pet   bool    // adoptado: no se va nunca
	HP    float64
	Down  float64 // segundos que le quedan de descanso, si lo han tumbado

	fed    int // bananas que le ha dado fedBy
	fedBy  *Player
	friend float64 // segundos de amistad que quedan
	scared float64
	fromX  float64 // de qué huye
	inv    float64
	next   float64 // hasta poder ayudar otra vez
	dir    float64 // hacia dónde pasea; 0 = parado
	turn   float64 // hasta cambiar de idea
	perch  bool    // los que vuelan, a ratos se posan
	hop    float64
	phase  float64
	lost   float64 // segundos lejos de su dueño

	roll             float64 // segundos que le quedan rodando hacia dir
	rolledBy         *Player
	echo, shout      float64 // hasta repetir un grito, y lo que dura
	lick             float64
	TongueX, TongueY float64
	leap             float64 // hasta el próximo salto de rana
	hang, falling    bool
}

const (
	friendTime = 180.0
	petCost    = 3 // bananas para adoptarlo
	maxFriends = 3 // que acompañan a la vez a cada mono, aparte de la mascota
	maxWild    = 2 // animales sueltos alrededor de cada jugador
	napTime    = 20.0
	allyTime   = 40.0
	giveRange  = 34.0 // px a los que se da una banana
)

func (c *Critter) kind() *CritterKind { return &CritterKinds[c.Kind] }

// Friend es 0 si va suelto, 1 si acompaña a alguien y 2 si es su mascota.
func (c *Critter) Friend() int {
	switch {
	case c.Owner == nil:
		return 0
	case c.Pet:
		return 2
	}
	return 1
}

func (c *Critter) Scared() bool { return c.scared > 0 }

// Frac es la vida que le queda, de 0 a 1.
func (c *Critter) Frac() float64 { return math.Max(0, c.HP) / c.kind().HP }

func (a *Arena) addCritter(kind int, x, y float64) *Critter {
	k := &CritterKinds[kind]
	a.nextID++
	c := &Critter{ID: a.nextID, Kind: kind, HP: k.HP, Body: Body{X: x, Y: y, W: k.W, H: k.H}, next: k.Every / 2}
	a.Critters = append(a.Critters, c)
	return c
}

// SummonCritter pone un animal a unos pasos del jugador, si hay sitio.
func (a *Arena) SummonCritter(kind int, p *Player) bool {
	if x, y, ok := a.vineNear(p.X, p.Y, 14, func(float64, float64) bool { return true }); ok && kind == Sloth {
		a.addCritter(kind, x, y).hang = true
		return true
	}
	x, y, ok := a.beside(p, CritterKinds[kind].W, CritterKinds[kind].H)
	if ok {
		a.addCritter(kind, x, y)
	}
	return ok
}

func (c *Critter) release() {
	c.Owner, c.Pet, c.friend, c.fed, c.fedBy, c.Down = nil, false, 0, 0, nil, 0
	c.HP = c.kind().HP
}

func (a *Arena) event(kind string, x, y float64) {
	a.Events = append(a.Events, Event{Kind: kind, X: math.Round(x), Y: math.Round(y)})
}

// recruit da una banana dorada a un enemigo aturdido, que se pone de su lado un rato.
func (a *Arena) recruit(p *Player) {
	if p.Blocks[world.BananaGold] == 0 {
		return
	}
	for _, e := range a.Enemies {
		x, y := e.center()
		if e.HP <= 0 || e.Stun == 0 || e.Allied > 0 || dist(p, x, y) > giveRange+e.W/2 {
			continue
		}
		p.Blocks[world.BananaGold]--
		p.EatHeld = true
		if e.Loot != world.Air {
			p.Blocks[e.Loot]++
		}
		e.Allied, e.ally, e.Stun, e.Loot = allyTime, p, 0, world.Air
		p.note("¡" + e.kind().Name + " de tu lado, por un rato!")
		a.event("love", x, y)
		return
	}
}

// feed da una banana al animal más cercano que la quiera.
func (a *Arena) feed(p *Player, in Input) {
	var c *Critter
	best := math.Inf(1)
	for _, o := range a.Critters {
		x, y := o.center()
		d := dist(p, x, y) - o.W/2
		if o.Owner != nil && o.Owner != p || d > giveRange {
			continue
		}
		if o.Owner == p && o.Down == 0 { // si estás herido, la banana es para ti
			if o.Pet || p.HP < p.MaxHP {
				continue
			}
			d += giveRange // antes los que aún no te acompañan
		}
		if d < best {
			c, best = o, d
		}
	}
	if c == nil || p.takeBanana(in.Block) == world.Air {
		return
	}
	p.EatHeld = true
	x, y := c.center()
	a.event("love", x, y)
	c.HP, c.Down, c.scared, c.roll, c.hang, c.falling = c.kind().HP, 0, 0, 0, false, false
	if c.Pet {
		return // solo necesitaba ánimos
	}
	if c.fedBy != p {
		c.fed, c.fedBy = 0, p
	}
	c.fed++
	if c.Owner == nil {
		a.makeRoom(p)
	}
	c.Owner, c.friend = p, friendTime
	if left := petCost - c.fed; left > 0 {
		more := itoa(left) + " bananas"
		if left == 1 {
			more = "1 banana"
		}
		p.note("¡" + c.kind().Name + " te acompaña! Con " + more + " más, se queda para siempre")
		return
	}
	for _, o := range a.Critters {
		if o.Owner == p && o.Pet {
			o.release()
		}
	}
	c.Pet, p.Pet = true, c.kind().ID
	p.note("¡" + c.kind().Name + " es tu mascota! Se queda contigo para siempre")
}

// makeRoom despide al amigo al que menos le queda, si ya van demasiados.
func (a *Arena) makeRoom(p *Player) {
	n := 0
	var first *Critter
	for _, c := range a.Critters {
		if c.Owner == p && !c.Pet {
			if n++; first == nil || c.friend < first.friend {
				first = c
			}
		}
	}
	if n >= maxFriends {
		first.release()
	}
}

// tickFauna avanza a los animales, trae a las mascotas y hace aparecer algunos sueltos.
func (a *Arena) tickFauna(players []*Player) {
	keep := a.Critters[:0]
	for _, c := range a.Critters {
		if c.Owner != nil && !slices.Contains(players, c.Owner) || c.Pet && c.Owner.Pet != c.kind().ID {
			if c.Pet {
				continue // volverá con su dueño
			}
			c.release()
		}
		a.stepCritter(c, players)
		x, y := c.center()
		if _, d := nearest(players, x, y, false); c.Owner != nil || d < forget {
			keep = append(keep, c)
		}
	}
	clear(a.Critters[len(keep):])
	a.Critters = keep

	if a.ticks%TickRate != 0 {
		return
	}
	for _, p := range players {
		a.bringPet(p)
		wild := 0
		for _, c := range a.Critters {
			if x, y := c.center(); c.Owner == nil && dist(p, x, y) < forget {
				wild++
			}
		}
		if wild < maxWild && a.Rng.Float64() < 0.07 {
			a.spawnCritter(p, players)
		}
	}
}

func (a *Arena) bringPet(p *Player) {
	kind := CritterByID(p.Pet)
	if kind < 0 || slices.ContainsFunc(a.Critters, func(c *Critter) bool { return c.Owner == p && c.Pet }) {
		return
	}
	c := a.addCritter(kind, 0, 0)
	c.Owner, c.Pet = p, true
	if !a.fetch(c) {
		a.Critters = a.Critters[:len(a.Critters)-1] // sin sitio ahora: ya vendrá
	}
}

func (a *Arena) spawnCritter(p *Player, players []*Player) {
	x, y, ok := a.spot(p, players)
	if !ok {
		return
	}
	cave := y > a.World.Surface[x]+2
	var here []int
	for i, k := range CritterKinds {
		if cave && k.Cave || !cave && k.Surface {
			here = append(here, i)
		}
	}
	if len(here) == 0 {
		return
	}
	kind := here[a.Rng.Intn(len(here))]
	k := &CritterKinds[kind]
	if kind == Sloth { // solo donde haya una liana, y sin que se le vea aparecer
		hidden := func(px, py float64) bool {
			_, d := nearest(players, px, py, false)
			return d > spawnMin && world.ToTile(py) <= a.World.Surface[world.ToTile(px)]
		}
		if vx, vy, ok := a.vineNear(float64(x*world.Size), float64(y*world.Size), 14, hidden); ok {
			a.addCritter(kind, vx, vy).hang = true
		}
		return
	}
	if px, py := float64(x*world.Size)+1, float64((y+1)*world.Size)-k.H; !a.blocked(px, py, k.W, k.H) {
		a.addCritter(kind, px, py)
	}
}

// fetch lleva a un animal junto a su dueño, si cabe y no se va a caer.
func (a *Arena) fetch(c *Critter) bool {
	x, y := c.Owner.X+(PlayerW-c.W)/2, c.Owner.Y+PlayerH-c.H
	for _, dx := range []float64{0, -5, 5, -10, 10} {
		if !a.blocked(x+dx, y, c.W, c.H) && (c.kind().Fly || a.blocked(x+dx, y+2, c.W, c.H)) {
			c.X, c.Y, c.VX, c.VY, c.lost = x+dx, y, 0, 0, 0
			return true
		}
	}
	return false
}

func (a *Arena) stepCritter(c *Critter, players []*Player) {
	for _, t := range []*float64{&c.scared, &c.inv, &c.next, &c.turn, &c.Down, &c.roll, &c.shout, &c.lick, &c.leap} {
		*t = math.Max(0, *t-dt)
	}
	if c.Down > 0 { // tumbado, pero no muerto
		if c.Grounded {
			c.VX = approach(c.VX, 0, 300*dt)
		}
		c.VY = math.Min(c.VY+Monkey.Gravity*dt, Monkey.MaxFall)
		a.slide(&c.Body)
		return
	}
	if c.HP <= 0 {
		c.HP = c.kind().HP
	}
	if c.Owner != nil && !c.Pet {
		if c.friend -= dt; c.friend <= 0 {
			c.Owner.note(c.kind().Name + " vuelve a la selva")
			c.release()
		}
	}
	if c.riding() {
		c.X, c.Y, c.VX, c.VY, c.Left = c.Owner.X, c.Owner.Y+1, 0, 0, c.Owner.FacingLeft
	}
	if c.next == 0 {
		c.next = 0.5
		if a.help(c) {
			c.next = c.kind().Every
		}
	}
	if c.echo > 0 {
		if c.echo -= dt; c.echo <= 0 {
			x, y := c.center()
			c.echo, c.shout = 0, 1.2
			a.yell(x, y)
			a.event("shout", x, y)
		}
	}
	switch {
	case c.riding():
		return
	case c.hang:
		a.cling(c)
		return
	case c.roll > 0:
		a.spin(c)
		return
	}
	if c.turn == 0 {
		x, y := c.center()
		c.hang = c.Kind == Sloth && c.Grounded && a.World.At(world.ToTile(x), world.ToTile(y)) == world.Vine
		c.turn = 1.5 + 3*a.Rng.Float64()
		c.dir = float64(a.Rng.Intn(3) - 1)
		c.perch = a.Rng.Intn(2) == 0
	}
	if c.kind().Fly {
		a.flutter(c)
	} else {
		a.stroll(c)
	}
	if c.falling {
		a.land(c, players)
	}
	a.bruise(c)
}

// leash es el camino hasta su dueño. Si se queda atrás un rato, aparece a su lado.
func (a *Arena) leash(c *Critter) (dx, dy float64) {
	x, y := c.center()
	ox, oy := c.Owner.Center()
	dx, dy = ox-x, oy-y
	d := math.Hypot(dx, dy)
	if d < 120 {
		c.lost = 0
	} else if c.lost += dt; (c.lost > 3 || d > 330) && a.fetch(c) {
		return 0, 0
	}
	return dx, dy
}

// stroll mueve a los que caminan.
func (a *Arena) stroll(c *Critter) {
	k := c.kind()
	speed := 0.0
	switch {
	case c.scared > 0:
		x, _ := c.center()
		speed = math.Copysign(math.Min(2.4*k.Speed, 150), x-c.fromX)
	case c.Owner != nil:
		if dx, _ := a.leash(c); math.Abs(dx) > 38 {
			speed = math.Copysign(math.Max(k.Speed, math.Min(230, 1.7*math.Abs(dx))), dx)
		}
	default:
		speed = c.dir * k.Speed * 0.5
		x, y := world.ToTile(c.X+c.W/2+c.dir*(c.W/2+2)), world.ToTile(c.Y+c.H+1)
		if c.Grounded && !a.World.Solid(x, y) && !a.World.Solid(x, y+1) {
			c.dir, speed = -c.dir, 0 // no se tira por un barranco
		}
	}
	if speed != 0 {
		c.Left = speed < 0
	}
	if c.Grounded {
		c.hop = 0
		if c.Kind == Frog { // va a saltos
			if speed != 0 && c.leap == 0 {
				c.VY, c.Grounded, c.leap = -190, false, 0.65
				c.hop = math.Copysign(math.Max(60, 1.3*math.Abs(speed)), speed)
			}
			speed = 0
		}
		c.VX = approach(c.VX, speed, 600*dt)
	} else if c.hop != 0 {
		c.VX = c.hop
	}
	c.VY = math.Min(c.VY+Monkey.Gravity*dt, Monkey.MaxFall)
	if a.slide(&c.Body) && c.Grounded { // salta hasta dos bloques
		x, y := world.ToTile(c.ahead()), world.ToTile(c.Y+c.H-1)
		if !a.World.Solid(x, y-1) || !a.World.Solid(x, y-2) {
			c.VY, c.Grounded = -285, false
			c.hop = math.Copysign(math.Max(50, math.Abs(speed)), speed)
		} else {
			c.dir = -c.dir
		}
	}
}

// flutter mueve a los que vuelan.
func (a *Arena) flutter(c *Critter) {
	k := c.kind()
	c.phase += dt
	vx, vy := c.dir*k.Speed*0.6, 0.0
	x, y := c.center()
	switch {
	case c.scared > 0:
		vx, vy = math.Copysign(150, x-c.fromX), -70
	case c.Owner != nil: // un poco por encima y por detrás
		dx, dy := a.leash(c)
		if c.Owner.FacingLeft {
			dx += 22
		} else {
			dx -= 22
		}
		dy -= 24
		vx, vy = clamp(dx*2.5, 230), clamp(dy*2.5, 200)
	case c.perch:
		if vy = 60; c.Grounded {
			vx = 0
		}
	default:
		low := false // cerca del suelo, sube
		for i := 1; i <= 4; i++ {
			low = low || a.World.Solid(world.ToTile(x), world.ToTile(y)+i)
		}
		if vy = 20; low {
			vy = -45
		}
	}
	if !c.Grounded || vy < 0 {
		vy += 14 * math.Sin(c.phase*5)
	}
	if math.Abs(vx) > 6 {
		c.Left = vx < 0
	}
	c.VX, c.VY = approach(c.VX, vx, 500*dt), approach(c.VY, vy, 500*dt)
	if a.slide(&c.Body) {
		c.dir = -c.dir
	}
}

func clamp(v, limit float64) float64 { return math.Max(-limit, math.Min(limit, v)) }

// bruise cansa a un amigo al que toca un enemigo. A los animales sueltos los dejan en paz.
func (a *Arena) bruise(c *Critter) {
	if c.Owner == nil || c.inv > 0 {
		return
	}
	for _, e := range a.Enemies {
		if e.HP <= 0 || e.harmless() || !c.touches(&e.Body) {
			continue
		}
		x, y := c.center()
		n := math.Max(1, math.Round(e.damage))
		c.HP, c.inv = c.HP-n, 1
		c.VX, c.VY = math.Copysign(120, x-e.X-e.W/2), -100
		a.Events = append(a.Events, Event{"ouch", math.Round(x), math.Round(y), int(n)})
		if c.HP <= 0 {
			c.Down = napTime
			c.Owner.note(c.kind().Name + " necesita descansar. Una banana lo anima")
			a.event("down", x, y)
		}
		return
	}
}

// help es lo que hace cada animal de vez en cuando. Es falso si ahora no hace falta.
func (a *Arena) help(c *Critter) bool {
	k := c.kind()
	x, y := c.center()
	switch c.Kind {
	case Capybara: // calma a los enemigos cercanos, salvo a los de élite
		done := false
		for _, e := range a.Enemies {
			ex, ey := e.center()
			if e.HP > 0 && !e.Elite && e.Allied == 0 && e.Act != Asleep && math.Hypot(ex-x, ey-y) < k.Range {
				e.soothed, done = k.Power, true
			}
		}
		if done {
			a.event("calm", x, y)
		}
		return done
	case Toucan: // suelta fruta, que acaba en el suelo
		tx, ty := world.ToTile(x), world.ToTile(y)
		for i := 0; i < 16; i++ {
			if a.World.Solid(tx, ty+1) {
				return a.World.DropFruit(a.Rng, tx, ty)
			}
			ty++
		}
	case Armadillo: // rueda por ti; suelto, solo si le pegan
		if c.Owner == nil {
			return false
		}
		e := a.closest(c, func(e *Enemy) bool { _, ey := e.center(); return math.Abs(ey-y) < 24 })
		if e == nil {
			return false
		}
		c.curl(math.Copysign(1, e.X+e.W/2-x), c.Owner)
		return true
	case Frog: // caza murciélagos; a los de élite solo los hiere
		e := a.closest(c, func(e *Enemy) bool { return e.Kind == Bat })
		if e == nil {
			return false
		}
		dmg := k.Power
		if !e.Elite {
			dmg = e.HP
		}
		c.TongueX, c.TongueY = e.center()
		c.lick, c.Left = lickTime, c.TongueX < x
		a.hit(e, c.Owner, dmg, 0)
		a.event("lick", x, y)
		return true
	case Sloth: // a cuestas, da un manotazo sin prisa
		if c.Owner == nil {
			return false
		}
		e := a.closest(c, func(e *Enemy) bool { return e.Stun == 0 })
		if e == nil {
			return false
		}
		a.hit(e, c.Owner, 1, math.Copysign(60, e.X+e.W/2-x))
		e.Stun = math.Max(e.Stun, k.Power)
		return true
	}
	return false
}
