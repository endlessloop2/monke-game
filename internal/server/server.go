// Package server aloja la partida. Es quien manda: aplica las entradas de cada
// jugador con las reglas de sim y envía el resultado a todos.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"maps"
	"math"
	"math/rand"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/coder/websocket"

	"monke/internal/proto"
	"monke/internal/sim"
	"monke/internal/world"
)

const (
	MaxPlayers = 8
	WorldW     = 400
	WorldH     = 200

	snapEvery  = 2                 // ticks entre envíos (30 por segundo)
	maxBurst   = 20                // entradas atrasadas que se aceptan de golpe
	maxQueue   = 240               // más que esto en cola se descarta
	starve     = 20                // ticks sin noticias antes de soltar los mandos
	growEvery  = sim.TickRate / 30 // ritmo al que reaparecen bananas
	saveEvery  = 10 * time.Second
	writeLimit = 10 * time.Second
	pingEvery  = 5 * time.Second // quien no contesta (tablet dormida) deja libre su nombre
)

type client struct {
	id     int
	name   string
	admin  bool
	player *sim.Player
	out    chan []byte
	cancel context.CancelFunc

	queue  []queued
	ack    int
	budget int // evita que un cliente vaya más rápido que el reloj
	idle   int
}

type queued struct {
	seq int
	in  sim.Input
}

// Server es una partida en marcha.
type Server struct {
	mu      sync.Mutex
	world   *world.World
	arena   *sim.Arena
	saved   map[string]sim.Player // todos los que han jugado alguna vez
	clients map[int]*client
	nextID  int
	refused map[string]time.Time // último aviso por nombre
	changes []proto.TileChange
	rng     *rand.Rand
	store   *Store
	path    string

	stop chan struct{}
	done sync.WaitGroup
}

// Start abre (o crea) la partida del archivo y la pone en marcha.
// La semilla solo cuenta si la partida es nueva.
func Start(path string, seed int64) (*Server, error) {
	store, err := OpenStore(path)
	if err != nil {
		return nil, err
	}
	w, players, err := store.Load()
	if err != nil {
		store.Close()
		return nil, err
	}
	diff, err := store.Difficulty()
	if err != nil {
		store.Close()
		return nil, err
	}
	if w == nil {
		w = world.Generate(WorldW, WorldH, seed)
	}
	s := &Server{
		world: w, saved: players, clients: map[int]*client{}, refused: map[string]time.Time{}, store: store, path: path,
		rng: rand.New(rand.NewSource(time.Now().UnixNano())), stop: make(chan struct{}),
	}
	s.arena = &sim.Arena{World: w, Rng: s.rng, Difficulty: diff}
	s.watch()
	if err := s.save(); err != nil {
		store.Close()
		return nil, err
	}
	s.done.Add(2)
	go s.loop()
	go s.autosave()
	return s, nil
}

// watch apunta cada bloque que cambia para contárselo a los jugadores.
func (s *Server) watch() {
	s.changes = nil
	s.world.OnChange = func(x, y int, t world.Tile) {
		s.changes = append(s.changes, proto.TileChange{X: x, Y: y, T: t})
	}
}

func (s *Server) welcome(c *client) {
	s.send(c, proto.ServerMsg{Welcome: &proto.Welcome{ID: c.id, Admin: c.admin, World: s.world.Dump()}})
}

// isLocal indica si quien entra juega en el mismo equipo que el servidor. Solo esos
// pueden usar la consola dentro del juego. Tras un proxy nadie cuenta como local.
func isLocal(r *http.Request) bool {
	if r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("Forwarded") != "" {
		return false
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	return err == nil && net.ParseIP(host).IsLoopback()
}

// Close echa a todos, guarda y cierra.
func (s *Server) Close() error {
	close(s.stop)
	s.done.Wait()
	s.mu.Lock()
	for _, c := range s.clients {
		s.remove(c)
	}
	s.mu.Unlock()
	return errors.Join(s.save(), s.store.Close())
}

func (s *Server) save() error {
	s.mu.Lock()
	d := s.world.Dump()
	for _, c := range s.clients {
		s.saved[c.name] = *c.player
	}
	players, diff := maps.Clone(s.saved), s.arena.Difficulty
	s.mu.Unlock()
	return s.store.Save(d, players, diff)
}

func (s *Server) autosave() {
	defer s.done.Done()
	t := time.NewTicker(saveEvery)
	defer t.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-t.C:
			if err := s.save(); err != nil {
				log.Print("no se pudo guardar: ", err)
			}
		}
	}
}

