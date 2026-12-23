package sim

import (
	"math"
	"math/rand"

	"monke/data"
	"monke/internal/world"
)

// EnemyKind son los valores de data/enemies.json.
type EnemyKind struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	HP     float64 `json:"hp"`
	Damage float64 `json:"damage"`
	XP     int     `json:"xp"`
	Speed  float64 `json:"speed"`
	W      float64 `json:"w"`
	H      float64 `json:"h"`
}

const (
	Snake = iota
	Bat
	Boar
	NumEnemies
)

var EnemyKinds = decode[[NumEnemies]EnemyKind]("enemies.json", data.Enemies)

type Enemy struct {
	ID, Kind     int
	X, Y, VX, VY float64
	HP           float64
	Left         bool
	Grounded     bool
	Stun         float64
	phase        float64
	dashed       float64

	Level  int
	Elite  bool
	MaxHP  float64
	damage float64
	xp     int

	W, H   float64
	Trait  int        // ver Traits
	Small  bool       // mitad de uno doble
	Loot   world.Tile // banana robada
	fuse   float64    // segundos hasta reventar, ya vencido
	killer *Player
	alert  float64 // segundos en guardia
	callIn float64 // hasta poder llamar otra vez
	bitten float64 // a salvo de otro golpe de un furioso
}

func (e *Enemy) kind() *EnemyKind { return &EnemyKinds[e.Kind] }

func (e *Enemy) center() (x, y float64) { return e.X + e.W/2, e.Y + e.H/2 }

// Shot es un dardo o un coco en el aire. X, Y es su centro.
type Shot struct {
	ID, Weapon   int
	X, Y, VX, VY float64
	damage, life float64
	owner        *Player
}

// Event es algo que pasó y solo sirve para dibujarlo.
type Event struct {
	Kind string  `json:"k"` // hit, ouch, boom
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	N    int     `json:"n,omitempty"`
}

// Arena es todo lo que pelea: enemigos y proyectiles. Solo existe en el servidor.
type Arena struct {
	World   *world.World
	Enemies []*Enemy
	Shots   []*Shot
	Events  []Event
	Rng     *rand.Rand
	nextID  int
	ticks   int

	Difficulty Difficulty
	crowd      int // cuántos juegan
}

const (
	maxNear  = 5   // enemigos alrededor de cada jugador
	spawnMin = 350 // px: justo fuera de la pantalla
	spawnMax = 520
	forget   = 900
	safeZone = 10 // casillas tranquilas a cada lado del punto de aparición
)

// Act resuelve lo que un jugador hace a los demás: atacar, revivir, mejorar.
// Va antes de Player.Step, para que la banana de revivir no se la coma él.
func (a *Arena) Act(p *Player, in Input, all []*Player) {
	if p.Down {
		if p.DownTime == 0 || in.Jump && p.DownTime < downSeconds-giveUpAfter {
			p.Respawn(a.World)
		}
		return
	}
	p.upgrade(in.Upgrade)
	p.learn(in.Learn - 1)
	if in.Forget {
		p.Skills = [NumSkills]int{}
	}
	regen := p.passive(Regen)
	if p.Rest == 0 {
		regen += 4
	}
	p.HP = math.Min(p.MaxHP, p.HP+regen*dt)
	a.cast(p, in.Skill-1, in, all)
	a.dashHits(p)
	if in.Weapon >= 0 && in.Weapon < NumWeapons && p.Weapons[in.Weapon] > 0 {
		p.Weapon = in.Weapon
	}
	if dx, dy := direction(p, in); in.AimX != 0 || in.AimY != 0 {
		p.Aim = math.Atan2(dy, dx)
	}
	if in.Eat && !p.EatHeld {
		a.revive(p, in, all)
	}
	if in.Attack && p.Cooldown == 0 && p.Slip == 0 {
		a.attack(p, in)
	}
}

func (a *Arena) revive(p *Player, in Input, all []*Player) {
	cx, cy := p.Center()
	for _, f := range all {
		fx, fy := f.Center()
		if f != p && f.Down && math.Hypot(fx-cx, fy-cy) < 34 && p.takeBanana(in.Block) != world.Air {
			f.Down, f.DownTime, f.HP, f.Inv = false, 0, f.MaxHP/2, 2
			p.EatHeld = true
			f.note("¡Una banana te ha devuelto a la vida!")
			a.Events = append(a.Events, Event{Kind: "revive", X: math.Round(fx), Y: math.Round(fy)})
			return
		}
	}
}

const burstGap = 0.09 // segundos entre disparos de una ráfaga

