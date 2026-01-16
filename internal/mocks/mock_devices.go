package mocks

import (
	"log"
	"math"
	"time"
)

type MockSensor struct {
	ch chan float64
}

func NewMockSensor() *MockSensor {
	m := &MockSensor{ch: make(chan float64, 1)}
	go func() {
		var t float64
		for {
			v := 0.45 + 0.15*math.Sin(t)
			select {
			case m.ch <- v:
			default:
			}
			t += 0.1
			time.Sleep(500 * time.Millisecond)
		}
	}()
	return m
}

func (m *MockSensor) Readings() <-chan float64 { return m.ch }

type MockRelay struct {
	state bool
}

func NewMockRelay() *MockRelay { return &MockRelay{} }

func (r *MockRelay) Set(on bool) error {
	if r.state != on {
		r.state = on
		log.Printf("PUMP %v", map[bool]string{true: "ON", false: "OFF"}[on])
	}
	return nil
}
