// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	processv1 "github.com/timsolov/agent-sandbox/spec/process/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestTransportValidation(t *testing.T) {
	for _, tc := range []struct {
		name, host string
		opts       transportConfig
		token      bool
	}{
		{"remote plaintext with token", "0.0.0.0", transportConfig{}, true},
		{"remote unauthenticated", "::", transportConfig{certFile: "cert", keyFile: "key"}, false},
		{"missing key", "127.0.0.1", transportConfig{certFile: "cert"}, true},
		{"client CA without TLS", "localhost", transportConfig{clientCAFile: "ca"}, false},
		{"client URI without CA", "localhost", transportConfig{clientURI: "spiffe://test/client"}, true},
		{"invalid paths no fallback", "localhost", transportConfig{certFile: "missing", keyFile: "missing", allowInsecure: true}, true},
	} {
		t.Run(tc.name, func(t *testing.T) { _, err := loadTransport(tc.opts, tc.host, tc.token); require.Error(t, err) })
	}
	cfg, err := loadTransport(transportConfig{}, "127.0.0.1", false)
	require.NoError(t, err)
	require.Nil(t, cfg)
	cfg, err = loadTransport(transportConfig{allowInsecure: true}, "0.0.0.0", true)
	require.NoError(t, err)
	require.Nil(t, cfg)
}

type testPKI struct {
	caFile, certFile, keyFile string
	roots                     *x509.CertPool
	client, other             tls.Certificate
}

func makeTestPKI(t *testing.T) testPKI {
	t.Helper()
	dir := t.TempDir()
	now := time.Now()
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	caTemplate := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign}
	caDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, &caKey.PublicKey, caKey)
	require.NoError(t, err)
	ca, err := x509.ParseCertificate(caDER)
	require.NoError(t, err)
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER})
	caFile := filepath.Join(dir, "ca.pem")
	require.NoError(t, os.WriteFile(caFile, caPEM, 0600))
	pool := x509.NewCertPool()
	pool.AddCert(ca)
	issue := func(serial int64, usage x509.ExtKeyUsage, identity string) ([]byte, []byte) {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		require.NoError(t, err)
		template := &x509.Certificate{SerialNumber: big.NewInt(serial), NotBefore: now.Add(-time.Minute), NotAfter: now.Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{usage}}
		if usage == x509.ExtKeyUsageServerAuth {
			template.IPAddresses = []net.IP{net.ParseIP("127.0.0.1")}
		} else {
			uri, e := url.Parse(identity)
			require.NoError(t, e)
			template.URIs = []*url.URL{uri}
		}
		der, err := x509.CreateCertificate(rand.Reader, template, ca, &key.PublicKey, caKey)
		require.NoError(t, err)
		keyDER, err := x509.MarshalPKCS8PrivateKey(key)
		require.NoError(t, err)
		return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	}
	certPEM, keyPEM := issue(2, x509.ExtKeyUsageServerAuth, "")
	certFile, keyFile := filepath.Join(dir, "server.pem"), filepath.Join(dir, "server-key.pem")
	require.NoError(t, os.WriteFile(certFile, certPEM, 0600))
	require.NoError(t, os.WriteFile(keyFile, keyPEM, 0600))
	c, k := issue(3, x509.ExtKeyUsageClientAuth, "spiffe://test/gateway-a")
	client, err := tls.X509KeyPair(c, k)
	require.NoError(t, err)
	c, k = issue(4, x509.ExtKeyUsageClientAuth, "spiffe://test/gateway-b")
	other, err := tls.X509KeyPair(c, k)
	require.NoError(t, err)
	return testPKI{caFile: caFile, certFile: certFile, keyFile: keyFile, roots: pool, client: client, other: other}
}

