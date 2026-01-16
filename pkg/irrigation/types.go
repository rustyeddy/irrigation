package irrigation

import "time"

// MoistureSensor provides a stream of moisture readings in whatever unit you choose
// (volts, percent, VWC). Thresholds must be in the same unit.
type MoistureSensor interface {
	Readings() <-chan float64
}

// Relay controls the pump.
type Relay interface {
	Set(on bool) error
}

type Config struct {
	LowMark     float64
	HighMark    float64
	SampleEvery time.Duration

	MinOnTime  time.Duration
	MinOffTime time.Duration
	MaxOnTime  time.Duration

	WindowSize int
}

// Status is safe to expose over HTTP/MQTT.
type Status struct {
	Moisture        float64   `json:"moisture"`
	MoistureRaw     float64   `json:"moisture_raw"`
	PumpOn          bool      `json:"pump_on"`
	LowMark         float64   `json:"low_mark"`
	HighMark        float64   `json:"high_mark"`
	LastSwitch      time.Time `json:"last_switch"`
	PumpOnSince     time.Time `json:"pump_on_since"`
	LastSample      time.Time `json:"last_sample"`
	SamplesInWindow int       `json:"samples_in_window"`
	WindowSize      int       `json:"window_size"`
}
