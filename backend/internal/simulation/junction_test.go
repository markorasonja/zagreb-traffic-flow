package simulation

import (
	"os"
	"testing"

	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/network"
	"github.com/markorasonja/zagreb-traffic-flow/backend/internal/osm"
)

// crossroads has two-way arms in four directions. Road "Xi" leads in from arm X
// and "Xo" leads out. Arms are connected outside so that no road ends.
func crossroads() []network.Road {
	arms := []struct {
		name string
		x, y float64
	}{{"E", 1, 0}, {"N", 0, 1}, {"W", -1, 0}, {"S", 0, -1}}

	var roads []network.Road
	for i, arm := range arms {
		far := network.Point{X: arm.x * 200, Y: arm.y * 200}
		node := network.NodeID(i + 1)
		roads = append(roads,
			network.Road{ID: arm.name + "i", From: node, To: 0, Points: []network.Point{far, {}}, SpeedLimit: 14},
			network.Road{ID: arm.name + "o", From: 0, To: node, Points: []network.Point{{}, far}, SpeedLimit: 14},
		)
	}
	return roads
}

func newCrossroads(t *testing.T, roads []network.Road) *Simulation {
	t.Helper()
	s, err := New(roads, nil, Demand{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (s *Simulation) testTurn(from, to string) turn {
	return turn{s.roadIndex[from], s.roadIndex[to]}
}

func (s *Simulation) addTrip(id int, position, speed float64, from, to string) {
	t := s.testTurn(from, to)
	v := testVehicle(id, position, speed)
	v.RoadID = from
	s.vehicles = append(s.vehicles, vehicleState{Vehicle: v, road: t.from, route: []int{t.to}, trip: true, end: 150})
	s.sortVehicles()
}

func (s *Simulation) checkCrossings(t *testing.T) {
	t.Helper()
	for _, crossing := range s.crossing {
		for i, a := range crossing {
			for _, b := range crossing[i+1:] {
				if a.id != b.id && s.conflict(a.turn, b.turn) {
					t.Fatalf("%.1f s: vehicles %d and %d cross in conflict", s.Time(), a.id, b.id)
				}
			}
		}
	}
	for i := range s.vehicles {
		v := &s.vehicles[i]
		r := &s.roads[v.road]
		if r.junction && len(v.route) > 0 && v.Position > r.stopLine+0.5 && !v.hasPermit(turn{v.road, v.route[0]}) {
			t.Fatalf("%.1f s: vehicle %d passed the stop line without a permit", s.Time(), v.ID)
		}
	}
}

func TestConflict(t *testing.T) {
	s := newCrossroads(t, crossroads())
	tests := map[string]struct {
		a, b [2]string
		want bool
	}{
		"opposite straight":        {[2]string{"Ei", "Wo"}, [2]string{"Wi", "Eo"}, false},
		"crossing straight":        {[2]string{"Ei", "Wo"}, [2]string{"Si", "No"}, true},
		"left across oncoming":     {[2]string{"Ei", "So"}, [2]string{"Wi", "Eo"}, true},
		"opposite left turns":      {[2]string{"Ei", "So"}, [2]string{"Wi", "No"}, false},
		"merge":                    {[2]string{"Ei", "So"}, [2]string{"Ni", "So"}, true},
		"right turn and straight":  {[2]string{"Ei", "No"}, [2]string{"Wi", "Eo"}, false},
		"right turns":              {[2]string{"Ei", "No"}, [2]string{"Ni", "Wo"}, false},
		"same road":                {[2]string{"Ei", "No"}, [2]string{"Ei", "So"}, false},
		"left across left":         {[2]string{"Ei", "So"}, [2]string{"Si", "Wo"}, true},
		"right turn before a left": {[2]string{"Si", "Eo"}, [2]string{"Ei", "So"}, false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			a, b := s.testTurn(tt.a[0], tt.a[1]), s.testTurn(tt.b[0], tt.b[1])
			if got, reverse := s.conflict(a, b), s.conflict(b, a); got != tt.want || reverse != tt.want {
				t.Errorf("conflict = %v and %v, want %v", got, reverse, tt.want)
			}
		})
	}
}

func TestGoesFirst(t *testing.T) {
	roads := crossroads()
	for i := range roads {
		if roads[i].ID == "Ni" {
			roads[i].Priority = 1
		}
	}
	s := newCrossroads(t, roads)
	tests := map[string]struct {
		a, b         [2]string
		waitA, waitB int
		want         bool
	}{
		"vehicle from the right":   {[2]string{"Si", "No"}, [2]string{"Wi", "Eo"}, 0, 0, true},
		"oncoming before left":     {[2]string{"Wi", "Eo"}, [2]string{"Ei", "So"}, 0, 0, true},
		"higher priority":          {[2]string{"Ni", "So"}, [2]string{"Wi", "Eo"}, 0, 0, true},
		"priority before waiting":  {[2]string{"Ni", "So"}, [2]string{"Wi", "Eo"}, 0, 100, true},
		"equal roads by waiting":   {[2]string{"Wi", "Eo"}, [2]string{"Si", "No"}, 100, 0, true},
		"long wait beats priority": {[2]string{"Wi", "Eo"}, [2]string{"Ni", "So"}, 400, 0, true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			a := &vehicleState{Vehicle: Vehicle{ID: 1}, waitingSteps: tt.waitA}
			b := &vehicleState{Vehicle: Vehicle{ID: 2}, waitingSteps: tt.waitB}
			turnA, turnB := s.testTurn(tt.a[0], tt.a[1]), s.testTurn(tt.b[0], tt.b[1])
			got, reverse := s.goesFirst(a, turnA, b, turnB), s.goesFirst(b, turnB, a, turnA)
			if got != tt.want || reverse == got {
				t.Errorf("a first = %v, b first = %v, want a first = %v", got, reverse, tt.want)
			}
		})
	}
}

func TestFourWaitingVehiclesAllCross(t *testing.T) {
	s := newCrossroads(t, crossroads())
	s.addTrip(1, 190, 0, "Ei", "Wo")
	s.addTrip(2, 190, 0, "Ni", "So")
	s.addTrip(3, 190, 0, "Wi", "Eo")
	s.addTrip(4, 190, 0, "Si", "No")
	for range 600 {
		s.Step()
		s.checkCrossings(t)
	}
	if s.Arrived() != 4 {
		t.Errorf("%d of 4 vehicles crossed", s.Arrived())
	}
}

func TestVehicleWaitsForRoomBehindIntersection(t *testing.T) {
	s := newCrossroads(t, crossroads())
	s.addTrip(1, 150, 10, "Ei", "Wo")
	s.addTrip(2, 8, 0, "Wo", "Wi")
	for range 600 {
		s.vehicles[1].brakeStepsLeft = brakeSteps
		s.Step()
		s.checkCrossings(t)
	}
	if v := s.vehicles[0]; s.roads[v.road].ID != "Ei" || v.Speed > 0.1 {
		t.Errorf("vehicle is at %v on %s with speed %v, want it to wait", v.Position, v.RoadID, v.Speed)
	}
}

func TestNewVehicleDoesNotEnterBeforeVehicleWithPermit(t *testing.T) {
	s := newCrossroads(t, crossroads())
	s.addTrip(1, 160, 0, "Ei", "Wo")
	s.vehicles[0].permits = []permit{{turn: s.testTurn("Ei", "Wo"), until: 50}}
	s.grantPermits()

	entering := testVehicle(2, 190, 0)
	entering.RoadID = "Ei"
	last := s.testTurn("Ei", "No")
	if s.enter(vehicleState{Vehicle: entering, road: last.from, route: []int{last.to}, trip: true, end: 50}) {
		t.Error("vehicle entered in front of a vehicle with a permit")
	}
}

func TestVehicleSlowsDownForTurn(t *testing.T) {
	s := newCrossroads(t, crossroads())
	s.addTrip(1, 50, 14, "Ei", "No")
	for s.vehicles[0].RoadID == "Ei" {
		s.Step()
	}
	if speed := s.vehicles[0].Speed; speed > sharpTurnSpeed*1.2 {
		t.Errorf("turning speed = %v, want about %v", speed, sharpTurnSpeed)
	}
}

func TestZagrebIntersections(t *testing.T) {
	file, err := os.Open("../scenario/zagreb.json")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	roads, err := osm.Read(file)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(roads, nil, testDemand(3000), 1)
	if err != nil {
		t.Fatal(err)
	}
	for range 9000 {
		s.Step()
		s.checkCrossings(t)
		for i := range s.vehicles {
			if waiting := float64(s.vehicles[i].waitingSteps) * TimeStep; waiting > 2*maxPatience {
				t.Fatalf("vehicle %d has been waiting for its turn for %.0f s", s.vehicles[i].ID, waiting)
			}
		}
	}
}
