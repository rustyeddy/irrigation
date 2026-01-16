package irrigation

import "context"

// Observer is for "side effects" / observability: MQTT, logging, metrics, etc.
type Observer interface {
	OnSample(ctx context.Context, st Status)
	OnPumpChange(ctx context.Context, st Status)
}

// MultiObserver fans out to multiple observers.
type MultiObserver struct {
	list []Observer
}

func NewMultiObserver(obs ...Observer) *MultiObserver {
	var filtered []Observer
	for _, o := range obs {
		if o != nil {
			filtered = append(filtered, o)
		}
	}
	return &MultiObserver{list: filtered}
}

func (m *MultiObserver) OnSample(ctx context.Context, st Status) {
	for _, o := range m.list {
		o.OnSample(ctx, st)
	}
}

func (m *MultiObserver) OnPumpChange(ctx context.Context, st Status) {
	for _, o := range m.list {
		o.OnPumpChange(ctx, st)
	}
}
