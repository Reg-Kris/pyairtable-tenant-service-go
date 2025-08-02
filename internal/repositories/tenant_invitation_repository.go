package repositories

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"github.com/pyairtable/pyairtable-tenant-service-go/internal/models"
)

type tenantInvitationRepository struct {
	db    *gorm.DB
	redis *redis.Client
}

func NewTenantInvitationRepository(db *gorm.DB, redis *redis.Client) TenantInvitationRepositoryInterface {
	return &tenantInvitationRepository{
		db:    db,
		redis: redis,
	}
}

func (r *tenantInvitationRepository) Create(ctx context.Context, invitation *models.TenantInvitation) error {
	if err := r.db.WithContext(ctx).Create(invitation).Error; err != nil {
		return fmt.Errorf("failed to create tenant invitation: %w", err)
	}

	return nil
}

func (r *tenantInvitationRepository) GetByID(ctx context.Context, id uint) (*models.TenantInvitation, error) {
	var invitation models.TenantInvitation
	
	if err := r.db.WithContext(ctx).
		Preload("Tenant").
		First(&invitation, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get tenant invitation by ID: %w", err)
	}

	return &invitation, nil
}

func (r *tenantInvitationRepository) GetByToken(ctx context.Context, token string) (*models.TenantInvitation, error) {
	var invitation models.TenantInvitation
	
	if err := r.db.WithContext(ctx).
		Preload("Tenant").
		Where("token = ?", token).
		First(&invitation).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get tenant invitation by token: %w", err)
	}

	return &invitation, nil
}

func (r *tenantInvitationRepository) ListByTenant(ctx context.Context, tenantID uuid.UUID, offset, limit int) ([]models.TenantInvitation, int64, error) {
	query := r.db.WithContext(ctx).Model(&models.TenantInvitation{}).Where("tenant_id = ?", tenantID)

	// Get total count
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count tenant invitations: %w", err)
	}

	// Get paginated results
	var invitations []models.TenantInvitation
	if err := query.
		Preload("Tenant").
		Offset(offset).
		Limit(limit).
		Order("created_at DESC").
		Find(&invitations).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to list tenant invitations: %w", err)
	}

	return invitations, total, nil
}

func (r *tenantInvitationRepository) Update(ctx context.Context, invitation *models.TenantInvitation) error {
	if err := r.db.WithContext(ctx).Save(invitation).Error; err != nil {
		return fmt.Errorf("failed to update tenant invitation: %w", err)
	}

	return nil
}

func (r *tenantInvitationRepository) Delete(ctx context.Context, id uint) error {
	if err := r.db.WithContext(ctx).Delete(&models.TenantInvitation{}, id).Error; err != nil {
		return fmt.Errorf("failed to delete tenant invitation: %w", err)
	}

	return nil
}

func (r *tenantInvitationRepository) GetPendingInvitations(ctx context.Context, tenantID uuid.UUID) ([]models.TenantInvitation, error) {
	var invitations []models.TenantInvitation
	
	if err := r.db.WithContext(ctx).
		Preload("Tenant").
		Where("tenant_id = ? AND status = ? AND expires_at > ?", tenantID, models.InvitationPending, time.Now()).
		Order("created_at DESC").
		Find(&invitations).Error; err != nil {
		return nil, fmt.Errorf("failed to get pending invitations: %w", err)
	}

	return invitations, nil
}

func (r *tenantInvitationRepository) ExpireInvitations(ctx context.Context) error {
	// Update expired invitations
	if err := r.db.WithContext(ctx).
		Model(&models.TenantInvitation{}).
		Where("status = ? AND expires_at <= ?", models.InvitationPending, time.Now()).
		Update("status", models.InvitationExpired).Error; err != nil {
		return fmt.Errorf("failed to expire invitations: %w", err)
	}

	return nil
}