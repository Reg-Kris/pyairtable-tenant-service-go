# PyAirtable Tenant Service API Documentation

## Overview

The PyAirtable Tenant Service provides comprehensive multi-tenant management capabilities for the PyAirtable platform. It handles tenant isolation, subscription management, resource quotas, and user membership.

## Base URL

```
http://localhost:8080/api/v1
```

## Authentication

All protected endpoints require JWT authentication. Include the JWT token in the Authorization header:

```
Authorization: Bearer <jwt-token>
```

## Tenant Context

For tenant-specific operations, include the tenant ID in the `X-Tenant-ID` header:

```
X-Tenant-ID: <tenant-uuid>
```

## Endpoints

### Health Check

#### GET /health
- **Description**: Service health check
- **Authentication**: None required
- **Response**: 200 OK

```json
{
  "status": "healthy",
  "service": "tenant-service",
  "timestamp": "2023-01-01T00:00:00Z"
}
```

---

### Tenant Management

#### POST /tenants
- **Description**: Create a new tenant
- **Authentication**: JWT required
- **Request Body**:

```json
{
  "name": "Acme Corporation",
  "slug": "acme-corp",
  "description": "Leading enterprise solutions provider",
  "domain": "acme.com",
  "industry": "Technology",
  "company_size": "51-200",
  "country": "US",
  "billing_email": "billing@acme.com",
  "subscription_plan": "pro"
}
```

- **Response**: 201 Created

#### GET /tenants
- **Description**: List all tenants (admin only)
- **Authentication**: JWT required
- **Query Parameters**:
  - `offset` (int): Pagination offset (default: 0)
  - `limit` (int): Page size (default: 20, max: 100)
  - `status` (string): Filter by status (active, suspended, deactivated, pending)
  - `subscription_plan` (string): Filter by plan (free, starter, pro, enterprise)
  - `search` (string): Search in name and description
  - `created_by` (uuid): Filter by creator
- **Response**: 200 OK

```json
{
  "data": [
    {
      "id": 1,
      "tenant_id": "uuid",
      "name": "Acme Corporation",
      "slug": "acme-corp",
      "status": "active",
      "subscription_plan": "pro",
      "member_count": 5,
      "created_at": "2023-01-01T00:00:00Z"
    }
  ],
  "total": 1,
  "offset": 0,
  "limit": 20,
  "has_next": false,
  "has_prev": false
}
```

#### GET /tenants/:id
- **Description**: Get tenant details
- **Authentication**: JWT required + Tenant membership
- **Path Parameters**: `id` (uuid): Tenant ID
- **Response**: 200 OK

#### PUT /tenants/:id
- **Description**: Update tenant information
- **Authentication**: JWT required + Tenant membership (admin role)
- **Path Parameters**: `id` (uuid): Tenant ID
- **Request Body**: Partial tenant update (same fields as POST, all optional)
- **Response**: 200 OK

#### DELETE /tenants/:id
- **Description**: Deactivate tenant
- **Authentication**: JWT required + Tenant membership (owner role)
- **Path Parameters**: `id` (uuid): Tenant ID
- **Response**: 204 No Content

---

### Tenant Statistics

#### GET /tenants/:id/stats
- **Description**: Get tenant usage statistics
- **Authentication**: JWT required + Tenant membership
- **Path Parameters**: `id` (uuid): Tenant ID
- **Query Parameters**:
  - `from` (date): Start date (YYYY-MM-DD, default: 1 month ago)
  - `to` (date): End date (YYYY-MM-DD, default: today)
- **Response**: 200 OK

```json
{
  "tenant_id": "uuid",
  "period": "2023-01-01 to 2023-01-31",
  "usage": [
    {
      "date": "2023-01-01T00:00:00Z",
      "active_users": 15,
      "storage_used_gb": "2.5",
      "api_calls_count": 1250,
      "workspaces_count": 3,
      "tables_count": 12,
      "records_count": 5000
    }
  ],
  "current_quotas": {
    "max_users": 100,
    "max_storage_gb": "100",
    "max_api_calls_per_day": 100000,
    "max_workspaces": 50,
    "max_tables": 500,
    "max_records": 500000
  },
  "current_usage": {
    "max_users": 15,
    "max_storage_gb": "2.5",
    "max_api_calls_per_day": 1250,
    "max_workspaces": 3,
    "max_tables": 12,
    "max_records": 5000
  }
}
```

