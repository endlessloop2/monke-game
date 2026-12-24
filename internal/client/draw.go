package client

import (
	"fmt"
	"hash/fnv"
	"image/color"
	"math"

	"github.com/hajimehoshi/bitmapfont/v4"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"monke/internal/proto"
	"monke/internal/sim"
	"monke/internal/world"
)

var font = text.NewGoXFace(bitmapfont.Face)

func (g *Game) Draw(screen *ebiten.Image) {
	if g.net.World == nil || g.net.Me == nil {
		screen.Fill(hex("#14210f"))
		msg := "Buscando la selva…"
		if g.net.Reason != "" {
			msg = "No se puede entrar: " + g.net.Reason
		}
		label(screen, msg, (float64(g.w)-textW(msg))/2, ScreenH/2-8)
		return
	}
	camX, camY := math.Floor(g.camX), math.Floor(g.camY)
	monkeys := g.monkeys()
	g.drawSky(screen, camX, camY)
	g.drawTiles(screen, camX, camY, monkeys)
	g.drawCritters(screen, camX, camY, monkeys)
	g.drawFoes(screen, camX, camY)
	for _, m := range monkeys {
		g.drawMonkey(screen, camX, camY, m)
	}
	g.drawTarget(screen, camX, camY)
	g.drawPadAim(screen, camX, camY)
	g.drawSparks(screen, camX, camY)
	g.drawHUD(screen)
	g.drawTouch(screen)
	g.drawStatus(screen)
	g.drawSkillBar(screen)
	g.drawPanel(screen)
	g.drawConsole(screen)
	if !g.net.Online {
		msg := "Conexión perdida (" + g.net.Reason + "). Reintentando…"
		label(screen, msg, (float64(g.w)-textW(msg))/2, 60)
	}
}

// monkeys son todos los monos ya suavizados, con el tuyo al final (se dibuja encima).
func (g *Game) monkeys() []proto.View {
	var out []proto.View
	for _, o := range g.net.Others {
		if p, ok := g.smooth[o.ID]; ok {
			o.X, o.Y = p.x, p.y
		}
		out = append(out, o)
	}
	me := proto.ViewOf(g.net.ID, g.net.Name, g.net.Me)
	me.X, me.Y = g.net.Me.X+g.errX, g.net.Me.Y+g.errY
	return append(out, me)
}

func (g *Game) drawFoes(screen *ebiten.Image, camX, camY float64) {
	g.signs = g.signs[:0]
	for _, e := range g.net.Enemies {
		k, p := sim.EnemyKinds[e.Kind], g.enemies[e.ID]
		frame := int(p.anim/9) % 2
		if e.Kind == sim.Bat {
			frame = g.ticks / 7 % 2
		}
		w, h := e.Size()
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(-k.W/2-4, -k.H/2-4)
		op.GeoM.Scale(w/k.W, h/k.H)
		x, y := math.Floor(p.x-camX), math.Floor(p.y-camY)
		if !e.Stun {
			g.poseFoe(screen, op, e, x, y, w, h)
		}
		if e.Left {
			op.GeoM.Scale(-1, 1)
		}
		if e.Stun || e.Act == sim.Asleep {
			op.GeoM.Scale(1, -1) // patas arriba
		}
		op.GeoM.Translate(x+w/2, y+h/2)
		switch {
		case e.Mood == sim.Fused && g.ticks/4%2 == 0: // parpadea antes de reventar
			op.ColorScale.Scale(3, 2.4, 1.6, 1)
		case e.Mood == sim.Angry:
			op.ColorScale.Scale(1.8, 0.6, 0.5, 1)
		case e.Elite:
			op.ColorScale.Scale(1.9, 1.6, 0.6, 1)
		}
		screen.DrawImage(g.sprites.enemies[e.Kind][frame], op)
		g.drawFoeLabel(screen, e, x, y, w)
	}
	for _, h := range g.net.Shots {
		if h.Weapon == sim.Coconut {
			g.drawWeapon(screen, sim.Coconut, 1, h.X-camX, h.Y-camY, float64(g.ticks)*0.3, 0.7)
			continue
		}
		d := math.Hypot(h.VX, h.VY) + 0.01
		x, y := h.X-camX, h.Y-camY
		ball := func(r float32, c color.RGBA) {
			vector.FillCircle(screen, float32(x), float32(y), r, c, true)
		}
		switch h.Weapon {
		case sim.CocoGun:
			ball(3.5, hex("#6e4526"))
			rect(screen, x-2, y-2, 2, 2, hex("#b98a5c"))
			continue
		case sim.PeanutGun:
			ball(2, hex("#d8b06a"))
			continue
		case sim.PineGun:
			rect(screen, x-h.VX/d*8-3, y-h.VY/d*8-3, 6, 6, hex("#5da23c"))
			ball(5.5, hex("#f0c040"))
			continue
		}
		vector.StrokeLine(screen, float32(x-h.VX/d*7), float32(y-h.VY/d*7), float32(x), float32(y), 2, hex("#fff1c9"), false)
	}
}