func (s *Server) loop() {
	defer s.done.Done()
	const step = time.Second / sim.TickRate
	t := time.NewTicker(step)
	defer t.Stop()
	next := time.Now()
	for tick := 0; ; {
		select {
		case <-s.stop:
			return
		case <-t.C:
		}
		now := time.Now()
		if now.Sub(next) > time.Second { // el equipo se durmió: no intentes recuperar
			next = now
		}
		for ; !next.After(now); next = next.Add(step) {
			tick++
			s.mu.Lock()
			s.tick(tick)
			s.mu.Unlock()
		}
	}
}

func (s *Server) tick(n int) {
	players := make([]*sim.Player, 0, len(s.clients))
	for _, c := range s.clients {
		players = append(players, c.player)
	}
	step := func(c *client, in sim.Input) {
		s.arena.Act(c.player, in, players)
		c.player.Step(s.world, in)
	}
	for _, c := range s.clients {
		c.budget = min(c.budget+1, maxBurst)
		if len(c.queue) == 0 {
			if c.idle++; c.idle > starve && c.budget > 0 {
				c.budget--
				step(c, sim.Input{}) // que no se quede flotando
			}
			continue
		}
		c.idle = 0
		for len(c.queue) > 0 && c.budget > 0 {
			q := c.queue[0]
			c.queue = c.queue[1:]
			c.budget--
			c.ack = q.seq
			if q.in.Place && s.buries(c, q.in) {
				q.in.Place = false
			}
			step(c, q.in)
		}
	}
	s.arena.Tick(players)
	if n%growEvery == 0 {
		s.world.Grow(s.rng)
	}
	if n%snapEvery == 0 {
		s.broadcast()
	}
}

// buries indica si el bloque quedaría encima de otro jugador.
func (s *Server) buries(me *client, in sim.Input) bool {
	if in.Block >= world.NumTiles || !in.Block.Info().Solid {
		return false
	}
	for _, c := range s.clients {
		if c != me && c.player.Covers(in.TargetX, in.TargetY) {
			return true
		}
	}
	return false
}

func (s *Server) broadcast() {
	ids := map[*sim.Player]int{}
	for _, c := range s.clients {
		ids[c.player] = c.id
	}
	for _, c := range s.clients {
		snap := &proto.Snap{Ack: c.ack, You: *c.player, Tiles: s.changes}
		cx, cy := c.player.Center()
		near := func(x, y float64) bool { return math.Abs(x-cx) < 480 && math.Abs(y-cy) < 320 }
		for _, e := range s.arena.Enemies {
			if near(e.X, e.Y) {
				snap.Enemies = append(snap.Enemies, proto.EnemyOf(e))
			}
		}
		for _, k := range s.arena.Critters {
			if near(k.X, k.Y) {
				snap.Critters = append(snap.Critters, proto.CritterOf(k, ids[k.Owner]))
			}
		}
		for _, h := range s.arena.Shots {
			if near(h.X, h.Y) {
				snap.Shots = append(snap.Shots, proto.ShotOf(h))
			}
		}
		for _, e := range s.arena.Events {
			if near(e.X, e.Y) {
				snap.Events = append(snap.Events, e)
			}
		}
		for _, o := range s.clients {
			if o != c {
				snap.Others = append(snap.Others, proto.ViewOf(o.id, o.name, o.player))
			}
		}
		s.send(c, proto.ServerMsg{Snap: snap})
	}
	s.changes, s.arena.Events = nil, nil
}

// send encola sin esperar; a quien no da abasto se le desconecta (volverá a entrar solo).
func (s *Server) send(c *client, m proto.ServerMsg) {
	b, err := json.Marshal(m)
	if err != nil {
		log.Print("mensaje: ", err)
		return
	}
	select {
	case c.out <- b:
	default:
		c.cancel()
	}
}

