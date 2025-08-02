package services

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/pyairtable/pyairtable-tenant-service-go/internal/config"
	"github.com/pyairtable/pyairtable-tenant-service-go/internal/models"
	"github.com/pyairtable/pyairtable-tenant-service-go/internal/repositories"
)

type tenantService struct {
	tenantRepo      repositories.TenantRepositoryInterface
	memberRepo      repositories.TenantMemberRepositoryInterface
	usageStatsRepo  repositories.TenantUsageStatsRepositoryInterface
	eventRepo       repositories.EventRepositoryInterface
	config          *config.Config
	logger          *slog.Logger
	validator       *validator.Validate
}

func NewTenantService(
	repos *repositories.Repositories,
	config *config.Config,
	logger *slog.Logger,
	validator *validator.Validate,
) TenantServiceInterface {
	return &tenantService{
		tenantRepo:     repos.TenantRepo,
		memberRepo:     repos.TenantMemberRepo,
		usageStatsRepo: repos.TenantUsageStatsRepo,
		eventRepo:      repos.EventRepo,
		config:         config,
		logger:         logger,
		validator:      validator,
	}
}

func (s *tenantService) CreateTenant(ctx context.Context, req CreateTenantRequest) (*models.Tenant, error) {
	// Validate request
	if err := s.validator.Struct(req); err != nil {
		return nil, fmt.Errorf("validation error: %w", err)
	}

	// Check if slug already exists
	existing, err := s.tenantRepo.GetBySlug(ctx, req.Slug)
	if err != nil {
		return nil, fmt.Errorf("failed to check slug existence: %w", err)
	}
	if existing != nil {
		return nil, ErrTenantSlugExists
	}

	// Normalize slug
	slug := strings.ToLower(strings.TrimSpace(req.Slug))

	// Create tenant
	tenant := &models.Tenant{
		TenantID:         uuid.New(),
		Name:             strings.TrimSpace(req.Name),
		Slug:             slug,
		Description:      req.Description,
		Status:           models.TenantStatusPending,
		SubscriptionPlan: req.SubscriptionPlan,
		BillingEmail:     req.BillingEmail,
		Domain:           req.Domain,
		Industry:         req.Industry,
		CompanySize:      req.CompanySize,
		Country:          req.Country,
		CreatedBy:        req.CreatedBy,
	}

	// Set subscription start time if plan is not free
	if req.SubscriptionPlan != models.PlanFree {
		now := time.Now()
		tenant.SubscriptionStart = &now
	}

	if err := s.tenantRepo.Create(ctx, tenant); err != nil {
		return nil, fmt.Errorf("failed to create tenant: %w", err)
	}

	// Create owner membership for the creator
	owner := &models.TenantMember{
		TenantID:  tenant.TenantID,
		UserID:    req.CreatedBy,
		Role:      models.RoleOwner,
		JoinedAt:  time.Now(),
		InvitedBy: req.CreatedBy,
	}

	if err := s.memberRepo.Create(ctx, owner); err != nil {
		s.logger.Error("Failed to create owner membership", "tenant_id", tenant.TenantID, "error", err)
		// Don't fail the entire operation, but log the error
	}

	// Emit tenant created event
	eventData := map[string]interface{}{
		"tenant_id":         tenant.TenantID,
		"name":              tenant.Name,
		"slug":              tenant.Slug,
		"subscription_plan": tenant.SubscriptionPlan,
		"created_by":        tenant.CreatedBy,
	}
	
	if err := s.emitEvent(ctx, tenant.TenantID, "tenant.created", eventData, req.CreatedBy, "user"); err != nil {
		s.logger.Error("Failed to emit tenant created event", "tenant_id", tenant.TenantID, "error", err)
	}

	// Activate tenant if it's free plan
	if req.SubscriptionPlan == models.PlanFree {
		if err := s.tenantRepo.UpdateStatus(ctx, tenant.TenantID, models.TenantStatusActive); err != nil {
			s.logger.Error("Failed to activate free tenant", "tenant_id", tenant.TenantID, "error", err)
		} else {
			tenant.Status = models.TenantStatusActive
		}
	}

	s.logger.Info("Tenant created successfully", "tenant_id", tenant.TenantID, "name", tenant.Name)
	return tenant, nil
}

