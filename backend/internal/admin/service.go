package admin

import (
	"context"
	"fmt"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"recomp/backend/internal/config"
	"recomp/backend/internal/settings"
)

// CreateUserInput defines payload for creating a user from the master panel.
type CreateUserInput struct {
	Email          string                         `json:"email" binding:"required,email"`
	Name           string                         `json:"name" binding:"required"`
	Password       string                         `json:"password" binding:"required,min=8"`
	Role           string                         `json:"role"`
	ImportDefaults settings.ImportDefaultsOptions `json:"import_defaults"`
}

// UpdateUserInput defines mutable user fields for master administration.
type UpdateUserInput struct {
	Name     string `json:"name" binding:"required"`
	Role     string `json:"role" binding:"required"`
	IsActive bool   `json:"is_active"`
}

// Service implements master user management rules.
type Service struct {
	repo      *Repository
	assetsDir string
}

// NewService creates an admin Service.
func NewService(repo *Repository, cfg *config.Config) *Service {
	return &Service{
		repo:      repo,
		assetsDir: cfg.AssetsDir,
	}
}

func (s *Service) ListUsers(ctx context.Context) ([]AdminUser, error) {
	return s.repo.ListUsers(ctx)
}

func (s *Service) CreateUser(ctx context.Context, in CreateUserInput) (*AdminUser, error) {
	role := strings.TrimSpace(in.Role)
	if role == "" {
		role = "user"
	}
	if role != "user" && role != "master" {
		return nil, fmt.Errorf("rol no vàlid (ha de ser 'user' o 'master')")
	}
	if len(in.Password) < 8 {
		return nil, fmt.Errorf("la contrasenya ha de tenir almenys 8 caràcters")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	return s.repo.CreateUserTx(ctx, in.Email, in.Name, string(hash), role, s.assetsDir, in.ImportDefaults)
}

func (s *Service) UpdateUser(ctx context.Context, actorID, targetID string, in UpdateUserInput) (*AdminUser, error) {
	if in.Role != "user" && in.Role != "master" {
		return nil, fmt.Errorf("rol no vàlid (ha de ser 'user' o 'master')")
	}
	if actorID == targetID {
		if !in.IsActive {
			return nil, fmt.Errorf("no pots desactivar el teu propi compte master")
		}
		if in.Role != "master" {
			return nil, fmt.Errorf("no pots treure't el rol master a tu mateix")
		}
	}
	return s.repo.UpdateUser(ctx, targetID, in.Name, in.Role, in.IsActive)
}

func (s *Service) ResetPassword(ctx context.Context, targetID, newPassword string) error {
	if len(newPassword) < 8 {
		return fmt.Errorf("la nova contrasenya ha de tenir almenys 8 caràcters")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.repo.ResetPassword(ctx, targetID, string(hash))
}

func (s *Service) DeleteUser(ctx context.Context, actorID, targetID string) error {
	if actorID == targetID {
		return fmt.Errorf("no pots eliminar el teu propi compte master")
	}
	return s.repo.DeleteUser(ctx, targetID)
}