func (a *Arena) attack(p *Player, in Input) {
	wp := Weapons[p.Weapon]
	if wp.Ammo {
		if p.Blocks[world.Coconut] == 0 {
			return
		}
		p.Blocks[world.Coconut]--
	}
	p.Cooldown = wp.Cooldown
	if p.Shots++; p.Shots < wp.Burst {
		p.Cooldown = burstGap
	} else {
		p.Shots = 0
	}
	cx, cy := p.Center()
	dx, dy := direction(p, in)

	dmg := wp.Damage * p.strength() * rarityMult[p.Weapons[p.Weapon]]
	// El gibón pega más fuerte cuanto más rápido va.
	dmg *= 1 + p.Momentum*math.Min(1.5, math.Hypot(p.VX, p.VY)/250)

	if wp.Speed == 0 {
		hx, hy := cx+dx*wp.Range*0.6, cy+dy*wp.Range*0.6
		for _, e := range a.Enemies {
			ex, ey := e.center()
			reach := wp.Range*0.6 + (e.W+e.H)/4
			if math.Hypot(ex-hx, ey-hy) < reach && a.sees(cx, cy, e) {
				a.hit(e, p, dmg, math.Copysign(170, ex-cx))
			}
		}
		return
	}
	n := max(1, wp.Pellets)
	for k := 0; k < n; k++ {
		ang := math.Atan2(dy, dx)
		if n > 1 {
			ang += wp.Spread * (float64(k)/float64(n-1) - 0.5)
		}
		a.shoot(p, p.Weapon, math.Cos(ang), math.Sin(ang), dmg)
	}
	if wp.Recoil > 0 && p.RageTime == 0 { // apuntando al suelo sirve para saltar más
		p.push(p.VX-dx*wp.Recoil, math.Min(p.VY, 60)-dy*wp.Recoil)
	}
	if wp.Sound != "" {
		a.Events = append(a.Events, Event{Kind: wp.Sound, X: math.Round(cx), Y: math.Round(cy)})
	}
}

// direction es el vector unitario hacia donde apunta.
func direction(p *Player, in Input) (dx, dy float64) {
	cx, cy := p.Center()
	dx, dy = float64(in.AimX)-cx, float64(in.AimY)-cy
	d := math.Hypot(dx, dy)
	if d < 1 {
		return 1, 0
	}
	return dx / d, dy / d
}

func (a *Arena) shoot(p *Player, weapon int, dx, dy, dmg float64) {
	cx, cy := p.Center()
	wp := Weapons[weapon]
	a.nextID++
	a.Shots = append(a.Shots, &Shot{
		ID: a.nextID, Weapon: weapon, X: cx, Y: cy - 3,
		VX: dx * wp.Speed, VY: dy * wp.Speed, damage: dmg, life: wp.Life, owner: p,
	})
}

// sees indica si desde x, y se llega al enemigo sin una pared en medio. Basta con
// alcanzar su centro o su lomo, para que un escalón no lo proteja.
func (a *Arena) sees(x, y float64, e *Enemy) bool {
	ex, ey := e.center()
	return a.World.Clear(x, y, ex, ey) || a.World.Clear(x, y, ex, e.Y+1)
}

func (a *Arena) hit(e *Enemy, by *Player, dmg, push float64) {
	if e.HP <= 0 {
		return
	}
	if e.Stun > 0 {
		dmg *= 1.5 // patas arriba duele más
	}
	event := "hit"
	if by != nil {
		dmg *= 1 + 0.05*float64(by.KillTier(e.Kind))
		if a.Rng.Float64() < by.passive(Crit) {
			dmg, event = dmg*2, "crit"
		}
	}
	dmg = math.Max(1, math.Round(dmg))
	e.HP -= dmg
	e.VX, e.VY = push, -110
	x, y := e.center()
	a.Events = append(a.Events, Event{event, math.Round(x), math.Round(y), int(dmg)})
	if e.HP <= 0 {
		a.Events = append(a.Events, Event{Kind: "kill", X: math.Round(x), Y: math.Round(y)})
		a.die(e, by)
	}
	if e.HP > 0 || by == nil {
		return
	}
	if a.Rng.Float64() < 0.30 {
		by.Blocks[world.Coconut]++
	}
	if e.Elite || a.Rng.Float64() < 0.14+by.passive(Luck) {
		rarity := 1
		if r := a.Rng.Float64(); r < 0.10 || e.Elite && r < 0.25 {
			rarity = 3
		} else if r < 0.55 || e.Elite {
			rarity = 2
		}
		by.findWeapon(a.Rng.Intn(NumWeapons), rarity)
	}
}