// poseFoe deforma el dibujo según lo que hace el enemigo, para que se le vea venir.
func (g *Game) poseFoe(screen *ebiten.Image, op *ebiten.DrawImageOptions, e proto.EnemyView, x, y, w, h float64) {
	stretch := func(sx, sy float64) { // sin despegar los pies del suelo
		op.GeoM.Scale(sx, sy)
		op.GeoM.Translate(0, h*(1-sy)/2)
	}
	switch {
	case e.Act == sim.Asleep:
		op.GeoM.Scale(0.75, 1)
	case e.Act == sim.Windup && e.Kind == sim.Snake:
		stretch(0.7, 1.5)
	case e.Act == sim.Rush && e.Kind == sim.Snake:
		stretch(1.2, 0.9)
	case e.Act == sim.Windup:
		op.GeoM.Translate(float64(g.ticks/2%2*2)-1, 0)
	}
	if e.Kind == sim.Boar && (e.Act == sim.Windup || e.Act == sim.Rush) { // polvo a su espalda
		back, dir := x, -1.0
		if e.Left {
			back, dir = x+w, 1
		}
		for i := 0; i < 4; i++ {
			d := float64((g.ticks+i*5)%16) * 1.4
			rect(screen, back+dir*d, y+h-3-d/3, 3, 3, hex("#c9a77a"))
		}
	}
}

// drawFoeLabel escribe encima del enemigo su manía, nivel, vida y humor.
func (g *Game) drawFoeLabel(screen *ebiten.Image, e proto.EnemyView, x, y, w float64) {
	center := func(s string, y float64, c color.RGBA) { colored(screen, s, x+(w-textW(s))/2, y, c) }
	white := color.RGBA{255, 255, 255, 255}
	if e.Mood == sim.Fused {
		return
	}
	if e.Ally {
		heart(screen, x+w/2, y-31, hex("#ff7aa8"))
	}
	if e.Elite || e.Trait != sim.NoTrait || e.HP < 1 {
		s, c := "Nv "+itoa(e.Level), white
		if e.Trait != sim.NoTrait && e.Trait < len(sim.Traits) {
			t := sim.Traits[e.Trait]
			s, c = t.Name+" "+s, hex(t.Color)
		}
		if e.Elite {
			s, c = "Élite "+s, hex("#ffd23f")
		}
		rect(screen, x, y-8, w, 2, color.Black)
		rect(screen, x, y-8, w*e.HP, 2, hex("#e2483d"))
		y = g.freeSign(x+w/2, y-25, textW(s)) + 25
		center(s, y-25, c)
	}
	switch {
	case e.Loot != world.Air && e.Loot < world.NumTiles:
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(x+w/2-world.Size/2, y-41+2*math.Sin(float64(g.ticks)/6))
		screen.DrawImage(g.sprites.tiles[e.Loot][0], op)
	case e.Act == sim.Windup:
		center("¡!", g.freeSign(x+w/2, y-25, textW("¡!")), hex("#ffd23f"))
	case e.Mood == sim.Soothed:
		center("♪", g.freeSign(x+w/2, y-25+2*math.Sin(float64(g.ticks)/9), textW("♪")), hex("#a8f0c0"))
	case e.Act == sim.Asleep:
		center("zzz"[:1+g.ticks/25%3], y+12, white)
	case e.Mood == sim.Fleeing, e.Mood == sim.Angry, e.Mood == sim.Alert:
		s := map[int]string{sim.Fleeing: "¡ay, ay!", sim.Angry: "¡GRRR!", sim.Alert: "¡!"}[e.Mood]
		center(s, g.freeSign(x+w/2, y-25, textW(s)), white)
	}
}

