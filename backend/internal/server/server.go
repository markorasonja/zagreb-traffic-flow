package server

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/city"
	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/experiment"
)

type message struct {
	data   []byte
	binary bool
}

// client holds what one browser sees. Only the session changes it.
type client struct {
	messages    chan message
	view        rectangle
	moved       bool
	generation  int
	samples     int
	twinSamples int
	frameTime   float64
	lastFrame   time.Time
	pause       time.Duration
	tooSlow     context.CancelFunc
}

// send never waits. Clients that fall behind are disconnected and can connect again.
func (c *client) send(m message) {
	select {
	case c.messages <- m:
	default:
		c.tooSlow()
	}
}

type cityMessage struct {
	Bridges   []bridgeMessage     `json:"bridges"`
	Entrances []entranceMessage   `json:"entrances"`
	Lines     []string            `json:"lines"`
	People    float64             `json:"people"`
	Trips     float64             `json:"trips"`
	Results   *experiment.Results `json:"results"`
}

type bridgeMessage struct {
	Name string  `json:"name"`
	X    float32 `json:"x"`
	Y    float32 `json:"y"`
}

type entranceMessage struct {
	Name    string  `json:"name"`
	X       float32 `json:"x"`
	Y       float32 `json:"y"`
	Daily   float32 `json:"daily"`
	Counted bool    `json:"counted"`
}

// NewHandler starts a simulation at the given hour and returns its HTTP handler.
func NewHandler(ctx context.Context, c *city.City, hour float64) (http.Handler, error) {
	results, err := experiment.Saved()
	if err != nil {
		return nil, err
	}
	s := newSession(c, hour)
	inside, entering := s.engine.DailyTrips()
	info := cityMessage{Results: results, Trips: inside + entering}
	for _, b := range c.Bridges {
		info.Bridges = append(info.Bridges, bridgeMessage{b.Name, b.Center.X, b.Center.Y})
	}
	for _, e := range c.Entrances {
		p := c.Edges[e.In].Points[0]
		info.Entrances = append(info.Entrances, entranceMessage{e.Name, p.X, p.Y, e.Daily, e.Counted})
	}
	for _, l := range c.Lines {
		info.Lines = append(info.Lines, l.Name)
	}
	for _, z := range c.Zones {
		info.People += float64(z.People)
	}
	go s.run(ctx)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/city", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(info)
	})
	mux.HandleFunc("GET /ws", func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		serve(r.Context(), conn, s)
	})
	return mux, nil
}

func serve(ctx context.Context, conn *websocket.Conn, s *session) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	c := &client{messages: make(chan message, 64), tooSlow: cancel}
	s.join <- c
	defer func() { s.leave <- c }()

	go func() {
		defer cancel()
		for {
			var m command
			if err := wsjson.Read(ctx, conn, &m); err != nil {
				return
			}
			select {
			case s.commands <- clientCommand{c, m}:
			case <-ctx.Done():
				return
			}
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case m := <-c.messages:
			kind := websocket.MessageText
			if m.binary {
				kind = websocket.MessageBinary
			}
			if err := conn.Write(ctx, kind, m.data); err != nil {
				return
			}
		}
	}
}
