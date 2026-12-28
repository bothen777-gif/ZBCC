//go:build win7

package main

import (
	"crypto/tls"
	"crypto/x509"
	_ "embed"
)

// Win7 自带的根证书太旧，很多官网会校验失败，所以附带一份 Mozilla 根证书（来自 certifi）。
//
//go:embed win7/cacert.pem
var rootPEM []byte

func tlsConfig() *tls.Config {
	p, err := x509.SystemCertPool()
	if err != nil {
		p = x509.NewCertPool()
	}
	p.AppendCertsFromPEM(rootPEM)
	return &tls.Config{RootCAs: p}
}
