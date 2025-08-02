package models

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// BaseModel contains common fields for all models
type BaseModel struct {
	ID        uint           `gorm:"primarykey" json:"id"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"deleted_at,omitempty"`
}

// TenantStatus represents the status of a tenant
type TenantStatus string

const (
	TenantStatusActive     TenantStatus = "active"
	TenantStatusSuspended  TenantStatus = "suspended"
	TenantStatusDeactivated TenantStatus = "deactivated"
	TenantStatusPending    TenantStatus = "pending"
)

// SubscriptionPlan represents different subscription tiers
type SubscriptionPlan string

const (
	PlanFree       SubscriptionPlan = "free"
	PlanStarter    SubscriptionPlan = "starter"
	PlanPro        SubscriptionPlan = "pro"
	PlanEnterprise SubscriptionPlan = "enterprise"
	PlanCustom     SubscriptionPlan = "custom"
)

// ResourceQuotas represents resource limits for a tenant
type ResourceQuotas struct {
	MaxUsers          int                `json:"max_users"`
	MaxStorageGB      decimal.Decimal    `json:"max_storage_gb"`
	MaxAPICallsPerDay int                `json:"max_api_calls_per_day"`
	MaxWorkspaces     int                `json:"max_workspaces"`
	MaxTables         int                `json:"max_tables"`
	MaxRecords        int                `json:"max_records"`
	Features          map[string]bool    `json:"features"`
}

// Value implements driver.Valuer for database storage
func (r ResourceQuotas) Value() (driver.Value, error) {
	return json.Marshal(r)
}

// Scan implements sql.Scanner for database retrieval
func (r *ResourceQuotas) Scan(value interface{}) error {
	if value == nil {
		return nil
	}
	
	bytes, ok := value.([]byte)
	if !ok {
		return fmt.Errorf("cannot scan %T into ResourceQuotas", value)
	}
	
	return json.Unmarshal(bytes, r)
}

// TenantSettings represents tenant-specific configuration
type TenantSettings struct {
	Timezone           string             `json:"timezone"`
	DateFormat         string             `json:"date_format"`
	Currency           string             `json:"currency"`
	Language           string             `json:"language"`
	BrandingConfig     map[string]string  `json:"branding_config"`
	SecuritySettings   map[string]bool    `json:"security_settings"`
	NotificationConfig map[string]bool    `json:"notification_config"`
}

// Value implements driver.Valuer for database storage
func (s TenantSettings) Value() (driver.Value, error) {
	return json.Marshal(s)
}

// Scan implements sql.Scanner for database retrieval
func (s *TenantSettings) Scan(value interface{}) error {
	if value == nil {
		return nil
	}
	
	bytes, ok := value.([]byte)
	if !ok {
		return fmt.Errorf("cannot scan %T into TenantSettings", value)
	}
	
	return json.Unmarshal(bytes, s)
}

// Tenant represents a tenant in the multi-tenant system
type Tenant struct {
	BaseModel
	
	// Core tenant identification
	TenantID     uuid.UUID      `gorm:"type:uuid;unique;not null;index" json:"tenant_id"`
	Name         string         `gorm:"size:255;not null" json:"name" validate:"required,min=1,max=255"`
	Slug         string         `gorm:"size:100;unique;not null;index" json:"slug" validate:"required,min=1,max=100,alphanum"`
	Description  string         `gorm:"type:text" json:"description"`
	Status       TenantStatus   `gorm:"size:20;not null;default:'pending'" json:"status"`
	
	// Subscription and billing
	SubscriptionPlan   SubscriptionPlan `gorm:"size:20;not null;default:'free'" json:"subscription_plan"`
	SubscriptionStart  *time.Time       `json:"subscription_start"`
	SubscriptionEnd    *time.Time       `json:"subscription_end"`
	BillingEmail       string           `gorm:"size:255" json:"billing_email" validate:"omitempty,email"`
	
	// Resource management
	Quotas           ResourceQuotas `gorm:"type:jsonb" json:"quotas"`
	CurrentUsage     ResourceQuotas `gorm:"type:jsonb" json:"current_usage"`
	
	// Configuration
	Settings         TenantSettings `gorm:"type:jsonb" json:"settings"`
	
	// Metadata
	Domain           string         `gorm:"size:255" json:"domain" validate:"omitempty,fqdn"`
	Industry         string         `gorm:"size:100" json:"industry"`
	CompanySize      string         `gorm:"size:50" json:"company_size"`
	Country          string         `gorm:"size:2" json:"country" validate:"omitempty,iso3166_1_alpha2"`
	
	// Audit fields
	CreatedBy        uuid.UUID      `gorm:"type:uuid" json:"created_by"`
	LastLoginAt      *time.Time     `json:"last_login_at"`
	
	// Relationships
	Members          []TenantMember `gorm:"foreignKey:TenantID;references:TenantID" json:"members,omitempty"`
	Invitations      []TenantInvitation `gorm:"foreignKey:TenantID;references:TenantID" json:"invitations,omitempty"`
}

