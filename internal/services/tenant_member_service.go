package services

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"

	"github.com/pyairtable/pyairtable-tenant-service-go/internal/config"
	"github.com/pyairtable/pyairtable-tenant-service-go/internal/models"
	"github.com/pyairtable/pyairtable-tenant-service-go/internal/repositories"
)

type tenantMemberService struct {
	tenantRepo     repositories.TenantRepositoryInterface
	memberRepo     repositories.TenantMemberRepositoryInterface
	invitationRepo repositories.TenantInvitationRepositoryInterface
	eventRepo      repositories.EventRepositoryInterface
	config         *config.Config
	logger         *slog.Logger
	validator      *validator.Validate
}

func NewTenantMemberService(
	repos *repositories.Repositories,
	config *config.Config,
	logger *slog.Logger,
	validator *validator.Validate,
) TenantMemberServiceInterface {
	return &tenantMemberService{
		tenantRepo:     repos.TenantRepo,
		memberRepo:     repos.TenantMemberRepo,
		invitationRepo: repos.TenantInvitationRepo,
		eventRepo:      repos.EventRepo,
		config:         config,
		logger:         logger,
		validator:      validator,
	}
}

func (s *tenantMemberService) InviteUser(ctx context.Context, req InviteUserRequest) (*models.TenantInvitation, error) {
	// Validate request
	if err := s.validator.Struct(req); err != nil {
		return nil, fmt.Errorf("validation error: %w", err)
	}

	// Verify tenant exists and is active
	tenant, err := s.tenantRepo.GetByTenantID(ctx, req.TenantID)
	if err != nil {
		return nil, fmt.Errorf("failed to get tenant: %w", err)
	}
	if tenant == nil {
		return nil, ErrTenantNotFound
	}
	if tenant.Status != models.TenantStatusActive {
		return nil, fmt.Errorf("tenant is not active")
	}

	// Check if user is already a member
	existingMember, err := s.memberRepo.GetByTenantAndUser(ctx, req.TenantID, req.InvitedBy)
	if err != nil {
		return nil, fmt.Errorf("failed to check inviter membership: %w", err)
	}
	if existingMember == nil {
		return nil, ErrPermissionDenied
	}

	// Check if inviter has permission to invite
	if existingMember.Role != models.RoleOwner && existingMember.Role != models.RoleAdmin {
		return nil, ErrPermissionDenied
	}

	// Check quota - ensure we don't exceed user limits
	memberCount, err := s.memberRepo.GetMemberCount(ctx, req.TenantID)
	if err != nil {
		return nil, fmt.Errorf("failed to get member count: %w", err)
	}

	if tenant.Quotas.MaxUsers > 0 && int(memberCount) >= tenant.Quotas.MaxUsers {
		return nil, ErrQuotaExceeded
	}

	// Check for existing pending invitation for this email
	// TODO: Could add a method to get invitation by tenant and email

	// Create invitation
	invitation := &models.TenantInvitation{
		TenantID:  req.TenantID,
		Email:     req.Email,
		Role:      req.Role,
		Status:    models.InvitationPending,
		InvitedBy: req.InvitedBy,
		ExpiresAt: time.Now().Add(7 * 24 * time.Hour), // 7 days
	}

	if err := s.invitationRepo.Create(ctx, invitation); err != nil {
		return nil, fmt.Errorf("failed to create invitation: %w", err)
	}

	// Emit invitation created event
	eventData := map[string]interface{}{
		"tenant_id":      req.TenantID,
		"invitation_id":  invitation.ID,
		"email":          req.Email,
		"role":           req.Role,
		"invited_by":     req.InvitedBy,
		"expires_at":     invitation.ExpiresAt,
	}

	if err := s.emitEvent(ctx, req.TenantID, "tenant.user_invited", eventData, req.InvitedBy, "user"); err != nil {
		s.logger.Error("Failed to emit user invited event", "tenant_id", req.TenantID, "error", err)
	}

	s.logger.Info("User invited to tenant", "tenant_id", req.TenantID, "email", req.Email, "role", req.Role)
	return invitation, nil
}

