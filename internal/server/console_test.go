package server

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"monke/internal/sim"
	"monke/internal/world"
)

func TestCommands(t *testing.T) {
	dir := t.TempDir()
	s, err := Start(filepath.Join(dir, "p.db"), 7)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a, _ := s.join("Ana Bel", "gibon", true, func() {})
	b, _ := s.join("Beto", "gorila", false, func() {})
	// El bucle del servidor sigue en marcha: se lee el estado con el candado.
	with := func(f func()) { s.mu.Lock(); defer s.mu.Unlock(); f() }
	run := func(cmd, want string) {
		t.Helper()
		if out := s.Command(cmd); !strings.Contains(out, want) {
			t.Errorf("%q responde %q", cmd, out)
		}
	}
	sx, _ := s.world.SpawnPixel(sim.PlayerW, sim.PlayerH)

	run("ayuda", "spawn")
	run("jugadores", "Beto: Gorila")
	run("volar", "No conozco")
	run("dar ana bel coco 5", "recibe 5")
	run("dar Ana Bel queso", "No conozco")
	run("dar Nadie coco", "No está jugando")
	run("nivel Ana Bel 9", "nivel 9")
	run("nivel Beto mucho", "Uso")
	with(func() {
		if a.player.Blocks[world.Coconut] != 5 || a.player.Level != 9 || a.player.FreeSkillPoints() != 8 {
			t.Errorf("Ana: %+v", a.player.Fighter)
		}
		a.player.X -= 500
		b.player.HP, b.player.Down = 0, true
	})
	run("curar beto", "1 jugadores")
	run("/spawn", "2 jugadores")
	with(func() {
		if math.Abs(a.player.X-sx) > 1 || b.player.Down || b.player.HP != b.player.MaxHP {
			t.Error("spawn o curar no funcionan")
		}
	})
	run("limpiar", "retirados")
	run("enemigo jabali Ana Bel 4 elite", "Ahí va")
	with(func() {
		if e := s.arena.Enemies; len(e) == 0 || !e[0].Elite || e[0].Level != 4 {
			t.Error("no apareció el jabalí")
		}
	})
	run("limpiar", "retirados")
	run("enemigo jabalí Ana Bel 3 ladrón elite", "Ahí va")
	run("enemigo serpiente Ana Bel doble", "Ahí va")
	with(func() {
		e := s.arena.Enemies
		if len(e) < 2 || e[0].Trait != sim.Thief || !e[0].Elite || e[0].Level != 3 || e[1].Trait != sim.Double || e[1].Elite {
			t.Error("no aparecieron con su manía")
		}
	})
	run("animal tucán Ana Bel", "Ahí va")
	run("animal gato Ana Bel", "No conozco")
	run("animal tucan Nadie", "Nadie")
	with(func() {
		if c := s.arena.Critters; len(c) == 0 || c[len(c)-1].Kind != sim.Toucan {
			t.Error("no aparece el tucán")
		}
	})
	run("dificultad", "normal")
	run("dificultad imposible", "Uso")
	run("dificultad Difícil", "difícil")
	run("dificultad auto", "auto (ahora, difícil)")
	run("reiniciar Ana Bel", "de cero")
	with(func() {
		if a.player.Level != 1 || a.player.Blocks[world.Coconut] != 0 {
			t.Error("no reinició")
		}
	})
	run("nivel Beto 4", "nivel 4")
	run("mundo", "Uso")
	run("mundo nuevo 99", "semilla 99")
	with(func() {
		if !s.arena.Difficulty.Auto || s.arena.Difficulty.Level != 1 {
			t.Error("el mundo nuevo pierde la dificultad")
		}
		if s.world.Seed != 99 || s.arena.World != s.world || b.player.Level != 4 || b.player.Stuck(s.world) {
			t.Error("mundo nuevo mal puesto")
		}
	})
	if copies, _ := filepath.Glob(filepath.Join(dir, "p-copia-*.db")); len(copies) != 1 {
		t.Errorf("copias: %v", copies)
	} else if st, err := os.Stat(copies[0]); err != nil || st.Size() == 0 {
		t.Error("copia vacía")
	}
	run("expulsar Beto", "Expulsado")
	run("guardar", "guardada")
}

func TestDifficultyIsSaved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.db")
	open := func() *Server {
		t.Helper()
		s, err := Start(path, 7)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	s.Command("dificultad facil")
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = open()
	if out := s.Command("dificultad"); !strings.Contains(out, "fácil") {
		t.Errorf("al volver: %q", out)
	}
	s.Close()

	// Las partidas de antes no tienen esa tabla.
	st, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`DROP TABLE settings`); err != nil {
		t.Fatal(err)
	}
	st.Close()
	s = open()
	defer s.Close()
	if out := s.Command("dificultad"); !strings.Contains(out, "normal") {
		t.Errorf("partida antigua: %q", out)
	}
}
