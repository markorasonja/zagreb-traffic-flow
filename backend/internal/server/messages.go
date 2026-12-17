package server

import (
	"encoding/binary"
	"encoding/json"
	"math"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/traffic"
)

// Binary messages start with one of these bytes.
const (
	frameMessage = 1
	flowMessage  = 2
)

// rectangle is the visible part of the map in metres.
type rectangle struct {
	MinX float32 `json:"minX"`
	MinY float32 `json:"minY"`
	MaxX float32 `json:"maxX"`
	MaxY float32 `json:"maxY"`
	// Detail is set when lights and pedestrians are visible.
	Detail bool `json:"detail"`
}

type command struct {
	Type     string            `json:"type"`
	View     rectangle         `json:"view"`
	Running  bool              `json:"running"`
	Rate     float64           `json:"rate"`
	Settings *traffic.Settings `json:"settings"`
	Bridge   int               `json:"bridge"`
	Closed   bool              `json:"closed"`
	X        float32           `json:"x"`
	Y        float32           `json:"y"`
	Crash    bool              `json:"crash"`
	Hour     float64           `json:"hour"`
	Seed     uint64            `json:"seed"`
}

type stateMessage struct {
	Type       string           `json:"type"`
	Generation int              `json:"generation"`
	Time       float64          `json:"time"`
	Running    bool             `json:"running"`
	Rate       float64          `json:"rate"`
	Measured   float64          `json:"measured"`
	ReadyAt    float64          `json:"readyAt"`
	StartedAt  float64          `json:"startedAt"`
	Settings   traffic.Settings `json:"settings"`
	Closed     []int            `json:"closed"`
	Trams      int              `json:"trams"`
	Buses      int              `json:"buses"`
	Totals     traffic.Totals   `json:"totals"`
	// Samples continue from the index First.
	First   int              `json:"first"`
	Samples []traffic.Sample `json:"samples"`
	Twin    *twinMessage     `json:"twin"`
}

type twinMessage struct {
	Start   float64          `json:"start"`
	Totals  traffic.Totals   `json:"totals"`
	First   int              `json:"first"`
	Samples []traffic.Sample `json:"samples"`
}

func (s *session) stateFor(c *client) message {
	if c.generation != s.generation {
		c.generation, c.samples, c.twinSamples = s.generation, 0, 0
	}
	trams, buses := s.engine.Transit()
	samples := s.engine.Samples()
	m := stateMessage{
		Type: "state", Generation: s.generation, Time: s.engine.Time(), Running: s.running, Rate: s.rate,
		Measured: s.measured, ReadyAt: s.readyAt, StartedAt: s.startedAt, Settings: s.settings,
		Closed: append([]int{}, s.closed...), Trams: trams, Buses: buses, Totals: s.engine.Totals(),
		First: c.samples, Samples: samples[c.samples:],
	}
	c.samples = len(samples)
	if s.twin == nil {
		c.twinSamples = 0
	} else {
		twin := s.twin.Samples()
		m.Twin = &twinMessage{Start: s.twinStart, Totals: s.twin.Totals(), First: c.twinSamples, Samples: twin[c.twinSamples:]}
		c.twinSamples = len(twin)
	}
	data, err := json.Marshal(m)
	if err != nil {
		panic(err)
	}
	return message{data: data}
}

// encodeFrame writes everything that moves inside the view.
func encodeFrame(e *traffic.Engine, view rectangle) []byte {
	const header = 48
	order := binary.LittleEndian
	data := make([]byte, header, 64*1024)
	data[0] = frameMessage
	order.PutUint64(data[8:], math.Float64bits(e.Time()))
	for i, v := range [4]float32{view.MinX, view.MinY, view.MaxX, view.MaxY} {
		order.PutUint32(data[16+4*i:], math.Float32bits(v))
	}
	width, height := max(view.MaxX-view.MinX, 1), max(view.MaxY-view.MinY, 1)
	position := func(x, y float32) {
		data = order.AppendUint16(data, uint16((x-view.MinX)/width*math.MaxUint16))
		data = order.AppendUint16(data, uint16((y-view.MinY)/height*math.MaxUint16))
	}
	angle := func(a float32) uint8 {
		return uint8(int(math.Round(float64(a)/(2*math.Pi)*256)) & 255)
	}

	count := uint32(0)
	e.Views(view.MinX, view.MinY, view.MaxX, view.MaxY, func(v traffic.View) {
		count++
		data = order.AppendUint32(data, v.ID)
		position(v.X, v.Y)
		state := uint8(v.Kind) | v.Trouble<<4
		if v.Braking {
			state |= 8
		}
		data = append(data, angle(v.Angle), state, uint8(v.Length*4), uint8(v.Line))
	})
	order.PutUint32(data[32:], count)

	if view.Detail {
		count = 0
		e.Lights(view.MinX, view.MinY, view.MaxX, view.MaxY, func(l traffic.Light) {
			count++
			position(l.X, l.Y)
			data = append(data, l.State, 0)
		})
		order.PutUint32(data[36:], count)
		count = 0
		e.Walkers(view.MinX, view.MinY, view.MaxX, view.MaxY, func(w traffic.Walker) {
			count++
			position(w.X, w.Y)
			data = append(data, angle(w.Angle), uint8(w.Progress*255), uint8(min(w.Width*4, 255)), uint8(w.Seed))
		})
		order.PutUint32(data[40:], count)
	}

	incidents := e.Incidents()
	order.PutUint32(data[44:], uint32(len(incidents)))
	for _, i := range incidents {
		data = order.AppendUint32(data, i.ID)
		data = order.AppendUint16(data, uint16(int16(i.X*2)))
		data = order.AppendUint16(data, uint16(int16(i.Y*2)))
		kind := uint16(0)
		if i.Crash {
			kind = 1
		}
		data = order.AppendUint16(data, kind)
		data = order.AppendUint16(data, uint16(max(i.End-e.Time(), 0)/60))
	}
	return data
}

// encodeFlow writes the state of every road, also without the changes when they are compared.
func encodeFlow(e, twin *traffic.Engine, edges int) []byte {
	const header = 8
	size := edges
	if twin != nil {
		size *= 2
	}
	data := make([]byte, header+size)
	data[0] = flowMessage
	binary.LittleEndian.PutUint32(data[4:], uint32(edges))
	e.Flow(data[header : header+edges])
	if twin != nil {
		data[1] = 1
		twin.Flow(data[header+edges:])
	}
	return data
}
