package middleware

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/pyairtable/pyairtable-tenant-service-go/internal/repositories"
	"github.com/pyairtable/pyairtable-tenant-service-go/pkg/metrics"
)

// ErrorHandler provides centralized error handling
func ErrorHandler(logger *slog.Logger) fiber.ErrorHandler {
	return func(c fiber.Ctx, err error) error {
		code := fiber.StatusInternalServerError

		var e *fiber.Error
		if errors.As(err, &e) {
			code = e.Code
		}

		logger.Error("Request error",
			"method", c.Method(),
			"path", c.Path(),
			"status", code,
			"error", err.Error(),
		)

		return c.Status(code).JSON(fiber.Map{
			"error":   true,
			"message": err.Error(),
		})
	}
}

// JWT middleware for authentication
func JWT(secret string) fiber.Handler {
	return func(c fiber.Ctx) error {
		authHeader := c.Get("Authorization")
		if authHeader == "" {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error":   true,
				"message": "Missing authorization header",
			})
		}

		tokenString := strings.Replace(authHeader, "Bearer ", "", 1)
		
		token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, errors.New("unexpected signing method")
			}
			return []byte(secret), nil
		})

		if err != nil || !token.Valid {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error":   true,
				"message": "Invalid token",
			})
		}

		claims, ok := token.Claims.(jwt.MapClaims)
		if !ok {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error":   true,
				"message": "Invalid token claims",
			})
		}

		c.Locals("userID", claims["user_id"])
		c.Locals("claims", claims)

		return c.Next()
	}
}

// Metrics middleware for Prometheus metrics
func Metrics(registry *metrics.Registry) fiber.Handler {
	return func(c fiber.Ctx) error {
		start := time.Now()

		err := c.Next()

		duration := time.Since(start)
		status := c.Response().StatusCode()

		registry.HTTPRequestsTotal.WithLabelValues(
			c.Method(),
			c.Path(),
			fmt.Sprintf("%d", status),
		).Inc()

		registry.HTTPRequestDuration.WithLabelValues(
			c.Method(),
			c.Path(),
		).Observe(duration.Seconds())

		return err
	}
}

// TenantContext injects tenant information from headers or JWT claims
func TenantContext(logger *slog.Logger) fiber.Handler {
	return func(c fiber.Ctx) error {
		// Try to get tenant ID from X-Tenant-ID header first
		tenantIDStr := c.Get("X-Tenant-ID")
		
		// If not in header, try to get from JWT claims
		if tenantIDStr == "" {
			if claims, ok := c.Locals("claims").(jwt.MapClaims); ok {
				if tid, exists := claims["tenant_id"]; exists {
					tenantIDStr = fmt.Sprintf("%v", tid)
				}
			}
		}

		// If tenant ID is provided, validate and inject into context
		if tenantIDStr != "" {
			tenantID, err := uuid.Parse(tenantIDStr)
			if err != nil {
				logger.Debug("Invalid tenant ID format", "tenant_id", tenantIDStr, "error", err)
				return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
					"error":   true,
					"message": "Invalid tenant ID format",
				})
			}

			// Store tenant ID in context
			c.Locals("tenantID", tenantID)
			c.Locals("tenantIDStr", tenantIDStr)
			
			// Add to request context for deeper layers
			ctx := context.WithValue(c.Context(), "tenant_id", tenantID)
			c.SetUserContext(ctx)

			logger.Debug("Tenant context injected", "tenant_id", tenantID)
		}

		return c.Next()
	}
}

// RequireTenant ensures a valid tenant ID is present in the request
func RequireTenant(logger *slog.Logger) fiber.Handler {
	return func(c fiber.Ctx) error {
		tenantID := c.Locals("tenantID")
		if tenantID == nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error":   true,
				"message": "Tenant ID is required",
				"code":    "TENANT_REQUIRED",
			})
		}

		return c.Next()
	}
}

