package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"irrigation/internal/mocks"
	"irrigation/pkg/irrigation"
)

func main() {
	var (
		mock      = flag.Bool("mock", true, "use mock sensor/relay (set false when wiring real devices)")
		low       = flag.Float64("low", 0.35, "low-water mark (pump turns ON at/below this)")
		high      = flag.Float64("high", 0.55, "high-water mark (pump turns OFF at/above this)")
		every     = flag.Duration("every", 1*time.Second, "sampling interval")
		minOn     = flag.Duration("min-on", 10*time.Second, "minimum pump ON duration")
		minOff    = flag.Duration("min-off", 10*time.Second, "minimum pump OFF duration")
		maxOn     = flag.Duration("max-on", 10*time.Minute, "maximum continuous ON duration (safety cutoff)")
		window    = flag.Int("window", 10, "moving average window size")

		httpAddr  = flag.String("http", "", "HTTP listen address (e.g. :8080). Empty disables HTTP.")
		mqttURL   = flag.String("mqtt", "", "MQTT broker URL (e.g. tcp://localhost:1883). Empty disables MQTT.")
		mqttTopic = flag.String("mqtt-topic", "otto/irrigation/demo", "MQTT topic base")
		mqttID    = flag.String("mqtt-client-id", "", "MQTT client id (empty auto-generates)")
		mqttUser  = flag.String("mqtt-user", "", "MQTT username (optional)")
		mqttPass  = flag.String("mqtt-pass", "", "MQTT password (optional)")
		mqttQoS   = flag.Int("mqtt-qos", 0, "MQTT QoS (0,1,2)")
		mqttRet   = flag.Bool("mqtt-retain", true, "MQTT retain published values")
	)
	flag.Parse()

	cfg := irrigation.Config{
		LowMark:     *low,
		HighMark:    *high,
		SampleEvery: *every,
		MinOnTime:   *minOn,
		MinOffTime:  *minOff,
		MaxOnTime:   *maxOn,
		WindowSize:  *window,
	}

	var sensor irrigation.MoistureSensor
	var pump irrigation.Relay
	if *mock {
		sensor = mocks.NewMockSensor()
		pump = mocks.NewMockRelay()
	} else {
		log.Fatal("TODO: wire real VH400 (ADS1115) + relay from your devices repo")
	}

	store := irrigation.NewStatusStore(irrigation.Status{
		LowMark:    cfg.LowMark,
		HighMark:   cfg.HighMark,
		WindowSize: cfg.WindowSize,
	})
	metrics := &irrigation.Metrics{}

	// Optional MQTT
	var obs irrigation.Observer
	var mqttObs *irrigation.MQTTObserver
	if *mqttURL != "" {
		o, err := irrigation.NewMQTTObserver(irrigation.MQTTConfig{
			BrokerURL: *mqttURL,
			ClientID:  *mqttID,
			TopicBase: *mqttTopic,
			Username:  *mqttUser,
			Password:  *mqttPass,
			Retain:    *mqttRet,
			QoS:       byte(*mqttQoS),
		})
		if err != nil {
			log.Fatalf("mqtt: %v", err)
		}
		mqttObs = o
		obs = irrigation.NewMultiObserver(o)
		defer mqttObs.Close()
	}

	ctrl, err := irrigation.New(cfg, sensor, pump, obs, store, metrics)
	if err != nil {
		log.Fatal(err)
	}

	// Optional HTTP
	if *httpAddr != "" {
		srv := &irrigation.HTTPServer{
			Addr:    *httpAddr,
			Store:   ctrl.Store(),
			Metrics: ctrl.Metrics(),
		}
		go func() {
			log.Printf("HTTP listening on %s", *httpAddr)
			if err := srv.ListenAndServe(); err != nil {
				log.Printf("http server error: %v", err)
			}
		}()
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sig
		cancel()
	}()

	log.Printf("controller running (low=%.3f high=%.3f)", cfg.LowMark, cfg.HighMark)
	if err := ctrl.Run(ctx); err != nil {
		log.Fatal(err)
	}
}