func TestDaemonMTLSAndTokenBothTransports(t *testing.T) {
	pki := makeTestPKI(t)
	grpcReservation, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer grpcReservation.Close()
	httpReservation, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer httpReservation.Close()
	gp := grpcReservation.Addr().(*net.TCPAddr).Port
	hp := httpReservation.Addr().(*net.TCPAddr).Port
	token := "test-tenant-a-token"
	digest := sha256.Sum256([]byte(token))
	cmd, logs := policyDaemonCommand(t, "--listen-host=127.0.0.1", "--grpc-port="+strconv.Itoa(gp), "--rest-port="+strconv.Itoa(hp), "--root-dir="+t.TempDir(),
		"--tls-cert-file="+pki.certFile, "--tls-key-file="+pki.keyFile, "--tls-client-ca-file="+pki.caFile, "--tls-client-uri=spiffe://test/gateway-a",
		"--auth-token-sha256="+hex.EncodeToString(digest[:]), "--metrics", "--shutdown-timeout=3s")
	require.NoError(t, grpcReservation.Close())
	require.NoError(t, httpReservation.Close())
	require.NoError(t, cmd.Start())
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	t.Cleanup(func() {
		_ = cmd.Process.Signal(syscall.SIGTERM)
		select {
		case err := <-done:
			if !t.Failed() {
				require.NoError(t, err, logs.String())
			}
		case <-time.After(7 * time.Second):
			_ = cmd.Process.Kill()
			<-done
			t.Error("daemon did not stop")
		}
		if t.Failed() {
			t.Log(logs.String())
		}
	})
	base := "https://127.0.0.1:" + strconv.Itoa(hp)
	clientTLS := &tls.Config{RootCAs: pki.roots, Certificates: []tls.Certificate{pki.client}, MinVersion: tls.VersionTLS12}
	get := func(config *tls.Config, path, bearer string) (int, string, error) {
		tr := &http.Transport{TLSClientConfig: config}
		defer tr.CloseIdleConnections()
		client := &http.Client{Transport: tr, Timeout: 2 * time.Second}
		req, e := http.NewRequest(http.MethodGet, base+path, nil)
		if e != nil {
			return 0, "", e
		}
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		resp, e := client.Do(req)
		if e != nil {
			return 0, "", e
		}
		defer resp.Body.Close()
		body, e := io.ReadAll(resp.Body)
		return resp.StatusCode, string(body), e
	}
	require.Eventually(t, func() bool { code, _, e := get(clientTLS, "/v1/health", ""); return e == nil && code == 200 }, 15*time.Second, 100*time.Millisecond)
	code, _, err := get(clientTLS, "/v1/metadata", "wrong")
	require.NoError(t, err)
	require.Equal(t, 401, code)
	code, _, err = get(clientTLS, "/v1/metadata", token)
	require.NoError(t, err)
	require.Equal(t, 200, code)
	code, _, err = get(clientTLS, "/metrics", "")
	require.NoError(t, err)
	require.Equal(t, 401, code)
	code, body, err := get(clientTLS, "/metrics", token)
	require.NoError(t, err)
	require.Equal(t, 200, code)
	require.Contains(t, body, "sandboxd_http_duration_seconds")
	other := clientTLS.Clone()
	other.Certificates = []tls.Certificate{pki.other}
	_, _, err = get(other, "/v1/health", token)
	require.Error(t, err)
	noClient := clientTLS.Clone()
	noClient.Certificates = nil
	_, _, err = get(noClient, "/v1/health", token)
	require.Error(t, err)
	wrongCA := clientTLS.Clone()
	wrongCA.RootCAs = x509.NewCertPool()
	_, _, err = get(wrongCA, "/v1/health", token)
	require.Error(t, err)

	run := func(creds credentials.TransportCredentials, bearer string) (*processv1.ExecuteResponse, error) {
		conn, e := grpc.NewClient("127.0.0.1:"+strconv.Itoa(gp), grpc.WithTransportCredentials(creds))
		if e != nil {
			return nil, e
		}
		defer conn.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+bearer)
		return processv1.NewProcessServiceClient(conn).Execute(ctx, &processv1.ExecuteRequest{Config: &processv1.ProcessConfig{Command: []string{"printf", "hello"}}})
	}
	resp, err := run(credentials.NewTLS(clientTLS), token)
	require.NoError(t, err)
	require.Equal(t, "hello", string(resp.GetStdout()))
	_, err = run(credentials.NewTLS(clientTLS), "wrong")
	require.Equal(t, codes.Unauthenticated, status.Code(err))
	_, err = run(credentials.NewTLS(other), token)
	require.Error(t, err)
	_, err = run(insecure.NewCredentials(), token)
	require.Error(t, err)
}
