package repositories

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"github.com/pyairtable/pyairtable-tenant-service-go/internal/models"
)

type eventRepository struct {
	db    *gorm.DB
	redis *redis.Client
}

func NewEventRepository(db *gorm.DB, redis *redis.Client) EventRepositoryInterface {
	return &eventRepository{
		db:    db,
		redis: redis,
	}
}

func (r *eventRepository) Create(ctx context.Context, event *models.Event) error {
	if err := r.db.WithContext(ctx).Create(event).Error; err != nil {
		return fmt.Errorf("failed to create event: %w", err)
	}

	return nil
}

func (r *eventRepository) GetByTenant(ctx context.Context, tenantID uuid.UUID, offset, limit int, eventTypes []string) ([]models.Event, int64, error) {
	query := r.db.WithContext(ctx).Model(&models.Event{}).Where("tenant_id = ?", tenantID)

	// Filter by event types if provided
	if len(eventTypes) > 0 {
		query = query.Where("event_type IN ?", eventTypes)
	}

	// Get total count
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to count events: %w", err)
	}

	// Get paginated results
	var events []models.Event
	if err := query.
		Preload("Tenant").
		Offset(offset).
		Limit(limit).
		Order("created_at DESC").
		Find(&events).Error; err != nil {
		return nil, 0, fmt.Errorf("failed to list events: %w", err)
	}

	return events, total, nil
}

func (r *eventRepository) GetByID(ctx context.Context, id uint) (*models.Event, error) {
	var event models.Event
	
	if err := r.db.WithContext(ctx).
		Preload("Tenant").
		First(&event, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get event by ID: %w", err)
	}

	return &event, nil
}