package sim

import (
	"math"

	"monke/internal/world"
)

// Lo que hace a su manera cada animal: rodar, repetir gritos, cazar y caerse encima.

// Pose de un animal, para dibujarlo.
const (
	Plain = iota
	Rolling
	Licking // con la lengua fuera, hasta Critter.Tongue
	Hanging // de una liana
	Shouting
	Riding // a la espalda de su dueño
)

const (
	rollTime   = 2.2
	rollSpeed  = 270.0
	rollStun   = 1.2
	lickTime   = 0.25
	echoDelay  = 0.7 // lo que tarda un loro en repetir el grito
	fallStun   = 2.5
	fallSlip   = 1.0 // segundos que un mono pierde el control
	fallDamage = 10.0
)

func (c *Critter) Pose() int {
	switch {
	case c.riding():
		return Riding
	case c.hang:
		return Hanging
	case c.roll > 0:
		return Rolling
	case c.lick > 0:
		return Licking
	case c.shout > 0:
		return Shouting
	}
	return Plain
}

// riding indica si va a cuestas: un perezoso no podría seguir a nadie andando.
func (c *Critter) riding() bool { return c.Kind == Sloth && c.Owner != nil && c.Down == 0 }

// startle es la reacción a un golpe que viene de fromX. El armadillo se hace bola y sale
// rodando; el perezoso se cae de su liana, y los demás huyen. A los que acompañan a alguien
// no les afecta, porque en una pelea les caerían golpes sin querer; al armadillo sí, que es
// como se juega con él.
func (c *Critter) startle(fromX float64, by *Player) {
	x, _ := c.center()
	switch {
	case c.Kind == Armadillo && c.Down == 0:
		if c.roll == 0 {
			c.curl(math.Copysign(1, x-fromX), by)
		}
	case c.Owner != nil:
	case c.hang:
		c.drop()
	default:
		c.scared, c.fromX, c.perch = 4, fromX, false
	}
}

func (c *Critter) curl(dir float64, by *Player) { c.roll, c.dir, c.rolledBy = rollTime, dir, by }

// spin hace rodar al armadillo: rebota en las paredes y tumba enemigos como bolos.
func (a *Arena) spin(c *Critter) {
	c.VX = c.dir * rollSpeed
	c.Left = c.dir < 0
	c.VY = math.Min(c.VY+Monkey.Gravity*dt, Monkey.MaxFall)
	if a.slide(&c.Body) {
		if c.Grounded && !a.World.Solid(world.ToTile(c.ahead()), world.ToTile(c.Y+c.H-1)-1) {
			c.VY = -240
		} else if c.Grounded || c.VY > 0 {
			c.dir = -c.dir
		}
	}
	for _, e := range a.Enemies {
		if e.HP > 0 && e.Allied == 0 && e.bitten == 0 && c.touches(&e.Body) {
			e.bitten = 0.6
			a.hit(e, c.rolledBy, c.kind().Power, c.dir*200)
			e.Stun = math.Max(e.Stun, rollStun)
		}
	}
}

// echo prepara a los loros que han oído un grito para repetirlo.
func (a *Arena) echo(x, y float64) {
	for _, c := range a.Critters {
		if cx, cy := c.center(); c.Kind == Parrot && c.Down == 0 && c.echo == 0 && math.Hypot(cx-x, cy-y) < c.kind().Range {
			c.echo = echoDelay
		}
	}
}

// cling mantiene al perezoso colgado mientras tenga liana. Si alguien la corta, se cae.
func (a *Arena) cling(c *Critter) {
	c.VX, c.VY = 0, 0
	x, _ := c.center()
	if a.World.At(world.ToTile(x), world.ToTile(c.Y+2)) != world.Vine {
		c.drop()
	}
}

func (c *Critter) drop() { c.hang, c.falling = false, true }

// land aturde a quien pille debajo un perezoso que se cae, sea mono o enemigo.
func (a *Arena) land(c *Critter, players []*Player) {
	if c.VY < 90 && !c.Grounded {
		return
	}
	x, y := c.center()
	for _, e := range a.Enemies {
		if e.HP > 0 && e.Allied == 0 && c.touches(&e.Body) {
			a.hit(e, nil, fallDamage, 0)
			e.Stun = math.Max(e.Stun, fallStun)
			c.falling = false
		}
	}
	for _, p := range players {
		if !p.Down && c.touches(&Body{X: p.X, Y: p.Y, W: PlayerW, H: PlayerH}) {
			p.push(0, 0)
			p.Slip = math.Max(p.Slip, fallSlip)
			p.note("¡Te ha caído un perezoso encima!")
			c.falling = false
		}
	}
	if !c.falling || c.Grounded {
		c.falling = false
		a.event("stomp", x, y)
	}
}

// vineNear busca una liana de la que colgar un animal, lo más cerca posible de x, y.
func (a *Arena) vineNear(x, y float64, reach int, ok func(px, py float64) bool) (px, py float64, found bool) {
	k := &CritterKinds[Sloth]
	best := math.Inf(1)
	tx, ty := world.ToTile(x), world.ToTile(y)
	for j := ty - reach; j <= ty+reach; j++ {
		for i := tx - reach; i <= tx+reach; i++ {
			if a.World.At(i, j) != world.Vine || a.World.At(i, j-1) != world.Vine || a.World.Solid(i, j+1) {
				continue
			}
			vx, vy := (float64(i)+0.5)*world.Size-k.W/2, float64(j*world.Size)
			if d := math.Hypot(vx-x, vy-y); d < best && ok(vx, vy) && !a.blocked(vx, vy, k.W, k.H) {
				px, py, best, found = vx, vy, d, true
			}
		}
	}
	return px, py, found
}

// closest es el enemigo a la vista más cercano a un animal, de los que cumplan ok.
func (a *Arena) closest(c *Critter, ok func(*Enemy) bool) (foe *Enemy) {
	x, y := c.center()
	best := c.kind().Range
	for _, e := range a.Enemies {
		ex, ey := e.center()
		if d := math.Hypot(ex-x, ey-y); e.HP > 0 && e.Allied == 0 && d < best && ok(e) && a.sees(x, y, &e.Body) {
			foe, best = e, d
		}
	}
	return foe
}