// CleanName quita espacios y símbolos invisibles y recorta.
func CleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return -1
	}, strings.TrimSpace(s))
	if r := []rune(s); len(r) > proto.MaxName {
		s = strings.TrimSpace(string(r[:proto.MaxName]))
	}
	return s
}

func (s *Server) join(name, species string, admin bool, cancel context.CancelFunc) (*client, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if name == "" {
		return nil, errors.New("falta el nombre")
	}
	if len(s.clients) >= MaxPlayers {
		return nil, errors.New("la partida está llena")
	}
	for _, c := range s.clients {
		if strings.EqualFold(c.name, name) {
			return nil, errors.New("ya hay un mono con ese nombre; recarga y elige otro")
		}
	}
	if _, ok := sim.AllSpecies[species]; !ok {
		species = "gibon"
	}
	p := sim.NewPlayer(s.world, species)
	if old, ok := s.saved[name]; ok {
		old.Species = species // se puede cambiar al entrar; el nivel se conserva
		old.Normalize()
		if old.Stuck(s.world) {
			old.X, old.Y, old.Swinging = p.X, p.Y, false
		}
		p = &old
	}
	s.nextID++
	c := &client{id: s.nextID, name: name, admin: admin, player: p, out: make(chan []byte, 90), cancel: cancel}
	s.welcome(c)
	s.clients[c.id] = c
	log.Printf("%s ha entrado (%d jugando)", name, len(s.clients))
	return c, nil
}

// logRefusal anota cada rechazo como mucho una vez por minuto: quien no puede
// entrar lo reintenta y llenaría la consola.
func (s *Server) logRefusal(name string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.refused) > 100 {
		clear(s.refused)
	}
	if time.Since(s.refused[name]) > time.Minute {
		log.Printf("rechazado %q: %v", name, err)
		s.refused[name] = time.Now()
	}
}

// remove exige tener s.mu.
func (s *Server) remove(c *client) {
	if s.clients[c.id] != c {
		return
	}
	s.saved[c.name] = *c.player
	delete(s.clients, c.id)
	c.cancel()
	log.Printf("%s ha salido (%d jugando)", c.name, len(s.clients))
}

// ServeHTTP atiende una conexión WebSocket: /ws?name=Fulano&species=gorila
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil) // rechaza páginas de otros sitios
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(64 << 10)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	c, err := s.join(CleanName(r.URL.Query().Get("name")), r.URL.Query().Get("species"), isLocal(r), cancel)
	if err != nil {
		s.logRefusal(CleanName(r.URL.Query().Get("name")), err)
		if b, e := json.Marshal(proto.ServerMsg{Refused: err.Error()}); e == nil {
			wctx, done := context.WithTimeout(ctx, writeLimit)
			conn.Write(wctx, websocket.MessageText, b)
			done()
		}
		conn.Close(websocket.StatusPolicyViolation, "")
		return
	}
	defer func() {
		s.mu.Lock()
		s.remove(c)
		s.mu.Unlock()
	}()

	go func() {
		defer cancel()
		for {
			select {
			case <-ctx.Done():
				return
			case b := <-c.out:
				wctx, done := context.WithTimeout(ctx, writeLimit)
				err := conn.Write(wctx, websocket.MessageText, b)
				done()
				if err != nil {
					return
				}
			}
		}
	}()

	go func() {
		defer cancel()
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(pingEvery):
			}
			pctx, done := context.WithTimeout(ctx, writeLimit)
			err := conn.Ping(pctx)
			done()
			if err != nil {
				return
			}
		}
	}()

	for {
		_, b, err := conn.Read(ctx)
		if err != nil {
			return
		}
		var m proto.ClientMsg
		if json.Unmarshal(b, &m) != nil {
			return
		}
		if m.Command != "" && c.admin {
			out := s.Command(m.Command)
			s.mu.Lock()
			s.send(c, proto.ServerMsg{Console: out})
			s.mu.Unlock()
		}
		s.mu.Lock()
		for i, in := range m.Inputs {
			c.queue = append(c.queue, queued{m.Seq - len(m.Inputs) + 1 + i, in})
		}
		if extra := len(c.queue) - maxQueue; extra > 0 {
			c.queue = c.queue[extra:]
		}
		s.mu.Unlock()
	}
}
