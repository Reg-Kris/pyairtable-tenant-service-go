package services

import (
	"time"

	"github.com/google/uuid"

	"github.com/pyairtable/pyairtable-tenant-service-go/internal/models"
)

// CreateTenantRequest represents a request to create a new tenant
type CreateTenantRequest struct {
	Name             string                   `json:"name" validate:"required,min=1,max=255"`
	Slug             string                   `json:"slug" validate:"required,min=1,max=100,alphanum"`
	Description      string                   `json:"description"`
	Domain           string                   `json:"domain" validate:"omitempty,fqdn"`
	Industry         string                   `json:"industry"`
	CompanySize      string                   `json:"company_size"`
	Country          string                   `json:"country" validate:"omitempty,iso3166_1_alpha2"`
	BillingEmail     string                   `json:"billing_email" validate:"omitempty,email"`
	SubscriptionPlan models.SubscriptionPlan `json:"subscription_plan"`
	CreatedBy        uuid.UUID               `json:"created_by" validate:"required"`
}

// UpdateTenantRequest represents a request to update a tenant
type UpdateTenantRequest struct {
	Name         string                 `json:"name" validate:"omitempty,min=1,max=255"`
	Description  string                 `json:"description"`
	Domain       string                 `json:"domain" validate:"omitempty,fqdn"`
	Industry     string                 `json:"industry"`
	CompanySize  string                 `json:"company_size"`
	Country      string                 `json:"country" validate:"omitempty,iso3166_1_alpha2"`
	BillingEmail string                 `json:"billing_email" validate:"omitempty,email"`
	Settings     *models.TenantSettings `json:"settings"`
}

// ListTenantsRequest represents a request to list tenants
type ListTenantsRequest struct {
	Offset           int                      `json:"offset"`
	Limit            int                      `json:"limit" validate:"min=1,max=100"`
	Status           models.TenantStatus      `json:"status"`
	SubscriptionPlan models.SubscriptionPlan `json:"subscription_plan"`
	CreatedBy        uuid.UUID               `json:"created_by"`
	Search           string                   `json:"search"`
}

// InviteUserRequest represents a request to invite a user to a tenant
type InviteUserRequest struct {
	TenantID  uuid.UUID                `json:"tenant_id" validate:"required"`
	Email     string                   `json:"email" validate:"required,email"`
	Role      models.TenantMemberRole  `json:"role" validate:"required"`
	InvitedBy uuid.UUID               `json:"invited_by" validate:"required"`
}

// TenantResponse represents a tenant response
type TenantResponse struct {
	ID                uint                         `json:"id"`
	TenantID          uuid.UUID                   `json:"tenant_id"`
	Name              string                       `json:"name"`
	Slug              string                       `json:"slug"`
	Description       string                       `json:"description"`
	Status            models.TenantStatus         `json:"status"`
	SubscriptionPlan  models.SubscriptionPlan     `json:"subscription_plan"`
	SubscriptionStart *time.Time                  `json:"subscription_start"`
	SubscriptionEnd   *time.Time                  `json:"subscription_end"`
	BillingEmail      string                       `json:"billing_email"`
	Quotas            models.ResourceQuotas       `json:"quotas"`
	CurrentUsage      models.ResourceQuotas       `json:"current_usage"`
	Settings          models.TenantSettings       `json:"settings"`
	Domain            string                       `json:"domain"`
	Industry          string                       `json:"industry"`
	CompanySize       string                       `json:"company_size"`
	Country           string                       `json:"country"`
	CreatedBy         uuid.UUID                   `json:"created_by"`
	LastLoginAt       *time.Time                  `json:"last_login_at"`
	CreatedAt         time.Time                   `json:"created_at"`
	UpdatedAt         time.Time                   `json:"updated_at"`
	MemberCount       int                         `json:"member_count,omitempty"`
	Members           []TenantMemberResponse      `json:"members,omitempty"`
	Invitations       []TenantInvitationResponse  `json:"invitations,omitempty"`
}

// TenantMemberResponse represents a tenant member response
type TenantMemberResponse struct {
	ID        uint                    `json:"id"`
	TenantID  uuid.UUID              `json:"tenant_id"`
	UserID    uuid.UUID              `json:"user_id"`
	Role      models.TenantMemberRole `json:"role"`
	JoinedAt  time.Time              `json:"joined_at"`
	InvitedBy uuid.UUID              `json:"invited_by"`
	CreatedAt time.Time              `json:"created_at"`
	UpdatedAt time.Time              `json:"updated_at"`
}