// sign es el hueco que ocupa un letrero ya escrito en este fotograma.
type sign struct{ x, y, w float64 }

// freeSign sube el letrero hasta que no tape a otro, si hay varios enemigos juntos.
func (g *Game) freeSign(x, y, w float64) float64 {
	for i := 0; i < len(g.signs); i++ {
		if s := g.signs[i]; math.Abs(s.x-x) < (s.w+w)/2 && math.Abs(s.y-y) < 12 {
			y, i = s.y-12, -1 // y vuelve a mirar los demás
		}
	}
	g.signs = append(g.signs, sign{x, y, w})
	return y
}

func (g *Game) drawSparks(screen *ebiten.Image, camX, camY float64) {
	for _, s := range g.sparks {
		x, y := s.x-camX, s.y-camY
		if s.kind == "boom" && s.text == "" {
			size := 2 + s.life*9
			rect(screen, x-size/2, y-size/2, size, size, mix(hex("#7a3a1a"), hex("#ffd23f"), s.life/0.6))
			continue
		}
		if s.kind == "love" {
			heart(screen, x, y, hex("#ff7aa8"))
			continue
		}
		if s.text == "" { // onda de pisotón, de rugido o de grito
			radius, c := 80.0, hex("#d9a066")
			switch s.kind {
			case "roar":
				radius, c = 130, hex("#ffe08a")
			case "calm":
				radius, c = sim.CritterKinds[sim.Capybara].Range, hex("#a8f0c0")
			case "yell":
				radius, c = sim.Monkey.ShoutRange, hex("#eaf6ff")
			}
			vector.StrokeCircle(screen, float32(x), float32(y), float32(radius*(1-s.life/0.5)), 2, c, true)
			continue
		}
		c := color.RGBA{255, 255, 255, 255}
		switch s.kind {
		case "ouch":
			c = color.RGBA{255, 110, 90, 255}
		case "crit":
			c = color.RGBA{255, 210, 63, 255}
			s.text = "¡" + s.text + "!"
		}
		colored(screen, s.text, x-textW(s.text)/2, y, c)
	}
}

func textW(s string) float64 { return text.Advance(s, font) }

// drawSky pinta el degradado del cielo y dos filas de colinas que se mueven más despacio.
func (g *Game) drawSky(screen *ebiten.Image, camX, camY float64) {
	top, bottom := hex("#4fb3d9"), hex("#fbe3a2")
	const band = 6
	for y := 0; y < ScreenH; y += band {
		rect(screen, 0, float64(y), float64(g.w), band, mix(top, bottom, float64(y)/ScreenH))
	}
	horizon := float64(g.net.World.H*world.Size)*0.42 - camY
	for i, c := range []color.RGBA{hex("#8fc79a"), hex("#5fa573")} {
		speed := 0.15 + 0.2*float64(i)
		size := 38 - 12*float64(i)
		y0 := ScreenH*0.55 + float64(i)*24 + (horizon-ScreenH/2)*speed
		for x := 0; x < g.w; x += 4 {
			fx := (float64(x) + camX*speed) / 60
			y := math.Floor(y0 + size*(math.Sin(fx)*0.6+math.Sin(fx*2.3+1)*0.4))
			if y < ScreenH {
				rect(screen, float64(x), y, 4, ScreenH-y, c)
			}
		}
	}
}

func (g *Game) drawTiles(screen *ebiten.Image, camX, camY float64, monkeys []proto.View) {
	const s = world.Size
	// Las lianas con alguien balanceándose se dibujan inclinadas, no en su casilla.
	swung := map[[2]int]bool{}
	for _, m := range monkeys {
		if m.Swinging {
			for y := m.AnchorY; g.net.World.At(m.AnchorX, y) == world.Vine; y++ {
				swung[[2]int{m.AnchorX, y}] = true
			}
		}
	}
	wall, deep := hex("#3d2c24"), hex("#1a1620")
	for y := world.ToTile(camY); y <= world.ToTile(camY+ScreenH); y++ {
		for x := world.ToTile(camX); x <= world.ToTile(camX+float64(g.w)); x++ {
			if !g.net.World.In(x, y) {
				continue
			}
			px, py := float64(x*s)-camX, float64(y*s)-camY
			t := g.net.World.At(x, y)
			if d := y - g.net.World.Surface[x]; d >= 0 && !t.Info().Solid {
				rect(screen, px, py, s, s, mix(wall, deep, float64(d)/50)) // pared del fondo
			}
			if t == world.Air || swung[[2]int{x, y}] {
				continue
			}
			op := &ebiten.DrawImageOptions{}
			op.GeoM.Translate(px, py)
			screen.DrawImage(g.sprites.tiles[t][(x*7+y*13)%variants], op)
		}
	}
}

