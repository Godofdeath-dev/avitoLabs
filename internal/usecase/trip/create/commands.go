package create

import (
	"context"

	"github.com/google/uuid"

	"github.com/Godofdeath-dev/avitoLabs/internal/model"
)

//go:generate go tool mockgen -source commands.go -destination commands_mocks_test.go -package create_test
type commandRepository interface {
	LockCommand(context.Context, uuid.UUID) error
	CommandProcessed(context.Context, uuid.UUID) (bool, error)
	SaveCommand(context.Context, uuid.UUID, uuid.UUID) error
}

func (u *Usecase) WithCommands(repo commandRepository) *Usecase { u.commands = repo; return u }
func (u *Usecase) ExecuteCommand(ctx context.Context, id uuid.UUID, in model.CreateTripInput) (bool, error) {
	_, duplicate, err := u.execute(ctx, in, &id)
	return duplicate, err
}
