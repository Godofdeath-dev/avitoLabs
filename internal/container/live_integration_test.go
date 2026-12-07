//go:build integration

package container_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/Godofdeath-dev/avitoLabs/internal/config"
	"github.com/Godofdeath-dev/avitoLabs/internal/container"
	pb "github.com/Godofdeath-dev/avitoLabs/internal/generated/trip/v1"
)

func unusedAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := listener.Addr().String()
	require.NoError(t, listener.Close())
	return addr
}

func TestLiveHTTPGRPCAndStreaming(t *testing.T) {
	if os.Getenv("DATABASE_URL") == "" || os.Getenv("BROKER_BROKERS") == "" || os.Getenv("PUSH_GRPC_ADDR") == "" {
		t.Skip("lab 4 environment required")
	}
	cfg, err := config.Load()
	require.NoError(t, err)
	cfg.HTTPAddr = unusedAddress(t)
	cfg.GRPCAddr = unusedAddress(t)
	cfg.PositionCheckInterval = time.Hour
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	require.NoError(t, err)
	defer pool.Close()
	user, driver := uuid.New(), uuid.New()
	defer func() { _, _ = pool.Exec(context.WithoutCancel(ctx), "DELETE FROM trips WHERE user_id=$1", user) }()
	app, err := container.New(context.Background(), cfg)
	require.NoError(t, err)
	app.Start(context.Background())
	defer func() {
		stop, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		require.NoError(t, app.Shutdown(stop))
	}()
	conn, err := grpc.NewClient(cfg.GRPCAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer conn.Close()
	client := pb.NewTripServiceClient(conn)
	item, err := client.CreateTrip(ctx, &pb.CreateTripRequest{UserId: user.String(), DriverId: driver.String(), StartPoint: &pb.Coordinates{}, EndPoint: &pb.Coordinates{}, Price: 100}, grpc.WaitForReady(true))
	require.NoError(t, err)
	httpClient := &http.Client{Timeout: 3 * time.Second}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+cfg.HTTPAddr+"/api/v1/trips/"+item.Id, nil)
	require.NoError(t, err)
	response, err := httpClient.Do(request)
	require.NoError(t, err)
	require.Equal(t, 200, response.StatusCode)
	var payload map[string]any
	require.NoError(t, json.NewDecoder(response.Body).Decode(&payload))
	require.NoError(t, response.Body.Close())
	require.Equal(t, item.Id, payload["id"])
	require.Equal(t, item.UserId, payload["user_id"])
	require.Equal(t, item.DriverId, payload["driver_id"])
	require.Equal(t, float64(item.Price), payload["price"])
	require.Equal(t, "active", payload["status"])
	stream, err := client.WatchTripPositions(ctx, &pb.WatchTripPositionsRequest{TripId: item.Id})
	require.NoError(t, err)
	_, err = stream.Header()
	require.NoError(t, err)
	body, err := json.Marshal(map[string]any{"coordinates": map[string]any{"latitude": 1.0, "longitude": 2.0}, "recorded_at": time.Now().UTC()})
	require.NoError(t, err)
	request, err = http.NewRequestWithContext(ctx, http.MethodPost, "http://"+cfg.HTTPAddr+"/api/v1/trips/"+item.Id+"/positions", bytes.NewReader(body))
	require.NoError(t, err)
	response, err = httpClient.Do(request)
	require.NoError(t, err)
	require.Equal(t, 201, response.StatusCode)
	require.NoError(t, response.Body.Close())
	position, err := stream.Recv()
	require.NoError(t, err)
	require.Equal(t, item.Id, position.TripId)
	require.Equal(t, 1.0, position.Coordinates.Latitude)
	route, err := client.ListPositions(ctx, &pb.ListPositionsRequest{TripId: item.Id})
	require.NoError(t, err)
	require.Len(t, route.Positions, 1)
	second, err := client.AddPosition(ctx, &pb.AddPositionRequest{TripId: item.Id, Coordinates: &pb.Coordinates{Latitude: 3, Longitude: 4}, RecordedAt: timestamppb.Now()})
	require.NoError(t, err)
	position, err = stream.Recv()
	require.NoError(t, err)
	require.Equal(t, second.Id, position.Id)
	finished, err := client.FinishTrip(ctx, &pb.FinishTripRequest{TripId: item.Id})
	require.NoError(t, err)
	require.Equal(t, pb.TripStatus_TRIP_STATUS_COMPLETED, finished.Status)
	_, err = stream.Recv()
	require.ErrorIs(t, err, io.EOF)
	reader, err := kgo.NewClient(kgo.SeedBrokers(cfg.BrokerBrokers...), kgo.ConsumeTopics(cfg.TripEventsTopic), kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()))
	require.NoError(t, err)
	defer reader.Close()
	found := false
	for !found && ctx.Err() == nil {
		for _, record := range reader.PollRecords(ctx, 100).Records() {
			if string(record.Key) == item.Id {
				var event map[string]any
				require.NoError(t, json.Unmarshal(record.Value, &event))
				require.Equal(t, "trip.completed", event["event_type"])
				found = true
			}
		}
	}
	require.True(t, found, "completion event missing")
}
