package server

import "github.com/markorasonja/zagreb-traffic-flow/backend/internal/simulation"

type commandMessage struct {
	Type command `json:"type"`
}

type networkMessage struct {
	Type  string    `json:"type"`
	Roads []roadDTO `json:"roads"`
}

type snapshotMessage struct {
	Type     string       `json:"type"`
	Time     float64      `json:"time"`
	Running  bool         `json:"running"`
	Waiting  int          `json:"waiting"`
	Arrived  int          `json:"arrived"`
	Metrics  metricsDTO   `json:"metrics"`
	Signals  []signalDTO  `json:"signals"`
	Vehicles []vehicleDTO `json:"vehicles"`

	samples []simulation.Sample
}

type historyMessage struct {
	Type    string      `json:"type"`
	Samples []sampleDTO `json:"samples"`
}

type metricsDTO struct {
	AverageSpeed float64 `json:"averageSpeed"`
	Stopped      int     `json:"stopped"`
	RecentTrips  int     `json:"recentTrips"`
	AverageDelay float64 `json:"averageDelay"`
}

type sampleDTO struct {
	Time         float64 `json:"time"`
	AverageSpeed float64 `json:"averageSpeed"`
	Vehicles     int     `json:"vehicles"`
}

type pointDTO struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type roadDTO struct {
	ID     string     `json:"id"`
	Points []pointDTO `json:"points"`
}

type vehicleDTO struct {
	ID       int     `json:"id"`
	RoadID   string  `json:"roadId"`
	Position float64 `json:"position"`
	Speed    float64 `json:"speed"`
	Length   float64 `json:"length"`
}

type signalDTO struct {
	RoadID   string           `json:"roadId"`
	Position float64          `json:"position"`
	Light    simulation.Light `json:"light"`
}

func newNetworkMessage(sim *simulation.Simulation) networkMessage {
	roads := sim.Roads()
	message := networkMessage{Type: "network", Roads: make([]roadDTO, 0, len(roads))}
	for _, r := range roads {
		road := roadDTO{ID: r.ID, Points: make([]pointDTO, 0, len(r.Points))}
		for _, p := range r.Points {
			road.Points = append(road.Points, pointDTO(p))
		}
		message.Roads = append(message.Roads, road)
	}
	return message
}

func newHistoryMessage(samples []simulation.Sample) historyMessage {
	message := historyMessage{Type: "history", Samples: make([]sampleDTO, 0, len(samples))}
	for _, s := range samples {
		message.Samples = append(message.Samples, sampleDTO(s))
	}
	return message
}

func newSnapshotMessage(sim *simulation.Simulation, running bool) snapshotMessage {
	vehicles, signals := sim.Vehicles(), sim.Signals()
	message := snapshotMessage{
		Type:     "snapshot",
		Time:     sim.Time(),
		Running:  running,
		Waiting:  sim.Waiting(),
		Arrived:  sim.Arrived(),
		Metrics:  metricsDTO(sim.Metrics()),
		samples:  sim.Samples(),
		Signals:  make([]signalDTO, 0, len(signals)),
		Vehicles: make([]vehicleDTO, 0, len(vehicles)),
	}
	for _, v := range vehicles {
		message.Vehicles = append(message.Vehicles, vehicleDTO{
			ID:       v.ID,
			RoadID:   v.RoadID,
			Position: v.Position,
			Speed:    v.Speed,
			Length:   v.Length,
		})
	}
	for _, signal := range signals {
		message.Signals = append(message.Signals, signalDTO(signal))
	}
	return message
}
