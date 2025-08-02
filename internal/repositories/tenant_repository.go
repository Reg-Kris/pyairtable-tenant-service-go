package repositories

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/pyairtable/pyairtable-tenant-service-go/internal/models"
)

const (
	tenantCacheKeyPrefix     = "tenant:"
	tenantSlugCacheKeyPrefix = "tenant_slug:"
	tenantCacheTTL           = 30 * time.Minute
)

type tenantRepository struct {
	db    *gorm.DB
	redis *redis.Client
}

func NewTenantRepository(db *gorm.DB, redis *redis.Client) TenantRepositoryInterface {
	return &tenantRepository{
		db:    db,
		redis: redis,
	}
}

func (r *tenantRepository) Create(ctx context.Context, tenant *models.Tenant) error {
	// Set default values
	if tenant.Status == "" {
		tenant.Status = models.TenantStatusPending
	}
	if tenant.SubscriptionPlan == "" {
		tenant.SubscriptionPlan = models.PlanFree
	}
	
	// Set default quotas and settings
	tenant.Quotas = models.GetDefaultQuotas(tenant.SubscriptionPlan)
	tenant.Settings = models.GetDefaultSettings()
	
	// Initialize current usage
	tenant.CurrentUsage = models.ResourceQuotas{
		MaxUsers:          0,
		MaxStorageGB:      decimal.NewFromInt(0),
		MaxAPICallsPerDay: 0,
		MaxWorkspaces:     0,
		MaxTables:         0,
		MaxRecords:        0,
		Features:          make(map[string]bool),
	}

	if err := r.db.WithContext(ctx).Create(tenant).Error; err != nil {
		return fmt.Errorf("failed to create tenant: %w", err)
	}

	// Cache the tenant
	go r.cacheTenant(tenant)

	return nil
}

func (r *tenantRepository) GetByID(ctx context.Context, id uint) (*models.Tenant, error) {
	var tenant models.Tenant
	
	if err := r.db.WithContext(ctx).
		Preload("Members").
		Preload("Invitations").
		First(&tenant, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get tenant by ID: %w", err)
	}

	return &tenant, nil
}

func (r *tenantRepository) GetByTenantID(ctx context.Context, tenantID uuid.UUID) (*models.Tenant, error) {
	// Try cache first
	if r.redis != nil {
		cacheKey := tenantCacheKeyPrefix + tenantID.String()
		cached, err := r.redis.Get(ctx, cacheKey).Result()
		if err == nil {
			var tenant models.Tenant
			if json.Unmarshal([]byte(cached), &tenant) == nil {
				return &tenant, nil
			}
		}
	}

	var tenant models.Tenant
	if err := r.db.WithContext(ctx).
		Preload("Members").
		Preload("Invitations").
		Where("tenant_id = ?", tenantID).
		First(&tenant).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get tenant by tenant ID: %w", err)
	}

	// Cache the result
	go r.cacheTenant(&tenant)

	return &tenant, nil
}

func (r *tenantRepository) GetBySlug(ctx context.Context, slug string) (*models.Tenant, error) {
	// Try cache first
	if r.redis != nil {
		cacheKey := tenantSlugCacheKeyPrefix + slug
		tenantIDStr, err := r.redis.Get(ctx, cacheKey).Result()
		if err == nil {
			if tenantID, parseErr := uuid.Parse(tenantIDStr); parseErr == nil {
				return r.GetByTenantID(ctx, tenantID)
			}
		}
	}

	var tenant models.Tenant
	if err := r.db.WithContext(ctx).
		Preload("Members").
		Preload("Invitations").
		Where("slug = ?", slug).
		First(&tenant).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get tenant by slug: %w", err)
	}

	// Cache the result
	go r.cacheTenant(&tenant)
	go r.cacheSlugMapping(slug, tenant.TenantID)

	return &tenant, nil
}

