package irrigation

type MovingAverage struct {
	window []float64
	size   int
	sum    float64
}

func NewMovingAverage(size int) *MovingAverage {
	if size <= 0 {
		size = 1
	}
	return &MovingAverage{size: size}
}

func (m *MovingAverage) Add(v float64) (avg float64, n int) {
	if len(m.window) == m.size {
		m.sum -= m.window[0]
		m.window = m.window[1:]
	}
	m.window = append(m.window, v)
	m.sum += v
	return m.sum / float64(len(m.window)), len(m.window)
}
