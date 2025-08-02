package handlers

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/pyairtable/pyairtable-tenant-service-go/internal/models"
	"github.com/pyairtable/pyairtable-tenant-service-go/internal/services"
)

type Handlers struct {
	services *services.Services
	logger   *slog.Logger
}

type ErrorResponse struct {
	Error   string `json:"error"`
	Code    string `json:"code,omitempty"`
	Details string `json:"details,omitempty"`
}

func New(services *services.Services, logger *slog.Logger) *Handlers {
	return &Handlers{
		services: services,
		logger:   logger,
	}
}

// Ping handles health check requests
func (h *Handlers) Ping(c fiber.Ctx) error {
	return c.JSON(fiber.Map{
		"status":    "ok",
		"service":   "tenant-service",
		"timestamp": time.Now(),
	})
}

// Protected is an example protected endpoint
func (h *Handlers) Protected(c fiber.Ctx) error {
	userID := c.Locals("userID")
	
	return c.JSON(fiber.Map{
		"message": "This is a protected endpoint",
		"user_id": userID,
		"service": "tenant-service",
	})
}

// CreateTenant handles POST /tenants
func (h *Handlers) CreateTenant(c fiber.Ctx) error {
	var req services.CreateTenantRequest
	if err := c.Bind().Body(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error: "Invalid request body",
			Details: err.Error(),
		})
	}

	// Get user ID from JWT context
	userID, err := h.getUserIDFromContext(c)
	if err != nil {
		return c.Status(http.StatusUnauthorized).JSON(ErrorResponse{
			Error: "Unauthorized",
			Details: err.Error(),
		})
	}
	req.CreatedBy = userID

	tenant, err := h.services.TenantService.CreateTenant(c.Context(), req)
	if err != nil {
		if err == services.ErrTenantSlugExists {
			return c.Status(http.StatusConflict).JSON(ErrorResponse{
				Error: "Tenant slug already exists",
				Code: "SLUG_EXISTS",
			})
		}
		h.logger.Error("Failed to create tenant", "error", err)
		return c.Status(http.StatusInternalServerError).JSON(ErrorResponse{
			Error: "Failed to create tenant",
		})
	}

	response := services.TenantToResponse(tenant)
	return c.Status(http.StatusCreated).JSON(response)
}

// ListTenants handles GET /tenants
func (h *Handlers) ListTenants(c fiber.Ctx) error {
	// Parse query parameters
	offset, _ := strconv.Atoi(c.Query("offset", "0"))
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	
	req := services.ListTenantsRequest{
		Offset: offset,
		Limit:  limit,
		Status: models.TenantStatus(c.Query("status")),
		SubscriptionPlan: models.SubscriptionPlan(c.Query("subscription_plan")),
		Search: c.Query("search"),
	}

	// Parse created_by if provided
	if createdByStr := c.Query("created_by"); createdByStr != "" {
		if createdBy, err := uuid.Parse(createdByStr); err == nil {
			req.CreatedBy = createdBy
		}
	}

	tenants, total, err := h.services.TenantService.ListTenants(c.Context(), req)
	if err != nil {
		h.logger.Error("Failed to list tenants", "error", err)
		return c.Status(http.StatusInternalServerError).JSON(ErrorResponse{
			Error: "Failed to list tenants",
		})
	}

	// Convert to response format
	responses := make([]*services.TenantResponse, len(tenants))
	for i, tenant := range tenants {
		responses[i] = services.TenantToResponse(&tenant)
	}

	paginatedResponse := services.CreatePaginatedResponse(responses, total, offset, limit)
	return c.JSON(paginatedResponse)
}

// GetTenant handles GET /tenants/:id
func (h *Handlers) GetTenant(c fiber.Ctx) error {
	tenantID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error: "Invalid tenant ID",
		})
	}

	tenant, err := h.services.TenantService.GetTenant(c.Context(), tenantID)
	if err != nil {
		if err == services.ErrTenantNotFound {
			return c.Status(http.StatusNotFound).JSON(ErrorResponse{
				Error: "Tenant not found",
				Code: "TENANT_NOT_FOUND",
			})
		}
		h.logger.Error("Failed to get tenant", "tenant_id", tenantID, "error", err)
		return c.Status(http.StatusInternalServerError).JSON(ErrorResponse{
			Error: "Failed to get tenant",
		})
	}

	response := services.TenantToResponse(tenant)
	return c.JSON(response)
}

// UpdateTenant handles PUT /tenants/:id
func (h *Handlers) UpdateTenant(c fiber.Ctx) error {
	tenantID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error: "Invalid tenant ID",
		})
	}

	var req services.UpdateTenantRequest
	if err := c.Bind().Body(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error: "Invalid request body",
			Details: err.Error(),
		})
	}

	tenant, err := h.services.TenantService.UpdateTenant(c.Context(), tenantID, req)
	if err != nil {
		if err == services.ErrTenantNotFound {
			return c.Status(http.StatusNotFound).JSON(ErrorResponse{
				Error: "Tenant not found",
				Code: "TENANT_NOT_FOUND",
			})
		}
		h.logger.Error("Failed to update tenant", "tenant_id", tenantID, "error", err)
		return c.Status(http.StatusInternalServerError).JSON(ErrorResponse{
			Error: "Failed to update tenant",
		})
	}

	response := services.TenantToResponse(tenant)
	return c.JSON(response)
}