---

### Member Management

#### POST /tenants/:id/invite
- **Description**: Invite a user to join the tenant
- **Authentication**: JWT required + Tenant membership (admin role)
- **Path Parameters**: `id` (uuid): Tenant ID
- **Request Body**:

```json
{
  "email": "user@example.com",
  "role": "member"
}
```

- **Response**: 201 Created

```json
{
  "id": 1,
  "tenant_id": "uuid",
  "email": "user@example.com",
  "role": "member",
  "status": "pending",
  "invited_by": "uuid",
  "expires_at": "2023-01-08T00:00:00Z",
  "created_at": "2023-01-01T00:00:00Z"
}
```

#### GET /tenants/:id/members
- **Description**: List tenant members
- **Authentication**: JWT required + Tenant membership
- **Path Parameters**: `id` (uuid): Tenant ID
- **Query Parameters**:
  - `offset` (int): Pagination offset (default: 0)
  - `limit` (int): Page size (default: 20)
- **Response**: 200 OK

```json
{
  "data": [
    {
      "id": 1,
      "tenant_id": "uuid",
      "user_id": "uuid",
      "role": "owner",
      "joined_at": "2023-01-01T00:00:00Z",
      "invited_by": "uuid"
    }
  ],
  "total": 1,
  "offset": 0,
  "limit": 20,
  "has_next": false,
  "has_prev": false
}
```

---

## Data Models

### Tenant
- **tenant_id**: UUID - Unique tenant identifier
- **name**: string - Tenant display name
- **slug**: string - URL-safe identifier
- **status**: enum - active, suspended, deactivated, pending
- **subscription_plan**: enum - free, starter, pro, enterprise, custom
- **quotas**: object - Resource limits
- **current_usage**: object - Current resource usage
- **settings**: object - Tenant-specific configuration

### Subscription Plans

| Plan | Max Users | Max Storage | API Calls/Day | Max Workspaces | Max Tables | Max Records |
|------|-----------|-------------|---------------|----------------|------------|-------------|
| Free | 5 | 1 GB | 1,000 | 2 | 10 | 1,000 |
| Starter | 25 | 10 GB | 10,000 | 10 | 100 | 50,000 |
| Pro | 100 | 100 GB | 100,000 | 50 | 500 | 500,000 |
| Enterprise | 1,000 | 1 TB | 1,000,000 | Unlimited | Unlimited | Unlimited |

### Member Roles

- **viewer**: Read-only access
- **member**: Standard user with read/write access
- **admin**: Can manage users and tenant settings
- **owner**: Full control including billing and deletion

---

## Error Responses

All error responses follow this format:

```json
{
  "error": "Error message",
  "code": "ERROR_CODE",
  "details": "Additional error details"
}
```

### Common Error Codes

- `TENANT_NOT_FOUND`: Tenant does not exist
- `SLUG_EXISTS`: Tenant slug already in use
- `PERMISSION_DENIED`: Insufficient permissions
- `QUOTA_EXCEEDED`: Resource quota exceeded
- `ACCESS_DENIED`: User not a member of tenant
- `TENANT_INACTIVE`: Tenant is not active

---

## Environment Variables

| Variable | Description | Default |
|----------|-------------|---------|
| `PORT` | Server port | 8080 |
| `DB_HOST` | Database host | localhost |
| `DB_PORT` | Database port | 5432 |
| `DB_NAME` | Database name | tenant_service_db |
| `DB_USER` | Database user | postgres |
| `DB_PASSWORD` | Database password | postgres |
| `REDIS_HOST` | Redis host | localhost |
| `REDIS_PORT` | Redis port | 6379 |
| `JWT_SECRET` | JWT signing secret | your-secret-key |
| `LOG_LEVEL` | Log level | info |
| `VALIDATE_TENANT_ON_EVENT` | Validate tenant on event emission | false |

---

## Getting Started

1. **Database Setup**: Ensure PostgreSQL is running and create the database
2. **Redis Setup**: Ensure Redis is running for caching
3. **Environment**: Set required environment variables
4. **Run Migrations**: The service auto-migrates on startup
5. **Start Service**: `go run cmd/tenant-service/main.go`

## Testing

Use the provided `/health` and `/ping` endpoints to verify the service is running correctly.

Example curl command:
```bash
curl -X GET http://localhost:8080/health
```