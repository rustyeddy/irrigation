package irrigation

import (
	"context"
	"fmt"
	"time"
)

type Controller struct {
	cfg     Config
	sensor  MoistureSensor
	pump    Relay
	obs     Observer
	store   *StatusStore
	metrics *Metrics
}

func New(cfg Config, sensor MoistureSensor, pump Relay, obs Observer, store *StatusStore, metrics *Metrics) (*Controller, error) {
	if cfg.LowMark >= cfg.HighMark {
		return nil, fmt.Errorf("invalid marks: LowMark must be < HighMark")
	}
	if cfg.WindowSize <= 0 {
		cfg.WindowSize = 1
	}
	if store == nil {
		store = NewStatusStore(Status{LowMark: cfg.LowMark, HighMark: cfg.HighMark, WindowSize: cfg.WindowSize})
	}
	if metrics == nil {
		metrics = &Metrics{}
	}
	return &Controller{
		cfg:     cfg,
		sensor:  sensor,
		pump:    pump,
		obs:     obs,
		store:   store,
		metrics: metrics,
	}, nil
}

func (c *Controller) Store() *StatusStore { return c.store }
func (c *Controller) Metrics() *Metrics   { return c.metrics }

func (c *Controller) Run(ctx context.Context) error {
	_ = c.pump.Set(false)

	var (
		pumpOn      bool
		lastSwitch  time.Time
		pumpOnSince time.Time
		filter      = NewMovingAverage(c.cfg.WindowSize)
	)

	readings := c.sensor.Readings()
	ticker := time.NewTicker(c.cfg.SampleEvery)
	defer ticker.Stop()

	var latest float64
	for {
		select {
		case <-ctx.Done():
			_ = c.pump.Set(false)
			return nil

		case v := <-readings:
			latest = v

		case <-ticker.C:
			now := time.Now()
			avg, n := filter.Add(latest)
			c.metrics.IncSample()

			st := Status{
				Moisture:        avg,
				MoistureRaw:     latest,
				PumpOn:          pumpOn,
				LowMark:         c.cfg.LowMark,
				HighMark:        c.cfg.HighMark,
				LastSwitch:      lastSwitch,
				PumpOnSince:     pumpOnSince,
				LastSample:      now,
				SamplesInWindow: n,
				WindowSize:      c.cfg.WindowSize,
			}
			c.store.Set(st)
			if c.obs != nil {
				c.obs.OnSample(ctx, st)
			}

			if pumpOn && c.cfg.MaxOnTime > 0 && now.Sub(pumpOnSince) > c.cfg.MaxOnTime {
				_ = c.pump.Set(false)
				pumpOn = false
				lastSwitch = now
				c.metrics.IncPumpOff()

				st.PumpOn = pumpOn
				st.LastSwitch = lastSwitch
				c.store.Set(st)
				if c.obs != nil {
					c.obs.OnPumpChange(ctx, st)
				}
				continue
			}

			if !pumpOn {
				if now.Sub(lastSwitch) < c.cfg.MinOffTime {
					continue
				}
				if avg <= c.cfg.LowMark {
					if err := c.pump.Set(true); err != nil {
						return err
					}
					pumpOn = true
					lastSwitch = now
					pumpOnSince = now
					c.metrics.IncPumpOn()

					st.PumpOn = pumpOn
					st.LastSwitch = lastSwitch
					st.PumpOnSince = pumpOnSince
					c.store.Set(st)
					if c.obs != nil {
						c.obs.OnPumpChange(ctx, st)
					}
				}
			} else {
				if now.Sub(lastSwitch) < c.cfg.MinOnTime {
					continue
				}
				if avg >= c.cfg.HighMark {
					if err := c.pump.Set(false); err != nil {
						return err
					}
					pumpOn = false
					lastSwitch = now
					c.metrics.IncPumpOff()

					st.PumpOn = pumpOn
					st.LastSwitch = lastSwitch
					c.store.Set(st)
					if c.obs != nil {
						c.obs.OnPumpChange(ctx, st)
					}
				}
			}
		}
	}
}
