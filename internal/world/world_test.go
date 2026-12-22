package world

import (
	"slices"
	"testing"
)

func TestGenerateIsDeterministic(t *testing.T) {
	a, b, c := Generate(400, 200, 7), Generate(400, 200, 7), Generate(400, 200, 8)
	if !slices.Equal(a.tiles, b.tiles) {
		t.Error("la misma semilla dio mundos distintos")
	}
	if slices.Equal(a.tiles, c.tiles) {
		t.Error("semillas distintas dieron el mismo mundo")
	}
}

func TestGeneratedWorldsArePlayable(t *testing.T) {
	for seed := int64(0); seed < 100; seed++ {
		w := Generate(400, 200, seed)
		x, y := w.Spawn()
		if w.At(x, y) != Air || w.At(x, y-1) != Air || !w.Solid(x, y+1) {
			t.Fatalf("semilla %d: mala aparición en %d,%d", seed, x, y)
		}
		var n [NumTiles]int
		caves := 0
		for y := 0; y < w.H; y++ {
			for x := 0; x < w.W; x++ {
				n[w.At(x, y)]++
				if y > w.Surface[x] && !w.Solid(x, y) {
					caves++
				}
			}
		}
		for id := Grass; id < NumTiles; id++ {
			if id == BananaGold || id == Peel {
				continue // una es rara y la otra solo aparece al comer
			}
			if n[id] == 0 {
				t.Errorf("semilla %d: no hay %s", seed, id.Info().ID)
			}
		}
		if under := w.W * w.H / 2; caves < under/50 || caves > under/2 {
			t.Errorf("semilla %d: %d casillas de cueva", seed, caves)
		}
	}
}

func TestDumpRoundTrip(t *testing.T) {
	w := Generate(100, 80, 3)
	d := w.Dump()
	got, err := FromDump(d)
	if err != nil || !slices.Equal(got.tiles, w.tiles) || !slices.Equal(got.Surface, w.Surface) {
		t.Fatalf("no se recupera igual: %v", err)
	}
	d.Tiles[0] = 200
	if _, err := FromDump(d); err == nil {
		t.Error("aceptó un bloque desconocido")
	}
}

func TestLoadRejectsBadData(t *testing.T) {
	for _, s := range []string{`{`, `[]`, `[{"id":"queso"}]`, `[{"id":"dirt","drops":"queso"}]`} {
		if _, err := load([]byte(s)); err == nil {
			t.Errorf("se aceptó %s", s)
		}
	}
}