// DeactivateTenant handles DELETE /tenants/:id
func (h *Handlers) DeactivateTenant(c fiber.Ctx) error {
	tenantID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error: "Invalid tenant ID",
		})
	}

	if err := h.services.TenantService.DeactivateTenant(c.Context(), tenantID); err != nil {
		if err == services.ErrTenantNotFound {
			return c.Status(http.StatusNotFound).JSON(ErrorResponse{
				Error: "Tenant not found",
				Code: "TENANT_NOT_FOUND",
			})
		}
		h.logger.Error("Failed to deactivate tenant", "tenant_id", tenantID, "error", err)
		return c.Status(http.StatusInternalServerError).JSON(ErrorResponse{
			Error: "Failed to deactivate tenant",
		})
	}

	return c.Status(http.StatusNoContent).Send(nil)
}

// GetTenantStats handles GET /tenants/:id/stats
func (h *Handlers) GetTenantStats(c fiber.Ctx) error {
	tenantID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error: "Invalid tenant ID",
		})
	}

	// Parse date range parameters
	fromDateStr := c.Query("from", time.Now().AddDate(0, -1, 0).Format("2006-01-02"))
	toDateStr := c.Query("to", time.Now().Format("2006-01-02"))
	
	fromDate, err := time.Parse("2006-01-02", fromDateStr)
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error: "Invalid from date format (YYYY-MM-DD)",
		})
	}
	
	toDate, err := time.Parse("2006-01-02", toDateStr)
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error: "Invalid to date format (YYYY-MM-DD)",
		})
	}

	stats, err := h.services.TenantService.GetTenantStats(c.Context(), tenantID, fromDate, toDate)
	if err != nil {
		if err == services.ErrTenantNotFound {
			return c.Status(http.StatusNotFound).JSON(ErrorResponse{
				Error: "Tenant not found",
				Code: "TENANT_NOT_FOUND",
			})
		}
		h.logger.Error("Failed to get tenant stats", "tenant_id", tenantID, "error", err)
		return c.Status(http.StatusInternalServerError).JSON(ErrorResponse{
			Error: "Failed to get tenant stats",
		})
	}

	response := &services.TenantStatsResponse{
		TenantID: tenantID,
		Period:   fromDateStr + " to " + toDateStr,
		Usage:    stats,
	}

	return c.JSON(response)
}

// InviteUser handles POST /tenants/:id/invite
func (h *Handlers) InviteUser(c fiber.Ctx) error {
	tenantID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error: "Invalid tenant ID",
		})
	}

	var req services.InviteUserRequest
	if err := c.Bind().Body(&req); err != nil {
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error: "Invalid request body",
			Details: err.Error(),
		})
	}

	// Get user ID from JWT context
	userID, err := h.getUserIDFromContext(c)
	if err != nil {
		return c.Status(http.StatusUnauthorized).JSON(ErrorResponse{
			Error: "Unauthorized",
			Details: err.Error(),
		})
	}

	req.TenantID = tenantID
	req.InvitedBy = userID

	invitation, err := h.services.TenantMemberService.InviteUser(c.Context(), req)
	if err != nil {
		if err == services.ErrTenantNotFound {
			return c.Status(http.StatusNotFound).JSON(ErrorResponse{
				Error: "Tenant not found",
				Code: "TENANT_NOT_FOUND",
			})
		}
		if err == services.ErrPermissionDenied {
			return c.Status(http.StatusForbidden).JSON(ErrorResponse{
				Error: "Permission denied",
				Code: "PERMISSION_DENIED",
			})
		}
		if err == services.ErrQuotaExceeded {
			return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
				Error: "User quota exceeded",
				Code: "QUOTA_EXCEEDED",
			})
		}
		h.logger.Error("Failed to invite user", "tenant_id", tenantID, "error", err)
		return c.Status(http.StatusInternalServerError).JSON(ErrorResponse{
			Error: "Failed to invite user",
		})
	}

	response := &services.TenantInvitationResponse{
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

	return c.Status(http.StatusCreated).JSON(response)
}

// ListTenantMembers handles GET /tenants/:id/members
func (h *Handlers) ListTenantMembers(c fiber.Ctx) error {
	tenantID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return c.Status(http.StatusBadRequest).JSON(ErrorResponse{
			Error: "Invalid tenant ID",
		})
	}

	// Parse query parameters
	offset, _ := strconv.Atoi(c.Query("offset", "0"))
	limit, _ := strconv.Atoi(c.Query("limit", "20"))

	members, total, err := h.services.TenantMemberService.ListMembers(c.Context(), tenantID, offset, limit)
	if err != nil {
		if err == services.ErrTenantNotFound {
			return c.Status(http.StatusNotFound).JSON(ErrorResponse{
				Error: "Tenant not found",
				Code: "TENANT_NOT_FOUND",
			})
		}
		h.logger.Error("Failed to list tenant members", "tenant_id", tenantID, "error", err)
		return c.Status(http.StatusInternalServerError).JSON(ErrorResponse{
			Error: "Failed to list tenant members",
		})
	}

	// Convert to response format
	responses := make([]services.TenantMemberResponse, len(members))
	for i, member := range members {
		responses[i] = services.TenantMemberResponse{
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

	paginatedResponse := services.CreatePaginatedResponse(responses, total, offset, limit)
	return c.JSON(paginatedResponse)
}

// Helper function to get user ID from JWT context
func (h *Handlers) getUserIDFromContext(c fiber.Ctx) (uuid.UUID, error) {
	userIDStr, ok := c.Locals("userID").(string)
	if !ok {
		return uuid.Nil, fiber.NewError(http.StatusUnauthorized, "User ID not found in context")
	}

	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return uuid.Nil, fiber.NewError(http.StatusUnauthorized, "Invalid user ID format")
	}

	return userID, nil
}