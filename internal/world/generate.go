package world

import (
	"math"
	"math/rand"
)

// Generate crea la selva: colinas, cuevas y árboles con lianas.
// La misma semilla produce siempre el mismo mundo.
func Generate(w, h int, seed int64) *World {
	wd := New(w, h)
	wd.Seed = seed
	rng := rand.New(rand.NewSource(seed))
	off := rng.Float64() * 10000 // desplaza el ruido según la semilla

	// 1. Terreno y cuevas.
	base := float64(h) * 0.42
	for x := 0; x < w; x++ {
		fx := float64(x) + off
		top := int(base + 14*(noise(fx/45, 1)-0.5)*2 + 4*(noise(fx/13, 2)-0.5)*2)
		wd.Surface[x] = top
		dirt := 5 + int(5*noise(fx/9, 3))
		for y := top; y < h; y++ {
			t := Stone
			switch {
			case y >= h-2:
				t = Bedrock
			case y == top:
				t = Grass
			case y < top+dirt:
				t = Dirt
			}
			// Las cuevas son franjas donde el ruido ronda 0,5; se ensanchan con la profundidad.
			depth := float64(y - top)
			n := 0.65*noise(fx/16, float64(y)/10+50) + 0.35*noise(fx/7, float64(y)/6+90)
			if t != Bedrock && depth > 4 && math.Abs(n-0.5) < math.Min(0.03+depth*0.0006, 0.07) {
				t = Air
			}
			wd.Set(x, y, t)
		}
	}

	// 2. Árboles, sin tapar el punto de aparición.
	for x := 6; x < w-6; x += 7 + rng.Intn(8) {
		if d := x - w/2; d > -8 && d < 8 { // las copas miden hasta 5 de radio
			continue
		}
		wd.tree(rng, x)
	}

	// 3. Lianas que cuelgan del techo de las cuevas.
	for x := 1; x < w-1; x++ {
		for y := wd.Surface[x] + 5; y < h-3; y++ {
			if wd.Solid(x, y-1) && wd.At(x, y) == Air && rng.Float64() < 0.10 {
				wd.vine(x, y, 3+rng.Intn(8))
			}
		}
	}

	// 4. Bananas bajo las copas.
	for i := 0; i < w*h/3; i++ {
		wd.Grow(rng)
	}
	return wd
}

// Grow prueba una casilla al azar: si es el borde inferior de una copa y no hay
// otra banana cerca, crece una (o un coco). El servidor lo llama a menudo para reponerlas.
func (w *World) Grow(rng *rand.Rand) {
	x, y := rng.Intn(w.W), 1+rng.Intn(w.H-1)
	if w.At(x, y-1) == Leaves {
		w.DropFruit(rng, x, y)
	}
}

// DropFruit pone una banana o un coco al azar en esa casilla, si está vacía y no hay otra
// fruta cerca. Dice si la puso.
func (w *World) DropFruit(rng *rand.Rand, x, y int) bool {
	const gap = 4
	if !w.In(x, y) || w.At(x, y) != Air {
		return false
	}
	for dy := -gap; dy <= gap; dy++ {
		for dx := -gap; dx <= gap; dx++ {
			if w.At(x+dx, y+dy).Fruit() {
				return false
			}
		}
	}
	kind := BananaRed
	switch r := rng.Float64(); {
	case r < 0.08:
		kind = BananaGold
	case r < 0.30:
		kind = BananaBlue
	case r < 0.52:
		kind = BananaGreen
	case r < 0.75:
		kind = Coconut
	}
	w.Set(x, y, kind)
	return true
}

// tree planta un árbol: tronco, copa ovalada y lianas en los bordes.
func (w *World) tree(rng *rand.Rand, x int) {
	ground := w.Surface[x]
	height := 9 + rng.Intn(12)
	rx, ry := 3+rng.Intn(3), 2+rng.Intn(2)
	top := ground - height
	for y := top; y < ground; y++ {
		w.Set(x, y, Trunk)
	}
	for dy := -ry; dy <= ry; dy++ {
		for dx := -rx; dx <= rx; dx++ {
			fx, fy := float64(dx)/(float64(rx)+0.5), float64(dy)/(float64(ry)+0.5)
			if fx*fx+fy*fy <= 1 && w.At(x+dx, top+dy) == Air {
				w.Set(x+dx, top+dy, Leaves)
			}
		}
	}
	for _, dx := range []int{-rx + 1, rx - 1} {
		if rng.Float64() < 0.75 {
			y := top
			for w.At(x+dx, y) == Leaves {
				y++
			}
			w.vine(x+dx, y, 4+rng.Intn(height))
		}
	}
}

// vine cuelga una liana hacia abajo hasta su longitud o hasta tocar algo.
func (w *World) vine(x, y, length int) {
	for i := 0; i < length && w.In(x, y+i) && w.At(x, y+i) == Air; i++ {
		w.Set(x, y+i, Vine)
	}
}

// noise es ruido suave en [0,1): interpola valores pseudoaleatorios de una rejilla.
func noise(x, y float64) float64 {
	x0, y0 := math.Floor(x), math.Floor(y)
	sx, sy := smooth(x-x0), smooth(y-y0)
	ix, iy := int64(x0), int64(y0)
	a := lerp(hash(ix, iy), hash(ix+1, iy), sx)
	b := lerp(hash(ix, iy+1), hash(ix+1, iy+1), sx)
	return lerp(a, b, sy)
}

func smooth(t float64) float64     { return t * t * (3 - 2*t) }
func lerp(a, b, t float64) float64 { return a + (b-a)*t }

func hash(x, y int64) float64 {
	h := uint64(x)*0x9E3779B97F4A7C15 ^ uint64(y)*0xC2B2AE3D27D4EB4F
	h ^= h >> 31
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 29
	return float64(h>>11) / (1 << 53)
}
