package push_test

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"github.com/Godofdeath-dev/avitoLabs/internal/gateway/push"
	pb "github.com/Godofdeath-dev/avitoLabs/internal/generated/push/v1"
	"github.com/Godofdeath-dev/avitoLabs/internal/model"
)

type pushServer struct {
	pb.UnimplementedPushServiceServer
	code     codes.Code
	requests chan *pb.SendPushRequest
}

func (s *pushServer) SendPush(_ context.Context, r *pb.SendPushRequest) (*pb.SendPushResponse, error) {
	s.requests <- r
	if s.code != codes.OK {
		return nil, status.Error(s.code, "push unavailable")
	}
	return &pb.SendPushResponse{}, nil
}

func TestGRPCGateway(t *testing.T) {
	for _, code := range []codes.Code{codes.OK, codes.Unavailable, codes.DeadlineExceeded, codes.ResourceExhausted} {
		t.Run(code.String(), func(t *testing.T) {
			listener := bufconn.Listen(1 << 20)
			server := grpc.NewServer()
			stub := &pushServer{code: code, requests: make(chan *pb.SendPushRequest, 2)}
			pb.RegisterPushServiceServer(server, stub)
			done := make(chan struct{})
			go func() { defer close(done); _ = server.Serve(listener) }()
			defer func() { server.Stop(); _ = listener.Close(); <-done }()
			gateway, err := push.NewGRPC("passthrough:///push", time.Second, noop.NewTracerProvider().Tracer("test"), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }))
			require.NoError(t, err)
			defer gateway.Close()
			item := model.StaleTrip{ID: uuid.New(), DriverID: uuid.New()}
			for range 2 {
				err = gateway.RequestPosition(context.Background(), item)
				require.Equal(t, code, status.Code(err))
				request := <-stub.requests
				require.Equal(t, item.DriverID.String(), request.RecipientId)
				require.Equal(t, item.ID.String(), request.Data["trip_id"])
				require.Equal(t, pb.PushKind_PUSH_KIND_REQUEST_POSITION, request.Kind)
				_, err = uuid.Parse(request.RequestId)
				require.NoError(t, err)
			}
		})
	}
}
