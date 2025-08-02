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

type tenantMemberRepository struct {
	db    *gorm.DB
	redis *redis.Client
}

func NewTenantMemberRepository(db *gorm.DB, redis *redis.Client) TenantMemberRepositoryInterface {
	return &tenantMemberRepository{
		db:    db,
		redis: redis,
	}
}

func (r *tenantMemberRepository) Create(ctx context.Context, member *models.TenantMember) error {
	// Set joined at time
	member.JoinedAt = time.Now()

	if err := r.db.WithContext(ctx).Create(member).Error; err != nil {
		return fmt.Errorf("failed to create tenant member: %w", err)
	}

	return nil
}

func (r *tenantMemberRepository) GetByID(ctx context.Context, id uint) (*models.TenantMember, error) {
	var member models.TenantMember
	
	if err := r.db.WithContext(ctx).
		Preload("Tenant").
		First(&member, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get tenant member by ID: %w", err)
	}

	return &member, nil
}

func (r *tenantMemberRepository) GetByTenantAndUser(ctx context.Context, tenantID, userID uuid.UUID) (*models.TenantMember, error) {
	var member models.TenantMember
	
	if err := r.db.WithContext(ctx).
		Preload("Tenant").
		Where("tenant_id = ? AND user_id = ?", tenantID, userID).
		First(&member).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get tenant member by tenant and user: %w", err)
	}

	return &member, nil
}

func (r *tenantMemberRepository) ListByTenant(ctx context.Context, tenantID uuid.UUID, offset, limit int) ([]models.TenantMember, int64, error) {
	query := r.db.WithContext(ctx).Model(&models.TenantMember{}).Where("tenant_id = ?", tenantID)

	// Get total count
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count tenant members: %w", err)
	}

	// Get paginated results
	var members []models.TenantMember
	if err := query.
		Preload("Tenant").
		Offset(offset).
		Limit(limit).
		Order("joined_at DESC").
		Find(&members).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to list tenant members: %w", err)
	}

	return members, total, nil
}

func (r *tenantMemberRepository) ListByUser(ctx context.Context, userID uuid.UUID) ([]models.TenantMember, error) {
	var members []models.TenantMember
	
	if err := r.db.WithContext(ctx).
		Preload("Tenant").
		Where("user_id = ?", userID).
		Order("joined_at DESC").
		Find(&members).Error; err != nil {
		return nil, fmt.Errorf("failed to list user memberships: %w", err)
	}

	return members, nil
}

func (r *tenantMemberRepository) Update(ctx context.Context, member *models.TenantMember) error {
	if err := r.db.WithContext(ctx).Save(member).Error; err != nil {
		return fmt.Errorf("failed to update tenant member: %w", err)
	}

	return nil
}

func (r *tenantMemberRepository) Delete(ctx context.Context, id uint) error {
	if err := r.db.WithContext(ctx).Delete(&models.TenantMember{}, id).Error; err != nil {
		return fmt.Errorf("failed to delete tenant member: %w", err)
	}

	return nil
}

func (r *tenantMemberRepository) GetMemberCount(ctx context.Context, tenantID uuid.UUID) (int64, error) {
	var count int64
	if err := r.db.WithContext(ctx).
		Model(&models.TenantMember{}).
		Where("tenant_id = ?", tenantID).
		Count(&count).Error; err != nil {
		return 0, fmt.Errorf("failed to count tenant members: %w", err)
	}

	return count, nil
}