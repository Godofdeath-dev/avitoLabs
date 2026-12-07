package tripcommands_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/Godofdeath-dev/avitoLabs/internal/consumer/tripcommands"
)

func validCommand() map[string]any {
	return map[string]any{"command_id": uuid.NewString(), "user_id": uuid.NewString(), "driver_id": uuid.NewString(), "price": 0, "start_point": map[string]any{"latitude": 0, "longitude": 0}, "end_point": map[string]any{"latitude": 0, "longitude": 0}, "issued_at": time.Now().UTC(), "future_field": "ignored"}
}

func TestValidAndDuplicate(t *testing.T) {
	for _, duplicate := range []bool{false, true} {
		ctrl := gomock.NewController(t)
		uc := NewMockcreator(ctrl)
		command := validCommand()
		id := uuid.MustParse(command["command_id"].(string))
		uc.EXPECT().ExecuteCommand(gomock.Any(), id, gomock.Any()).Return(duplicate, nil)
		body, err := json.Marshal(command)
		require.NoError(t, err)
		result, err := tripcommands.New(uc).Handle(context.Background(), []byte(command["driver_id"].(string)), body)
		require.NoError(t, err)
		if duplicate {
			require.Equal(t, "duplicate", result)
		} else {
			require.Equal(t, "ok", result)
		}
	}
}

func TestInvalidCommands(t *testing.T) {
	for _, field := range []string{"command_id", "user_id", "driver_id", "start_point", "end_point", "issued_at", "price"} {
		t.Run(field, func(t *testing.T) {
			command := validCommand()
			key := []byte(command["driver_id"].(string))
			delete(command, field)
			body, err := json.Marshal(command)
			require.NoError(t, err)
			uc := NewMockcreator(gomock.NewController(t))
			_, err = tripcommands.New(uc).Handle(context.Background(), key, body)
			require.Error(t, err)
		})
	}
}
