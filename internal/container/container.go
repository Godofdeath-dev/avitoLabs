package container

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jonboulle/clockwork"
	"go.opentelemetry.io/otel"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	"github.com/Godofdeath-dev/avitoLabs/internal/config"
	"github.com/Godofdeath-dev/avitoLabs/internal/consumer/tripcommands"
	"github.com/Godofdeath-dev/avitoLabs/internal/domain/trip"
	pushgateway "github.com/Godofdeath-dev/avitoLabs/internal/gateway/push"
	"github.com/Godofdeath-dev/avitoLabs/internal/gateway/tripevents"
	pb "github.com/Godofdeath-dev/avitoLabs/internal/generated/trip/v1"
	grpcmiddleware "github.com/Godofdeath-dev/avitoLabs/internal/grpc/middleware"
	grpctrip "github.com/Godofdeath-dev/avitoLabs/internal/grpc/trip"
	grpcaddposition "github.com/Godofdeath-dev/avitoLabs/internal/grpc/trip/addposition"
	grpccreate "github.com/Godofdeath-dev/avitoLabs/internal/grpc/trip/create"
	grpcfinish "github.com/Godofdeath-dev/avitoLabs/internal/grpc/trip/finish"
	grpcget "github.com/Godofdeath-dev/avitoLabs/internal/grpc/trip/get"
	grpclistpositions "github.com/Godofdeath-dev/avitoLabs/internal/grpc/trip/listpositions"
	"github.com/Godofdeath-dev/avitoLabs/internal/grpc/trip/watchpositions"
	httphealth "github.com/Godofdeath-dev/avitoLabs/internal/http/health"
	"github.com/Godofdeath-dev/avitoLabs/internal/http/middleware"
	createhttp "github.com/Godofdeath-dev/avitoLabs/internal/http/trip/create"
	finishhttp "github.com/Godofdeath-dev/avitoLabs/internal/http/trip/finish"
	gethttp "github.com/Godofdeath-dev/avitoLabs/internal/http/trip/get"
	listpositionshttp "github.com/Godofdeath-dev/avitoLabs/internal/http/trip/positions/list"
	savepositionhttp "github.com/Godofdeath-dev/avitoLabs/internal/http/trip/positions/save"
	"github.com/Godofdeath-dev/avitoLabs/internal/infra/kafka"
	"github.com/Godofdeath-dev/avitoLabs/internal/infra/postgres"
	"github.com/Godofdeath-dev/avitoLabs/internal/infra/postgres/transaction"
	"github.com/Godofdeath-dev/avitoLabs/internal/infra/telemetry"
	"github.com/Godofdeath-dev/avitoLabs/internal/model"
	triprepo "github.com/Godofdeath-dev/avitoLabs/internal/repository/trip"
	createuc "github.com/Godofdeath-dev/avitoLabs/internal/usecase/trip/create"
	finishuc "github.com/Godofdeath-dev/avitoLabs/internal/usecase/trip/finish"
	getuc "github.com/Godofdeath-dev/avitoLabs/internal/usecase/trip/get"
	listpositionsuc "github.com/Godofdeath-dev/avitoLabs/internal/usecase/trip/positions/list"
	savepositionuc "github.com/Godofdeath-dev/avitoLabs/internal/usecase/trip/positions/save"
	"github.com/Godofdeath-dev/avitoLabs/internal/usecase/trip/positions/watch"
	"github.com/Godofdeath-dev/avitoLabs/internal/worker/positions"
)

type Container struct {
	hub                   *watch.Hub
	consumer              *kafka.Consumer
	producer              *kafka.Producer
	grpcServer            *grpc.Server
	grpcAddr              string
	grpcHealth            *health.Server
	httpServer            *http.Server
	pool                  *pgxpool.Pool
	otelShutdown          func(context.Context) error
	logger                *slog.Logger
	positions             *positions.Pool
	push                  interface{ Close() }
	unregisterPoolMetrics func() error
}

