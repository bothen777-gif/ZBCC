//go:build !win7

package main

import "crypto/tls"

func tlsConfig() *tls.Config { return nil }
