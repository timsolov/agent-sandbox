// Copyright 2026 The Kubernetes Authors.
// Modified for the standalone agent-sandbox distribution.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Binary sandboxd is the portable sandbox runtime daemon defined by
// KEP-539.2. It serves the hybrid runtime API from inside a sandbox pod:
//
//	gRPC  :9090  ProcessService    — streaming process execution
//	HTTP  :8080  FilesystemService — stateless file operations & probes
//
// Both listeners bind to --listen-host (default 127.0.0.1). For direct
// remote access, configure TLS and authentication. The surrounding runtime
// (for example a dedicated Kubernetes pod) provides process isolation;
// the daemon is not a container orchestrator or a security boundary.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/go-logr/logr"
	"golang.org/x/sync/errgroup"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/reflection"

	"github.com/timsolov/agent-sandbox/internal/version"
	"github.com/timsolov/agent-sandbox/pkg/processmanager"
	"github.com/timsolov/agent-sandbox/pkg/server"
)

// Daemon-level timing knobs. Process-lifecycle grace periods live in one
// const block in pkg/server (they are internal to that package).
const (
	// defaultShutdownTimeout is the default for --shutdown-timeout.
	defaultShutdownTimeout = 10 * time.Second
	// defaultHTTPIdleTimeout is the default for --http-idle-timeout.
	defaultHTTPIdleTimeout = 60 * time.Second
	// readHeaderTimeout bounds reading request headers only. Body transfers
	// are deliberately unbounded: ReadTimeout/WriteTimeout would abort large
	// file PUT/GET streams, which this API exists to serve.
	readHeaderTimeout = 10 * time.Second

	// defaultListenHost is the interface sandboxd binds by default. It is
	// loopback so a local development daemon is not reachable remotely by default.
	// Containment is provided by pod isolation and NetworkPolicy, not by
	// loopback binding.
	// Set --listen-host=127.0.0.1 to restrict to loopback (e.g. local dev).
	defaultListenHost = "127.0.0.1"
)

// config holds the daemon's flag-configurable settings.
type config struct {
	listenHost              string
	grpcPort                int
	restPort                int
	rootDir                 string
	metadataEnvPrefix       string
	shutdownTimeout         time.Duration
	httpIdleTimeout         time.Duration
	streamChunkSize         int
	authTokenSHA256         string
	authTokenFile           string
	printVersion            bool
	executionPolicy         server.ExecutionPolicy
	transport               transportConfig
	maxConcurrentExecutions int
	metrics                 bool
	tracing                 bool
}

