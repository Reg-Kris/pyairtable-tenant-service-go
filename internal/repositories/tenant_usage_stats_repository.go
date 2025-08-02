package repositories

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/pyairtable/pyairtable-tenant-service-go/internal/models"
)

type tenantUsageStatsRepository struct {
	db    *gorm.DB
	redis *redis.Client
}

func NewTenantUsageStatsRepository(db *gorm.DB, redis *redis.Client) TenantUsageStatsRepositoryInterface {
	return &tenantUsageStatsRepository{
		db:    db,
		redis: redis,
	}
}

func (r *tenantUsageStatsRepository) Create(ctx context.Context, stats *models.TenantUsageStats) error {
	if err := r.db.WithContext(ctx).Create(stats).Error; err != nil {
		return fmt.Errorf("failed to create tenant usage stats: %w", err)
	}

	return nil
}

func (r *tenantUsageStatsRepository) GetByTenantAndDate(ctx context.Context, tenantID uuid.UUID, date time.Time) (*models.TenantUsageStats, error) {
	var stats models.TenantUsageStats
	
	// Normalize date to start of day
	dateStart := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, date.Location())
	
	if err := r.db.WithContext(ctx).
		Preload("Tenant").
		Where("tenant_id = ? AND DATE(date) = DATE(?)", tenantID, dateStart).
		First(&stats).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get tenant usage stats: %w", err)
	}

	return &stats, nil
}

func (r *tenantUsageStatsRepository) GetTenantStats(ctx context.Context, tenantID uuid.UUID, fromDate, toDate time.Time) ([]models.TenantUsageStats, error) {
	var stats []models.TenantUsageStats
	
	if err := r.db.WithContext(ctx).
		Preload("Tenant").
		Where("tenant_id = ? AND date >= ? AND date <= ?", tenantID, fromDate, toDate).
		Order("date ASC").
		Find(&stats).Error; err != nil {
		return nil, fmt.Errorf("failed to get tenant stats: %w", err)
	}

	return stats, nil
}

func (r *tenantUsageStatsRepository) Update(ctx context.Context, stats *models.TenantUsageStats) error {
	if err := r.db.WithContext(ctx).Save(stats).Error; err != nil {
		return fmt.Errorf("failed to update tenant usage stats: %w", err)
	}

	return nil
}

func (r *tenantUsageStatsRepository) GetCurrentUsage(ctx context.Context, tenantID uuid.UUID) (*models.ResourceQuotas, error) {
	// Get the latest usage stats for the tenant
	var stats models.TenantUsageStats
	if err := r.db.WithContext(ctx).
		Where("tenant_id = ?", tenantID).
		Order("date DESC").
		First(&stats).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			// Return zero usage if no stats found
			return &models.ResourceQuotas{
				MaxUsers:          0,
				MaxStorageGB:      decimal.NewFromInt(0),
				MaxAPICallsPerDay: 0,
				MaxWorkspaces:     0,
				MaxTables:         0,
				MaxRecords:        0,
				Features:          make(map[string]bool),
			}, nil
		}
		return nil, fmt.Errorf("failed to get current usage: %w", err)
	}

	// Convert stats to ResourceQuotas format
	usage := &models.ResourceQuotas{
		MaxUsers:          stats.ActiveUsers,
		MaxStorageGB:      stats.StorageUsedGB,
		MaxAPICallsPerDay: stats.APICallsCount,
		MaxWorkspaces:     stats.WorkspacesCount,
		MaxTables:         stats.TablesCount,
		MaxRecords:        stats.RecordsCount,
		Features:          make(map[string]bool),
	}

	return usage, nil
}