// TenantInvitationResponse represents a tenant invitation response
type TenantInvitationResponse struct {
	ID         uint                           `json:"id"`
	TenantID   uuid.UUID                     `json:"tenant_id"`
	Email      string                         `json:"email"`
	Role       models.TenantMemberRole       `json:"role"`
	Status     models.TenantInvitationStatus `json:"status"`
	InvitedBy  uuid.UUID                     `json:"invited_by"`
	ExpiresAt  time.Time                     `json:"expires_at"`
	AcceptedAt *time.Time                    `json:"accepted_at"`
	CreatedAt  time.Time                     `json:"created_at"`
	UpdatedAt  time.Time                     `json:"updated_at"`
}

// TenantStatsResponse represents tenant usage statistics response
type TenantStatsResponse struct {
	TenantID        uuid.UUID                  `json:"tenant_id"`
	Period          string                     `json:"period"`
	Usage           []models.TenantUsageStats  `json:"usage"`
	CurrentQuotas   models.ResourceQuotas      `json:"current_quotas"`
	CurrentUsage    models.ResourceQuotas      `json:"current_usage"`
	QuotaUtilization map[string]float64        `json:"quota_utilization"`
}

// PaginatedResponse represents a paginated response
type PaginatedResponse struct {
	Data       interface{} `json:"data"`
	Total      int64       `json:"total"`
	Offset     int         `json:"offset"`
	Limit      int         `json:"limit"`
	HasNext    bool        `json:"has_next"`
	HasPrev    bool        `json:"has_prev"`
}

// Helper functions to convert between models and DTOs
func TenantToResponse(tenant *models.Tenant) *TenantResponse {
	response := &TenantResponse{
		ID:                tenant.ID,
		TenantID:          tenant.TenantID,
		Name:              tenant.Name,
		Slug:              tenant.Slug,
		Description:       tenant.Description,
		Status:            tenant.Status,
		SubscriptionPlan:  tenant.SubscriptionPlan,
		SubscriptionStart: tenant.SubscriptionStart,
		SubscriptionEnd:   tenant.SubscriptionEnd,
		BillingEmail:      tenant.BillingEmail,
		Quotas:            tenant.Quotas,
		CurrentUsage:      tenant.CurrentUsage,
		Settings:          tenant.Settings,
		Domain:            tenant.Domain,
		Industry:          tenant.Industry,
		CompanySize:       tenant.CompanySize,
		Country:           tenant.Country,
		CreatedBy:         tenant.CreatedBy,
		LastLoginAt:       tenant.LastLoginAt,
		CreatedAt:         tenant.CreatedAt,
		UpdatedAt:         tenant.UpdatedAt,
	}

	// Convert members
	if len(tenant.Members) > 0 {
		response.Members = make([]TenantMemberResponse, len(tenant.Members))
		for i, member := range tenant.Members {
			response.Members[i] = TenantMemberResponse{
				ID:        member.ID,
				TenantID:  member.TenantID,
				UserID:    member.UserID,
				Role:      member.Role,
				JoinedAt:  member.JoinedAt,
				InvitedBy: member.InvitedBy,
				CreatedAt: member.CreatedAt,
				UpdatedAt: member.UpdatedAt,
			}
		}
		response.MemberCount = len(tenant.Members)
	}

	// Convert invitations
	if len(tenant.Invitations) > 0 {
		response.Invitations = make([]TenantInvitationResponse, len(tenant.Invitations))
		for i, invitation := range tenant.Invitations {
			response.Invitations[i] = TenantInvitationResponse{
				ID:         invitation.ID,
				TenantID:   invitation.TenantID,
				Email:      invitation.Email,
				Role:       invitation.Role,
				Status:     invitation.Status,
				InvitedBy:  invitation.InvitedBy,
				ExpiresAt:  invitation.ExpiresAt,
				AcceptedAt: invitation.AcceptedAt,
				CreatedAt:  invitation.CreatedAt,
				UpdatedAt:  invitation.UpdatedAt,
			}
		}
	}

	return response
}

func CreatePaginatedResponse(data interface{}, total int64, offset, limit int) *PaginatedResponse {
	return &PaginatedResponse{
		Data:    data,
		Total:   total,
		Offset:  offset,
		Limit:   limit,
		HasNext: int64(offset+limit) < total,
		HasPrev: offset > 0,
	}
}