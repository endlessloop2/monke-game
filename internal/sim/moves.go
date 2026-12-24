package sim

import (
	"math"

	"monke/internal/world"
)

// Cómo pelea cada especie. Todas siguen el mismo ciclo: avisan, atacan y descansan.
// Los tiempos y las distancias están en data/enemies.json.

// Lo que está haciendo un enemigo.
const (
	Roam   = iota
	Asleep // colgado del techo
	Windup // avisa de que va a atacar
	Rush   // embiste, salta o baja en picado
	Rest   // recupera el aliento
)

const (
	crashStun  = 1.8 // segundos aturdido tras embestir una pared
	hopSpeed   = 240.0
	roamSpeed  = 35.0
	noticeTime = 3.0 // en guardia tras un golpe
	yellTime   = 4.0 // lo que dura el efecto de un grito
	wakeRange  = 90.0
	roost      = 12 // casillas que sube un murciélago a buscar techo
)

var warnings = [NumEnemies]string{Snake: "hiss", Bat: "squeak", Boar: "snort"}

func (e *Enemy) do(act int, seconds float64) { e.Act, e.actIn = act, seconds }

// wake despierta a un murciélago; tarda un poco en atacar.
func (e *Enemy) wake() {
	if e.Act == Asleep {
		e.do(Roam, 0.7)
	}
}

// warn empieza el ataque avisando. Los furiosos avisan la mitad.
func (a *Arena) warn(e *Enemy) {
	t := e.kind().Windup
	if e.Mood() == Angry {
		t /= 2
	}
	e.do(Windup, t)
	x, y := e.center()
	a.Events = append(a.Events, Event{Kind: warnings[e.Kind], X: math.Round(x), Y: math.Round(y)})
}

// rush es la velocidad de su ataque, mayor si está furioso.
func (e *Enemy) rush() float64 {
	if e.Mood() == Angry {
		return e.kind().Rush * Traits[e.Trait].Speed
	}
	return e.kind().Rush
}

// notices indica si ve a su presa, que está a d píxeles.
func (e *Enemy) notices(d float64) bool {
	if e.alert > 0 {
		return d < alertSight
	}
	return d < e.kind().Sight
}

// clearTo indica si nada tapa el camino hasta un punto que está a dx, dy de su centro.
func (a *Arena) clearTo(e *Enemy, dx, dy float64) bool {
	x, y := e.center()
	return a.sees(x+dx, y+dy, &e.Body)
}

// walk mueve serpientes y jabalíes por el suelo. dx, dy va hacia su presa, a d píxeles.
func (a *Arena) walk(e *Enemy, d, dx, dy float64) {
	k := e.kind()
	speed := math.Min(roamSpeed, k.Speed)
	chase := e.notices(d) && math.Abs(dy) < 40
	switch {
	case e.Mood() == Fleeing: // dx ya apunta al otro lado
		e.Act = Roam
		if chase = d < 300; chase {
			speed = e.pace()
		}
	case e.Act == Windup:
		chase, speed = true, 0
		if e.Grounded {
			e.Left = dx < 0
		}
		if e.actIn == 0 && e.Grounded {
			e.do(Rush, k.RushTime)
			if e.Kind == Snake { // salta para caer encima
				e.VX = math.Max(-e.rush(), math.Min(e.rush(), dx/0.45))
				e.VY = -math.Max(180, math.Min(250, 180-dy*2))
				e.Grounded = false
			}
		}
	case e.Act == Rush && e.Kind == Snake:
		chase, speed = true, 0
		if e.Grounded {
			e.do(Rest, k.Rest)
		}
	case e.Act == Rush:
		chase, speed = true, e.rush() // en línea recta: no puede girar
		if e.actIn == 0 {
			e.do(Rest, k.Rest)
		}
	case e.Act == Rest:
		chase, speed = true, 0
		if e.actIn == 0 || e.Mood() == Angry {
			e.do(Roam, 0)
		}
	case chase && e.Grounded:
		e.Left = dx < 0
		clear := a.clearTo(e, dx, dy)
		speed = e.pace()
		if clear && d < k.Reach {
			a.warn(e)
			speed = 0
		} else if clear && e.Kind == Snake && e.alert == 0 {
			speed = 0 // al acecho
		}
	}
	if e.Grounded && !chase {
		x, y := world.ToTile(e.ahead()), world.ToTile(e.Y+e.H+1)
		if !a.World.Solid(x, y) && !a.World.Solid(x, y+1) {
			e.Left = !e.Left // no se tira por un barranco
		}
	}
	if e.Mood() == Fleeing && chase && math.Abs(dx) > 6 && e.Grounded {
		e.Left = dx < 0
	}
	if e.Left {
		speed = -speed
	}
	if e.Grounded {
		accel := 420.0
		if e.Act == Rush {
			accel = 900
		}
		e.VX = approach(e.VX, speed, accel*dt)
	} else if e.hop != 0 {
		e.VX = e.hop // subiendo un escalón
	}
	e.VY += Monkey.Gravity * dt
}

