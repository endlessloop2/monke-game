package server

import (
	"fmt"
	"math/rand"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"monke/internal/sim"
	"monke/internal/world"
)

const help = `spawn [nombre]: lleva a todos (o a uno) al inicio
traer <nombre>: lleva a todos con ese jugador
curar [nombre]: vida completa, y levanta a los caídos
dar <nombre> <cosa> [cantidad]: coco, roja, azul, verde, dorada, tierra, piedra, tronco, hojas o liana
nivel <nombre> <número>: cambia su nivel
reiniciar <nombre>: su progreso vuelve a cero
limpiar: quita todos los enemigos
enemigo <serpiente|murcielago|jabali> <nombre> [nivel] [elite] [manía]: aparece junto a ese jugador
  manías: explosivo, cobarde, furioso, ladron, doble o jefe
animal <capibara|tucan|armadillo|loro|rana|perezoso> <nombre>: aparece junto a ese jugador
dificultad [facil|normal|dificil|auto]: cómo salen los enemigos; auto se adapta a cómo les va
mundo nuevo [semilla]: mundo desde cero; guarda antes una copia
decir <texto>: aviso para todos
jugadores, expulsar <nombre>, guardar`

var gifts = map[string]world.Tile{
	"coco": world.Coconut, "roja": world.BananaRed, "azul": world.BananaBlue, "verde": world.BananaGreen,
	"dorada": world.BananaGold, "tierra": world.Dirt, "piedra": world.Stone, "tronco": world.Trunk,
	"hojas": world.Leaves, "liana": world.Vine,
}

var beasts = map[string]int{"serpiente": sim.Snake, "murcielago": sim.Bat, "murciélago": sim.Bat, "jabali": sim.Boar, "jabalí": sim.Boar}

