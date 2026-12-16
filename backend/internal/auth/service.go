package auth

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"recomp/backend/internal/config"
	"recomp/backend/internal/settings"
)

// AuthResponse contains tokens and user profile returned on login/setup/refresh.
type AuthResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	User         *User  `json:"user"`
}

// Service implements authentication, initial setup, and password management.
type Service struct {
	repo      *Repository
	jwtSecret string
	assetsDir string
}

// NewService creates an auth Service.
func NewService(repo *Repository, cfg *config.Config) *Service {
	return &Service{
		repo:      repo,
		jwtSecret: cfg.JWTSecret,
		assetsDir: cfg.AssetsDir,
	}
}

// BootstrapMasterIfConfigured seeds the initial master account when no users exist and ADMIN_EMAIL/ADMIN_PASSWORD are set.
func (s *Service) BootstrapMasterIfConfigured(ctx context.Context, cfg *config.Config) error {
	if cfg.AdminEmail == "" || cfg.AdminPassword == "" {
		return nil
	}
	count, err := s.repo.CountUsers(ctx)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(cfg.AdminPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	u, err := s.repo.CreateMasterTx(ctx, cfg.AdminEmail, cfg.AdminName, string(hash), s.assetsDir, settings.ImportDefaultsOptions{})
	if errors.Is(err, ErrSetupAlreadyDone) {
		return nil
	}
	if err != nil {
		return err
	}
	log.Printf("Usuari master inicialitzat per env: %s", u.Email)
	return nil
}

func (s *Service) NeedsSetup(ctx context.Context) (bool, error) {
	count, err := s.repo.CountUsers(ctx)
	if err != nil {
		return false, err
	}
	return count == 0, nil
}

func (s *Service) issueTokens(ctx context.Context, u *User) (*AuthResponse, error) {
	access, err := GenerateAccessToken(s.jwtSecret, u.ID, u.Email, u.Name, u.Role)
	if err != nil {
		return nil, err
	}
	rawRefresh, hashRefresh, err := GenerateRefreshToken()
	if err != nil {
		return nil, err
	}
	if err := s.repo.SaveRefreshToken(ctx, u.ID, hashRefresh, time.Now().Add(RefreshTokenTTL)); err != nil {
		return nil, err
	}
	return &AuthResponse{
		AccessToken:  access,
		RefreshToken: rawRefresh,
		User:         u,
	}, nil
}

func (s *Service) SetupMaster(ctx context.Context, email, name, password string, importOpts settings.ImportDefaultsOptions) (*AuthResponse, error) {
	if strings.TrimSpace(email) == "" || strings.TrimSpace(name) == "" {
		return nil, fmt.Errorf("el correu i el nom són obligatoris")
	}
	if len(password) < 8 {
		return nil, fmt.Errorf("la contrasenya ha de tenir almenys 8 caràcters")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	u, err := s.repo.CreateMasterTx(ctx, email, name, string(hash), s.assetsDir, importOpts)
	if err != nil {
		return nil, err
	}
	return s.issueTokens(ctx, u)
}

func (s *Service) Login(ctx context.Context, email, password string) (*AuthResponse, error) {
	u, err := s.repo.FindByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if !u.IsActive {
		return nil, ErrUserInactive
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)); err != nil {
		return nil, ErrInvalidCreds
	}
	return s.issueTokens(ctx, &u.User)
}

func (s *Service) Refresh(ctx context.Context, rawRefreshToken string) (*AuthResponse, error) {
	if strings.TrimSpace(rawRefreshToken) == "" {
		return nil, ErrInvalidRefresh
	}
	oldHash := HashToken(rawRefreshToken)
	newRaw, newHash, err := GenerateRefreshToken()
	if err != nil {
		return nil, err
	}
	u, err := s.repo.RotateRefreshToken(ctx, oldHash, newHash, time.Now().Add(RefreshTokenTTL))
	if err != nil {
		return nil, err
	}
	access, err := GenerateAccessToken(s.jwtSecret, u.ID, u.Email, u.Name, u.Role)
	if err != nil {
		return nil, err
	}
	return &AuthResponse{
		AccessToken:  access,
		RefreshToken: newRaw,
		User:         u,
	}, nil
}

func (s *Service) Logout(ctx context.Context, rawRefreshToken string) error {
	if strings.TrimSpace(rawRefreshToken) == "" {
		return nil
	}
	return s.repo.RevokeRefreshToken(ctx, HashToken(rawRefreshToken))
}

func (s *Service) GetMe(ctx context.Context, userID string) (*User, error) {
	return s.repo.FindByID(ctx, userID)
}

func (s *Service) ChangePassword(ctx context.Context, userID, currentPassword, newPassword string) error {
	if len(newPassword) < 8 {
		return fmt.Errorf("la nova contrasenya ha de tenir almenys 8 caràcters")
	}
	currentHash, err := s.repo.FindPasswordHashByID(ctx, userID)
	if err != nil {
		return err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(currentHash), []byte(currentPassword)); err != nil {
		return ErrInvalidCreds
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.repo.UpdatePasswordAndRevokeTokens(ctx, userID, string(newHash))
}