// bump resuelve un choque de lado: salta los escalones de un bloque y, si no puede, da la
// vuelta. want es la velocidad que llevaba. Un jabalí que iba embistiendo se queda aturdido.
func (a *Arena) bump(e *Enemy, want float64) {
	if !e.Grounded || e.Kind == Bat {
		return
	}
	if !a.World.Solid(world.ToTile(e.ahead()), world.ToTile(e.Y+e.H-1)-1) {
		e.VY, e.Grounded = -hopSpeed, false
		e.hop = math.Copysign(math.Max(50, math.Abs(want)), e.ahead()-e.X-e.W/2)
		return
	}
	if e.Act == Rush && e.Kind == Boar {
		x, y := e.center()
		e.Stun, e.VY = crashStun, -130
		e.VX = math.Copysign(60, x-e.ahead())
		a.Events = append(a.Events, Event{Kind: "stomp", X: math.Round(e.ahead()), Y: math.Round(y)})
		return
	}
	e.Left = !e.Left
}

// fly mueve a los murciélagos: duermen en el techo, bajan en picado y se alejan.
func (a *Arena) fly(e *Enemy, d, dx, dy float64) {
	k := e.kind()
	vx, vy := 25*math.Cos(e.phase), 25*math.Sin(e.phase*2.3)
	accel := 320.0
	toward := func(dx, dy, v float64) {
		r := math.Max(1, math.Hypot(dx, dy))
		vx, vy = dx/r*v, dy/r*v
	}
	switch {
	case e.Act == Asleep:
		if d < wakeRange && a.clearTo(e, dx, dy) || e.Mood() == Fleeing || !a.roofed(e) {
			e.wake()
		}
		e.VX, e.VY = 0, 0
		return
	case e.Mood() == Fleeing:
		e.Act = Roam
		if d < 300 {
			toward(dx, dy, e.pace())
			vx += 30 * math.Sin(e.phase*5)
		}
	case e.Act == Windup:
		vx, vy, accel = 0, -20, 600
		if e.actIn == 0 {
			toward(dx, dy, e.rush())
			e.diveX, e.diveY = vx, vy
			e.do(Rush, k.RushTime)
		}
	case e.Act == Rush:
		vx, vy, accel = e.diveX, e.diveY, 2000
		if e.actIn == 0 {
			e.do(Rest, k.Rest)
		}
	case e.Act == Rest:
		vx, vy = math.Copysign(70, -dx), -80
		if e.actIn == 0 {
			e.do(Roam, 0)
		}
	case e.notices(d): // ronda por encima hasta que se decide
		toward(dx+45*math.Cos(e.phase*1.7), dy-60, e.pace())
		vy += 30 * math.Cos(e.phase*7)
		if e.actIn == 0 && d < k.Reach && a.clearTo(e, dx, dy) {
			a.warn(e)
		}
	case a.roofed(e):
		e.do(Asleep, 0)
	case a.roofNear(e):
		vy = -50
	}
	e.VX, e.VY = approach(e.VX, vx, accel*dt), approach(e.VY, vy, accel*dt)
	if math.Abs(e.VX) > 5 {
		e.Left = e.VX < 0
	}
}