// TableName sets the table name for Tenant
func (Tenant) TableName() string {
	return "tenants"
}

// BeforeCreate sets the TenantID before creating
func (t *Tenant) BeforeCreate(tx *gorm.DB) error {
	if t.TenantID == uuid.Nil {
		t.TenantID = uuid.New()
	}
	return nil
}

// TenantMemberRole represents the role of a member in a tenant
type TenantMemberRole string

const (
	RoleOwner  TenantMemberRole = "owner"
	RoleAdmin  TenantMemberRole = "admin"
	RoleMember TenantMemberRole = "member"
	RoleViewer TenantMemberRole = "viewer"
)

// TenantMember represents a user's membership in a tenant
type TenantMember struct {
	BaseModel
	
	TenantID     uuid.UUID        `gorm:"type:uuid;not null;index" json:"tenant_id"`
	UserID       uuid.UUID        `gorm:"type:uuid;not null;index" json:"user_id"`
	Role         TenantMemberRole `gorm:"size:20;not null" json:"role"`
	JoinedAt     time.Time        `json:"joined_at"`
	InvitedBy    uuid.UUID        `gorm:"type:uuid" json:"invited_by"`
	
	// Relationships
	Tenant       Tenant           `gorm:"foreignKey:TenantID;references:TenantID" json:"tenant,omitempty"`
}

// TableName sets the table name for TenantMember
func (TenantMember) TableName() string {
	return "tenant_members"
}

// TenantInvitationStatus represents the status of an invitation
type TenantInvitationStatus string

const (
	InvitationPending  TenantInvitationStatus = "pending"
	InvitationAccepted TenantInvitationStatus = "accepted"
	InvitationExpired  TenantInvitationStatus = "expired"
	InvitationRevoked  TenantInvitationStatus = "revoked"
)

// TenantInvitation represents an invitation to join a tenant
type TenantInvitation struct {
	BaseModel
	
	TenantID     uuid.UUID              `gorm:"type:uuid;not null;index" json:"tenant_id"`
	Email        string                 `gorm:"size:255;not null" json:"email" validate:"required,email"`
	Role         TenantMemberRole       `gorm:"size:20;not null" json:"role"`
	Status       TenantInvitationStatus `gorm:"size:20;not null;default:'pending'" json:"status"`
	Token        string                 `gorm:"size:255;unique;not null" json:"token"`
	InvitedBy    uuid.UUID              `gorm:"type:uuid;not null" json:"invited_by"`
	ExpiresAt    time.Time              `json:"expires_at"`
	AcceptedAt   *time.Time             `json:"accepted_at"`
	
	// Relationships
	Tenant       Tenant                 `gorm:"foreignKey:TenantID;references:TenantID" json:"tenant,omitempty"`
}

// TableName sets the table name for TenantInvitation
func (TenantInvitation) TableName() string {
	return "tenant_invitations"
}

// BeforeCreate sets the token and expiration before creating
func (ti *TenantInvitation) BeforeCreate(tx *gorm.DB) error {
	if ti.Token == "" {
		ti.Token = uuid.New().String()
	}
	if ti.ExpiresAt.IsZero() {
		ti.ExpiresAt = time.Now().Add(7 * 24 * time.Hour) // 7 days
	}
	return nil
}

