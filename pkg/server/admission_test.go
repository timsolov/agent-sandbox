// SPDX-License-Identifier: Apache-2.0

package server

import (
	"context"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/require"
	processv1 "github.com/timsolov/agent-sandbox/spec/process/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestConcurrentExecutionAdmissionAllowsControlRPCs(t *testing.T) {
	s, err := New(Options{RootDir: t.TempDir(), MaxConcurrentExecutions: 1, Log: logr.Discard()})
	require.NoError(t, err)
	gs := grpc.NewServer(s.GRPCServerOptions()...)
	s.RegisterGRPC(gs)
	client := connectProcessClient(t, gs)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	stream, err := client.Start(ctx, &processv1.StartRequest{Config: &processv1.ProcessConfig{Command: []string{"sleep", "60"}}})
	require.NoError(t, err)
	msg, err := stream.Recv()
	require.NoError(t, err)
	require.NotNil(t, msg.GetInit())
	pid := msg.GetInit().GetProcessId()
	req := &processv1.ExecuteRequest{Config: &processv1.ProcessConfig{Command: []string{"echo", "ok"}}}
	_, err = client.Execute(ctx, req)
	require.Equal(t, codes.ResourceExhausted, status.Code(err))
	_, err = client.ExecuteWithLimits(ctx, &processv1.ExecuteWithLimitsRequest{Config: req.Config})
	require.Equal(t, codes.ResourceExhausted, status.Code(err))
	// Control RPCs are not blocked by a running command.
	_, err = client.SendSignal(ctx, &processv1.SendSignalRequest{ProcessId: pid, Signal: processv1.Signal_SIGNAL_SIGTERM})
	require.NoError(t, err)
	for {
		msg, err = stream.Recv()
		require.NoError(t, err)
		if msg.GetExit() != nil {
			break
		}
	}
	require.Eventually(t, func() bool {
		resp, e := client.Execute(ctx, req)
		return e == nil && string(resp.GetStdout()) == "ok\n"
	}, 3*time.Second, 20*time.Millisecond)
}
