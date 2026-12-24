package client

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"monke/internal/sim"
	"monke/internal/world"
)

var rarityColor = [4]color.RGBA{{120, 120, 120, 255}, {255, 255, 255, 255}, {110, 180, 255, 255}, {255, 200, 60, 255}}

const panelW, panelH = 316, 208

var tabs = []string{"Mono", "Habilidades", "Bestiario"}

const (
	tabMonkey = iota
	tabSkills
	tabBeasts
)

const tabW = 92

func (g *Game) panelPos() (x, y float64) { return float64(g.w-panelW) / 2, 24 }

// box es una zona que se puede pulsar con ratón o dedo.
type box struct {
	x, y, w, h float64
	do         func()
}

func (b box) has(x, y float64) bool { return x >= b.x && x < b.x+b.w && y >= b.y && y < b.y+b.h }

// boxes son las zonas pulsables ahora mismo, de más a menos prioritaria.
func (g *Game) boxes() []box {
	var out []box
	if g.panel {
		px, py := g.panelPos()
		out = append(out, box{px + panelW - 26, py, 26, 22, func() { g.panel = false }})
		for i := range tabs {
			out = append(out, box{px + 4 + float64(i)*tabW, py, tabW, 22, func() { g.openTab(i) }})
		}
		out = append(out, g.items()...)
		if g.tab == tabSkills && g.net.Me != nil { // tocar el nombre solo la explica
			for i, id := range sim.SkillsOf(g.net.Me.Species) {
				out = append(out, box{px, py + 40 + float64(i)*14, panelW - 44, 14, func() { g.skillInfo = id }})
			}
		}
		out = append(out, box{px, py, panelW, panelH, func() {}}) // tocar el fondo del panel no hace nada
	}
	w := float64(g.w)
	return append(out,
		box{w - 50, 4, 46, 16, g.audio.toggleMusic},
		box{w - 104, 4, 50, 16, g.audio.toggleEffects},
		box{0, 0, 132, 32, func() { g.panel = !g.panel }})
}

// items son las acciones de la pestaña abierta, de arriba abajo. El mando las recorre.
func (g *Game) items() (out []box) {
	px, py := g.panelPos()
	switch g.tab {
	case tabMonkey:
		for i := range sim.Upgrades {
			out = append(out, box{px, py + 56 + float64(i)*16, panelW, 16, func() { g.upgrade = i + 1 }})
		}
		for i := range sim.Weapons {
			out = append(out, box{px + 6, py + 108 + float64(i)*16, panelW - 12, 16, func() { g.pickWeapon(i) }})
		}
	case tabSkills:
		out = append(out, box{px + panelW - 104, py + 23, 100, 15, func() { g.forget = true }})
		if g.net.Me != nil {
			for i, id := range sim.SkillsOf(g.net.Me.Species) {
				out = append(out, box{px + panelW - 44, py + 40 + float64(i)*14, 44, 14,
					func() { g.skillInfo, g.learn = id, id+1 }})
			}
		}
	}
	return out
}

func (g *Game) openTab(i int) {
	g.tab, g.pad.focus = i, 0
	if i == tabSkills {
		g.pad.focus = 1 // en la primera habilidad, no en «Olvidar todas»
	}
}

// press ejecuta la zona pulsada, si la hay.
func (g *Game) press(x, y float64) bool {
	for _, b := range g.boxes() {
		if b.has(x, y) {
			b.do()
			return true
		}
	}
	if i, ok := g.slotAt(x, y); ok {
		if i == 0 && g.selected == 0 {
			g.nextWeapon()
		}
		g.selected = i
		return true
	}
	return false
}

func (g *Game) pickWeapon(i int) {
	if g.net.Me != nil && g.net.Me.Weapons[i] > 0 {
		g.weapon, g.selected = i, 0
	}
}

func (g *Game) nextWeapon() {
	if g.net.Me == nil {
		return
	}
	for i := 1; i <= sim.NumWeapons; i++ {
		if n := (g.weapon + i) % sim.NumWeapons; g.net.Me.Weapons[n] > 0 {
			g.weapon = n
			return
		}
	}
}

// skillKeys son las teclas, o los botones del mando, de las habilidades activas.
func (g *Game) skillKeys() [3]string {
	if g.pad.on {
		return [3]string{"Y", "B", "LB"}
	}
	return [3]string{"Z", "X", "C"}
}

// drawSkillBar muestra las habilidades activas y su recarga (en tablet van en los botones).
func (g *Game) drawSkillBar(screen *ebiten.Image) {
	if g.touch.on {
		return
	}
	for i, key := range g.skillKeys() {
		s, ready, ok := g.skillSlot(i)
		if !ok {
			continue
		}
		x := 4 + float64(i)*62
		rect(screen, x, 33, 60, 16, color.RGBA{0, 0, 0, 150})
		rect(screen, x, 47, 60*ready, 2, hex("#ffd23f"))
		c := color.RGBA{255, 255, 255, 255}
		if ready < 1 {
			c = color.RGBA{140, 140, 140, 255}
		}
		colored(screen, key+" "+s.Short, x+3, 32, c)
	}
}