func (g *Game) drawMonkey(screen *ebiten.Image, camX, camY float64, m proto.View) {
	cx, cy := m.X+sim.PlayerW/2-camX, m.Y+sim.PlayerH/2-camY
	if m.Swinging {
		g.drawRope(screen, camX, camY, cx, cy, m)
	}
	frame := int(g.smooth[m.ID].anim/11) % 2
	ps := poseIdle
	switch {
	case m.Slip, m.Down:
		ps = poseJump
	case m.Swinging:
		ps = poseClimb1
	case m.Climbing:
		ps = poseClimb1 + pose(frame)
	case !m.Grounded:
		ps = poseJump
	case math.Abs(m.VX) > 8:
		ps = poseRun1 + pose(frame)
	}
	op := &ebiten.DrawImageOptions{}
	// El cuerpo está centrado en la columna 14 del dibujo; los pies, en la fila 23.
	op.GeoM.Translate(-spriteW/2, -23+sim.PlayerH/2)
	if m.Slip || m.Down {
		op.GeoM.Rotate(-math.Pi / 2) // patas arriba
	}
	if m.Left {
		op.GeoM.Scale(-1, 1)
	}
	op.GeoM.Translate(math.Floor(cx), math.Floor(cy))
	r, gr, b := tint(m.Name)
	if m.Rage || m.Dash {
		r, gr, b = 1.7, 1.3, 1.1
	}
	if g.ticks/6%2 == 0 { // parpadeo del color del efecto
		if m.Red {
			r, gr, b = 1.5, 0.7, 0.6
		}
		if m.Blue && (!m.Red || g.ticks/12%2 == 0) {
			r, gr, b = 0.7, 0.9, 1.6
		}
	}
	op.ColorScale.Scale(r, gr, b, 1)
	if m.Hurt && g.ticks/4%2 == 0 {
		op.ColorScale.ScaleAlpha(0.4)
	}
	sheet := g.sprites.monkey[m.Species]
	if sheet == nil {
		sheet = g.sprites.monkey["gibon"]
	}
	screen.DrawImage(sheet[ps], op)
	g.drawGear(screen, cx, cy, m)

	if m.ID != g.net.ID {
		label(screen, m.Name, cx-textW(m.Name)/2, cy-32)
		rect(screen, cx-12, cy-15, 24, 2, color.Black)
		rect(screen, cx-12, cy-15, 24*m.HP, 2, hex("#7fc843"))
		if m.Down {
			s := "¡Dale una banana!"
			label(screen, s, cx-textW(s)/2, cy-46)
		}
	}
	if m.Shout {
		s := "¡UH UH AH AH!"
		label(screen, s, cx-textW(s)/2+math.Sin(float64(g.ticks))*1.5, cy-43)
	}
	if m.Break > 0 {
		const s = world.Size
		x, y := float64(m.BreakX*s)-camX, float64(m.BreakY*s)-camY
		rect(screen, x+2, y+s-4, s-4, 2, color.Black)
		rect(screen, x+2, y+s-4, (s-4)*m.Break, 2, hex("#ffd23f"))
	}
}

