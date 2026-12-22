package world

import (
	"errors"
	"math"
)

// World es el mapa. Las coordenadas son casillas: x a la derecha, y hacia abajo.
type World struct {
	W, H    int
	Seed    int64
	Surface []int // altura original del suelo en cada columna (para el fondo)
	tiles   []Tile

	// OnChange, si existe, se llama con cada bloque que cambia (lo usa el servidor).
	OnChange func(x, y int, t Tile)
}

// Dump es el mundo listo para guardar o enviar.
type Dump struct {
	W, H    int
	Seed    int64
	Surface []int
	Tiles   []byte
}

// Dump copia el mundo.
func (w *World) Dump() Dump {
	d := Dump{W: w.W, H: w.H, Seed: w.Seed, Surface: append([]int(nil), w.Surface...), Tiles: make([]byte, len(w.tiles))}
	for i, t := range w.tiles {
		d.Tiles[i] = byte(t)
	}
	return d
}

// FromDump reconstruye el mundo, comprobando que los datos cuadren.
func FromDump(d Dump) (*World, error) {
	if d.W <= 0 || d.H <= 0 || len(d.Surface) != d.W || len(d.Tiles) != d.W*d.H {
		return nil, errors.New("mundo dañado: los tamaños no cuadran")
	}
	w := New(d.W, d.H)
	w.Seed = d.Seed
	copy(w.Surface, d.Surface)
	for i, b := range d.Tiles {
		if Tile(b) >= NumTiles {
			return nil, errors.New("mundo dañado: bloque desconocido")
		}
		w.tiles[i] = Tile(b)
	}
	return w, nil
}

// New crea un mapa vacío.
func New(w, h int) *World {
	return &World{W: w, H: h, Surface: make([]int, w), tiles: make([]Tile, w*h)}
}

// In indica si la casilla está dentro del mapa.
func (w *World) In(x, y int) bool { return x >= 0 && y >= 0 && x < w.W && y < w.H }

// At devuelve el bloque. Fuera del mapa hay roca irrompible, salvo por arriba, que es cielo.
func (w *World) At(x, y int) Tile {
	if w.In(x, y) {
		return w.tiles[y*w.W+x]
	}
	if y < 0 && x >= 0 && x < w.W {
		return Air
	}
	return Bedrock
}

// Set cambia un bloque; fuera del mapa no hace nada.
func (w *World) Set(x, y int, t Tile) {
	if w.In(x, y) {
		w.tiles[y*w.W+x] = t
		if w.OnChange != nil {
			w.OnChange(x, y, t)
		}
	}
}

// Solid indica si el bloque impide el paso.
func (w *World) Solid(x, y int) bool { return infos[w.At(x, y)].Solid }

// Climbable indica si se puede trepar por el bloque.
func (w *World) Climbable(x, y int) bool { return infos[w.At(x, y)].Climbable }

// Platform indica si se puede estar de pie encima, aunque se atraviese desde abajo:
// es el extremo superior de cualquier cosa trepable (copas, troncos, lianas).
func (w *World) Platform(x, y int) bool {
	return w.Climbable(x, y) && !w.Climbable(x, y-1)
}

// Spawn devuelve la columna central y la primera casilla libre sobre su suelo.
func (w *World) Spawn() (x, y int) {
	x = w.W / 2
	for y = 0; y < w.H && !w.Solid(x, y); y++ {
	}
	return x, y - 1
}

// SpawnPixel es dónde poner la esquina de una caja de ese tamaño para que aparezca de pie.
func (w *World) SpawnPixel(width, height float64) (x, y float64) {
	tx, ty := w.Spawn()
	return float64(tx*Size) + (Size-width)/2, float64((ty+1)*Size) - height
}

// Clear indica si no hay bloques sólidos en la línea entre dos puntos, en píxeles.
func (w *World) Clear(x0, y0, x1, y1 float64) bool {
	n := int(math.Hypot(x1-x0, y1-y0)/3) + 1
	for i := 0; i <= n; i++ {
		t := float64(i) / float64(n)
		if w.Solid(ToTile(x0+(x1-x0)*t), ToTile(y0+(y1-y0)*t)) {
			return false
		}
	}
	return true
}

// ToTile convierte píxeles en casilla (correcto también con negativos).
func ToTile(px float64) int { return int(math.Floor(px / Size)) }