// TenantUsageStats represents usage statistics for a tenant
type TenantUsageStats struct {
	BaseModel
	
	TenantID          uuid.UUID       `gorm:"type:uuid;not null;index" json:"tenant_id"`
	Date              time.Time       `gorm:"not null;index" json:"date"`
	ActiveUsers       int             `json:"active_users"`
	StorageUsedGB     decimal.Decimal `json:"storage_used_gb"`
	APICallsCount     int             `json:"api_calls_count"`
	WorkspacesCount   int             `json:"workspaces_count"`
	TablesCount       int             `json:"tables_count"`
	RecordsCount      int             `json:"records_count"`
	
	// Relationships
	Tenant            Tenant          `gorm:"foreignKey:TenantID;references:TenantID" json:"tenant,omitempty"`
}

// TableName sets the table name for TenantUsageStats
func (TenantUsageStats) TableName() string {
	return "tenant_usage_stats"
}

// Event represents a tenant lifecycle event
type Event struct {
	BaseModel
	
	TenantID     uuid.UUID              `gorm:"type:uuid;not null;index" json:"tenant_id"`
	EventType    string                 `gorm:"size:100;not null" json:"event_type"`
	EventData    map[string]interface{} `gorm:"type:jsonb" json:"event_data"`
	ActorID      uuid.UUID              `gorm:"type:uuid" json:"actor_id"`
	ActorType    string                 `gorm:"size:50" json:"actor_type"`
	IPAddress    string                 `gorm:"size:45" json:"ip_address"`
	UserAgent    string                 `gorm:"size:500" json:"user_agent"`
	
	// Relationships
	Tenant       Tenant                 `gorm:"foreignKey:TenantID;references:TenantID" json:"tenant,omitempty"`
}

// TableName sets the table name for Event
func (Event) TableName() string {
	return "tenant_events"
}

// GetDefaultQuotas returns default quotas for a subscription plan
func GetDefaultQuotas(plan SubscriptionPlan) ResourceQuotas {
	switch plan {
	case PlanFree:
		return ResourceQuotas{
			MaxUsers:          5,
			MaxStorageGB:      decimal.NewFromInt(1),
			MaxAPICallsPerDay: 1000,
			MaxWorkspaces:     2,
			MaxTables:         10,
			MaxRecords:        1000,
			Features: map[string]bool{
				"api_access":        true,
				"custom_branding":   false,
				"advanced_security": false,
				"priority_support":  false,
			},
		}
	case PlanStarter:
		return ResourceQuotas{
			MaxUsers:          25,
			MaxStorageGB:      decimal.NewFromInt(10),
			MaxAPICallsPerDay: 10000,
			MaxWorkspaces:     10,
			MaxTables:         100,
			MaxRecords:        50000,
			Features: map[string]bool{
				"api_access":        true,
				"custom_branding":   true,
				"advanced_security": false,
				"priority_support":  false,
			},
		}
	case PlanPro:
		return ResourceQuotas{
			MaxUsers:          100,
			MaxStorageGB:      decimal.NewFromInt(100),
			MaxAPICallsPerDay: 100000,
			MaxWorkspaces:     50,
			MaxTables:         500,
			MaxRecords:        500000,
			Features: map[string]bool{
				"api_access":        true,
				"custom_branding":   true,
				"advanced_security": true,
				"priority_support":  true,
			},
		}
	case PlanEnterprise:
		return ResourceQuotas{
			MaxUsers:          1000,
			MaxStorageGB:      decimal.NewFromInt(1000),
			MaxAPICallsPerDay: 1000000,
			MaxWorkspaces:     -1, // unlimited
			MaxTables:         -1, // unlimited
			MaxRecords:        -1, // unlimited
			Features: map[string]bool{
				"api_access":        true,
				"custom_branding":   true,
				"advanced_security": true,
				"priority_support":  true,
			},
		}
	default:
		return GetDefaultQuotas(PlanFree)
	}
}

// GetDefaultSettings returns default settings for a new tenant
func GetDefaultSettings() TenantSettings {
	return TenantSettings{
		Timezone:   "UTC",
		DateFormat: "YYYY-MM-DD",
		Currency:   "USD",
		Language:   "en",
		BrandingConfig: map[string]string{
			"primary_color":   "#007bff",
			"secondary_color": "#6c757d",
			"logo_url":        "",
		},
		SecuritySettings: map[string]bool{
			"two_factor_required":     false,
			"password_complexity":     true,
			"session_timeout_enabled": true,
		},
		NotificationConfig: map[string]bool{
			"email_notifications":    true,
			"security_alerts":        true,
			"usage_warnings":         true,
		},
	}
}