func (r *tenantRepository) List(ctx context.Context, offset, limit int, filters map[string]interface{}) ([]models.Tenant, int64, error) {
	query := r.db.WithContext(ctx).Model(&models.Tenant{})

	// Apply filters
	for key, value := range filters {
		switch key {
		case "status":
			query = query.Where("status = ?", value)
		case "subscription_plan":
			query = query.Where("subscription_plan = ?", value)
		case "created_by":
			query = query.Where("created_by = ?", value)
		case "search":
			searchTerm := fmt.Sprintf("%%%s%%", value)
			query = query.Where("name ILIKE ? OR description ILIKE ?", searchTerm, searchTerm)
		}
	}

	// Get total count
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count tenants: %w", err)
	}

	// Get paginated results
	var tenants []models.Tenant
	if err := query.
		Preload("Members").
		Preload("Invitations").
		Offset(offset).
		Limit(limit).
		Order("created_at DESC").
		Find(&tenants).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to list tenants: %w", err)
	}

	return tenants, total, nil
}

func (r *tenantRepository) Update(ctx context.Context, tenant *models.Tenant) error {
	if err := r.db.WithContext(ctx).Save(tenant).Error; err != nil {
		return fmt.Errorf("failed to update tenant: %w", err)
	}

	// Invalidate cache
	go r.invalidateCache(tenant.TenantID, tenant.Slug)

	return nil
}

func (r *tenantRepository) Delete(ctx context.Context, id uint) error {
	var tenant models.Tenant
	if err := r.db.WithContext(ctx).Select("tenant_id", "slug").First(&tenant, id).Error; err != nil {
		return fmt.Errorf("failed to find tenant for deletion: %w", err)
	}

	if err := r.db.WithContext(ctx).Delete(&models.Tenant{}, id).Error; err != nil {
		return fmt.Errorf("failed to delete tenant: %w", err)
	}

	// Invalidate cache
	go r.invalidateCache(tenant.TenantID, tenant.Slug)

	return nil
}

func (r *tenantRepository) UpdateStatus(ctx context.Context, tenantID uuid.UUID, status models.TenantStatus) error {
	if err := r.db.WithContext(ctx).
		Model(&models.Tenant{}).
		Where("tenant_id = ?", tenantID).
		Update("status", status).Error; err != nil {
		return fmt.Errorf("failed to update tenant status: %w", err)
	}

	// Invalidate cache
	go r.invalidateTenantCache(tenantID)

	return nil
}

func (r *tenantRepository) GetActiveTenantsCount(ctx context.Context) (int64, error) {
	var count int64
	if err := r.db.WithContext(ctx).
		Model(&models.Tenant{}).
		Where("status = ?", models.TenantStatusActive).
		Count(&count).Error; err != nil {
		return 0, fmt.Errorf("failed to count active tenants: %w", err)
	}

	return count, nil
}

func (r *tenantRepository) UpdateLastLoginAt(ctx context.Context, tenantID uuid.UUID) error {
	now := time.Now()
	if err := r.db.WithContext(ctx).
		Model(&models.Tenant{}).
		Where("tenant_id = ?", tenantID).
		Update("last_login_at", now).Error; err != nil {
		return fmt.Errorf("failed to update last login time: %w", err)
	}

	// Invalidate cache
	go r.invalidateTenantCache(tenantID)

	return nil
}

// Cache helper methods
func (r *tenantRepository) cacheTenant(tenant *models.Tenant) {
	if r.redis == nil {
		return
	}

	ctx := context.Background()
	data, err := json.Marshal(tenant)
	if err != nil {
		return
	}

	cacheKey := tenantCacheKeyPrefix + tenant.TenantID.String()
	r.redis.Set(ctx, cacheKey, data, tenantCacheTTL)
}

func (r *tenantRepository) cacheSlugMapping(slug string, tenantID uuid.UUID) {
	if r.redis == nil {
		return
	}

	ctx := context.Background()
	cacheKey := tenantSlugCacheKeyPrefix + slug
	r.redis.Set(ctx, cacheKey, tenantID.String(), tenantCacheTTL)
}

func (r *tenantRepository) invalidateCache(tenantID uuid.UUID, slug string) {
	if r.redis == nil {
		return
	}

	ctx := context.Background()
	tenantKey := tenantCacheKeyPrefix + tenantID.String()
	slugKey := tenantSlugCacheKeyPrefix + slug

	r.redis.Del(ctx, tenantKey, slugKey)
}

func (r *tenantRepository) invalidateTenantCache(tenantID uuid.UUID) {
	if r.redis == nil {
		return
	}

	ctx := context.Background()
	tenantKey := tenantCacheKeyPrefix + tenantID.String()
	r.redis.Del(ctx, tenantKey)
}