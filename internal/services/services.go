package services

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"

	"github.com/pyairtable/pyairtable-tenant-service-go/internal/config"
	"github.com/pyairtable/pyairtable-tenant-service-go/internal/models"
	"github.com/pyairtable/pyairtable-tenant-service-go/internal/repositories"
)

// TenantServiceInterface defines methods for tenant business logic
type TenantServiceInterface interface {
	CreateTenant(ctx context.Context, req CreateTenantRequest) (*models.Tenant, error)
	GetTenant(ctx context.Context, tenantID uuid.UUID) (*models.Tenant, error)
	GetTenantBySlug(ctx context.Context, slug string) (*models.Tenant, error)
	ListTenants(ctx context.Context, req ListTenantsRequest) ([]models.Tenant, int64, error)
	UpdateTenant(ctx context.Context, tenantID uuid.UUID, req UpdateTenantRequest) (*models.Tenant, error)
	DeactivateTenant(ctx context.Context, tenantID uuid.UUID) error
	GetTenantStats(ctx context.Context, tenantID uuid.UUID, fromDate, toDate time.Time) ([]models.TenantUsageStats, error)
	ValidateQuotas(ctx context.Context, tenant *models.Tenant) error
	UpdateSubscription(ctx context.Context, tenantID uuid.UUID, plan models.SubscriptionPlan) error
}

// TenantMemberServiceInterface defines methods for tenant member management
type TenantMemberServiceInterface interface {
	InviteUser(ctx context.Context, req InviteUserRequest) (*models.TenantInvitation, error)
	AcceptInvitation(ctx context.Context, token string) (*models.TenantMember, error)
	ListMembers(ctx context.Context, tenantID uuid.UUID, offset, limit int) ([]models.TenantMember, int64, error)
	RemoveMember(ctx context.Context, tenantID, userID uuid.UUID) error
	UpdateMemberRole(ctx context.Context, tenantID, userID uuid.UUID, role models.TenantMemberRole) error
	GetUserTenants(ctx context.Context, userID uuid.UUID) ([]models.TenantMember, error)
}

// EventServiceInterface defines methods for event management
type EventServiceInterface interface {
	EmitEvent(ctx context.Context, tenantID uuid.UUID, eventType string, eventData map[string]interface{}, actorID uuid.UUID, actorType string) error
	GetTenantEvents(ctx context.Context, tenantID uuid.UUID, offset, limit int, eventTypes []string) ([]models.Event, int64, error)
}

// Common errors
var (
	ErrTenantNotFound      = errors.New("tenant not found")
	ErrTenantSlugExists    = errors.New("tenant slug already exists")
	ErrInvalidCredentials  = errors.New("invalid credentials")
	ErrPermissionDenied    = errors.New("permission denied")
	ErrQuotaExceeded      = errors.New("quota exceeded")
	ErrInvitationNotFound  = errors.New("invitation not found")
	ErrInvitationExpired   = errors.New("invitation expired")
	ErrMemberNotFound      = errors.New("member not found")
)

type Services struct {
	TenantService      TenantServiceInterface
	TenantMemberService TenantMemberServiceInterface
	EventService       EventServiceInterface
	
	config    *config.Config
	logger    *slog.Logger
	repos     *repositories.Repositories
	validator *validator.Validate
}

func New(repos *repositories.Repositories, config *config.Config, logger *slog.Logger) *Services {
	validator := validator.New()
	
	return &Services{
		TenantService:      NewTenantService(repos, config, logger, validator),
		TenantMemberService: NewTenantMemberService(repos, config, logger, validator),
		EventService:       NewEventService(repos, config, logger),
		config:    config,
		logger:    logger,
		repos:     repos,
		validator: validator,
	}
}