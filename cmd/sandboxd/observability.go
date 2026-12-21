// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/go-logr/logr"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	otelcodes "go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type telemetry struct {
	registry     *prometheus.Registry
	rpcDuration  *prometheus.HistogramVec
	httpDuration *prometheus.HistogramVec
	httpRequests *prometheus.CounterVec
	rpcActive    *prometheus.GaugeVec
	tracer       trace.Tracer
}

func setupObservability(ctx context.Context, cfg *config, log logr.Logger) (*telemetry, func(), error) {
	o := &telemetry{}
	stop := func() {}
	if cfg.metrics {
		o.registry = prometheus.NewRegistry()
		o.rpcDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "sandboxd_rpc_duration_seconds", Help: "RPC duration by registered operation and gRPC status.",
		}, []string{"operation", "code"})
		o.rpcActive = prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "sandboxd_rpc_active", Help: "Active RPCs by registered operation.",
		}, []string{"operation"})
		o.httpDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "sandboxd_http_duration_seconds", Help: "HTTP duration by bounded route and method.",
		}, []string{"route", "method"})
		o.httpRequests = prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "sandboxd_http_requests_total", Help: "HTTP requests by status and method.",
		}, []string{"code", "method"})
		o.registry.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
			o.rpcDuration, o.rpcActive, o.httpDuration, o.httpRequests)
	}
	if cfg.tracing {
		exporter, err := otlptracegrpc.New(ctx)
		if err != nil {
			return nil, nil, err
		}
		res, err := resource.New(ctx, resource.WithAttributes(attribute.String("service.name", "sandboxd")), resource.WithTelemetrySDK(), resource.WithFromEnv())
		if err != nil {
			_ = exporter.Shutdown(ctx)
			return nil, nil, err
		}
		provider := sdktrace.NewTracerProvider(sdktrace.WithBatcher(exporter), sdktrace.WithResource(res))
		o.tracer = provider.Tracer("github.com/timsolov/agent-sandbox")
		otel.SetTracerProvider(provider)
		stop = func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := provider.Shutdown(ctx); err != nil {
				log.Error(err, "trace exporter shutdown incomplete")
			}
		}
	}
	return o, stop, nil
}

func (o *telemetry) grpcOptions() []grpc.ServerOption {
	if o.registry == nil && o.tracer == nil {
		return nil
	}
	return []grpc.ServerOption{grpc.ChainUnaryInterceptor(o.unary), grpc.ChainStreamInterceptor(o.stream)}
}

func rpcOperation(method string) string {
	switch method {
	case "/process.v1.ProcessService/Start",
		"/process.v1.ProcessService/Execute",
		"/process.v1.ProcessService/ExecuteWithLimits",
		"/process.v1.ProcessService/WriteStdin",
		"/process.v1.ProcessService/SendSignal",
		"/process.v1.ProcessService/ResizeTTY",
		"/watcher.v1.FileWatcherService/WatchDir":
		return method
	default:
		return "other"
	}
}

type metadataCarrier metadata.MD

func (m metadataCarrier) Get(key string) string {
	values := metadata.MD(m).Get(key)
	if len(values) == 0 {
		return ""
	}
	return values[0]
}
func (m metadataCarrier) Set(key, value string) { metadata.MD(m).Set(key, value) }
func (m metadataCarrier) Keys() []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	return keys
}

func (o *telemetry) observeRPC(ctx context.Context, method string) (context.Context, func(error)) {
	op := rpcOperation(method)
	start := time.Now()
	if o.registry != nil {
		o.rpcActive.WithLabelValues(op).Inc()
	}
	var span trace.Span
	if o.tracer != nil {
		md, _ := metadata.FromIncomingContext(ctx)
		ctx = propagation.TraceContext{}.Extract(ctx, metadataCarrier(md))
		ctx, span = o.tracer.Start(ctx, op, trace.WithSpanKind(trace.SpanKindServer))
	}
	return ctx, func(err error) {
		code := status.Code(err).String()
		if o.registry != nil {
			o.rpcActive.WithLabelValues(op).Dec()
			o.rpcDuration.WithLabelValues(op, code).Observe(time.Since(start).Seconds())
		}
		if span != nil {
			span.SetAttributes(attribute.String("rpc.grpc.status_code", code))
			if err != nil {
				span.SetStatus(otelcodes.Error, code)
			}
			span.End()
		}
	}
}

func (o *telemetry) unary(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
	ctx, finish := o.observeRPC(ctx, info.FullMethod)
	defer func() { finish(err) }()
	return handler(ctx, req)
}

type streamContext struct {
	grpc.ServerStream
	ctx context.Context
}

func (s streamContext) Context() context.Context { return s.ctx }

func (o *telemetry) stream(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) (err error) {
	ctx, finish := o.observeRPC(ss.Context(), info.FullMethod)
	defer func() { finish(err) }()
	return handler(srv, streamContext{ServerStream: ss, ctx: ctx})
}

func httpRoute(path string) string {
	switch {
	case path == "/metrics":
		return "metrics"
	case path == "/v1/health":
		return "health"
	case path == "/v1/metadata":
		return "metadata"
	case path == "/v1/files" || strings.HasPrefix(path, "/v1/files/"):
		return "files"
	default:
		return "other"
	}
}
func httpMethod(method string) string {
	switch method {
	case "GET", "HEAD", "PUT", "DELETE", "POST", "PATCH", "OPTIONS":
		return method
	default:
		return "other"
	}
}

func (o *telemetry) wrapHTTP(api http.Handler, protect func(http.Handler) http.Handler) http.Handler {
	if o.registry == nil && o.tracer == nil {
		return api
	}
	next := api
	if o.registry != nil {
		metrics := protect(promhttp.HandlerFor(o.registry, promhttp.HandlerOpts{}))
		next = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/metrics" {
				metrics.ServeHTTP(w, r)
				return
			}
			api.ServeHTTP(w, r)
		})
		next = promhttp.InstrumentHandlerCounter(o.httpRequests, next)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		route, method, start := httpRoute(r.URL.Path), httpMethod(r.Method), time.Now()
		if o.registry != nil {
			defer func() { o.httpDuration.WithLabelValues(route, method).Observe(time.Since(start).Seconds()) }()
		}
		if o.tracer != nil {
			ctx := propagation.TraceContext{}.Extract(r.Context(), propagation.HeaderCarrier(r.Header))
			ctx, span := o.tracer.Start(ctx, method+" "+route, trace.WithSpanKind(trace.SpanKindServer))
			defer span.End()
			r = r.WithContext(ctx)
		}
		next.ServeHTTP(w, r)
	})
}
