package config

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

func Check(checks ...error) error {
	for _, err := range checks {
		if err != nil {
			return err
		}
	}
	return nil
}

func Addr(value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("адрес не задан")
	}
	_, port, err := net.SplitHostPort(value)
	if err != nil {
		return fmt.Errorf("адрес %q: нужен вид host:port", value)
	}
	number, err := strconv.Atoi(port)
	if err != nil || number < 0 || number > 65535 {
		return fmt.Errorf("адрес %q: порт %q вне диапазона 0..65535", value, port)
	}
	return nil
}

func URL(name, value string) error {
	parsed, err := url.Parse(value)
	if err != nil {
		return fmt.Errorf("%s %q: %v", name, value, err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("%s %q: нужна схема http или https", name, value)
	}
	if parsed.Host == "" {
		return fmt.Errorf("%s %q: не указан хост", name, value)
	}
	return nil
}

func NATSURL(name, value string) error {
	parsed, err := url.Parse(value)
	if err != nil {
		return fmt.Errorf("%s %q: %v", name, value, err)
	}
	switch parsed.Scheme {
	case "nats", "tls", "ws", "wss":
	default:
		return fmt.Errorf("%s %q: нужна схема nats, tls, ws или wss", name, value)
	}
	if parsed.Host == "" {
		return fmt.Errorf("%s %q: не указан хост", name, value)
	}
	return nil
}

func DatabaseURL(name, value string) error {
	parsed, err := url.Parse(value)
	if err != nil {
		return fmt.Errorf("%s %q: %v", name, value, err)
	}
	if parsed.Scheme != "postgres" && parsed.Scheme != "postgresql" {
		return fmt.Errorf("%s %q: нужна схема postgres или postgresql", name, value)
	}
	if parsed.Host == "" {
		return fmt.Errorf("%s %q: не указан хост", name, value)
	}
	if strings.Trim(parsed.Path, "/") == "" {
		return fmt.Errorf("%s %q: не указано имя базы", name, value)
	}
	return nil
}