func main() {
	var cfg config
	var logLevel string

	flag.StringVar(&cfg.listenHost, "listen-host", defaultListenHost,
		"Host interface to bind the gRPC and REST listeners on. Defaults to 127.0.0.1. Bind to 0.0.0.0 explicitly for pod-network access.")
	flag.IntVar(&cfg.grpcPort, "grpc-port", 9090,
		"Port for the gRPC ProcessService.")
	flag.IntVar(&cfg.restPort, "rest-port", 8080,
		"Port for the Filesystem & Runtime REST API.")
	flag.StringVar(&cfg.rootDir, "root-dir", "/workspace",
		"Sandbox root directory that file operations and working directories are confined to. Created if missing.")
	flag.StringVar(&cfg.metadataEnvPrefix, "metadata-env-prefix", "SANDBOX_",
		"Only environment variables with this prefix are exposed on GET /v1/metadata.")
	flag.DurationVar(&cfg.shutdownTimeout, "shutdown-timeout", defaultShutdownTimeout,
		"Maximum time to wait for in-flight requests and child processes during graceful shutdown.")
	flag.DurationVar(&cfg.httpIdleTimeout, "http-idle-timeout", defaultHTTPIdleTimeout,
		"Close idle HTTP keep-alive connections after this duration.")
	flag.IntVar(&cfg.streamChunkSize, "stream-chunk-size", 0,
		"Buffer size in bytes for streaming process stdout/stderr chunks. 0 selects the default (4096).")
	flag.DurationVar(&cfg.executionPolicy.DefaultTimeLimit, "execute-default-time-limit", 30*time.Second,
		"Default time limit for unary command execution. 0 leaves the default unset.")
	flag.DurationVar(&cfg.executionPolicy.MaxTimeLimit, "execute-max-time-limit", 10*time.Minute,
		"Maximum unary execution time limit. 0 leaves the maximum unset.")
	flag.Uint64Var(&cfg.executionPolicy.DefaultStdoutLimitBytes, "execute-default-stdout-limit-bytes", 256*1024,
		"Default stdout capture bytes per unary execution. 0 leaves the default unset.")
	flag.Uint64Var(&cfg.executionPolicy.MaxStdoutLimitBytes, "execute-max-stdout-limit-bytes", 1024*1024,
		"Maximum stdout capture bytes per unary execution. 0 leaves the maximum unset.")
	flag.Uint64Var(&cfg.executionPolicy.DefaultStderrLimitBytes, "execute-default-stderr-limit-bytes", 256*1024,
		"Default stderr capture bytes per unary execution. 0 leaves the default unset.")
	flag.Uint64Var(&cfg.executionPolicy.MaxStderrLimitBytes, "execute-max-stderr-limit-bytes", 1024*1024,
		"Maximum stderr capture bytes per unary execution. 0 leaves the maximum unset.")
	flag.StringVar(&cfg.authTokenSHA256, "auth-token-sha256", "",
		"Hex SHA-256 digest of a bearer token required on every gRPC call and REST request except GET /v1/health. Only the digest is stored in configuration. Mutually exclusive with --auth-token-file; both empty disables authentication.")
	flag.StringVar(&cfg.authTokenFile, "auth-token-file", "",
		"File holding a bearer token (e.g. a mounted Secret), required like --auth-token-sha256. Mutually exclusive with it.")
	flag.BoolVar(&cfg.printVersion, "version", false, "Print version information and exit.")
	flag.StringVar(&logLevel, "log-level", "info", "Logging level: debug, info, warn, error.")
	flag.StringVar(&cfg.transport.certFile, "tls-cert-file", "", "PEM server certificate and chain for both APIs.")
	flag.StringVar(&cfg.transport.keyFile, "tls-key-file", "", "PEM server private key.")
	flag.StringVar(&cfg.transport.clientCAFile, "tls-client-ca-file", "", "PEM CA bundle; enables required client certificates on both APIs.")
	flag.StringVar(&cfg.transport.clientURI, "tls-client-uri", "", "Exact allowed client certificate URI SAN (requires --tls-client-ca-file).")
	flag.BoolVar(&cfg.transport.allowInsecure, "allow-insecure", false, "Explicitly allow non-loopback plaintext or unauthenticated access; development or trusted external TLS termination only.")
	flag.IntVar(&cfg.maxConcurrentExecutions, "max-concurrent-executions", 16, "Maximum simultaneous Execute, ExecuteWithLimits and Start RPCs; 0 disables the admission limit.")
	flag.BoolVar(&cfg.metrics, "metrics", false, "Serve authenticated Prometheus metrics at /metrics on the REST listener.")
	flag.BoolVar(&cfg.tracing, "otel-tracing", false, "Export RPC and REST spans via OTLP/gRPC using standard OpenTelemetry environment settings.")

	flag.Parse()

	if cfg.printVersion {
		fmt.Println(version.Print("sandboxd"))
		return
	}

	var level slog.Level
	if err := level.UnmarshalText([]byte(logLevel)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	log := logr.FromSlogHandler(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: level})).WithName("sandboxd")

	if err := run(&cfg, log); err != nil {
		log.Error(err, "exited with error")
		os.Exit(1)
	}
}

// validatePort rejects out-of-range port numbers before they reach
// net.Listen, where the error message would be less direct.
func validatePort(name string, port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("--%s must be in range 1-65535 (got %d)", name, port)
	}
	return nil
}

// authTokenDigest returns the configured bearer token's SHA-256 digest, or
// nil when authentication is off.
func authTokenDigest(cfg *config) ([]byte, error) {
	switch {
	case cfg.authTokenSHA256 != "" && cfg.authTokenFile != "":
		return nil, errors.New("--auth-token-sha256 and --auth-token-file are mutually exclusive")
	case cfg.authTokenSHA256 != "":
		return server.ParseAuthTokenSHA256(cfg.authTokenSHA256)
	case cfg.authTokenFile != "":
		return server.LoadAuthTokenFile(cfg.authTokenFile)
	}
	return nil, nil
}