// drawGear dibuja lo que cambia con el nivel, el escudo y el arma al golpear.
func (g *Game) drawGear(screen *ebiten.Image, cx, cy float64, m proto.View) {
	if !m.Slip && !m.Down {
		x, y := math.Floor(cx)-5, math.Floor(cy)-12
		if m.Left {
			x--
		}
		if m.Level >= 10 { // corona
			rect(screen, x, y-3, 11, 3, hex("#ffd23f"))
			for i := 0.0; i < 3; i++ {
				rect(screen, x+i*4.5, y-5, 2, 2, hex("#ffd23f"))
			}
		} else if m.Level >= 5 { // cinta
			rect(screen, x, y+1, 11, 2, hex("#d8322b"))
		}
	}
	if m.Green {
		vector.StrokeCircle(screen, float32(cx), float32(cy), 18, 1.5, hex("#8df06a"), true)
	}
	if m.Down || m.Slip || m.Weapon == sim.Coconut || m.Weapon >= sim.NumWeapons {
		return
	}
	left := math.Cos(m.Aim) < 0
	if m.Weapon == sim.Stick {
		if m.Attack > 0.3 { // barrido de arriba abajo
			dir, angle := 1.0, 1.6-m.Attack*2
			if left {
				dir, angle = -1, -angle-math.Pi/2
			}
			g.drawWeapon(screen, m.Weapon, m.Rarity, cx+dir*15, cy+1, angle, 1.3)
		}
		return
	}
	if m.Climbing && m.Attack == 0 {
		return // trepando hacen falta las dos manos
	}
	// Las armas de disparo giran hacia donde se apunta y dan un culatazo.
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(-4-m.Attack*3, -8)
	if left {
		op.GeoM.Scale(1, -1)
	}
	op.GeoM.Rotate(m.Aim)
	op.GeoM.Translate(cx+math.Cos(m.Aim)*5, cy+3)
	op.ColorScale.ScaleWithColor(rarityColor[min(m.Rarity, 3)])
	screen.DrawImage(g.sprites.weapons[m.Weapon], op)
}

// drawRope dibuja la liana recta desde el enganche, pasando por las manos del mono.
func (g *Game) drawRope(screen *ebiten.Image, camX, camY, cx, cy float64, m proto.View) {
	n := 0
	for g.net.World.At(m.AnchorX, m.AnchorY+n) == world.Vine {
		n++
	}
	ax := (float64(m.AnchorX)+0.5)*world.Size - camX
	ay := float64(m.AnchorY*world.Size) - camY
	op := &ebiten.DrawImageOptions{}
	angle := math.Atan2(cx-ax, cy-ay)
	for i := 0; i < n; i++ {
		op.GeoM.Reset()
		op.GeoM.Translate(-world.Size/2, float64(i*world.Size))
		op.GeoM.Rotate(-angle)
		op.GeoM.Translate(ax, ay)
		screen.DrawImage(g.sprites.tiles[world.Vine][0], op)
	}
}

// tint da a cada nombre un tono de pelo propio.
func tint(name string) (r, g, b float32) {
	h := fnv.New32a()
	h.Write([]byte(name))
	v := h.Sum32()
	f := func(n uint32) float32 { return 0.7 + 0.5*float32(n%64)/63 }
	return f(v), f(v >> 8), f(v >> 16)
}

// drawTarget marca la casilla apuntada: blanca si está al alcance, roja si no.
func (g *Game) drawTarget(screen *ebiten.Image, camX, camY float64) {
	const s = world.Size
	x, y := g.input.TargetX, g.input.TargetY
	if !g.net.World.In(x, y) {
		return
	}
	c := color.RGBA{255, 255, 255, 255}
	if !g.net.Me.InReach(x, y) {
		c = color.RGBA{200, 60, 60, 255}
	}
	vector.StrokeRect(screen, float32(float64(x*s)-camX)+0.5, float32(float64(y*s)-camY)+0.5, s-1, s-1, 1, c, false)
}

const slot = 22

// slotAt dice qué hueco de la barra hay en ese punto.
func (g *Game) slotAt(x, y float64) (int, bool) {
	x0, y0 := g.barPos()
	i := int(math.Floor((x - x0) / slot))
	return i, y >= y0 && i >= 0 && i < len(hotbar)
}

func (g *Game) barPos() (x, y float64) {
	return float64(g.w-slot*len(hotbar)) / 2, ScreenH - slot - 4
}