func (s *tenantService) GetTenant(ctx context.Context, tenantID uuid.UUID) (*models.Tenant, error) {
	tenant, err := s.tenantRepo.GetByTenantID(ctx, tenantID)
	if err != nil {
		return nil, fmt.Errorf("failed to get tenant: %w", err)
	}
	if tenant == nil {
		return nil, ErrTenantNotFound
	}

	return tenant, nil
}

func (s *tenantService) GetTenantBySlug(ctx context.Context, slug string) (*models.Tenant, error) {
	tenant, err := s.tenantRepo.GetBySlug(ctx, slug)
	if err != nil {
		return nil, fmt.Errorf("failed to get tenant by slug: %w", err)
	}
	if tenant == nil {
		return nil, ErrTenantNotFound
	}

	return tenant, nil
}

func (s *tenantService) ListTenants(ctx context.Context, req ListTenantsRequest) ([]models.Tenant, int64, error) {
	// Validate request
	if err := s.validator.Struct(req); err != nil {
		return nil, 0, fmt.Errorf("validation error: %w", err)
	}

	// Set default limit if not provided
	if req.Limit == 0 {
		req.Limit = 20
	}

	// Build filters
	filters := make(map[string]interface{})
	if req.Status != "" {
		filters["status"] = req.Status
	}
	if req.SubscriptionPlan != "" {
		filters["subscription_plan"] = req.SubscriptionPlan
	}
	if req.CreatedBy != uuid.Nil {
		filters["created_by"] = req.CreatedBy
	}
	if req.Search != "" {
		filters["search"] = req.Search
	}

	tenants, total, err := s.tenantRepo.List(ctx, req.Offset, req.Limit, filters)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list tenants: %w", err)
	}

	return tenants, total, nil
}

func (s *tenantService) UpdateTenant(ctx context.Context, tenantID uuid.UUID, req UpdateTenantRequest) (*models.Tenant, error) {
	// Validate request
	if err := s.validator.Struct(req); err != nil {
		return nil, fmt.Errorf("validation error: %w", err)
	}

	// Get existing tenant
	tenant, err := s.tenantRepo.GetByTenantID(ctx, tenantID)
	if err != nil {
		return nil, fmt.Errorf("failed to get tenant: %w", err)
	}
	if tenant == nil {
		return nil, ErrTenantNotFound
	}

	// Update fields
	if req.Name != "" {
		tenant.Name = strings.TrimSpace(req.Name)
	}
	if req.Description != "" {
		tenant.Description = req.Description
	}
	if req.Domain != "" {
		tenant.Domain = req.Domain
	}
	if req.Industry != "" {
		tenant.Industry = req.Industry
	}
	if req.CompanySize != "" {
		tenant.CompanySize = req.CompanySize
	}
	if req.Country != "" {
		tenant.Country = req.Country
	}
	if req.BillingEmail != "" {
		tenant.BillingEmail = req.BillingEmail
	}
	if req.Settings != nil {
		tenant.Settings = *req.Settings
	}

	if err := s.tenantRepo.Update(ctx, tenant); err != nil {
		return nil, fmt.Errorf("failed to update tenant: %w", err)
	}

	// Emit tenant updated event
	eventData := map[string]interface{}{
		"tenant_id": tenant.TenantID,
		"changes":   req,
	}
	
	if err := s.emitEvent(ctx, tenant.TenantID, "tenant.updated", eventData, uuid.Nil, "system"); err != nil {
		s.logger.Error("Failed to emit tenant updated event", "tenant_id", tenant.TenantID, "error", err)
	}

	s.logger.Info("Tenant updated successfully", "tenant_id", tenant.TenantID)
	return tenant, nil
}

func (s *tenantService) DeactivateTenant(ctx context.Context, tenantID uuid.UUID) error {
	// Get existing tenant
	tenant, err := s.tenantRepo.GetByTenantID(ctx, tenantID)
	if err != nil {
		return fmt.Errorf("failed to get tenant: %w", err)
	}
	if tenant == nil {
		return ErrTenantNotFound
	}

	if err := s.tenantRepo.UpdateStatus(ctx, tenantID, models.TenantStatusDeactivated); err != nil {
		return fmt.Errorf("failed to deactivate tenant: %w", err)
	}

	// Emit tenant deactivated event
	eventData := map[string]interface{}{
		"tenant_id":     tenantID,
		"previous_status": tenant.Status,
	}
	
	if err := s.emitEvent(ctx, tenantID, "tenant.deactivated", eventData, uuid.Nil, "system"); err != nil {
		s.logger.Error("Failed to emit tenant deactivated event", "tenant_id", tenantID, "error", err)
	}

	s.logger.Info("Tenant deactivated successfully", "tenant_id", tenantID)
	return nil
}