// Tick avanza enemigos y proyectiles 1/60 s.
func (a *Arena) Tick(players []*Player) {
	a.ticks++
	a.crowd = len(players)
	if a.ticks%TickRate == 0 {
		for _, p := range players {
			a.spawnNear(p, players)
		}
	}
	for _, s := range a.Shots {
		a.stepShot(s, players)
	}
	for _, e := range a.Enemies {
		if e.HP > 0 {
			a.stepEnemy(e, players)
		} else if e.fuse > 0 {
			a.burn(e, players)
		}
	}

	shots := a.Shots[:0]
	for _, s := range a.Shots {
		if s.life > 0 {
			shots = append(shots, s)
		}
	}
	clear(a.Shots[len(shots):])
	a.Shots = shots

	alive := a.Enemies[:0]
	for _, e := range a.Enemies {
		x, y := e.center()
		if e.HP <= 0 && e.fuse == 0 {
			for _, p := range players { // la experiencia es para todos los que andaban cerca
				if dist(p, x, y) < 450 {
					p.gainXP(e.xp)
					if !e.Small { // las mitades ya contaron enteras
						p.countKill(e.Kind)
					}
				}
			}
			continue
		}
		if _, d := nearest(players, x, y, false); d < forget {
			alive = append(alive, e)
		}
	}
	clear(a.Enemies[len(alive):])
	a.Enemies = alive
}

func dist(p *Player, x, y float64) float64 {
	cx, cy := p.Center()
	return math.Hypot(cx-x, cy-y)
}

func nearest(players []*Player, x, y float64, standing bool) (best *Player, d float64) {
	d = math.Inf(1)
	for _, p := range players {
		if standing && p.Down {
			continue
		}
		if q := dist(p, x, y); q < d {
			best, d = p, q
		}
	}
	return best, d
}

// spawnNear intenta poner un enemigo fuera de la vista del jugador.
func (a *Arena) spawnNear(p *Player, players []*Player) {
	cx, cy := p.Center()
	near := 0
	for _, e := range a.Enemies {
		if ex, ey := e.center(); dist(p, ex, ey) < forget {
			near++
		}
	}
	if near >= maxNear {
		return
	}
	for try := 0; try < 25; try++ {
		ang := a.Rng.Float64() * 2 * math.Pi
		r := spawnMin + a.Rng.Float64()*(spawnMax-spawnMin)
		x, y := world.ToTile(cx+r*math.Cos(ang)), world.ToTile(cy+r*math.Sin(ang))
		if !a.World.In(x, y) || !a.World.In(x+2, y) {
			continue
		}
		for i := 0; i < 12 && !a.World.Solid(x, y+1); i++ { // baja hasta el suelo
			y++
		}
		if !a.World.Solid(x, y+1) || a.World.Solid(x, y) || a.World.Solid(x+1, y) {
			continue
		}
		if d := x - a.World.W/2; d > -safeZone && d < safeZone && y < a.World.Surface[x] {
			continue
		}
		if _, d := nearest(players, float64(x*world.Size), float64(y*world.Size), false); d < spawnMin*0.9 {
			continue
		}
		kind := Snake
		cave := y > a.World.Surface[x]+2
		if r := a.Rng.Float64(); cave && r < 0.65 {
			kind = Bat
		} else if !cave && r < 0.4 {
			kind = Boar
		}
		level, trait := enemyLevel(a.World, x, y), NoTrait
		if a.Rng.Float64() < a.Difficulty.tuning().Traits {
			trait = a.randomTrait()
		}
		a.place(kind, level, level > 1 && a.Rng.Float64() < 0.09, trait,
			float64(x*world.Size)+1, float64((y+1)*world.Size)-EnemyKinds[kind].H)
		return
	}
}

// Summon pone un enemigo a unos pasos del jugador, si hay sitio.
func (a *Arena) Summon(kind, level int, elite bool, trait int, p *Player) bool {
	k := EnemyKinds[kind]
	for _, dx := range []float64{70, -70, 45, -45, 100, -100} {
		x, y := p.X+dx, p.Y+PlayerH-k.H-2
		cx, cy := p.Center()
		if !a.blocked(x, y, k.W, k.H) && a.World.Clear(cx, cy, x+k.W/2, y+k.H/2) {
			a.place(kind, level, elite, trait, x, y)
			return true
		}
	}
	return false
}

// Spawn añade un enemigo con su esquina superior izquierda en x, y.
func (a *Arena) Spawn(kind int, x, y float64) *Enemy {
	a.nextID++
	e := &Enemy{ID: a.nextID, Kind: kind, X: x, Y: y, W: EnemyKinds[kind].W, H: EnemyKinds[kind].H,
		Left: a.Rng.Intn(2) == 0, phase: a.Rng.Float64() * 6}
	e.promote(1, false)
	a.Enemies = append(a.Enemies, e)
	return e
}

