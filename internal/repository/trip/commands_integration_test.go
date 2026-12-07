//go:build integration

package trip_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Godofdeath-dev/avitoLabs/internal/infra/postgres/transaction"
	"github.com/Godofdeath-dev/avitoLabs/internal/model"
	repo "github.com/Godofdeath-dev/avitoLabs/internal/repository/trip"
	"github.com/Godofdeath-dev/avitoLabs/internal/usecase/trip/create"
)

type failingInbox struct{ *repo.Repository }

func (f failingInbox) SaveCommand(context.Context, uuid.UUID, uuid.UUID) error {
	return errors.New("inbox write failed")
}

func TestCommandAtomicityAndConcurrentDuplicate(t *testing.T) {
	pool := setupTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	r := repo.New(pool, 3*time.Second)
	tx := transaction.NewManager(pool, 3*time.Second)
	in := model.CreateTripInput{UserID: uuid.New(), DriverID: uuid.New()}
	defer func() { _, _ = pool.Exec(context.WithoutCancel(ctx), "DELETE FROM trips WHERE user_id=$1", in.UserID) }()
	id := uuid.New()
	_, err := create.New(r, tx, nil, nil).WithCommands(failingInbox{r}).ExecuteCommand(ctx, id, in)
	require.Error(t, err)
	var count int
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM trips WHERE user_id=$1", in.UserID).Scan(&count))
	require.Zero(t, count)
	uc := create.New(r, tx, nil, nil).WithCommands(r)
	type outcome struct {
		duplicate bool
		err       error
	}
	results := make(chan outcome, 2)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			duplicate, err := uc.ExecuteCommand(ctx, id, in)
			results <- outcome{duplicate, err}
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	duplicates := 0
	for result := range results {
		require.NoError(t, result.err)
		if result.duplicate {
			duplicates++
		}
	}
	require.Equal(t, 1, duplicates)
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM trips WHERE user_id=$1", in.UserID).Scan(&count))
	require.Equal(t, 1, count)
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM processed_commands WHERE command_id=$1", id).Scan(&count))
	require.Equal(t, 1, count)
}