func (s *tenantService) GetTenantStats(ctx context.Context, tenantID uuid.UUID, fromDate, toDate time.Time) ([]models.TenantUsageStats, error) {
	// Get tenant to ensure it exists
	tenant, err := s.tenantRepo.GetByTenantID(ctx, tenantID)
	if err != nil {
		return nil, fmt.Errorf("failed to get tenant: %w", err)
	}
	if tenant == nil {
		return nil, ErrTenantNotFound
	}

	stats, err := s.usageStatsRepo.GetTenantStats(ctx, tenantID, fromDate, toDate)
	if err != nil {
		return nil, fmt.Errorf("failed to get tenant stats: %w", err)
	}

	return stats, nil
}

func (s *tenantService) ValidateQuotas(ctx context.Context, tenant *models.Tenant) error {
	// Get current usage
	currentUsage, err := s.usageStatsRepo.GetCurrentUsage(ctx, tenant.TenantID)
	if err != nil {
		return fmt.Errorf("failed to get current usage: %w", err)
	}

	// Check quotas
	if tenant.Quotas.MaxUsers > 0 && currentUsage.MaxUsers > tenant.Quotas.MaxUsers {
		return ErrQuotaExceeded
	}
	if tenant.Quotas.MaxStorageGB.GreaterThan(decimal.Zero) && currentUsage.MaxStorageGB.GreaterThan(tenant.Quotas.MaxStorageGB) {
		return ErrQuotaExceeded
	}
	if tenant.Quotas.MaxAPICallsPerDay > 0 && currentUsage.MaxAPICallsPerDay > tenant.Quotas.MaxAPICallsPerDay {
		return ErrQuotaExceeded
	}
	if tenant.Quotas.MaxWorkspaces > 0 && currentUsage.MaxWorkspaces > tenant.Quotas.MaxWorkspaces {
		return ErrQuotaExceeded
	}
	if tenant.Quotas.MaxTables > 0 && currentUsage.MaxTables > tenant.Quotas.MaxTables {
		return ErrQuotaExceeded
	}
	if tenant.Quotas.MaxRecords > 0 && currentUsage.MaxRecords > tenant.Quotas.MaxRecords {
		return ErrQuotaExceeded
	}

	return nil
}

func (s *tenantService) UpdateSubscription(ctx context.Context, tenantID uuid.UUID, plan models.SubscriptionPlan) error {
	// Get existing tenant
	tenant, err := s.tenantRepo.GetByTenantID(ctx, tenantID)
	if err != nil {
		return fmt.Errorf("failed to get tenant: %w", err)
	}
	if tenant == nil {
		return ErrTenantNotFound
	}

	oldPlan := tenant.SubscriptionPlan
	tenant.SubscriptionPlan = plan
	tenant.Quotas = models.GetDefaultQuotas(plan)

	// Update subscription dates
	now := time.Now()
	if plan != models.PlanFree {
		tenant.SubscriptionStart = &now
		// Set end date to one year from now (this would typically come from billing system)
		endDate := now.AddDate(1, 0, 0)
		tenant.SubscriptionEnd = &endDate
	} else {
		tenant.SubscriptionStart = nil
		tenant.SubscriptionEnd = nil
	}

	if err := s.tenantRepo.Update(ctx, tenant); err != nil {
		return fmt.Errorf("failed to update subscription: %w", err)
	}

	// Emit subscription updated event
	eventData := map[string]interface{}{
		"tenant_id": tenantID,
		"old_plan":  oldPlan,
		"new_plan":  plan,
	}
	
	if err := s.emitEvent(ctx, tenantID, "tenant.subscription_updated", eventData, uuid.Nil, "system"); err != nil {
		s.logger.Error("Failed to emit subscription updated event", "tenant_id", tenantID, "error", err)
	}

	s.logger.Info("Tenant subscription updated", "tenant_id", tenantID, "old_plan", oldPlan, "new_plan", plan)
	return nil
}

func (s *tenantService) emitEvent(ctx context.Context, tenantID uuid.UUID, eventType string, eventData map[string]interface{}, actorID uuid.UUID, actorType string) error {
	event := &models.Event{
		TenantID:  tenantID,
		EventType: eventType,
		EventData: eventData,
		ActorID:   actorID,
		ActorType: actorType,
	}

	return s.eventRepo.Create(ctx, event)
}