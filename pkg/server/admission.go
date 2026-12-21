// SPDX-License-Identifier: Apache-2.0

package server

import (
	"context"

	processv1 "github.com/timsolov/agent-sandbox/spec/process/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type executionAdmission struct {
	slots chan struct{}
}

func newExecutionAdmission(maximum int) *executionAdmission {
	return &executionAdmission{slots: make(chan struct{}, maximum)}
}

func (a *executionAdmission) acquire(ctx context.Context) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, status.FromContextError(err).Err()
	}
	select {
	case a.slots <- struct{}{}:
		return func() { <-a.slots }, nil
	default:
		return nil, status.Error(codes.ResourceExhausted, "concurrent execution limit exceeded")
	}
}

func (a *executionAdmission) unaryInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	switch info.FullMethod {
	case processv1.ProcessService_Execute_FullMethodName, processv1.ProcessService_ExecuteWithLimits_FullMethodName:
		release, err := a.acquire(ctx)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	return handler(ctx, req)
}

func (a *executionAdmission) streamInterceptor(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	if info.FullMethod == processv1.ProcessService_Start_FullMethodName {
		release, err := a.acquire(ss.Context())
		if err != nil {
			return err
		}
		defer release()
	}
	return handler(srv, ss)
}
