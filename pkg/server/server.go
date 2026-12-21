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

// Package server implements the sandboxd hybrid runtime API defined by
// KEP-539.2: the ProcessService gRPC API (real-time process execution),
// the Filesystem & Runtime REST API (stateless file transfers and probes),
// and the FileWatcherService gRPC API (real-time filesystem event streaming).
package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"syscall"
	"time"

	"github.com/go-logr/logr"
	"google.golang.org/grpc"

	"github.com/timsolov/agent-sandbox/pkg/processmanager"
	processv1 "github.com/timsolov/agent-sandbox/spec/process/v1"
	watcherv1 "github.com/timsolov/agent-sandbox/spec/watcher/v1"
)

// Process-lifecycle timing knobs for the server package. Daemon-level knobs
// (HTTP timeouts, shutdown budget) live in cmd/sandboxd/main.go, mirroring
// how envd organizes its constants.
const (
	// processShutdownGrace is how long child processes get to exit after
	// SIGTERM before being SIGKILLed during daemon shutdown.
	processShutdownGrace = 2 * time.Second
	// pipeDrainGrace bounds how long Start waits for the stdout/stderr pipe
	// readers, or the PTY reader, to reach EOF after the child process has
	// exited (a grandchild may still hold the write end or the PTY slave).
	pipeDrainGrace = 5 * time.Second
	// waitDelay bounds how long cmd.Wait blocks on I/O drain after the
	// child exits. Without it, a grandchild holding the stdout/stderr
	// write ends keeps Wait blocked indefinitely.
	waitDelay = 10 * time.Second
	// executionCleanupTimeout bounds waiting for unary termination and reaping.
	executionCleanupTimeout = 10 * time.Second
)

// Options configures a sandboxd Server.
type Options struct {
	// RootDir is the sandbox root all file operations and working
	// directories are confined to. Required: New returns an error when
	// empty rather than defaulting to "/", which would disable confinement.
	RootDir string
	// MetadataEnvPrefix selects which environment variables are exposed on
	// GET /v1/metadata.
	MetadataEnvPrefix string
	// StreamChunkSize is the stdout/stderr streaming buffer size in bytes
	// for ProcessService.Start. Non-positive selects the 4096-byte default.
	StreamChunkSize int
	// ExecutionPolicy applies defaults and ceilings to unary command execution.
	ExecutionPolicy ExecutionPolicy
	// AuthTokenSHA256, when set, is the SHA-256 digest of a bearer token
	// required as "Authorization: Bearer <token>" on every gRPC call and
	// every REST request except GET /v1/health. Nil leaves the API
	// unauthenticated.
	AuthTokenSHA256 []byte
	// MaxConcurrentExecutions limits execution RPCs, not OS process count. Zero is unlimited.
	MaxConcurrentExecutions int
	Log                     logr.Logger
}

// Server bundles the gRPC ProcessService and FileWatcherService and the REST
// FilesystemService behind a shared process registry so shutdown can reach
// every child process.
type Server struct {
	registry      *processmanager.ProcessRegistry
	processServer *ProcessServer
	watcherServer *FileWatcherServer
	restServer    *RESTServer
	auth          *tokenChecker
	admission     *executionAdmission
}

// New assembles a Server from opts.
func New(opts Options) (*Server, error) {
	if opts.RootDir == "" {
		return nil, errors.New("RootDir is required: refusing to default to \"/\", which would disable sandbox confinement")
	}
	if err := opts.ExecutionPolicy.validate(); err != nil {
		return nil, fmt.Errorf("invalid execution policy: %w", err)
	}
	if opts.MaxConcurrentExecutions < 0 {
		return nil, errors.New("MaxConcurrentExecutions must not be negative")
	}
	registry := processmanager.NewProcessRegistry()
	s := &Server{
		registry:      registry,
		processServer: NewProcessServer(opts.RootDir, registry, opts.StreamChunkSize, opts.Log),
		watcherServer: NewFileWatcherServer(opts.RootDir, opts.Log),
		restServer:    NewRESTServer(opts.RootDir, opts.MetadataEnvPrefix, opts.Log),
	}
	s.processServer.executionPolicy = opts.ExecutionPolicy
	if opts.MaxConcurrentExecutions > 0 {
		s.admission = newExecutionAdmission(opts.MaxConcurrentExecutions)
	}
	if opts.AuthTokenSHA256 != nil {
		if len(opts.AuthTokenSHA256) != AuthTokenDigestSize {
			return nil, fmt.Errorf("AuthTokenSHA256 must be %d bytes, got %d",
				AuthTokenDigestSize, len(opts.AuthTokenSHA256))
		}
		s.auth = newTokenChecker(opts.AuthTokenSHA256)
	}
	return s, nil
}

// GRPCServerOptions returns the options the gRPC server must be built with:
// the bearer-token interceptors when an auth token is configured. They apply
// to every service on that server, reflection included.
func (s *Server) GRPCServerOptions() []grpc.ServerOption {
	var unary []grpc.UnaryServerInterceptor
	var stream []grpc.StreamServerInterceptor
	if s.auth != nil {
		unary = append(unary, s.auth.unaryInterceptor)
		stream = append(stream, s.auth.streamInterceptor)
	}
	if s.admission != nil {
		unary = append(unary, s.admission.unaryInterceptor)
		stream = append(stream, s.admission.streamInterceptor)
	}
	if len(unary) == 0 && len(stream) == 0 {
		return nil
	}
	return []grpc.ServerOption{grpc.ChainUnaryInterceptor(unary...), grpc.ChainStreamInterceptor(stream...)}
}

// RegisterGRPC attaches the ProcessService and FileWatcherService to grpcServer.
func (s *Server) RegisterGRPC(grpcServer *grpc.Server) {
	processv1.RegisterProcessServiceServer(grpcServer, s.processServer)
	watcherv1.RegisterFileWatcherServiceServer(grpcServer, s.watcherServer)
}

// RESTHandler returns the handler serving the Filesystem & Runtime REST API.
func (s *Server) RESTHandler() http.Handler {
	return s.ProtectREST(s.restServer.Handler())
}

// ProtectREST applies the same authentication policy to additional endpoints.
func (s *Server) ProtectREST(next http.Handler) http.Handler {
	if s.auth == nil {
		return next
	}
	return s.auth.middleware(next, s.restServer)
}

// SetReady toggles the /v1/health readiness response.
func (s *Server) SetReady(ready bool) {
	s.restServer.SetReady(ready)
}

// ShutdownProcesses terminates every command sandboxd started: SIGTERM, a
// grace period, then SIGKILL for stragglers. Ending them also ends their Start
// streams and Execute calls, unblocking a subsequent grpc GracefulStop.
func (s *Server) ShutdownProcesses(ctx context.Context) {
	s.registry.SignalAll(syscall.SIGTERM)

	select {
	case <-time.After(processShutdownGrace):
	case <-ctx.Done():
	}
	s.registry.SignalAll(syscall.SIGKILL)
}

// RunReaper collects orphaned grandchildren until ctx is done. Run it only when
// sandboxd is PID 1, the one case where orphans are re-parented to it.
func (s *Server) RunReaper(ctx context.Context) {
	s.registry.RunReaper(ctx)
}

// ShutdownWatches ends all active WatchDir streams with a clean
// end-of-stream, unblocking a subsequent grpc GracefulStop the same way
// ShutdownProcesses does for the Start streams.
func (s *Server) ShutdownWatches() {
	s.watcherServer.Shutdown()
}
