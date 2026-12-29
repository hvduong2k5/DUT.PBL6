package returninspection

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

type ListenerConfig struct {
	Enabled        bool
	Address, Token string
}

func Listener(enabled, address, token string) (ListenerConfig, error) {
	c := ListenerConfig{enabled == "true", address, token}
	if enabled != "" && enabled != "true" && enabled != "false" {
		return c, fmt.Errorf("INVENTORY_RETURN_INSPECTIONS_ENABLED must be true or false")
	}
	if !c.Enabled {
		return c, nil
	}
	host, port, e := net.SplitHostPort(address)
	number, nerr := strconv.Atoi(port)
	ip := net.ParseIP(host)
	if e != nil || nerr != nil || number < 1 || number > 65535 || (host != "" && host != "0.0.0.0" && host != "::" && (ip == nil || (!ip.IsPrivate() && !ip.IsLoopback()))) {
		return c, fmt.Errorf("inspection listener requires a private bind and port")
	}
	if len(token) < 32 || len(token) > 256 || strings.IndexFunc(token, func(c rune) bool { return c < 33 || c > 126 }) >= 0 {
		return c, fmt.Errorf("inspection listener requires a separate 32-256 byte credential")
	}
	return c, nil
}