// roofed indica si toca el techo.
func (a *Arena) roofed(e *Enemy) bool { return a.blocked(e.X, e.Y-3, e.W, e.H) }

func (a *Arena) roofNear(e *Enemy) bool {
	x, y := e.center()
	for i := 1; i <= roost; i++ {
		if ty := world.ToTile(y) - i; ty >= 0 && a.World.Solid(world.ToTile(x), ty) {
			return true
		}
	}
	return false
}

// hang cuelga del techo a un murciélago recién puesto, si hay techo y nadie lo vería aparecer.
func (a *Arena) hang(e *Enemy, players []*Player) {
	if !a.roofNear(e) {
		return
	}
	x, y := e.center()
	ty := world.ToTile(y)
	for !a.World.Solid(world.ToTile(x), ty-1) {
		ty--
	}
	top := float64(ty * world.Size)
	if _, d := nearest(players, x, top, false); d > spawnMin*0.9 && !a.blocked(e.X, top, e.W, e.H) {
		e.Y = top
		e.do(Asleep, 0)
	}
}

// prey es el camino hasta su presa y a cuánto está: el mono en pie más cercano o, si es
// aliado, el enemigo más cercano. La distancia es infinita si no tiene o está calmado.
func (a *Arena) prey(e *Enemy, players []*Player) (dx, dy, d float64) {
	cx, cy := e.center()
	if e.soothed > 0 {
		return 0, 0, math.Inf(1)
	}
	if e.Allied == 0 {
		p, d := nearest(players, cx, cy, true)
		if p == nil {
			return 0, 0, d
		}
		x, y := p.Center()
		return x - cx, y - cy, d
	}
	d = 2 * e.kind().Sight
	found := false
	for _, o := range a.Enemies {
		x, y := o.center()
		if r := math.Hypot(x-cx, y-cy); o != e && o.HP > 0 && o.Allied == 0 && r < d {
			dx, dy, d, found = x-cx, y-cy, r, true
		}
	}
	if !found {
		return 0, 0, math.Inf(1)
	}
	return dx, dy, math.Min(d, e.kind().Sight-1) // lo ve aunque esté algo más lejos
}

// heel hace que un aliado sin nadie a quien atacar vaya con su mono.
func (a *Arena) heel(e *Enemy) {
	e.do(Roam, 0)
	cx, cy := e.center()
	x, y := e.ally.Center()
	dx, dy := x-cx, y-35-cy
	if e.Kind == Bat {
		e.VX, e.VY = approach(e.VX, clamp(2*dx, 170), 320*dt), approach(e.VY, clamp(2*dy, 170), 320*dt)
		e.Left = dx < 0
		return
	}
	speed := 0.0
	if math.Abs(dx) > 45 {
		e.Left = dx < 0
		speed = math.Copysign(100, dx)
	}
	if e.Grounded {
		e.VX = approach(e.VX, speed, 420*dt)
	} else if e.hop != 0 {
		e.VX = e.hop
	}
	e.VY += Monkey.Gravity * dt
}

// yell es lo que provoca un grito de mono: despierta murciélagos, espanta cobardes y
// atrae jabalíes. Se oye a través de las paredes.
func (a *Arena) yell(x, y float64) {
	a.Events = append(a.Events, Event{Kind: "yell", X: math.Round(x), Y: math.Round(y)})
	for _, e := range a.Enemies {
		ex, ey := e.center()
		if e.HP <= 0 || math.Hypot(ex-x, ey-y) > Monkey.ShoutRange {
			continue
		}
		e.wake()
		if e.Trait == Coward {
			e.scared += yellTime
		} else if e.Kind == Boar {
			e.alert = math.Max(e.alert, yellTime)
		}
	}
}