// skillSlot es la habilidad activa de una tecla y su recarga (1 = lista).
func (g *Game) skillSlot(i int) (s sim.Skill, ready float64, ok bool) {
	me := g.net.Me
	if me == nil {
		return s, 0, false
	}
	list := sim.SkillsOf(me.Species)
	if i >= len(list) || me.Skills[list[i]] == 0 {
		return s, 0, false
	}
	s = sim.Skills[list[i]]
	return s, 1 - me.SkillCD[i]/s.Cooldown, true
}

// drawStatus dibuja vida, experiencia y los botones de sonido.
func (g *Game) drawStatus(screen *ebiten.Image) {
	me := g.net.Me
	rect(screen, 4, 4, 124, 26, color.RGBA{0, 0, 0, 150})
	rect(screen, 6, 6, 120*math.Max(0, me.HP/me.MaxHP), 13, hex("#c8372d"))
	rect(screen, 6, 21, 120*float64(me.XP)/float64(me.NextLevel()), 7, hex("#7fc843"))
	label(screen, fmt.Sprintf("%.0f/%.0f  Nv %d", math.Ceil(me.HP), me.MaxHP, me.Level), 9, 4)
	if n := me.Points + max(0, me.FreeSkillPoints()); n > 0 && g.ticks/30%2 == 0 {
		colored(screen, "+"+itoa(n), 132, 6, hex("#ffd23f"))
	}

	w := float64(g.w)
	button := func(x, bw float64, s string, off bool) {
		rect(screen, x, 4, bw, 16, color.RGBA{0, 0, 0, 150})
		label(screen, s, x+(bw-textW(s))/2, 4)
		if off {
			vector.StrokeLine(screen, float32(x+2), 12, float32(x+bw-2), 12, 2, color.RGBA{220, 60, 50, 255}, false)
		}
	}
	button(w-50, 46, "Música", g.audio.musicOff)
	button(w-104, 50, "Sonidos", g.audio.effectsOff)
}

func (g *Game) drawPanel(screen *ebiten.Image) {
	if !g.panel {
		return
	}
	x, y := g.panelPos()
	rect(screen, x, y, panelW, panelH, color.RGBA{16, 28, 12, 235})
	vector.StrokeRect(screen, float32(x)+0.5, float32(y)+0.5, panelW-1, panelH-1, 1, hex("#ffd23f"), false)
	label(screen, "X", x+panelW-16, y+4)
	for i, name := range tabs {
		tx := x + 4 + float64(i)*tabW
		if i == g.tab {
			rect(screen, tx, y+2, tabW-2, 18, color.RGBA{60, 90, 40, 255})
		}
		label(screen, name, tx+(tabW-2-textW(name))/2, y+3)
	}
	switch g.tab {
	case tabMonkey:
		g.drawTabMonkey(screen, x, y)
	case tabSkills:
		g.drawTabSkills(screen, x, y)
	case tabBeasts:
		g.drawTabBeasts(screen, x, y)
	}
	g.drawPadFocus(screen, x, y)
}

// plus es el botón de mejorar, apagado si no se puede.
func plus(screen *ebiten.Image, x, y, h float64, on bool) {
	c := color.RGBA{60, 60, 60, 255}
	if on {
		c = color.RGBA{60, 130, 40, 255}
	}
	rect(screen, x, y, 32, h, c)
	label(screen, "+", x+13, y-1)
}

func (g *Game) drawTabMonkey(screen *ebiten.Image, x, y float64) {
	me := g.net.Me
	label(screen, fmt.Sprintf("%s, %s de nivel %d", g.net.Name, sim.AllSpecies[me.Species].Name, me.Level), x+8, y+22)
	label(screen, fmt.Sprintf("Experiencia: %d de %d    Puntos de mejora: %d", me.XP, me.NextLevel(), me.Points), x+8, y+38)
	for i, name := range sim.Upgrades {
		yy := y + 56 + float64(i)*16
		label(screen, fmt.Sprintf("%s: %d", name, me.Upgrades[i]), x+16, yy)
		plus(screen, x+panelW-40, yy+1, 14, me.Points > 0)
	}
	if kind := sim.CritterByID(me.Pet); kind >= 0 {
		rect(screen, x+160, y+58, 34, 27, color.RGBA{110, 150, 120, 255}) // los oscuros también se ven
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(x+177-sim.CritterKinds[kind].W/2, y+72-sim.CritterKinds[kind].H/2)
		screen.DrawImage(g.sprites.critters[kind][0], op)
		s := "Mascota: " + sim.CritterKinds[kind].Name
		label(screen, s, x+176-textW(s)/2, y+86)
	}
	for i, wp := range sim.Weapons {
		yy := y + 108 + float64(i)*16
		if i == g.weapon {
			rect(screen, x+6, yy, panelW-12, 16, color.RGBA{70, 58, 17, 70})
		}
		s := wp.Name + ": " + sim.Rarities[me.Weapons[i]]
		if me.Weapons[i] == 0 {
			s = fmt.Sprintf("%s: en el nivel %d", wp.Name, wp.Level)
		}
		if wp.Ammo {
			s += fmt.Sprintf(" (%d cocos)", me.Blocks[world.Coconut])
		}
		g.drawWeapon(screen, i, me.Weapons[i], x+16, yy+8, 0, 0.9)
		label(screen, s, x+28, yy)
	}
}

