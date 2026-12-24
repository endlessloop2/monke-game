// Package netplay es el lado del cliente de la red: envía tus entradas, adelanta
// tu mono sin esperar al servidor y corrige cuando llega la versión oficial.
package netplay

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/url"
	"strings"
	"time"

	"github.com/coder/websocket"

	"monke/internal/proto"
	"monke/internal/sim"
	"monke/internal/world"
)

const (
	sendEvery  = 2   // ticks por mensaje
	maxPending = 180 // sin respuesta tanto tiempo, el mono espera
)

// Change es un bloque que ha cambiado.
type Change struct {
	X, Y     int
	Old, New world.Tile
}

// Tras maxRefusals rechazos seguidos (unos 30 s) deja de intentarlo.
const maxRefusals = 7

var refusalWait = 5 * time.Second

type event struct {
	msg *proto.ServerMsg
	out chan []byte // conexión nueva
	err error       // conexión perdida
}

// Client se usa desde un solo hilo: llama a Tick 60 veces por segundo.
type Client struct {
	World  *world.World // nil hasta entrar
	Me     *sim.Player
	ID     int
	Name   string
	Others []proto.View

	Enemies  []proto.EnemyView
	Shots    []proto.ShotView
	Critters []proto.CritterView

	// Lo ocurrido desde el Tick anterior, para efectos y sonidos.
	Events  []sim.Event
	Changes []Change

	Admin   bool     // puede dar órdenes
	Console []string // respuestas, línea a línea

	Online bool
	Reason string // por qué no hay conexión

	// ErrX, ErrY es la última corrección, para disimularla al dibujar.
	ErrX, ErrY float64

	events  chan event
	out     chan []byte
	seq     int
	pending []sim.Input // enviadas o por enviar, aún sin confirmar
	unsent  int
	cancel  context.CancelFunc
}

// Dial empieza a conectar en segundo plano y lo reintenta si se corta.
// base es, por ejemplo, ws://127.0.0.1:8080
func Dial(base, name, species string) *Client {
	ctx, cancel := context.WithCancel(context.Background())
	c := &Client{Name: name, events: make(chan event, 256), cancel: cancel}
	go c.run(ctx, base+"/ws?name="+url.QueryEscape(name)+"&species="+url.QueryEscape(species))
	return c
}

// Command envía una orden de consola.
func (c *Client) Command(s string) {
	b, err := json.Marshal(proto.ClientMsg{Command: s})
	if err != nil || !c.Online {
		return
	}
	select {
	case c.out <- b:
	default:
	}
}

func (c *Client) Close() { c.cancel() }

func (c *Client) run(ctx context.Context, addr string) {
	emit := func(e event) {
		select {
		case c.events <- e:
		case <-ctx.Done():
		}
	}
	refusals := 0
	for ctx.Err() == nil {
		err := session(ctx, addr, emit)
		var no refused
		wait := 2 * time.Second
		if errors.As(err, &no) {
			// Puede ser nuestra propia conexión anterior, que aún no ha caducado:
			// se insiste un rato y luego se deja de molestar.
			wait = refusalWait
			if refusals++; refusals >= maxRefusals {
				emit(event{err: err})
				return
			}
		} else {
			refusals = 0
			log.Print("conexión: ", err) // el detalle técnico, a la consola
			err = errors.New("sin conexión con el servidor")
		}
		emit(event{err: err})
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
}

// refused es un rechazo explicado por el servidor.
type refused string

func (r refused) Error() string { return string(r) }

func session(ctx context.Context, addr string, emit func(event)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	dctx, done := context.WithTimeout(ctx, 10*time.Second)
	conn, _, err := websocket.Dial(dctx, addr, nil)
	done()
	if err != nil {
		return err
	}
	defer conn.CloseNow()
	conn.SetReadLimit(4 << 20)

	out := make(chan []byte, 120)
	go func() {
		defer cancel()
		for {
			select {
			case <-ctx.Done():
				return
			case b := <-out:
				if conn.Write(ctx, websocket.MessageText, b) != nil {
					return
				}
			}
		}
	}()
	emit(event{out: out})
	for {
		_, b, err := conn.Read(ctx)
		if err != nil {
			return err
		}
		m := new(proto.ServerMsg)
		if err := json.Unmarshal(b, m); err != nil {
			return err
		}
		if m.Refused != "" {
			return refused(m.Refused)
		}
		emit(event{msg: m})
	}
}

// Tick aplica lo que haya llegado y avanza tu mono con esta entrada.
func (c *Client) Tick(in sim.Input) {
	c.ErrX, c.ErrY = 0, 0
	c.Events, c.Changes = nil, nil
	for more := true; more; {
		select {
		case e := <-c.events:
			c.handle(e)
		default:
			more = false
		}
	}
	if !c.Online || c.Me == nil || len(c.pending) >= maxPending {
		return
	}
	c.seq++
	c.pending = append(c.pending, in)
	c.unsent++
	c.Me.Move(c.World, in)
	if c.unsent >= sendEvery {
		b, err := json.Marshal(proto.ClientMsg{Seq: c.seq, Inputs: c.pending[len(c.pending)-c.unsent:]})
		if err != nil {
			return
		}
		select {
		case c.out <- b:
			c.unsent = 0
		default: // la red va atascada: se enviará junto en el próximo intento
		}
	}
}

func (c *Client) handle(e event) {
	switch {
	case e.err != nil:
		c.Online, c.Reason, c.Others = false, e.err.Error(), nil
	case e.out != nil:
		c.out, c.seq, c.pending, c.unsent = e.out, 0, nil, 0
		c.Me = nil
	case e.msg.Welcome != nil:
		w, err := world.FromDump(e.msg.Welcome.World)
		if err != nil {
			c.Reason = err.Error()
			return
		}
		c.World, c.ID, c.Admin = w, e.msg.Welcome.ID, e.msg.Welcome.Admin
	case e.msg.Console != "":
		c.Console = append(c.Console, strings.Split(e.msg.Console, "\n")...)
	case e.msg.Snap != nil && c.World != nil:
		c.reconcile(e.msg.Snap)
	}
}

// reconcile parte del estado oficial y repite las entradas que aún no conocía.
func (c *Client) reconcile(s *proto.Snap) {
	for _, t := range s.Tiles {
		if t.T < world.NumTiles {
			c.Changes = append(c.Changes, Change{t.X, t.Y, c.World.At(t.X, t.Y), t.T})
			c.World.Set(t.X, t.Y, t.T)
		}
	}
	c.Others, c.Enemies, c.Shots, c.Critters = s.Others, s.Enemies, s.Shots, s.Critters
	c.Events = append(c.Events, s.Events...)
	me := s.You
	me.Refresh()
	if n := len(c.pending) - (c.seq - s.Ack); n > 0 {
		c.pending = c.pending[min(n, len(c.pending)):]
	}
	for _, in := range c.pending {
		me.Move(c.World, in)
	}
	if c.Me != nil {
		c.ErrX += c.Me.X - me.X
		c.ErrY += c.Me.Y - me.Y
	}
	c.Me, c.Online = &me, true
}