// ValidateTenantAccess ensures the user has access to the specified tenant
func ValidateTenantAccess(tenantRepo repositories.TenantRepositoryInterface, memberRepo repositories.TenantMemberRepositoryInterface, logger *slog.Logger) fiber.Handler {
	return func(c fiber.Ctx) error {
		// Get tenant ID from context
		tenantID, ok := c.Locals("tenantID").(uuid.UUID)
		if !ok {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"error":   true,
				"message": "Valid tenant ID is required",
			})
		}

		// Get user ID from JWT context
		userIDStr, ok := c.Locals("userID").(string)
		if !ok {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error":   true,
				"message": "User authentication is required",
			})
		}

		userID, err := uuid.Parse(userIDStr)
		if err != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error":   true,
				"message": "Invalid user ID format",
			})
		}

		// Check if tenant exists and is active
		tenant, err := tenantRepo.GetByTenantID(c.Context(), tenantID)
		if err != nil {
			logger.Error("Failed to validate tenant", "tenant_id", tenantID, "error", err)
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error":   true,
				"message": "Failed to validate tenant access",
			})
		}

		if tenant == nil {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"error":   true,
				"message": "Tenant not found",
				"code":    "TENANT_NOT_FOUND",
			})
		}

		if tenant.Status != "active" {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"error":   true,
				"message": "Tenant is not active",
				"code":    "TENANT_INACTIVE",
			})
		}

		// Check if user is a member of the tenant
		member, err := memberRepo.GetByTenantAndUser(c.Context(), tenantID, userID)
		if err != nil {
			logger.Error("Failed to check tenant membership", "tenant_id", tenantID, "user_id", userID, "error", err)
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error":   true,
				"message": "Failed to validate tenant membership",
			})
		}

		if member == nil {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"error":   true,
				"message": "Access denied: not a member of this tenant",
				"code":    "ACCESS_DENIED",
			})
		}

		// Store member info in context for potential use in handlers
		c.Locals("tenantMember", member)
		c.Locals("tenantRole", member.Role)

		// Add member info to request context
		ctx := context.WithValue(c.Context(), "tenant_member", member)
		ctx = context.WithValue(ctx, "tenant_role", member.Role)
		c.SetUserContext(ctx)

		logger.Debug("Tenant access validated", 
			"tenant_id", tenantID, 
			"user_id", userID, 
			"role", member.Role,
		)

		return c.Next()
	}
}

// RequireRole ensures the user has at least the specified role in the tenant
func RequireRole(minRole string) fiber.Handler {
	roleHierarchy := map[string]int{
		"viewer": 1,
		"member": 2,
		"admin":  3,
		"owner":  4,
	}

	return func(c fiber.Ctx) error {
		currentRole, ok := c.Locals("tenantRole").(string)
		if !ok {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"error":   true,
				"message": "Tenant role not found",
				"code":    "ROLE_NOT_FOUND",
			})
		}

		currentLevel, exists := roleHierarchy[currentRole]
		if !exists {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"error":   true,
				"message": "Invalid role",
				"code":    "INVALID_ROLE",
			})
		}

		requiredLevel, exists := roleHierarchy[minRole]
		if !exists {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error":   true,
				"message": "Invalid required role configuration",
			})
		}

		if currentLevel < requiredLevel {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"error":   true,
				"message": fmt.Sprintf("Insufficient permissions: %s role required", minRole),
				"code":    "INSUFFICIENT_PERMISSIONS",
			})
		}

		return c.Next()
	}
}

// ExtractIPAndUserAgent middleware extracts client IP and User-Agent for audit logging
func ExtractIPAndUserAgent() fiber.Handler {
	return func(c fiber.Ctx) error {
		// Extract IP address
		ip := c.IP()
		if ip != "" {
			ctx := context.WithValue(c.Context(), "ip_address", ip)
			c.SetUserContext(ctx)
		}

		// Extract User-Agent
		userAgent := c.Get("User-Agent")
		if userAgent != "" {
			ctx := context.WithValue(c.Context(), "user_agent", userAgent)
			c.SetUserContext(ctx)
		}

		return c.Next()
	}
}