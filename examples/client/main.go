// SPDX-License-Identifier: Apache-2.0

// A direct ProcessService client. No Kubernetes client or sandbox controller.
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"flag"
	"fmt"
	"net"
	"os"
	"time"

	processv1 "github.com/timsolov/agent-sandbox/spec/process/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
)

func run() (int, error) {
	address := flag.String("address", "127.0.0.1:9090", "Address of the assigned runtime.")
	caFile := flag.String("ca-file", "", "PEM server CA (otherwise use system trust).")
	clientCert := flag.String("client-cert", "", "Optional client certificate PEM.")
	clientKey := flag.String("client-key", "", "Optional client private key PEM.")
	serverName := flag.String("server-name", "", "Expected DNS name in server certificate, if different from address.")
	plain := flag.Bool("insecure-local", false, "Allow plaintext for loopback development only; never with credentials.")
	timeout := flag.Duration("timeout", 40*time.Second, "Client RPC deadline.")
	flag.Parse()
	command := flag.Args()
	if len(command) == 0 {
		return 1, fmt.Errorf("provide command and arguments after --")
	}
	token := os.Getenv("SANDBOXD_TOKEN")
	var creds credentials.TransportCredentials
	if *plain {
		host, _, err := net.SplitHostPort(*address)
		ip := net.ParseIP(host)
		if err != nil || !(host == "localhost" || (ip != nil && ip.IsLoopback())) || token != "" || *clientCert != "" || *clientKey != "" || *caFile != "" || *serverName != "" {
			return 1, fmt.Errorf("plaintext is allowed only on loopback with no credentials")
		}
		creds = insecure.NewCredentials()
	} else {
		cfg := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: *serverName}
		if *caFile != "" {
			pem, err := os.ReadFile(*caFile)
			if err != nil {
				return 1, err
			}
			cfg.RootCAs = x509.NewCertPool()
			if !cfg.RootCAs.AppendCertsFromPEM(pem) {
				return 1, fmt.Errorf("invalid CA bundle")
			}
		}
		if *clientCert != "" || *clientKey != "" {
			cert, err := tls.LoadX509KeyPair(*clientCert, *clientKey)
			if err != nil {
				return 1, err
			}
			cfg.Certificates = []tls.Certificate{cert}
		}
		creds = credentials.NewTLS(cfg)
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	if token != "" {
		ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token)
	}
	conn, err := grpc.NewClient(*address, grpc.WithTransportCredentials(creds))
	if err != nil {
		return 1, err
	}
	defer conn.Close()
	result, err := processv1.NewProcessServiceClient(conn).ExecuteWithLimits(ctx, &processv1.ExecuteWithLimitsRequest{Config: &processv1.ProcessConfig{Command: command}})
	if err != nil {
		return 1, err
	}
	_, _ = os.Stdout.Write(result.GetStdout())
	_, _ = os.Stderr.Write(result.GetStderr())
	if result.GetStdoutTruncated() || result.GetStderrTruncated() {
		fmt.Fprintln(os.Stderr, "[output truncated by runtime policy]")
	}
	if result.GetTerminationReason() == processv1.ExecuteTerminationReason_EXECUTE_TERMINATION_REASON_TIME_LIMIT_EXCEEDED {
		return 1, fmt.Errorf("runtime time limit exceeded")
	}
	return int(result.GetExitCode()), nil
}
func main() {
	code, err := run()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(code)
}
