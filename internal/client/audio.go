package client

import (
	"bytes"
	"io"
	"log"
	"math"
	"math/rand"

	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/audio/vorbis"

	"monke/internal/proto"
	"monke/internal/sim"
	"monke/internal/sound"
	"monke/internal/world"
)

// speaker toca la música y los efectos.
type speaker struct {
	ctx        *audio.Context
	effects    map[string][]byte
	musicOff   bool
	effectsOff bool

	tracks    map[string]*audio.Player
	loaded    chan track
	loadedSFX chan sfx
	playing   string  // pista que suena
	volume    float64 // de 0 a 1, para fundirla si irrumpe un combate
	paused    bool
	lastShout int
}

type track struct {
	name   string
	player *audio.Player
}

type sfx struct {
	name string
	pcm  []byte
}

var shoutPool = []string{
	"shout1", "shout2", "shout3", "shout4",
	"shout5", "shout6", "shout7", "shout8",
}

var effectNames = []string{
	"jump", "break", "dig", "place", "pick", "eat", "slip", "swing",
	"blowgun", "hit", "crit", "kill", "ouch", "boom", "dash", "stomp",
	"roar", "coco", "peanut", "pine", "level", "down", "revive",
	"shout1", "shout2", "shout3", "shout4",
	"shout5", "shout6", "shout7", "shout8",
}

const musicVolume = 0.45

func newSpeaker() *speaker {
	s := &speaker{
		ctx: audio.NewContext(sound.Rate * 2), effects: map[string][]byte{},
		tracks: map[string]*audio.Player{}, loaded: make(chan track, 8),
		loadedSFX: make(chan sfx, len(effectNames)), lastShout: -1,
	}
	for name, wave := range sound.Effects() {
		s.effects[name] = sound.PCM(wave)
	}
	s.musicOff, s.effectsOff = loadMute("music"), loadMute("effects")
	go s.loadEffects(effectNames...)
	go s.load("selva1", "combate", "cueva", "selva2")
	return s
}

// loadEffects carga los efectos OGG en segundo plano; mientras llegan suenan los de respaldo.
func (s *speaker) loadEffects(names ...string) {
	for _, name := range names {
		raw, err := readEffect(name)
		if err != nil {
			log.Print("efecto ", name, ": ", err)
			continue
		}
		ogg, err := vorbis.DecodeWithSampleRate(sound.Rate*2, bytes.NewReader(raw))
		if err != nil {
			log.Print("efecto ", name, ": ", err)
			continue
		}
		pcm, err := io.ReadAll(ogg)
		if err != nil {
			log.Print("efecto ", name, ": ", err)
			continue
		}
		s.loadedSFX <- sfx{name, pcm}
	}
}

// load trae las pistas de una en una; el juego no espera por ellas.
func (s *speaker) load(names ...string) {
	for _, name := range names {
		raw, err := readTrack(name)
		if err != nil {
			log.Print("música: ", err)
			continue
		}
		ogg, err := vorbis.DecodeWithSampleRate(sound.Rate*2, bytes.NewReader(raw))
		if err != nil {
			log.Print("música ", name, ": ", err)
			continue
		}
		if p, err := s.ctx.NewPlayer(ogg); err == nil {
			s.loaded <- track{name, p}
		}
	}
}

// update deja acabar cada pista antes de pasar a la siguiente. Solo el combate
// interrumpe: funde la que suena y entra la suya. Se llama en cada tick.
func (s *speaker) update(want string) {
	for loading := true; loading; {
		select {
		case e := <-s.loadedSFX:
			s.effects[e.name] = e.pcm
		default:
			loading = false
		}
	}
	for loading := true; loading; {
		select {
		case t := <-s.loaded:
			s.tracks[t.name] = t.player
		default:
			loading = false
		}
	}
	if s.musicOff {
		if p := s.tracks[s.playing]; p != nil && p.IsPlaying() {
			p.Pause()
			s.paused = true
		}
		return
	}
	if s.paused {
		s.paused = false
		if p := s.tracks[s.playing]; p != nil {
			p.SetVolume(s.volume * musicVolume)
			p.Play()
			return
		}
	}
	if p := s.tracks[s.playing]; p != nil && p.IsPlaying() {
		const fade = 1.0 / (0.5 * sim.TickRate)
		if want != "combate" || s.playing == want || s.tracks[want] == nil {
			if s.volume < 1 { // el combate acabó a medio fundido
				s.volume = math.Min(1, s.volume+fade)
				p.SetVolume(s.volume * musicVolume)
			}
			return
		}
		if s.volume -= fade; s.volume > 0 {
			p.SetVolume(s.volume * musicVolume)
			return
		}
		p.Pause()
	}
	next := s.pickTrack(want)
	p := s.tracks[next]
	if p == nil {
		return
	}
	s.playing, s.volume = next, 1
	_ = p.Rewind()
	p.SetVolume(musicVolume)
	p.Play()
}

func (s *speaker) pickTrack(want string) string {
	if want == "selva" {
		if s.playing == "selva1" && s.tracks["selva2"] != nil {
			return "selva2"
		}
		if s.tracks["selva1"] != nil {
			return "selva1"
		}
		return "selva2"
	}
	if s.tracks[want] != nil {
		return want
	}
	return s.playing
}

func (s *speaker) toggleMusic() {
	s.musicOff = !s.musicOff
	saveMute("music", s.musicOff)
}

