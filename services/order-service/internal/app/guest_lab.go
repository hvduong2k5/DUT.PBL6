package app

import "crypto/tls"

func LoadLabKafkaTLS() (*tls.Config, error) { return loadKafkaTLS() }