func New(ctx context.Context, cfg *config.Config) (*Container, error) {
	serviceName := cfg.ServiceName
	logger := telemetry.NewLogger(cfg.LogLevel, serviceName, nil)

	otelShutdown, err := telemetry.SetupOTel(ctx, serviceName)
	if err != nil {
		_ = otelShutdown(ctx)
		return nil, fmt.Errorf("setup otel: %w", err)
	}

	metrics, err := telemetry.NewMetrics()
	if err != nil {
		_ = otelShutdown(ctx)
		return nil, fmt.Errorf("create metrics: %w", err)
	}

	pool, err := postgres.NewPool(ctx, cfg, metrics)
	if err != nil {
		_ = otelShutdown(ctx)
		return nil, fmt.Errorf("create postgres pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, cfg.DatabaseConnectTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		_ = otelShutdown(ctx)
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	txManager := transaction.NewManager(pool, cfg.DatabaseQueryTimeout)
	repo := triprepo.New(pool, cfg.DatabaseQueryTimeout)

	positionMetrics, err := telemetry.NewPositionMetrics()
	if err != nil {
		pool.Close()
		_ = otelShutdown(ctx)
		return nil, err
	}
	tracer := otel.Tracer(serviceName)
	var push interface {
		RequestPosition(context.Context, model.StaleTrip) error
		Close()
	}
	if cfg.PushTransport == "http" {
		push, err = pushgateway.New(cfg.PushHTTPURL, cfg.PushRequestTimeout, tracer)
	} else {
		push, err = pushgateway.NewGRPC(cfg.PushGRPCAddr, cfg.PushRequestTimeout, tracer)
	}
	if err != nil {
		pool.Close()
		_ = otelShutdown(ctx)
		return nil, err
	}
	positionPool, err := positions.New(repo, push, positionMetrics, clockwork.NewRealClock(), positions.Config{Interval: cfg.PositionCheckInterval, StaleAfter: cfg.PositionStaleAfter, Workers: cfg.PositionWorkers, QueueSize: cfg.PositionQueueSize, RequestTimeout: cfg.PushRequestTimeout}, logger, tracer)
	if err != nil {
		push.Close()
		pool.Close()
		_ = otelShutdown(ctx)
		return nil, err
	}
	unregister, err := positionMetrics.BindPool(positionPool.Snapshot)
	if err != nil {
		push.Close()
		pool.Close()
		_ = otelShutdown(ctx)
		return nil, err
	}
	hub := watch.New(cfg.PositionSubscriberBuffer)
	savePositionUsecase := savepositionuc.New(repo, txManager, positionPool, positionMetrics, clockwork.NewRealClock()).WithSaved(hub.Publish)
	savePositionHandler := savepositionhttp.New(savePositionUsecase, logger)
	listPositionsUsecase := listpositionsuc.New(repo)
	listPositionsHandler := listpositionshttp.New(listPositionsUsecase, logger)

	createUsecase := createuc.New(repo, txManager, metrics, logger).WithCommands(repo)
	getUsecase := getuc.New(repo)
	producer, err := kafka.NewProducer(cfg.BrokerBrokers, cfg.BrokerTimeout)
	if err != nil {
		push.Close()
		pool.Close()
		_ = unregister()
		_ = otelShutdown(ctx)
		return nil, err
	}
	publisher, err := tripevents.New(producer, cfg.TripEventsTopic, logger)
	if err != nil {
		producer.Close()
		push.Close()
		pool.Close()
		_ = unregister()
		_ = otelShutdown(ctx)
		return nil, err
	}
	finishUsecase := finishuc.New(repo, txManager, metrics, logger).WithCompleted(func(ctx context.Context, item *trip.Trip) { hub.Finish(item.ID); publisher.Completed(ctx, item) })

	createHandler := createhttp.New(createUsecase, logger)
	getHandler := gethttp.New(getUsecase, logger)
	finishHandler := finishhttp.New(finishUsecase, logger)
	healthHandler := httphealth.New(pool, cfg.DatabaseQueryTimeout)

	r := chi.NewRouter()
	// Порядок из п. 6.4: Recover -> Tracing -> Logging -> Metrics -> роутер
	r.Use(middleware.Recover(logger))
	r.Use(middleware.Tracing(serviceName))
	r.Use(middleware.Logging(logger))
	r.Use(middleware.Metrics(metrics))

	r.Post("/api/v1/trips", createHandler.Handle)
	r.Get("/api/v1/trips/{tripId}", getHandler.Handle)
	r.Post("/api/v1/trips/{tripId}/finish", finishHandler.Handle)
	r.Post("/api/v1/trips/{tripId}/positions", savePositionHandler.Handle)
	r.Get("/api/v1/trips/{tripId}/positions", listPositionsHandler.Handle)
	r.Get("/health", healthHandler.Health)
	r.Get("/ready", healthHandler.Ready)

	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           middleware.ResolveRoute(r)(r),
		ReadHeaderTimeout: cfg.HTTPReadHeaderTimeout,
		ReadTimeout:       cfg.HTTPReadTimeout,
		WriteTimeout:      cfg.HTTPWriteTimeout,
		IdleTimeout:       cfg.HTTPIdleTimeout,
	}

	interceptor, err := grpcmiddleware.Unary(logger)
	if err != nil {
		push.Close()
		pool.Close()
		_ = unregister()
		_ = otelShutdown(ctx)
		return nil, err
	}
	streamInterceptor, err := grpcmiddleware.Stream(logger)
	if err != nil {
		producer.Close()
		push.Close()
		pool.Close()
		_ = unregister()
		_ = otelShutdown(ctx)
		return nil, err
	}
	rpcServer := grpc.NewServer(grpc.UnaryInterceptor(interceptor), grpc.StreamInterceptor(streamInterceptor))
	pb.RegisterTripServiceServer(rpcServer, &grpctrip.Server{WatchHandler: watchpositions.New(getUsecase, hub), CreateTripHandler: grpccreate.New(createUsecase), GetTripHandler: grpcget.New(getUsecase), FinishTripHandler: grpcfinish.New(finishUsecase), AddPositionHandler: grpcaddposition.New(savePositionUsecase), ListPositionsHandler: grpclistpositions.New(listPositionsUsecase)})
	rpcHealth := health.NewServer()
	rpcHealth.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(rpcServer, rpcHealth)
	reflection.Register(rpcServer)
	processor, err := tripcommands.NewProcessor(tripcommands.New(createUsecase), producer, cfg.TripCommandsDLQTopic, logger)
	if err != nil {
		producer.Close()
		push.Close()
		pool.Close()
		_ = unregister()
		_ = otelShutdown(ctx)
		return nil, err
	}
	consumer, err := kafka.NewConsumer(cfg.BrokerBrokers, cfg.TripCommandsTopic, cfg.ConsumerGroup, cfg.ConsumerWorkers, cfg.BrokerTimeout, processor.Process, logger)
	if err != nil {
		producer.Close()
		push.Close()
		pool.Close()
		_ = unregister()
		_ = otelShutdown(ctx)
		return nil, err
	}
	return &Container{
		hub: hub, consumer: consumer, producer: producer, grpcServer: rpcServer, grpcAddr: cfg.GRPCAddr, grpcHealth: rpcHealth,
		httpServer:   httpServer,
		pool:         pool,
		otelShutdown: otelShutdown,
		logger:       logger,
		positions:    positionPool, push: push, unregisterPoolMetrics: unregister,
	}, nil
}

func (c *Container) Logger() *slog.Logger {
	return c.logger
}

func (c *Container) Start(ctx context.Context) <-chan error {
	c.positions.Start(ctx)
	c.consumer.Start(ctx)
	errCh := make(chan error, 2)
	go func() {
		listener, err := net.Listen("tcp", c.grpcAddr)
		if err != nil {
			errCh <- err
			return
		}
		c.logger.Info("starting gRPC server", "addr", c.grpcAddr)
		if err := c.grpcServer.Serve(listener); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			errCh <- err
		}
	}()
	go func() {
		c.logger.Info("starting HTTP server", slog.String("addr", c.httpServer.Addr))
		if err := c.httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()
	return errCh
}

func (c *Container) Shutdown(ctx context.Context) error {
	var err error
	c.grpcHealth.Shutdown()
	c.hub.Close()
	rpcDone := make(chan struct{})
	go func() { c.grpcServer.GracefulStop(); close(rpcDone) }()
	if shutdownErr := c.httpServer.Shutdown(ctx); shutdownErr != nil {
		err = errors.Join(err, shutdownErr)
		_ = c.httpServer.Close()
	}
	select {
	case <-rpcDone:
	case <-ctx.Done():
		c.grpcServer.Stop()
		err = errors.Join(err, ctx.Err())
	}
	if stopErr := c.consumer.Stop(ctx); stopErr != nil {
		err = errors.Join(err, stopErr)
	}
	if stopErr := c.positions.Stop(ctx); stopErr != nil {
		err = errors.Join(err, stopErr)
	}
	c.producer.Close()
	c.push.Close()
	if unregisterErr := c.unregisterPoolMetrics(); unregisterErr != nil {
		err = errors.Join(err, unregisterErr)
	}
	if c.pool != nil {
		c.pool.Close()
	}
	if c.otelShutdown != nil {
		err = errors.Join(err, c.otelShutdown(ctx))
	}
	return err
}
