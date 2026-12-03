package main

import (
	"errors"
	"fmt"
	"time"
)

func effectiveStopTimeout(requested int, model composeConfigModel) (int, error) {
	if requested < 1 {
		return 0, errors.New("stop-timeout must be at least 1 second")
	}
	effective := requested
	for name, service := range model.Services {
		if service.StopGracePeriod == "" {
			continue
		}
		duration, err := time.ParseDuration(service.StopGracePeriod)
		if err != nil || duration <= 0 {
			return 0, fmt.Errorf("service %s has invalid stop_grace_period %q", name, service.StopGracePeriod)
		}
		seconds := int(duration / time.Second)
		if duration%time.Second != 0 {
			seconds++
		}
		if seconds > effective {
			effective = seconds
		}
	}
	return effective, nil
}
