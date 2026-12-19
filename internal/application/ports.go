package application

import (
	"context"
	"github.com/sherzot/sherzot/internal/domain"
)

// RepositorySource has no mutation capability.
type RepositorySource interface {
	ListPublicRepositories(context.Context) ([]domain.Repository, error)
}