func run(cfg *config, log logr.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := validatePort("grpc-port", cfg.grpcPort); err != nil {
		return err
	}
	if err := validatePort("rest-port", cfg.restPort); err != nil {
		return err
	}
	if cfg.grpcPort == cfg.restPort {
		return fmt.Errorf("--grpc-port and --rest-port must differ (both %d)", cfg.grpcPort)
	}

	// Create the sandbox root if missing so a template whose image lacks the
	// directory still starts. MkdirAll errors if the path exists as a file.
	if err := os.MkdirAll(cfg.rootDir, 0o755); err != nil {
		return fmt.Errorf("root dir %q: %w", cfg.rootDir, err)
	}

	authDigest, err := authTokenDigest(cfg)
	if err != nil {
		return err
	}

	tlsConfig, err := loadTransport(cfg.transport, cfg.listenHost, len(authDigest) != 0)
	if err != nil {
		return err
	}
	obs, stopTracing, err := setupObservability(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer stopTracing()
	srv, err := server.New(server.Options{
		RootDir:                 cfg.rootDir,
		MetadataEnvPrefix:       cfg.metadataEnvPrefix,
		StreamChunkSize:         cfg.streamChunkSize,
		ExecutionPolicy:         cfg.executionPolicy,
		AuthTokenSHA256:         authDigest,
		MaxConcurrentExecutions: cfg.maxConcurrentExecutions,
		Log:                     log.WithName("rest"),
	})
	if err != nil {
		return fmt.Errorf("build server: %w", err)
	}

	grpcAddr := net.JoinHostPort(cfg.listenHost, strconv.Itoa(cfg.grpcPort))
	restAddr := net.JoinHostPort(cfg.listenHost, strconv.Itoa(cfg.restPort))

	grpcLis, err := net.Listen("tcp", grpcAddr)
	if err != nil {
		return fmt.Errorf("listen grpc %q: %w", grpcAddr, err)
	}
	restLis, err := net.Listen("tcp", restAddr)
	if err != nil {
		_ = grpcLis.Close()
		return fmt.Errorf("listen rest %q: %w", restAddr, err)
	}

	grpcOptions := obs.grpcOptions()
	grpcOptions = append(grpcOptions, srv.GRPCServerOptions()...)
	if tlsConfig != nil {
		grpcOptions = append(grpcOptions, grpc.Creds(credentials.NewTLS(tlsConfig.Clone())))
	}
	grpcServer := grpc.NewServer(grpcOptions...)
	srv.RegisterGRPC(grpcServer)
	reflection.Register(grpcServer)
	httpServer := &http.Server{
		Handler:           obs.wrapHTTP(srv.RESTHandler(), srv.ProtectREST),
		TLSConfig:         tlsConfig,
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       cfg.httpIdleTimeout,
	}

	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		if err := grpcServer.Serve(grpcLis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			return fmt.Errorf("grpc server: %w", err)
		}
		return nil
	})
	g.Go(func() error {
		var err error
		if tlsConfig != nil {
			httpServer.TLSConfig = tlsConfig.Clone()
			err = httpServer.ServeTLS(restLis, "", "")
		} else {
			err = httpServer.Serve(restLis)
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("rest server: %w", err)
		}
		return nil
	})
	if os.Getpid() == 1 {
		if !processmanager.ProcChildrenAvailable() {
			log.Info("orphaned processes will not be reaped: proc process enumeration is unavailable")
		}
		g.Go(func() error {
			srv.RunReaper(gctx)
			return nil
		})
	}
	g.Go(func() error {
		<-gctx.Done()
		log.Info("shutting down")

		// Flip readiness first so Kubernetes stops routing, then end child
		// processes and active watches — that closes their Start and
		// WatchDir streams and ends Execute calls, which is what allows
		// GracefulStop to complete.
		// Without ShutdownWatches an open watch would ride out the full
		// shutdown timeout and then be force-closed by Stop, which the
		// client observes as UNAVAILABLE instead of a clean end of stream.
		srv.SetReady(false)
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.shutdownTimeout)
		defer cancel()
		srv.ShutdownProcesses(shutdownCtx)
		srv.ShutdownWatches()
		// Shutdown is bounded by shutdownCtx; if it expires with connections
		// still open, force-close them so shutdown-timeout is a hard bound,
		// mirroring the gRPC GracefulStop/Stop fallback below.
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			log.Error(err, "rest server graceful shutdown incomplete; forcing close")
			_ = httpServer.Close()
		}

		grpcStopped := make(chan struct{})
		go func() {
			grpcServer.GracefulStop()
			close(grpcStopped)
		}()
		select {
		case <-grpcStopped:
		case <-shutdownCtx.Done():
			log.Info("grpc graceful stop exceeded shutdown-timeout; forcing stop")
			grpcServer.Stop()
			<-grpcStopped
		}
		return nil
	})

	log.Info("sandboxd listening",
		"version", version.Get().GitVersion,
		"sha", version.Get().GitSHA,
		"grpc", grpcLis.Addr().String(),
		"rest", restLis.Addr().String(),
		"rootDir", cfg.rootDir,
		"auth", authDigest != nil,
	)
	return g.Wait()
}