func (g *Game) drawTabSkills(screen *ebiten.Image, x, y float64) {
	me := g.net.Me
	free := me.FreeSkillPoints()
	label(screen, fmt.Sprintf("Puntos de habilidad: %d", free), x+8, y+23)
	rect(screen, x+panelW-104, y+23, 98, 14, color.RGBA{110, 50, 40, 255})
	label(screen, "Olvidar todas", x+panelW-94, y+22)
	list := sim.SkillsOf(me.Species)
	for i, id := range list {
		s := sim.Skills[id]
		yy := y + 40 + float64(i)*14
		if id == g.skillInfo {
			rect(screen, x+4, yy, panelW-50, 14, color.RGBA{70, 58, 17, 70})
		}
		name := s.Name
		if s.Active {
			name = g.skillKeys()[i] + "  " + name
		}
		c := color.RGBA{255, 255, 255, 255}
		if me.Skills[id] == 0 {
			c = color.RGBA{165, 165, 165, 255}
		}
		colored(screen, name, x+8, yy-1, c)
		if me.Level < s.Level {
			label(screen, fmt.Sprintf("nivel %d", s.Level), x+panelW-54, yy-1)
			continue
		}
		label(screen, fmt.Sprintf("%d/%d", me.Skills[id], s.Max), x+panelW-70, yy-1)
		plus(screen, x+panelW-40, yy, 13, me.CanLearn(id))
	}
	info := g.skillInfo
	if !slices.Contains(list, info) {
		info = list[0]
	}
	for i, line := range wrap(sim.Skills[info].Desc, panelW-16) {
		colored(screen, line, x+8, y+172+float64(i)*15, hex("#ffe08a"))
	}
}

func (g *Game) drawTabBeasts(screen *ebiten.Image, x, y float64) {
	me := g.net.Me
	label(screen, "Cada rango: experiencia y +5 % de daño", x+8, y+24)
	for i, k := range sim.EnemyKinds {
		yy := y + 50 + float64(i)*40
		op := &ebiten.DrawImageOptions{}
		op.GeoM.Translate(x+8, yy)
		screen.DrawImage(g.sprites.enemies[i][0], op)
		tier := me.KillTier(i)
		label(screen, fmt.Sprintf("%s: %d    Rango %d", k.Name, me.Kills[i], tier), x+48, yy)
		if tier < len(sim.KillTiers) {
			goal := sim.KillTiers[tier]
			rect(screen, x+216, yy+6, 66, 5, color.RGBA{50, 50, 50, 255})
			rect(screen, x+216, yy+6, 66*float64(me.Kills[i])/float64(goal), 5, hex("#7fc843"))
			label(screen, itoa(goal), x+287, yy)
		}
		colored(screen, k.Tip, x+48, yy+15, hex("#ffe08a"))
	}
	label(screen, "Lejos y en lo hondo, son de más nivel.", x+8, y+170)
	label(screen, "Los de élite, dorados, siempre sueltan un arma.", x+8, y+186)
}

// wrap parte un texto en líneas que quepan.
func wrap(s string, width float64) (out []string) {
	line := ""
	for _, word := range strings.Fields(s) {
		if line != "" && textW(line+" "+word) > width {
			out = append(out, line)
			line = ""
		}
		line = strings.TrimSpace(line + " " + word)
	}
	return append(out, line)
}

// drawWeapon dibuja el icono centrado en x, y; el color dice la rareza.
func (g *Game) drawWeapon(screen *ebiten.Image, kind, rarity int, x, y, angle, scale float64) {
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(-8, -8)
	op.GeoM.Scale(scale, scale)
	op.GeoM.Rotate(angle)
	op.GeoM.Translate(x, y)
	op.ColorScale.ScaleWithColor(rarityColor[rarity])
	screen.DrawImage(g.sprites.weapons[kind], op)
}

func itoa(n int) string { return fmt.Sprint(n) }
