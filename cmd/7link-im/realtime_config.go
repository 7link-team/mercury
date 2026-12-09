package main

import (
	"fmt"
	"os"
	"strconv"

	"sevenlink.im/internal/realtime"
)

// realtimeOptions reads connection limits. Unset values keep the defaults.
func realtimeOptions() (realtime.Options, error) {
	var options realtime.Options
	for _, setting := range []struct {
		name   string
		target *int
		max    int
	}{
		{"IM_REALTIME_MAX_USER_CONNECTIONS", &options.MaxUserConnections, 1000},
		{"IM_REALTIME_COMMAND_BURST", &options.CommandBurst, 10000},
		{"IM_REALTIME_HANDSHAKES_PER_MINUTE", &options.HandshakesPerMinute, 100000},
	} {
		if value := os.Getenv(setting.name); value != "" {
			parsed, err := strconv.Atoi(value)
			if err != nil || parsed < 1 || parsed > setting.max {
				return options, fmt.Errorf("%s must be an integer from 1 to %d", setting.name, setting.max)
			}
			*setting.target = parsed
		}
	}
	if value := os.Getenv("IM_REALTIME_COMMAND_RATE"); value != "" {
		parsed, err := strconv.ParseFloat(value, 64)
		if err != nil || parsed < 0.1 || parsed > 1000 {
			return options, fmt.Errorf("IM_REALTIME_COMMAND_RATE must be a number from 0.1 to 1000")
		}
		options.CommandRate = parsed
	}
	return options, nil
}