// promote ajusta al enemigo a su nivel. Los de élite aguantan mucho más y siempre
// sueltan un arma.
func (e *Enemy) promote(level int, elite bool) {
	k, l := e.kind(), float64(level-1)
	hp, dmg, xp := 1+0.22*l, 1+0.12*l, 1+0.25*l
	if elite {
		hp, dmg, xp = hp*3, dmg*1.3, xp*4
	}
	e.Level, e.Elite = level, elite
	e.MaxHP = math.Round(k.HP * hp)
	e.HP, e.damage, e.xp = e.MaxHP, k.Damage*dmg, int(math.Round(float64(k.XP)*xp))
}

func (a *Arena) stepEnemy(e *Enemy, players []*Player) {
	cx, cy := e.center()
	target, d := nearest(players, cx, cy, true)
	dx, dy := 0.0, 0.0
	if target != nil {
		tx, ty := target.Center()
		dx, dy = tx-cx, ty-cy
	}
	if e.Mood() == Fleeing {
		dx, dy = -dx, -dy
	}
	e.phase += dt
	e.Stun = math.Max(0, e.Stun-dt)
	e.dashed = math.Max(0, e.dashed-dt)
	e.alert = math.Max(0, e.alert-dt)
	e.bitten = math.Max(0, e.bitten-dt)
	if e.Trait == Bossy && e.Stun == 0 {
		a.call(e, target, d)
	}

	switch {
	case e.Stun > 0:
		e.VX = approach(e.VX, 0, 200*dt)
		e.VY += Monkey.Gravity * dt
	case e.Kind == Bat:
		vx, vy := 25*math.Cos(e.phase), 25*math.Sin(e.phase*2.3)
		if d < 210 || e.alert > 0 && d < alertSight {
			vx = dx/d*e.pace() + 30*math.Sin(e.phase*5)
			vy = dy/d*e.pace() + 45*math.Cos(e.phase*7)
		}
		e.VX, e.VY = approach(e.VX, vx, 320*dt), approach(e.VY, vy, 320*dt)
		if math.Abs(e.VX) > 5 {
			e.Left = e.VX < 0
		}
	default:
		a.walk(e, d, dx, dy)
	}
	e.VY = math.Min(e.VY, Monkey.MaxFall)

	hitX := a.slide(e)
	if hitX && e.Stun == 0 && e.Kind != Bat {
		if e.Grounded && !a.World.Solid(world.ToTile(e.ahead()), world.ToTile(e.Y+e.H-1)-1) {
			e.VY = -240 // escalón de un bloque: lo salta
		} else if e.Grounded {
			e.Left = !e.Left
		}
	}

	// Las cáscaras también tumban a los enemigos.
	if x, y := world.ToTile(e.X+e.W/2), world.ToTile(e.Y+e.H-1); e.Grounded && e.Stun == 0 && a.World.At(x, y) == world.Peel {
		a.World.Set(x, y, world.Air)
		e.Stun = 2.5
		e.VY = -130
		a.Events = append(a.Events, Event{Kind: "slip", X: math.Round(cx), Y: math.Round(cy)})
	}

	if e.Stun > 0 {
		return
	}
	if e.Mood() == Angry {
		a.brawl(e)
	}
	for _, p := range players {
		if p.X < e.X+e.W && p.X+PlayerW > e.X && p.Y < e.Y+e.H && p.Y+PlayerH > e.Y {
			if n := p.hurt(e.damage, e.X+e.W/2); n > 0 {
				px, py := p.Center()
				a.Events = append(a.Events, Event{"ouch", math.Round(px), math.Round(py), int(n)})
				e.steal(p)
				if p.Down {
					a.Difficulty.lost()
				}
			}
		}
	}
}

// ahead es la x justo delante del morro.
func (e *Enemy) ahead() float64 {
	if e.Left {
		return e.X - 2
	}
	return e.X + e.W + 2
}