// Command cumple una orden de consola y devuelve la respuesta.
func (s *Server) Command(line string) string {
	words := strings.Fields(strings.TrimPrefix(strings.TrimSpace(line), "/"))
	if len(words) == 0 {
		return ""
	}
	cmd, args := strings.ToLower(words[0]), words[1:]
	switch cmd { // estas usan s.mu por su cuenta
	case "guardar":
		if err := s.save(); err != nil {
			return "No se pudo guardar: " + err.Error()
		}
		return "Partida guardada"
	case "mundo":
		return s.newWorld(args)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.command(cmd, args)
}

// command exige tener s.mu.
func (s *Server) command(cmd string, args []string) string {
	rest := strings.Join(args, " ")
	switch cmd {
	case "ayuda", "help", "?":
		return help
	case "jugadores":
		if len(s.clients) == 0 {
			return "No hay nadie jugando"
		}
		var out []string
		for _, c := range s.clients {
			out = append(out, fmt.Sprintf("%s: %s, nivel %d, vida %.0f/%.0f", c.name,
				sim.AllSpecies[c.player.Species].Name, c.player.Level, c.player.HP, c.player.MaxHP))
		}
		slices.Sort(out)
		return strings.Join(out, "\n")
	case "decir":
		for _, c := range s.clients {
			c.player.Tell(rest)
		}
		return "Aviso enviado"
	case "limpiar":
		n := len(s.arena.Enemies)
		s.arena.Enemies = nil
		return fmt.Sprintf("Enemigos retirados: %d", n)
	case "spawn", "curar":
		who, err := s.targets(rest)
		if err != "" {
			return err
		}
		for _, c := range who {
			if cmd == "spawn" {
				c.player.Teleport(s.world.SpawnPixel(sim.PlayerW, sim.PlayerH))
			} else {
				c.player.Heal()
			}
		}
		return fmt.Sprintf("Hecho: %d jugadores", len(who))
	case "traer":
		c := s.find(rest)
		if c == nil {
			return unknown(rest)
		}
		for _, o := range s.clients {
			if o != c {
				o.player.Teleport(c.player.X, c.player.Y)
			}
		}
		return "Todos con " + c.name
	case "expulsar":
		c := s.find(rest)
		if c == nil {
			return unknown(rest)
		}
		s.remove(c)
		return "Expulsado: " + c.name + " (puede volver a entrar)"
	case "reiniciar":
		c := s.find(rest)
		if c == nil {
			return unknown(rest)
		}
		*c.player = *sim.NewPlayer(s.world, c.player.Species)
		return c.name + " empieza de cero"
	case "nivel":
		n, args, ok := lastNumber(args)
		c := s.find(strings.Join(args, " "))
		if !ok || c == nil || n < 1 || n > 99 {
			return "Uso: nivel <nombre> <1 a 99>"
		}
		c.player.SetLevel(n)
		return fmt.Sprintf("%s ahora es de nivel %d", c.name, n)
	case "dar":
		n, args, ok := lastNumber(args)
		if !ok {
			n = 1
		}
		if len(args) < 2 || n < 1 || n > 999 {
			return "Uso: dar <nombre> <cosa> [1 a 999]"
		}
		what := strings.ToLower(args[len(args)-1])
		t, known := gifts[what]
		c := s.find(strings.Join(args[:len(args)-1], " "))
		if !known {
			return "No conozco «" + what + "». Mira «ayuda»"
		}
		if c == nil {
			return unknown(strings.Join(args[:len(args)-1], " "))
		}
		c.player.Blocks[t] += n
		return fmt.Sprintf("%s recibe %d de %s", c.name, n, what)
	case "dificultad":
		d := &s.arena.Difficulty
		switch plain(rest) {
		case "":
			return "Dificultad: " + d.String()
		case "facil":
			*d = sim.Difficulty{Level: -1}
		case "normal":
			*d = sim.Difficulty{}
		case "dificil":
			*d = sim.Difficulty{Level: 1}
		case "auto": // parte de donde estuviera
			d.Auto = true
		default:
			return "Uso: dificultad [facil|normal|dificil|auto]"
		}
		return "Dificultad: " + d.String() + ". Vale para los enemigos que salgan desde ahora"
	case "animal":
		if len(args) < 2 {
			return "Uso: animal <tipo> <nombre>"
		}
		kind, name := sim.CritterByID(plain(args[0])), strings.Join(args[1:], " ")
		c := s.find(name)
		if kind < 0 {
			return "No conozco a ese animal. Mira «ayuda»"
		}
		if c == nil {
			return unknown(name)
		}
		if !s.arena.SummonCritter(kind, c.player) {
			return "No hay sitio junto a " + c.name
		}
		return "¡Ahí va!"
	case "enemigo":
		elite, trait := false, sim.NoTrait
		for len(args) > 2 { // élite y manía, en cualquier orden
			last := plain(args[len(args)-1])
			if t := sim.TraitByID(last); t != sim.NoTrait {
				trait = t
			} else if last == "elite" {
				elite = true
			} else {
				break
			}
			args = args[:len(args)-1]
		}
		level, args, ok := lastNumber(args)
		if !ok {
			level = 1
		}
		if len(args) < 2 || level < 1 || level > 99 {
			return "Uso: enemigo <tipo> <nombre> [nivel] [elite] [manía]"
		}
		kind, known := beasts[strings.ToLower(args[0])]
		c := s.find(strings.Join(args[1:], " "))
		if !known || c == nil {
			return "No conozco a ese enemigo o a ese jugador"
		}
		if !s.arena.Summon(kind, level, elite, trait, c.player) {
			return "No hay sitio junto a " + c.name
		}
		return "¡Ahí va!"
	}
	return "No conozco «" + cmd + "». Escribe «ayuda»"
}

// plain pasa a minúsculas y sin tildes, para no exigirlas.
func plain(s string) string {
	return strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u").Replace(strings.ToLower(s))
}

func unknown(name string) string { return "No está jugando nadie llamado «" + name + "»" }

// find busca a alguien conectado, sin distinguir mayúsculas.
func (s *Server) find(name string) *client {
	for _, c := range s.clients {
		if strings.EqualFold(c.name, name) {
			return c
		}
	}
	return nil
}

// targets es un jugador, o todos si no se dice nombre.
func (s *Server) targets(name string) (out []*client, problem string) {
	if name != "" && !strings.EqualFold(name, "todos") {
		if c := s.find(name); c != nil {
			return []*client{c}, ""
		}
		return nil, unknown(name)
	}
	for _, c := range s.clients {
		out = append(out, c)
	}
	return out, ""
}

// lastNumber separa el número final, si lo hay (los nombres pueden llevar espacios).
func lastNumber(args []string) (n int, rest []string, ok bool) {
	if len(args) == 0 {
		return 0, args, false
	}
	n, err := strconv.Atoi(args[len(args)-1])
	if err != nil {
		return 0, args, false
	}
	return n, args[:len(args)-1], true
}

// newWorld cambia el mundo sin echar a nadie. Los monos conservan su progreso.
func (s *Server) newWorld(args []string) string {
	seed, rest, ok := lastNumber(args)
	if len(rest) != 1 || !strings.EqualFold(rest[0], "nuevo") {
		return "Uso: mundo nuevo [semilla]"
	}
	if !ok {
		seed = rand.Intn(1_000_000)
	}
	if err := s.save(); err != nil {
		return "No se cambia el mundo, porque no se pudo guardar: " + err.Error()
	}
	ext := filepath.Ext(s.path)
	backup := strings.TrimSuffix(s.path, ext) + time.Now().Format("-copia-20060102-150405") + ext
	if err := s.store.Backup(backup); err != nil {
		return "No se cambia el mundo, porque falló la copia: " + err.Error()
	}
	w := world.Generate(WorldW, WorldH, int64(seed))

	s.mu.Lock()
	s.world, s.arena = w, &sim.Arena{World: w, Rng: s.rng, Difficulty: s.arena.Difficulty}
	s.watch()
	x, y := w.SpawnPixel(sim.PlayerW, sim.PlayerH)
	for name, p := range s.saved {
		p.Teleport(x, y)
		s.saved[name] = p
	}
	for _, c := range s.clients {
		c.player.Teleport(x, y)
		s.welcome(c)
	}
	s.mu.Unlock()
	if err := s.save(); err != nil {
		return "Mundo nuevo, pero no se pudo guardar: " + err.Error()
	}
	return fmt.Sprintf("Mundo nuevo con semilla %d. El anterior está en %s", seed, backup)
}
