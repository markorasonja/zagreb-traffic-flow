package traffic

import "math/rand/v2"

type Kind uint8

const (
	Car Kind = iota
	Van
	Truck
	Bus
	Tram
)

// Usual lengths in metres and accelerations in metres per second squared.
var kinds = [...]struct{ length, acceleration, deceleration float32 }{
	Car:   {4.5, 1.9, 2.2},
	Van:   {6, 1.5, 2},
	Truck: {12, 0.8, 1.6},
	Bus:   {12, 1.0, 1.4},
	Tram:  {32, 1.0, 1.2},
}

type trouble uint8

const (
	noTrouble trouble = iota
	breakdown
	crash
)

const none = int32(-1)

type vehicle struct {
	id      uint32
	alive   bool
	kind    Kind
	trouble trouble
	// informed drivers follow live traffic, others their habits.
	informed bool
	habit    uint8
	lane     uint8
	nextLane uint8
	// mayGo is set when the vehicle may enter the junction ahead.
	mayGo bool
	// noRoom is set when the road behind the junction is full.
	noRoom bool
	// stuck is noRoom from the previous step, which other vehicles can read.
	stuck bool

	edge int32
	// Neighbours in the same lane.
	ahead, behind int32
	// position is the distance of the front bumper from the start of the edge.
	// It is negative while the vehicle is still in the junction before the edge.
	position, speed float32
	acceleration    float32
	// room is the distance the vehicle can move without touching anything.
	room float32
	// move leads to the next edge and came from the previous one.
	move, came  int32
	destination int32
	waited      float32
	// shift is the sideways distance left from a lane change.
	shift float32

	length   float32
	driver   driver
	created  float32
	freeTime float32
	driven   float32
}

// driver describes the human at the wheel.
type driver struct {
	speed        float32
	gap          float32
	acceleration float32
	deceleration float32
	// reaction is the delay before starting when the light turns green.
	reaction float32
	patience float32
}

func newDriver(r *rand.Rand, kind Kind) driver {
	varied := func(mean, spread, low, high float64) float32 {
		return float32(min(high, max(low, mean+spread*r.NormFloat64())))
	}
	d := driver{
		speed:        varied(1, 0.09, 0.75, 1.3),
		gap:          varied(1.25, 0.3, 0.7, 2.2),
		acceleration: kinds[kind].acceleration * varied(1, 0.15, 0.6, 1.5),
		deceleration: kinds[kind].deceleration * varied(1, 0.15, 0.7, 1.4),
		reaction:     varied(0.9, 0.4, 0.3, 2.5),
		patience:     varied(1, 0.25, 0.5, 1.6),
	}
	if kind == Truck {
		d.speed = min(d.speed, 0.95)
	}
	// Some drivers look at their phones.
	if r.Float64() < 0.04 {
		d.reaction += 2.5
	}
	return d
}

const (
	minGap           = 1.8
	hardDeceleration = 8
)

// follow returns the braking caused by something ahead in the Intelligent Driver Model,
// as a share of the acceleration.
func (d *driver) follow(speed, gap, ahead, gapFactor float32) float32 {
	if gap < 0.1 {
		gap = 0.1
	}
	wanted := speed*d.gap*gapFactor + speed*(speed-ahead)*d.softness()
	if wanted < 0 {
		wanted = 0
	}
	ratio := (minGap + wanted) / gap
	return ratio * ratio
}
