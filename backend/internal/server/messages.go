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
	Vehicles []vehicleDTO `json:"vehicles"`
}

type pointDTO struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type roadDTO struct {
	ID    string   `json:"id"`
	Start pointDTO `json:"start"`
	End   pointDTO `json:"end"`
}

type vehicleDTO struct {
	ID       int     `json:"id"`
	RoadID   string  `json:"roadId"`
	Position float64 `json:"position"`
}

func newNetworkMessage(sim *simulation.Simulation) networkMessage {
	roads := sim.Roads()
	message := networkMessage{Type: "network", Roads: make([]roadDTO, 0, len(roads))}
	for _, r := range roads {
		message.Roads = append(message.Roads, roadDTO{
			ID:    r.ID,
			Start: pointDTO(r.Start),
			End:   pointDTO(r.End),
		})
	}
	return message
}

func newSnapshotMessage(sim *simulation.Simulation, running bool) snapshotMessage {
	vehicles := sim.Vehicles()
	message := snapshotMessage{
		Type:     "snapshot",
		Time:     sim.Time(),
		Running:  running,
		Vehicles: make([]vehicleDTO, 0, len(vehicles)),
	}
	for _, v := range vehicles {
		message.Vehicles = append(message.Vehicles, vehicleDTO{
			ID:       v.ID,
			RoadID:   v.RoadID,
			Position: v.Position,
		})
	}
	return message
}
