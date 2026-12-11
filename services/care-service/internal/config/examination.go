package config

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

func validateExaminationEvents(flag, brokers string) error {
	if flag != "" && flag != "true" && flag != "false" {
		return fmt.Errorf("CARE_RETURN_EXAMINATION_EVENTS_ENABLED must be true or false")
	}
	if flag != "true" {
		return nil
	}
	for _, broker := range strings.Split(brokers, ",") {
		host, port, err := net.SplitHostPort(broker)
		n, e := strconv.Atoi(port)
		if err != nil || e != nil || host == "" || len(host) > 253 || strings.IndexFunc(host, func(c rune) bool { return c <= 32 || c >= 127 || c == '/' || c == '\\' }) >= 0 || strings.TrimSpace(broker) != broker || n < 1 || n > 65535 {
			return fmt.Errorf("return examination consumer requires explicit valid KAFKA_BROKERS")
		}
	}
	return nil
}