// walk mueve serpientes y jabalíes por el suelo.
func (a *Arena) walk(e *Enemy, d, dx, dy float64) {
	speed, sight := e.pace(), 110.0
	if e.Kind == Boar {
		speed, sight = 35, 190
	}
	if e.alert > 0 {
		sight = alertSight
	}
	chase := d < sight && math.Abs(dy) < 40
	if e.Mood() == Fleeing {
		chase = d < 300 // dx ya apunta al otro lado
	}
	if chase && math.Abs(dx) > 6 && e.Grounded {
		e.Left = dx < 0
		speed = e.pace() // el jabalí embiste
	}
	if e.Grounded && !chase {
		x, y := world.ToTile(e.ahead()), world.ToTile(e.Y+e.H+1)
		if !a.World.Solid(x, y) && !a.World.Solid(x, y+1) {
			e.Left = !e.Left // no se tira por un barranco
		}
	}
	if e.Left {
		speed = -speed
	}
	if e.Grounded {
		e.VX = approach(e.VX, speed, 420*dt)
	}
	e.VY += Monkey.Gravity * dt
}

// slide mueve al enemigo sin atravesar bloques; dice si chocó de lado.
func (a *Arena) slide(e *Enemy) (hitX bool) {
	old := e.X
	e.X += e.VX * dt
	if a.blocked(e.X, e.Y, e.W, e.H) {
		e.X, e.VX, hitX = old, 0, true
	}
	old = e.Y
	e.Y += e.VY * dt
	e.Grounded = false
	if a.blocked(e.X, e.Y, e.W, e.H) {
		if e.VY > 0 {
			e.Grounded = true
			// pega los pies al borde del bloque
			e.Y = math.Max(old, math.Floor((e.Y+e.H)/world.Size)*world.Size-e.H)
			if a.blocked(e.X, e.Y, e.W, e.H) {
				e.Y = old
			}
		} else {
			e.Y = old
		}
		e.VY = 0
	}
	return hitX
}

func (a *Arena) blocked(x, y, w, h float64) bool {
	const eps = 0.001
	for ty := world.ToTile(y + eps); ty <= world.ToTile(y+h-eps); ty++ {
		for tx := world.ToTile(x + eps); tx <= world.ToTile(x+w-eps); tx++ {
			if a.World.Solid(tx, ty) {
				return true
			}
		}
	}
	return false
}

func (a *Arena) stepShot(s *Shot, players []*Player) {
	wp := &Weapons[s.Weapon]
	s.life -= dt
	s.VY += wp.Gravity * dt
	s.X += s.VX * dt
	s.Y += s.VY * dt
	impact := a.World.Solid(world.ToTile(s.X), world.ToTile(s.Y))
	for _, e := range a.Enemies {
		if impact {
			break // la pared va antes que el enemigo que haya detrás
		}
		if e.HP > 0 && s.X > e.X-3 && s.X < e.X+e.W+3 && s.Y > e.Y-3 && s.Y < e.Y+e.H+3 {
			impact = true
			if wp.Blast == 0 {
				a.hit(e, s.owner, s.damage, math.Copysign(90, s.VX))
			}
			break
		}
	}
	if impact || s.life <= 0 {
		s.life = 0
		if wp.Blast > 0 {
			a.explode(s, wp.Blast, players)
		}
	}
}

// explode abre un cráter, daña a los enemigos y lanza por los aires a los monos (sin daño).
func (a *Arena) explode(s *Shot, radius float64, players []*Player) {
	// Tras abrir el cráter, lo que siga tapado por roca queda a salvo. Se mira desde
	// un poco antes del impacto, que puede ser ya dentro de un bloque irrompible.
	ox, oy := s.X-s.VX*dt, s.Y-s.VY*dt
	a.Events = append(a.Events, Event{Kind: "boom", X: math.Round(s.X), Y: math.Round(s.Y)})
	for y := world.ToTile(s.Y - radius); y <= world.ToTile(s.Y+radius); y++ {
		for x := world.ToTile(s.X - radius); x <= world.ToTile(s.X+radius); x++ {
			bx, by := (float64(x)+0.5)*world.Size, (float64(y)+0.5)*world.Size
			t := a.World.At(x, y)
			if t != world.Air && t.Info().Hardness >= 0 && math.Hypot(bx-s.X, by-s.Y) < radius*0.8 {
				a.World.Set(x, y, world.Air)
			}
		}
	}
	for _, e := range a.Enemies {
		ex, ey := e.center()
		if d := math.Hypot(ex-s.X, ey-s.Y); d < radius+10 && a.sees(ox, oy, e) {
			a.hit(e, s.owner, s.damage*(1-0.5*d/(radius+10)), math.Copysign(220, ex-s.X))
		}
	}
	for _, p := range players {
		cx, cy := p.Center()
		if d := dist(p, s.X, s.Y); d < radius+10 && !p.Down && a.World.Clear(ox, oy, cx, cy) {
			p.push(math.Copysign(230*(1-d/(radius+10))+40, cx-s.X), -330)
		}
	}
}