// mood elige el ambiente: combate si hay enemigos cerca, cueva bajo tierra, o selva en la superficie.
func (g *Game) mood() string {
	me := g.net.Me
	cx, cy := me.Center()
	for _, e := range g.net.Enemies {
		if e.Act == sim.Asleep || e.Ally {
			continue
		}
		if d := math.Hypot(e.X-cx, e.Y-cy); d < 170 || e.Elite && d < 300 {
			g.fight = 5 * sim.TickRate // sigue unos segundos tras el combate
		}
	}
	if g.fight > 0 {
		g.fight--
		return "combate"
	}
	if x := world.ToTile(cx); g.net.World.In(x, 0) && world.ToTile(cy) > g.net.World.Surface[x]+5 {
		return "cueva"
	}
	return "selva"
}

func (s *speaker) toggleEffects() {
	s.effectsOff = !s.effectsOff
	saveMute("effects", s.effectsOff)
}

func (s *speaker) play(name string, vol float64) {
	if s.effectsOff || vol < 0.03 {
		return
	}
	if name == "shout" {
		name = s.pickShout()
	}
	if s.effects[name] == nil {
		return
	}
	p := s.ctx.NewPlayerFromBytes(s.effects[name])
	p.SetVolume(math.Min(1, vol) * 0.6)
	p.Play()
}

func (s *speaker) pickShout() string {
	var ready []int
	for i, k := range shoutPool {
		if s.effects[k] != nil {
			ready = append(ready, i)
		}
	}
	if len(ready) == 0 {
		return "shout"
	}
	pick := ready[rand.Intn(len(ready))]
	if len(ready) > 1 && pick == s.lastShout {
		for i, idx := range ready {
			if idx == pick {
				pick = ready[(i+1+rand.Intn(len(ready)-1))%len(ready)]
				break
			}
		}
	}
	s.lastShout = pick
	return shoutPool[pick]
}

// ears recuerda cómo estaba cada mono para notar los cambios.
type ears struct {
	views map[int]proto.View
	fruit int
	level int
}

// listen compara con el fotograma anterior y hace sonar lo que haya cambiado.
func (g *Game) listen(monkeys []proto.View) {
	me := g.net.Me
	cx, cy := me.Center()
	at := func(name string, x, y float64) { // más flojo cuanto más lejos
		g.audio.play(name, 1-math.Hypot(x-cx, y-cy)/420)
	}
	next := map[int]proto.View{}
	for _, m := range monkeys {
		next[m.ID] = m
		old, ok := g.ears.views[m.ID]
		if !ok {
			continue
		}
		if m.Shout && !old.Shout {
			at("shout", m.X, m.Y)
		}
		if m.Slip && !old.Slip {
			at("slip", m.X, m.Y)
		}
		if m.Down && !old.Down {
			at("down", m.X, m.Y)
		}
		if m.Attack > old.Attack && sim.Weapons[m.Weapon].Sound == "" {
			at("swing", m.X, m.Y)
		}
		if m.VY < -200 && old.VY > -100 && !m.Hurt {
			at("jump", m.X, m.Y)
		}
	}
	for _, c := range g.net.Changes {
		x, y := float64(c.X*world.Size), float64(c.Y*world.Size)
		switch {
		case c.New == world.Peel:
			at("eat", x, y)
		case c.New == world.Air && c.Old != world.Air && !c.Old.Info().Item:
			at("break", x, y)
		case c.Old == world.Air && c.New != world.Air && !c.New.Info().Item:
			at("place", x, y)
		}
	}
	for _, e := range g.net.Events {
		at(e.Kind, e.X, e.Y)
	}
	fruit := me.Blocks[world.Coconut]
	for _, t := range world.Bananas {
		fruit += me.Blocks[t]
	}
	if g.ears.views != nil {
		if me.BreakProgress > 0 && me.BreakProgress < 1 && g.ticks%12 == 0 {
			g.audio.play("dig", 0.45)
		}
		if fruit > g.ears.fruit {
			g.audio.play("pick", 0.8)
		}
		if me.Level > g.ears.level {
			g.audio.play("level", 1)
		}
	}
	g.ears = ears{views: next, fruit: fruit, level: me.Level}
}

// spark es una partícula o un número que flota.
type spark struct {
	x, y, vx, vy float64
	life         float64
	text         string
	kind         string
}

func (g *Game) updateSparks() {
	for _, e := range g.net.Events {
		if e.N > 0 {
			g.sparks = append(g.sparks, spark{x: e.X, y: e.Y - 12, vy: -28, life: 0.8, text: itoa(e.N), kind: e.Kind})
		}
		if e.Kind == "stomp" || e.Kind == "roar" || e.Kind == "yell" || e.Kind == "calm" {
			g.sparks = append(g.sparks, spark{x: e.X, y: e.Y, life: 0.5, kind: e.Kind})
		}
		if e.Kind == "love" {
			for i := -1.0; i <= 1; i++ {
				g.sparks = append(g.sparks, spark{x: e.X + 9*i, y: e.Y - 8, vx: 12 * i, vy: -26, life: 0.9, kind: "love"})
			}
		}
		if e.Kind == "boom" {
			for i := 0; i < 26; i++ {
				a, v := float64(i)*0.9, 60+float64(i*37%110)
				g.sparks = append(g.sparks, spark{x: e.X, y: e.Y, vx: v * math.Cos(a), vy: v*math.Sin(a) - 40, life: 0.6, kind: "boom"})
			}
		}
	}
	keep := g.sparks[:0]
	for _, s := range g.sparks {
		s.life -= 1.0 / sim.TickRate
		s.x += s.vx / sim.TickRate
		s.y += s.vy / sim.TickRate
		if s.life > 0 {
			keep = append(keep, s)
		}
	}
	g.sparks = keep
}
