package irrigation

import "sync/atomic"

type Metrics struct {
	samples      uint64
	pumpOnCount  uint64
	pumpOffCount uint64
}

func (m *Metrics) IncSample()  { atomic.AddUint64(&m.samples, 1) }
func (m *Metrics) IncPumpOn()  { atomic.AddUint64(&m.pumpOnCount, 1) }
func (m *Metrics) IncPumpOff() { atomic.AddUint64(&m.pumpOffCount, 1) }

func (m *Metrics) Snapshot() (samples, pumpOn, pumpOff uint64) {
	return atomic.LoadUint64(&m.samples),
		atomic.LoadUint64(&m.pumpOnCount),
		atomic.LoadUint64(&m.pumpOffCount)
}
