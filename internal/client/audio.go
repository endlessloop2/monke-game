package client

import (
	"bytes"
	"log"
	"math"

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

	tracks  map[string]*audio.Player
	loaded  chan track
	playing string  // pista que suena
	volume  float64 // de 0 a 1, para fundir una pista con otra
}

type track struct {
	name   string
	player *audio.Player
}

const musicVolume = 0.45

func newSpeaker() *speaker {
	s := &speaker{
		ctx: audio.NewContext(sound.Rate * 2), effects: map[string][]byte{},
		tracks: map[string]*audio.Player{}, loaded: make(chan track, 8),
	}
	for name, wave := range sound.Effects() {
		s.effects[name] = sound.PCM(wave)
	}
	s.musicOff, s.effectsOff = loadMute("music"), loadMute("effects")
	go s.load("selva1", "combate", "cueva", "selva2")
	return s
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
		if p, err := s.ctx.NewPlayer(audio.NewInfiniteLoop(ogg, ogg.Length())); err == nil {
			s.loaded <- track{name, p}
		}
	}
}

// update funde hacia la pista que pide el momento. Se llama en cada tick.
func (s *speaker) update(want string) {
	select {
	case t := <-s.loaded:
		s.tracks[t.name] = t.player
	default:
	}
	if s.tracks[want] == nil {
		want = s.playing // aún no ha llegado: sigue con la que suena
	}
	const fade = 1.0 / (1.2 * sim.TickRate)
	if want != s.playing {
		if s.volume -= fade; s.volume > 0 && s.playing != "" {
			s.tracks[s.playing].SetVolume(s.volume * musicVolume)
			return
		}
		if p := s.tracks[s.playing]; p != nil {
			p.Pause()
		}
		s.playing, s.volume = want, 0
	}
	p := s.tracks[s.playing]
	if p == nil {
		return
	}
	if s.musicOff {
		if p.IsPlaying() {
			p.Pause()
		}
		return
	}
	s.volume = math.Min(1, s.volume+fade)
	p.SetVolume(s.volume * musicVolume)
	if !p.IsPlaying() {
		p.Play()
	}
}

func (s *speaker) toggleMusic() {
	s.musicOff = !s.musicOff
	saveMute("music", s.musicOff)
}

// mood elige la pista: combate si hay enemigos encima, cueva bajo tierra, y en la
// superficie dos que se van turnando.
func (g *Game) mood() string {
	me := g.net.Me
	cx, cy := me.Center()
	for _, e := range g.net.Enemies {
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
	if g.ticks/(150*sim.TickRate)%2 == 1 {
		return "selva2"
	}
	return "selva1"
}

func (s *speaker) toggleEffects() {
	s.effectsOff = !s.effectsOff
	saveMute("effects", s.effectsOff)
}

func (s *speaker) play(name string, vol float64) {
	if s.effectsOff || vol < 0.03 || s.effects[name] == nil {
		return
	}
	p := s.ctx.NewPlayerFromBytes(s.effects[name])
	p.SetVolume(math.Min(1, vol) * 0.6)
	p.Play()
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
		if e.Kind == "stomp" || e.Kind == "roar" {
			g.sparks = append(g.sparks, spark{x: e.X, y: e.Y, life: 0.5, kind: e.Kind})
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
