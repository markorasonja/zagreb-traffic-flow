package simulation

import "math"

const (
	accelerationExponent = 4
	minEffectiveGap      = 0.1
)

// Driver holds the parameters of the Intelligent Driver Model.
type Driver struct {
	// SpeedFactor is the desired speed relative to the speed limit.
	SpeedFactor         float64
	TimeGap             float64
	MinGap              float64
	MaxAcceleration     float64
	ComfortDeceleration float64
}

func (d Driver) valid() bool {
	return d.SpeedFactor > 0 && d.TimeGap > 0 && d.MinGap > 0 &&
		d.MaxAcceleration > 0 && d.ComfortDeceleration > 0
}

// freeAcceleration applies when there is no vehicle ahead.
// Vehicles above the desired speed slow down comfortably.
func (d Driver) freeAcceleration(speed, desiredSpeed float64) float64 {
	acceleration := d.MaxAcceleration * (1 - math.Pow(speed/desiredSpeed, accelerationExponent))
	return math.Max(acceleration, -d.ComfortDeceleration)
}

// interaction is the deceleration caused by a vehicle ahead at the given bumper-to-bumper gap.
func (d Driver) interaction(speed, gap, leaderSpeed float64) float64 {
	closing := speed * (speed - leaderSpeed) /
		(2 * math.Sqrt(d.MaxAcceleration*d.ComfortDeceleration))
	desiredGap := d.MinGap + math.Max(0, speed*d.TimeGap+closing)
	ratio := desiredGap / math.Max(gap, minEffectiveGap)
	return d.MaxAcceleration * ratio * ratio
}
