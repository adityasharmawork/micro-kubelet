package config

import (
	"flag"
	"time"
)

// Config holds the CLI configuration for the micro-kubelet daemon.
type Config struct {
	StateFile  string
	StatusFile string
	Interval   time.Duration
}

// Parse reads CLI flags and returns a Config.
func Parse() Config {
	cfg := Config{}
	flag.StringVar(&cfg.StateFile, "state-file", "desired_state.json", "path to desired state JSON file")
	flag.StringVar(&cfg.StatusFile, "status-file", "current_status.json", "path to write current status JSON")
	flag.DurationVar(&cfg.Interval, "interval", 5*time.Second, "reconciliation loop interval")
	flag.Parse()
	return cfg
}
