package services

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/google/uuid"

	"github.com/pyairtable/pyairtable-tenant-service-go/internal/config"
	"github.com/pyairtable/pyairtable-tenant-service-go/internal/models"
	"github.com/pyairtable/pyairtable-tenant-service-go/internal/repositories"
)

type eventService struct {
	eventRepo  repositories.EventRepositoryInterface
	tenantRepo repositories.TenantRepositoryInterface
	config     *config.Config
	logger     *slog.Logger
}

func NewEventService(
	repos *repositories.Repositories,
	config *config.Config,
	logger *slog.Logger,
) EventServiceInterface {
	return &eventService{
		eventRepo:  repos.EventRepo,
		tenantRepo: repos.TenantRepo,
		config:     config,
		logger:     logger,
	}
}

func (s *eventService) EmitEvent(ctx context.Context, tenantID uuid.UUID, eventType string, eventData map[string]interface{}, actorID uuid.UUID, actorType string) error {
	// Verify tenant exists (optional check, might be expensive)
	if s.config.ValidateTenantOnEvent {
		tenant, err := s.tenantRepo.GetByTenantID(ctx, tenantID)
		if err != nil {
			return fmt.Errorf("failed to validate tenant: %w", err)
		}
		if tenant == nil {
			return ErrTenantNotFound
		}
	}

	// Create event
	event := &models.Event{
		TenantID:  tenantID,
		EventType: eventType,
		EventData: eventData,
		ActorID:   actorID,
		ActorType: actorType,
	}

	// Add metadata from context if available
	if ipAddress := getIPFromContext(ctx); ipAddress != "" {
		event.IPAddress = ipAddress
	}
	if userAgent := getUserAgentFromContext(ctx); userAgent != "" {
		event.UserAgent = userAgent
	}

	if err := s.eventRepo.Create(ctx, event); err != nil {
		return fmt.Errorf("failed to create event: %w", err)
	}

	s.logger.Debug("Event emitted", 
		"tenant_id", tenantID, 
		"event_type", eventType, 
		"actor_id", actorID, 
		"actor_type", actorType,
	)

	return nil
}

func (s *eventService) GetTenantEvents(ctx context.Context, tenantID uuid.UUID, offset, limit int, eventTypes []string) ([]models.Event, int64, error) {
	// Verify tenant exists
	tenant, err := s.tenantRepo.GetByTenantID(ctx, tenantID)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get tenant: %w", err)
	}
	if tenant == nil {
		return nil, 0, ErrTenantNotFound
	}

	events, total, err := s.eventRepo.GetByTenant(ctx, tenantID, offset, limit, eventTypes)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get tenant events: %w", err)
	}

	return events, total, nil
}

// Helper functions to extract metadata from context
// These would be implemented based on your middleware setup
func getIPFromContext(ctx context.Context) string {
	if ip, ok := ctx.Value("ip_address").(string); ok {
		return ip
	}
	return ""
}

func getUserAgentFromContext(ctx context.Context) string {
	if ua, ok := ctx.Value("user_agent").(string); ok {
		return ua
	}
	return ""
}