func (s *tenantMemberService) AcceptInvitation(ctx context.Context, token string) (*models.TenantMember, error) {
	// Get invitation by token
	invitation, err := s.invitationRepo.GetByToken(ctx, token)
	if err != nil {
		return nil, fmt.Errorf("failed to get invitation: %w", err)
	}
	if invitation == nil {
		return nil, ErrInvitationNotFound
	}

	// Check if invitation is still valid
	if invitation.Status != models.InvitationPending {
		return nil, ErrInvitationExpired
	}
	if time.Now().After(invitation.ExpiresAt) {
		// Update invitation status to expired
		invitation.Status = models.InvitationExpired
		s.invitationRepo.Update(ctx, invitation)
		return nil, ErrInvitationExpired
	}

	// Verify tenant is still active
	tenant, err := s.tenantRepo.GetByTenantID(ctx, invitation.TenantID)
	if err != nil {
		return nil, fmt.Errorf("failed to get tenant: %w", err)
	}
	if tenant == nil {
		return nil, ErrTenantNotFound
	}
	if tenant.Status != models.TenantStatusActive {
		return nil, fmt.Errorf("tenant is not active")
	}

	// TODO: This would need to be updated to get the actual user ID from the authentication context
	// For now, we'll generate a UUID representing the accepting user
	userID := uuid.New() // This should come from the authenticated user context

	// Check if user is already a member
	existingMember, err := s.memberRepo.GetByTenantAndUser(ctx, invitation.TenantID, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to check existing membership: %w", err)
	}
	if existingMember != nil {
		return existingMember, nil // User is already a member
	}

	// Create member
	member := &models.TenantMember{
		TenantID:  invitation.TenantID,
		UserID:    userID,
		Role:      invitation.Role,
		JoinedAt:  time.Now(),
		InvitedBy: invitation.InvitedBy,
	}

	if err := s.memberRepo.Create(ctx, member); err != nil {
		return nil, fmt.Errorf("failed to create member: %w", err)
	}

	// Update invitation status
	now := time.Now()
	invitation.Status = models.InvitationAccepted
	invitation.AcceptedAt = &now

	if err := s.invitationRepo.Update(ctx, invitation); err != nil {
		s.logger.Error("Failed to update invitation status", "invitation_id", invitation.ID, "error", err)
	}

	// Emit invitation accepted event
	eventData := map[string]interface{}{
		"tenant_id":      invitation.TenantID,
		"invitation_id":  invitation.ID,
		"user_id":        userID,
		"role":           invitation.Role,
		"invited_by":     invitation.InvitedBy,
	}

	if err := s.emitEvent(ctx, invitation.TenantID, "tenant.invitation_accepted", eventData, userID, "user"); err != nil {
		s.logger.Error("Failed to emit invitation accepted event", "tenant_id", invitation.TenantID, "error", err)
	}

	s.logger.Info("Invitation accepted", "tenant_id", invitation.TenantID, "user_id", userID, "role", invitation.Role)
	return member, nil
}

func (s *tenantMemberService) ListMembers(ctx context.Context, tenantID uuid.UUID, offset, limit int) ([]models.TenantMember, int64, error) {
	// Verify tenant exists
	tenant, err := s.tenantRepo.GetByTenantID(ctx, tenantID)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get tenant: %w", err)
	}
	if tenant == nil {
		return nil, 0, ErrTenantNotFound
	}

	members, total, err := s.memberRepo.ListByTenant(ctx, tenantID, offset, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to list members: %w", err)
	}

	return members, total, nil
}

func (s *tenantMemberService) RemoveMember(ctx context.Context, tenantID, userID uuid.UUID) error {
	// Get member
	member, err := s.memberRepo.GetByTenantAndUser(ctx, tenantID, userID)
	if err != nil {
		return fmt.Errorf("failed to get member: %w", err)
	}
	if member == nil {
		return ErrMemberNotFound
	}

	// Don't allow removing the owner
	if member.Role == models.RoleOwner {
		return fmt.Errorf("cannot remove tenant owner")
	}

	if err := s.memberRepo.Delete(ctx, member.ID); err != nil {
		return fmt.Errorf("failed to remove member: %w", err)
	}

	// Emit member removed event
	eventData := map[string]interface{}{
		"tenant_id": tenantID,
		"user_id":   userID,
		"role":      member.Role,
	}

	if err := s.emitEvent(ctx, tenantID, "tenant.member_removed", eventData, uuid.Nil, "system"); err != nil {
		s.logger.Error("Failed to emit member removed event", "tenant_id", tenantID, "error", err)
	}

	s.logger.Info("Member removed from tenant", "tenant_id", tenantID, "user_id", userID)
	return nil
}

func (s *tenantMemberService) UpdateMemberRole(ctx context.Context, tenantID, userID uuid.UUID, role models.TenantMemberRole) error {
	// Get member
	member, err := s.memberRepo.GetByTenantAndUser(ctx, tenantID, userID)
	if err != nil {
		return fmt.Errorf("failed to get member: %w", err)
	}
	if member == nil {
		return ErrMemberNotFound
	}

	// Don't allow changing owner role
	if member.Role == models.RoleOwner {
		return fmt.Errorf("cannot change tenant owner role")
	}

	oldRole := member.Role
	member.Role = role

	if err := s.memberRepo.Update(ctx, member); err != nil {
		return fmt.Errorf("failed to update member role: %w", err)
	}

	// Emit member role updated event
	eventData := map[string]interface{}{
		"tenant_id": tenantID,
		"user_id":   userID,
		"old_role":  oldRole,
		"new_role":  role,
	}

	if err := s.emitEvent(ctx, tenantID, "tenant.member_role_updated", eventData, uuid.Nil, "system"); err != nil {
		s.logger.Error("Failed to emit member role updated event", "tenant_id", tenantID, "error", err)
	}

	s.logger.Info("Member role updated", "tenant_id", tenantID, "user_id", userID, "old_role", oldRole, "new_role", role)
	return nil
}

func (s *tenantMemberService) GetUserTenants(ctx context.Context, userID uuid.UUID) ([]models.TenantMember, error) {
	members, err := s.memberRepo.ListByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user tenants: %w", err)
	}

	return members, nil
}

func (s *tenantMemberService) emitEvent(ctx context.Context, tenantID uuid.UUID, eventType string, eventData map[string]interface{}, actorID uuid.UUID, actorType string) error {
	event := &models.Event{
		TenantID:  tenantID,
		EventType: eventType,
		EventData: eventData,
		ActorID:   actorID,
		ActorType: actorType,
	}

	return s.eventRepo.Create(ctx, event)
}