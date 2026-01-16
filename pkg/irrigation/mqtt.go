package irrigation

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

type MQTTConfig struct {
	BrokerURL string
	ClientID  string
	TopicBase string // e.g. "otto/irrigation/station1"
	Username  string
	Password  string

	Retain bool
	QoS    byte
}

type MQTTObserver struct {
	cfg    MQTTConfig
	client mqtt.Client
}

func NewMQTTObserver(cfg MQTTConfig) (*MQTTObserver, error) {
	if cfg.BrokerURL == "" {
		return nil, fmt.Errorf("BrokerURL is required")
	}
	if cfg.ClientID == "" {
		cfg.ClientID = fmt.Sprintf("irrigation-%d", time.Now().UnixNano())
	}
	if cfg.TopicBase == "" {
		cfg.TopicBase = "otto/irrigation"
	}
	if cfg.QoS > 2 {
		cfg.QoS = 0
	}

	opts := mqtt.NewClientOptions().
		AddBroker(cfg.BrokerURL).
		SetClientID(cfg.ClientID).
		SetAutoReconnect(true).
		SetConnectRetry(true).
		SetConnectRetryInterval(2 * time.Second)

	if cfg.Username != "" {
		opts.SetUsername(cfg.Username)
		opts.SetPassword(cfg.Password)
	}

	c := mqtt.NewClient(opts)
	tok := c.Connect()
	if !tok.WaitTimeout(10 * time.Second) {
		return nil, fmt.Errorf("mqtt connect timeout")
	}
	if err := tok.Error(); err != nil {
		return nil, err
	}

	return &MQTTObserver{cfg: cfg, client: c}, nil
}

func (m *MQTTObserver) Close() {
	if m.client != nil && m.client.IsConnected() {
		m.client.Disconnect(250)
	}
}

func (m *MQTTObserver) OnSample(ctx context.Context, st Status) {
	m.publish(ctx, m.cfg.TopicBase+"/status", st)
	m.publish(ctx, m.cfg.TopicBase+"/moisture", st.Moisture)
	m.publish(ctx, m.cfg.TopicBase+"/pump_on", st.PumpOn)
}

func (m *MQTTObserver) OnPumpChange(ctx context.Context, st Status) {
	m.publish(ctx, m.cfg.TopicBase+"/pump_on", st.PumpOn)
	m.publish(ctx, m.cfg.TopicBase+"/status", st)
}

func (m *MQTTObserver) publish(ctx context.Context, topic string, v any) {
	if m.client == nil {
		return
	}
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	tok := m.client.Publish(topic, m.cfg.QoS, m.cfg.Retain, b)
	_ = tok.WaitTimeout(2 * time.Second)
}