func (g *Game) drawHUD(screen *ebiten.Image) {
	x0, y0 := g.barPos()
	me := g.net.Me
	for i, t := range hotbar {
		x := x0 + float64(i*slot)
		rect(screen, x, y0, slot-2, slot-2, color.RGBA{0, 0, 0, 150})
		if i == g.selected {
			vector.StrokeRect(screen, float32(x)+0.5, float32(y0)+0.5, slot-3, slot-3, 1, hex("#ffd23f"), false)
		}
		if t == world.Air { // el arma
			g.drawWeapon(screen, me.Weapon, me.Weapons[me.Weapon], x+10, y0+10, 0, 1)
			if sim.Weapons[me.Weapon].Ammo {
				label(screen, itoa(me.Blocks[world.Coconut]), x+2, y0+5)
			}
			continue
		}
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(x+2, y0+1)
		if me.Blocks[t] == 0 {
			op.ColorScale.ScaleAlpha(0.3)
		}
		screen.DrawImage(g.sprites.tiles[t][0], op)
		label(screen, fmt.Sprint(me.Blocks[t]), x+2, y0+5)
	}
	name := hotbar[g.selected].Info().Name
	if g.selected == 0 {
		name = sim.Weapons[me.Weapon].Name
	}
	if !g.panel || !g.pad.on { // ahí va la ayuda del panel con mando
		label(screen, name, (float64(g.w)-textW(name))/2, y0-17)
	}

	// Efectos activos.
	bar := func(y, left float64, c color.RGBA) {
		if left > 0 {
			rect(screen, x0, y, float64(slot*len(hotbar)-2)*left/sim.Monkey.BuffSeconds, 2, c)
		}
	}
	bar(y0-3, me.Red, hex("#e2483d"))
	bar(y0-6, me.Blue, hex("#4aa8ff"))
	bar(y0-9, me.Green, hex("#6fd04a"))

	center := func(s string, y float64) { label(screen, s, (float64(g.w)-textW(s))/2, y) }
	if me.NoteTime > 0 {
		center(me.Note, 62)
	}
	if g.ticks < g.pad.noteUntil {
		center(g.pad.note, 36)
	}
	if me.Down {
		center("¡Te han tumbado! Has perdido tus bananas", 90)
		center("Espera a que un amigo te dé una, o salta para reaparecer", 106)
		center(fmt.Sprintf("%.0f", math.Ceil(me.DownTime)), 122)
	}

	lines := []string{
		"A/D: moverse    Espacio: saltar",
		"W/S: trepar    En una liana, A/D: balancearse",
		"Clic izq.: golpear y romper    Clic der.: colocar",
		"F: atacar    R: cambiar de arma    Tab: tu mono",
		"Z, X, C: habilidades (se aprenden en Tab)",
		"E: comer banana, o dársela a un animal que tengas al lado",
		"Q: sonidos de mono, ¡UH UH AH AH!",
		"1-0 o rueda: elegir",
		"M: música    N: sonidos    F11: pantalla    H: ocultar",
		"Intro: consola (solo en el equipo del servidor)",
	}
	if g.touch.on {
		lines = []string{
			"Palanca: moverse y trepar",
			"En una liana, a los lados: balancearse",
			"Toca el mundo para romper o poner",
			"Toca tu barra de vida para ver tu mono",
		}
		if g.ticks > g.touchStart+12*sim.TickRate {
			lines = nil
		}
	} else if g.pad.on {
		lines = padHelp
		if g.hideHelp {
			lines = []string{"Back: ayuda"}
		}
	} else if g.hideHelp {
		lines = []string{"H: ayuda"}
	}
	if me.Down {
		lines = nil // deja sitio al aviso
	}
	for i, s := range lines {
		label(screen, s, 6, 52+float64(i)*14)
	}
}

// label escribe texto blanco con sombra.
func label(screen *ebiten.Image, s string, x, y float64) { colored(screen, s, x, y, color.White) }

func colored(screen *ebiten.Image, s string, x, y float64, front color.Color) {
	for _, l := range []struct {
		d float64
		c color.Color
	}{{1, color.Black}, {0, front}} {
		op := &text.DrawOptions{}
		op.GeoM.Translate(math.Floor(x)+l.d, math.Floor(y)+l.d)
		op.ColorScale.ScaleWithColor(l.c)
		text.Draw(screen, s, font, op)
	}
}

func rect(dst *ebiten.Image, x, y, w, h float64, c color.Color) {
	vector.FillRect(dst, float32(x), float32(y), float32(w), float32(h), c, false)
}
