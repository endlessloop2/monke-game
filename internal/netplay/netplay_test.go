package netplay

import (
	"math"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"monke/internal/server"
	"monke/internal/sim"
	"monke/internal/world"
)

func host(t *testing.T, path string) (string, func()) {
	t.Helper()
	s, err := server.Start(path, 7)
	if err != nil {
		t.Fatal(err)
	}
	h := httptest.NewServer(s)
	return "ws" + strings.TrimPrefix(h.URL, "http"), func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
		h.CloseClientConnections()
		h.Close()
	}
}

// play mueve a todos en tiempo real hasta que se cumpla la condición.
func play(t *testing.T, what string, in sim.Input, until func() bool, cs ...*Client) {
	t.Helper()
	tick := time.NewTicker(time.Second / sim.TickRate)
	defer tick.Stop()
	for i := 0; i < 5*sim.TickRate; i++ {
		<-tick.C
		for j, c := range cs {
			if j == 0 {
				c.Tick(in)
			} else {
				c.Tick(sim.Input{})
			}
		}
		if until() {
			return
		}
	}
	t.Fatalf("no ocurrió: %s", what)
}

func TestTwoMonkeysShareAWorldThatIsSaved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.db")
	base, stop := host(t, path)
	a, b := Dial(base, "Ana", "gibon"), Dial(base, "Beto", "gibon")
	play(t, "verse", sim.Input{}, func() bool { return len(a.Others) == 1 && len(b.Others) == 1 }, a, b)
	if b.Others[0].Name != "Ana" {
		t.Fatalf("ve a %q", b.Others[0].Name)
	}

	// Ana corre; la predicción no debe dar tirones y Beto la ve moverse.
	worst, x0 := 0.0, a.Me.X
	n := 0
	play(t, "correr", sim.Input{Right: true}, func() bool {
		worst = math.Max(worst, math.Hypot(a.ErrX, a.ErrY))
		n++
		return n > 40
	}, a, b)
	n = 0
	play(t, "parar", sim.Input{}, func() bool { n++; return n > 40 }, a, b)
	if worst > 1 {
		t.Errorf("corrección de %.1f px sin motivo", worst)
	}
	if a.Me.X < x0+20 || math.Abs(b.Others[0].X-a.Me.X) > 0.2 {
		t.Errorf("posiciones: Ana %v, vista por Beto %v", a.Me.X, b.Others[0].X)
	}

	// Ana rompe el suelo y Beto lo ve.
	cx, _ := a.Me.Center()
	x, y := world.ToTile(cx)+1, world.ToTile(a.Me.Y+sim.PlayerH+1)
	for !a.World.Solid(x, y) {
		y++
	}
	play(t, "romper", sim.Input{Break: true, TargetX: x, TargetY: y},
		func() bool { return b.World.At(x, y) == world.Air && a.Me.Blocks[world.Dirt] == 1 }, a, b)

	// El mismo nombre no puede entrar dos veces.
	dup := Dial(base, "ana", "gibon")
	play(t, "rechazar duplicado", sim.Input{}, func() bool { return strings.Contains(dup.Reason, "ya hay un mono con ese nombre") }, dup)
	dup.Close()

	ax := a.Me.X
	a.Close()
	b.Close()
	stop()

	// Al reabrir sigue todo igual.
	base, stop = host(t, path)
	defer stop()
	a = Dial(base, "Ana", "gibon")
	defer a.Close()
	play(t, "volver a entrar", sim.Input{}, func() bool { return a.Online }, a)
	if a.World.At(x, y) != world.Air || a.Me.Blocks[world.Dirt] != 1 || math.Abs(a.Me.X-ax) > 1 {
		t.Errorf("no se guardó bien: %v, %d tierra, x=%v (antes %v)",
			a.World.At(x, y), a.Me.Blocks[world.Dirt], a.Me.X, ax)
	}
}

func TestReconnects(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.db")
	s, err := server.Start(path, 7)
	if err != nil {
		t.Fatal(err)
	}
	h := httptest.NewServer(s)
	c := Dial("ws"+strings.TrimPrefix(h.URL, "http"), "Ana", "gibon")
	defer c.Close()
	play(t, "entrar", sim.Input{}, func() bool { return c.Online }, c)
	h.CloseClientConnections()
	// Las conexiones WebSocket ya no son de httptest: se cortan cerrando la partida.
	s.Close()
	play(t, "enterarse del corte", sim.Input{}, func() bool { return !c.Online }, c)
	s2, err := server.Start(path, 7)
	if err != nil {
		t.Fatal(err)
	}
	h.Config.Handler = s2
	play(t, "volver solo", sim.Input{}, func() bool { return c.Online }, c)
	s2.Close()
	h.Close()
}

func TestGivesUpWhenNameIsTaken(t *testing.T) {
	old := refusalWait
	refusalWait = 20 * time.Millisecond
	defer func() { refusalWait = old }()
	base, stop := host(t, filepath.Join(t.TempDir(), "p.db"))
	defer stop()
	a := Dial(base, "Ana", "gibon")
	defer a.Close()
	play(t, "entrar", sim.Input{}, func() bool { return a.Online }, a)
	done := make(chan struct{})
	b := &Client{events: make(chan event, 256)}
	go func() { b.run(t.Context(), base+"/ws?name=Ana"); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Error("sigue insistiendo")
	}
}
