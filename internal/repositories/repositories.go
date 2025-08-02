package repositories

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"github.com/pyairtable/pyairtable-tenant-service-go/internal/models"
)

// TenantRepositoryInterface defines methods for tenant data access
type TenantRepositoryInterface interface {
	Create(ctx context.Context, tenant *models.Tenant) error
	GetByID(ctx context.Context, id uint) (*models.Tenant, error)
	GetByTenantID(ctx context.Context, tenantID uuid.UUID) (*models.Tenant, error)
	GetBySlug(ctx context.Context, slug string) (*models.Tenant, error)
	List(ctx context.Context, offset, limit int, filters map[string]interface{}) ([]models.Tenant, int64, error)
	Update(ctx context.Context, tenant *models.Tenant) error
	Delete(ctx context.Context, id uint) error
	UpdateStatus(ctx context.Context, tenantID uuid.UUID, status models.TenantStatus) error
	GetActiveTenantsCount(ctx context.Context) (int64, error)
	UpdateLastLoginAt(ctx context.Context, tenantID uuid.UUID) error
}

// TenantMemberRepositoryInterface defines methods for tenant member data access
type TenantMemberRepositoryInterface interface {
	Create(ctx context.Context, member *models.TenantMember) error
	GetByID(ctx context.Context, id uint) (*models.TenantMember, error)
	GetByTenantAndUser(ctx context.Context, tenantID, userID uuid.UUID) (*models.TenantMember, error)
	ListByTenant(ctx context.Context, tenantID uuid.UUID, offset, limit int) ([]models.TenantMember, int64, error)
	ListByUser(ctx context.Context, userID uuid.UUID) ([]models.TenantMember, error)
	Update(ctx context.Context, member *models.TenantMember) error
	Delete(ctx context.Context, id uint) error
	GetMemberCount(ctx context.Context, tenantID uuid.UUID) (int64, error)
}

// TenantInvitationRepositoryInterface defines methods for tenant invitation data access
type TenantInvitationRepositoryInterface interface {
	Create(ctx context.Context, invitation *models.TenantInvitation) error
	GetByID(ctx context.Context, id uint) (*models.TenantInvitation, error)
	GetByToken(ctx context.Context, token string) (*models.TenantInvitation, error)
	ListByTenant(ctx context.Context, tenantID uuid.UUID, offset, limit int) ([]models.TenantInvitation, int64, error)
	Update(ctx context.Context, invitation *models.TenantInvitation) error
	Delete(ctx context.Context, id uint) error
	GetPendingInvitations(ctx context.Context, tenantID uuid.UUID) ([]models.TenantInvitation, error)
	ExpireInvitations(ctx context.Context) error
}

// TenantUsageStatsRepositoryInterface defines methods for usage statistics data access
type TenantUsageStatsRepositoryInterface interface {
	Create(ctx context.Context, stats *models.TenantUsageStats) error
	GetByTenantAndDate(ctx context.Context, tenantID uuid.UUID, date time.Time) (*models.TenantUsageStats, error)
	GetTenantStats(ctx context.Context, tenantID uuid.UUID, fromDate, toDate time.Time) ([]models.TenantUsageStats, error)
	Update(ctx context.Context, stats *models.TenantUsageStats) error
	GetCurrentUsage(ctx context.Context, tenantID uuid.UUID) (*models.ResourceQuotas, error)
}

// EventRepositoryInterface defines methods for event data access
type EventRepositoryInterface interface {
	Create(ctx context.Context, event *models.Event) error
	GetByTenant(ctx context.Context, tenantID uuid.UUID, offset, limit int, eventTypes []string) ([]models.Event, int64, error)
	GetByID(ctx context.Context, id uint) (*models.Event, error)
}

type Repositories struct {
	TenantRepo         TenantRepositoryInterface
	TenantMemberRepo   TenantMemberRepositoryInterface
	TenantInvitationRepo TenantInvitationRepositoryInterface
	TenantUsageStatsRepo TenantUsageStatsRepositoryInterface
	EventRepo          EventRepositoryInterface
	
	db    *gorm.DB
	redis *redis.Client
}

func New(db *gorm.DB, redis *redis.Client) *Repositories {
	return &Repositories{
		TenantRepo:         NewTenantRepository(db, redis),
		TenantMemberRepo:   NewTenantMemberRepository(db, redis),
		TenantInvitationRepo: NewTenantInvitationRepository(db, redis),
		TenantUsageStatsRepo: NewTenantUsageStatsRepository(db, redis),
		EventRepo:          NewEventRepository(db, redis),
		db:    db,
		redis: redis,
	}
}