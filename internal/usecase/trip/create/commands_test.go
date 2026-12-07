package create_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/Godofdeath-dev/avitoLabs/internal/model"
	"github.com/Godofdeath-dev/avitoLabs/internal/usecase/trip/create"
)

func TestCommandTransaction(t *testing.T) {
	for _, tc := range []struct {
		name      string
		duplicate bool
		commitErr error
	}{{"create", false, nil}, {"duplicate", true, nil}, {"rollback", false, errors.New("commit failed")}} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := NewMocktripRepository(ctrl)
			inbox := NewMockcommandRepository(ctrl)
			tx := NewMocktxManager(ctrl)
			id := uuid.New()
			inbox.EXPECT().LockCommand(gomock.Any(), id).Return(nil)
			inbox.EXPECT().CommandProcessed(gomock.Any(), id).Return(tc.duplicate, nil)
			if !tc.duplicate {
				repo.EXPECT().InsertTrip(gomock.Any(), gomock.Any()).Return(nil)
				repo.EXPECT().AddStatusHistory(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
				inbox.EXPECT().SaveCommand(gomock.Any(), id, gomock.Any()).Return(nil)
			}
			tx.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
				require.NoError(t, fn(ctx))
				return tc.commitErr
			})
			uc := create.New(repo, tx, nil, nil).WithCommands(inbox)
			duplicate, err := uc.ExecuteCommand(context.Background(), id, model.CreateTripInput{UserID: uuid.New(), DriverID: uuid.New()})
			if tc.commitErr != nil {
				require.ErrorIs(t, err, tc.commitErr)
			} else {
				require.NoError(t, err)
				require.Equal(t, tc.duplicate, duplicate)
			}
		})
	}
}
