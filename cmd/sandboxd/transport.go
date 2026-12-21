// SPDX-License-Identifier: Apache-2.0

package main

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"os"
)

type transportConfig struct {
	certFile      string
	keyFile       string
	clientCAFile  string
	clientURI     string
	allowInsecure bool
}

func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// loadTransport validates configuration before opening listeners. A TLS error
// never falls back to plaintext. A shared client CA alone is not tenant binding.
func loadTransport(opts transportConfig, host string, hasToken bool) (*tls.Config, error) {
	if (opts.certFile == "") != (opts.keyFile == "") {
		return nil, errors.New("both --tls-cert-file and --tls-key-file are required")
	}
	if opts.clientURI != "" && opts.clientCAFile == "" {
		return nil, errors.New("--tls-client-uri requires --tls-client-ca-file")
	}
	if opts.clientCAFile != "" && opts.certFile == "" {
		return nil, errors.New("--tls-client-ca-file requires server TLS")
	}
	if !loopback(host) && !opts.allowInsecure {
		if opts.certFile == "" {
			return nil, errors.New("non-loopback listeners require TLS or explicit --allow-insecure")
		}
		if !hasToken && opts.clientURI == "" {
			return nil, errors.New("non-loopback listeners require a per-runtime bearer token or a verified client URI SAN")
		}
	}
	if opts.certFile == "" {
		return nil, nil
	}
	cert, err := tls.LoadX509KeyPair(opts.certFile, opts.keyFile)
	if err != nil {
		return nil, fmt.Errorf("load server TLS key pair: %w", err)
	}
	cfg := &tls.Config{
		MinVersion:   tls.VersionTLS12,
		Certificates: []tls.Certificate{cert},
	}
	if opts.clientCAFile != "" {
		pem, err := os.ReadFile(opts.clientCAFile)
		if err != nil {
			return nil, fmt.Errorf("read client CA: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, errors.New("client CA file contains no valid PEM certificates")
		}
		cfg.ClientCAs = pool
		cfg.ClientAuth = tls.RequireAndVerifyClientCert
		if opts.clientURI != "" {
			cfg.VerifyConnection = func(cs tls.ConnectionState) error {
				// Standard TLS verification runs first, even on resumed connections.
				if len(cs.VerifiedChains) == 0 || len(cs.PeerCertificates) == 0 {
					return errors.New("verified client certificate required")
				}
				for _, uri := range cs.PeerCertificates[0].URIs {
					if uri.String() == opts.clientURI {
						return nil
					}
				}
				return errors.New("client certificate URI SAN is not authorized")
			}
		}
	}
	return cfg, nil
}
