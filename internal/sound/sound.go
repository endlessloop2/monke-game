// Package sound genera efectos de respaldo por código. La música y los efectos CC0 están en assets.
package sound

import (
	"math"
	"math/rand"
)

// Rate son las muestras por segundo de lo que se genera (mono, de -1 a 1).
const Rate = 22050

// Effects son los efectos, por nombre.
func Effects() map[string][]float64 {
	return map[string][]float64{
		"jump":    sweep(0.16, 260, 560, 0.25, 0),
		"break":   noise(0.10, 0.35, 0.35),
		"dig":     noise(0.05, 0.22, 0.5),
		"place":   mix(sweep(0.08, 190, 110, 0.4, 0), noise(0.04, 0.2, 0.5)),
		"pick":    join(sweep(0.06, 700, 700, 0.2, 0), sweep(0.09, 1050, 1050, 0.2, 0)),
		"eat":     join(noise(0.07, 0.3, 0.6), silence(0.05), noise(0.07, 0.3, 0.6), silence(0.04), sweep(0.18, 420, 880, 0.22, 0)),
		"slip":    sweep(0.55, 1300, 220, 0.25, 9),
		"swing":   noise(0.09, 0.18, 0.15),
		"blowgun": mix(sweep(0.06, 520, 920, 0.3, 0), noise(0.04, 0.2, 0.6)),
		"hit":     mix(sweep(0.09, 320, 120, 0.4, 0), noise(0.06, 0.25, 0.5)),
		"kill":    mix(sweep(0.18, 480, 110, 0.35, 16), noise(0.1, 0.28, 0.4)),
		"ouch":    sweep(0.22, 520, 180, 0.35, 30),
		"boom":    mix(noise(0.7, 0.8, 0.06), sweep(0.5, 120, 35, 0.6, 0)),
		"crit":    join(sweep(0.05, 900, 1300, 0.4, 0), sweep(0.1, 500, 200, 0.4, 0)),
		"dash":    mix(sweep(0.22, 300, 1100, 0.2, 0), noise(0.22, 0.25, 0.3)),
		"stomp":   mix(sweep(0.35, 95, 38, 0.8, 0), noise(0.25, 0.4, 0.1)),
		"roar":    mix(sweep(0.6, 190, 130, 0.5, 14), noise(0.5, 0.2, 0.12)),
		"coco":    mix(sweep(0.08, 420, 190, 0.5, 0), noise(0.03, 0.3, 0.7)),
		"peanut":  mix(noise(0.16, 0.6, 0.4), sweep(0.1, 260, 90, 0.4, 0)),
		"pine":    mix(noise(0.3, 0.5, 0.15), sweep(0.28, 180, 60, 0.5, 0)),
		"snort":   join(mix(noise(0.16, 0.5, 0.2), sweep(0.16, 150, 80, 0.4, 25)), silence(0.05), mix(noise(0.2, 0.5, 0.2), sweep(0.2, 140, 70, 0.4, 25))),
		"hiss":    noise(0.4, 0.2, 0.9),
		"squeak":  join(sweep(0.06, 2100, 3000, 0.2, 0), silence(0.03), sweep(0.08, 2300, 3300, 0.2, 0)),
		"love":    join(sweep(0.07, 780, 780, 0.2, 0), sweep(0.07, 990, 990, 0.2, 0), sweep(0.16, 1320, 1320, 0.2, 7)),
		"lick":    join(sweep(0.05, 240, 900, 0.3, 0), noise(0.05, 0.25, 0.7)),
		"calm":    join(sweep(0.16, 520, 500, 0.16, 5), sweep(0.3, 390, 380, 0.16, 5)),
		"level":   join(sweep(0.1, 523, 523, 0.25, 0), sweep(0.1, 659, 659, 0.25, 0), sweep(0.1, 784, 784, 0.25, 0), sweep(0.3, 1047, 1047, 0.25, 0)),
		"down":    sweep(0.9, 440, 90, 0.35, 6),
		"revive":  join(sweep(0.09, 440, 660, 0.28, 0), sweep(0.14, 660, 990, 0.28, 0)),
		// «uh uh ah ah»
		"shout": join(sweep(0.13, 300, 430, 0.4, 0), silence(0.05), sweep(0.13, 300, 430, 0.4, 0), silence(0.06),
			sweep(0.16, 620, 900, 0.4, 25), silence(0.04), sweep(0.2, 620, 950, 0.4, 25)),
	}
}

func samples(sec float64) int { return int(sec * Rate) }

func silence(sec float64) []float64 { return make([]float64, samples(sec)) }

// envelope evita chasquidos al empezar y al acabar.
func envelope(i, n int) float64 {
	attack := math.Min(1, float64(i)/(0.004*Rate))
	return attack * math.Pow(1-float64(i)/float64(n), 1.5)
}

// sweep es un tono que va de f0 a f1; wobble lo hace vibrar (Hz).
func sweep(sec, f0, f1, vol, wobble float64) []float64 {
	out := silence(sec)
	phase := 0.0
	for i := range out {
		t := float64(i) / float64(len(out))
		f := f0 + (f1-f0)*t
		if wobble > 0 {
			f *= 1 + 0.12*math.Sin(2*math.Pi*wobble*float64(i)/Rate)
		}
		phase += 2 * math.Pi * f / Rate
		out[i] = vol * envelope(i, len(out)) * (math.Sin(phase) + 0.25*math.Sin(2*phase)) / 1.25
	}
	return out
}

// noise es ruido; bright (0 a 1) deja pasar más o menos agudos.
func noise(sec, vol, bright float64) []float64 {
	out := silence(sec)
	rng := rand.New(rand.NewSource(int64(sec * 1000)))
	low := 0.0
	gain := 1 / math.Sqrt(bright)
	for i := range out {
		low += (rng.Float64()*2 - 1 - low) * bright
		out[i] = math.Max(-1, math.Min(1, vol*gain*low*envelope(i, len(out))))
	}
	return out
}

func join(parts ...[]float64) (out []float64) {
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func mix(a, b []float64) []float64 {
	if len(b) > len(a) {
		a, b = b, a
	}
	out := append([]float64(nil), a...)
	for i, v := range b {
		out[i] = math.Max(-1, math.Min(1, out[i]+v))
	}
	return out
}

// PCM convierte a estéreo de 16 bits y 44100 Hz, que es lo que espera Ebitengine.
func PCM(s []float64) []byte {
	out := make([]byte, 0, len(s)*8)
	for i, v := range s {
		next := v
		if i+1 < len(s) {
			next = s[i+1]
		}
		for _, x := range [2]float64{v, (v + next) / 2} {
			n := int16(x * 32000)
			out = append(out, byte(n), byte(n>>8), byte(n), byte(n>>8))
		}
	}
	return out
}
