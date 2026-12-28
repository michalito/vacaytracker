# 02 - API Specification

> Complete REST API documentation for VacayTracker backend

## Table of Contents

1. [Overview](#overview)
2. [Base Configuration](#base-configuration)
3. [Authentication](#authentication)
4. [Error Handling](#error-handling)
5. [Public Endpoints](#public-endpoints)
6. [Authenticated Endpoints](#authenticated-endpoints)
7. [Employee Endpoints](#employee-endpoints)
8. [Admin Endpoints](#admin-endpoints)
9. [Error Code Reference](#error-code-reference)

---

## Overview

### API Design Principles

| Principle | Implementation |
|-----------|----------------|
| **REST Convention** | Resource-based URLs, HTTP verbs for actions |
| **JSON** | All requests/responses use `application/json` |
| **Authentication** | JWT Bearer tokens in Authorization header |
| **Versioning** | No versioning (v1 implied), prefix `/api/` |
| **Error Format** | Consistent `{code, message, details?}` structure |

### Endpoint Summary

| Category | Count | Base Path |
|----------|-------|-----------|
| Public | 2 | `/health`, `/api/auth/login` |
| Authenticated | 4 | `/api/auth/`, `/api/settings/public` |
| Employee | 5 | `/api/vacation/` |
| Admin | 15 | `/api/admin/` |
| **Total** | **26** | - |

---

## Base Configuration

### Server Settings

```
Base URL:       http://localhost:3000 (development)
                APP_URL, e.g. https://vacay.example.com (production)
Content-Type:   application/json
Accept:         application/json
```

### Request Headers

| Header | Required | Description |
|--------|----------|-------------|
| `Content-Type` | Yes (POST/PUT/PATCH) | Must be `application/json` |
| `Authorization` | Conditional | `Bearer <jwt_token>` for protected routes |
| `Accept` | No | Defaults to `application/json` |

### Response Headers

| Header | Description |
|--------|-------------|
| `Content-Type` | Always `application/json` |
| `Cache-Control` | Always `no-store` |
| `X-RateLimit-Limit`, `X-RateLimit-Remaining` | Requests allowed per minute, and how many are left (see [Rate Limits](#rate-limits)) |
| `Retry-After` | With status 429: seconds until requests are accepted again |

---

## Authentication

### JWT Token Structure

```json
{
  "header": {
    "alg": "HS256",
    "typ": "JWT"
  },
  "payload": {
    "iss": "vacaytracker",
    "sub": "user_uuid",
    "pwk": "identifies the password the session began with",
    "exp": 1234567890,
    "iat": 1234567890,
    "nbf": 1234567890
  }
}
```

The token says who the user is, not what they may do. The API reads the user from the database for
every request, so a demoted admin loses access and a deleted user is signed out at once.

### Token Lifecycle

| Event | Duration |
|-------|----------|
| Token Expiry | 24 hours from issue, or when the user changes their password or is deleted |
| Refresh Strategy | Re-login required (no refresh tokens) |

### Authorization Header Format

```
Authorization: Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...
```

### Role-Based Access

| Role | Access Level |
|------|--------------|
| `admin` | All endpoints |
| `employee` | Public + Authenticated + Employee endpoints |

---

## Error Handling

### Error Response Format

```json
{
  "code": "ERROR_CODE",
  "message": "Human-readable error description",
  "details": {
    "field": "Additional context (optional)"
  }
}
```

### HTTP Status Codes

| Status | Usage |
|--------|-------|
| `200` | Success (GET, PUT, DELETE) |
| `201` | Created (POST) |
| `400` | Bad Request (validation errors) |
| `401` | Unauthorized (missing/invalid token) |
| `403` | Forbidden (insufficient permissions) |
| `404` | Not Found (resource doesn't exist) |
| `409` | Conflict (duplicate entry, or the resource is no longer in the required state) |
| `422` | Unprocessable Entity (business rule violation) |
| `429` | Too Many Requests |
| `500` | Internal Server Error |

### Rate Limits

| Requests | Limit | Counted per |
|----------|-------|-------------|
| Failed logins | 5 per minute | Client address |
| All other endpoints except `/health` | 100 per minute | User |

A login that succeeds does not count, so an office that shares one address can sign in at the same
time of day. Its `X-RateLimit-Remaining` still counts the attempt itself, because the headers are
sent before the outcome is known. Behind a reverse proxy the client address depends on
`TRUSTED_PROXIES`.

---

## Public Endpoints

### GET /health

Health check endpoint for monitoring and load balancers.

**Auth Required:** No

**Request:**
```http
GET /health HTTP/1.1
Host: localhost:3000
```

**Response (200 OK):**
```json
{
  "status": "healthy",
  "timestamp": "2024-01-15T10:30:00Z",
  "version": "1.0.0"
}
```

**Implementation File:** `internal/handler/health.go`

---

### POST /api/auth/login

Authenticate user and receive JWT token.

**Auth Required:** No

**Request:**
```http
POST /api/auth/login HTTP/1.1
Host: localhost:3000
Content-Type: application/json

{
  "email": "user@company.com",
  "password": "securePassword123"
}
```

**Request Schema:**

| Field | Type | Required | Validation |
|-------|------|----------|------------|
| `email` | string | Yes | Valid email format, case does not matter |
| `password` | string | Yes | Not empty, max 72 characters |

**Response (200 OK):**
```json
{
  "token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
  "user": {
    "id": "550e8400-e29b-41d4-a716-446655440000",
    "email": "user@company.com",
    "name": "John Doe",
    "role": "employee",
    "vacationBalance": 25,
    "startDate": "2023-01-15",
    "emailPreferences": {
      "vacationUpdates": true,
      "weeklyDigest": false,
      "teamNotifications": true
    }
  }
}
```

**Response Schema (User Object):**

| Field | Type | Description |
|-------|------|-------------|
| `id` | string (UUID) | User unique identifier |
| `email` | string | User email address |
| `name` | string | Display name |
| `role` | string | `admin` or `employee` |
| `vacationBalance` | number | Remaining vacation days |
| `startDate` | string (date) | Employment start date (YYYY-MM-DD) |
| `emailPreferences` | object | Email notification settings |

**Errors:**

| Code | Status | Condition |
|------|--------|-----------|
| `INVALID_CREDENTIALS` | 401 | Unknown email or wrong password |
| `VALIDATION_ERROR` | 400 | Missing/invalid fields |
| `RATE_LIMIT_EXCEEDED` | 429 | Too many failed logins from this address |

**Implementation File:** `internal/handler/auth.go`

---

## Authenticated Endpoints

> All endpoints require `Authorization: Bearer <token>` header

### GET /api/auth/me

Get current authenticated user profile.

**Auth Required:** Yes (any role)

**Request:**
```http
GET /api/auth/me HTTP/1.1
Host: localhost:3000
Authorization: Bearer <token>
```

**Response (200 OK):**
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "email": "user@company.com",
  "name": "John Doe",
  "role": "employee",
  "vacationBalance": 25,
  "startDate": "2023-01-15",
  "emailPreferences": {
    "vacationUpdates": true,
    "weeklyDigest": false,
    "teamNotifications": true
  }
}
```

**Errors:**

| Code | Status | Condition |
|------|--------|-----------|
| `AUTH_TOKEN_MISSING` | 401 | No Authorization header |
| `AUTH_TOKEN_INVALID` | 401 | Malformed token, or its user was deleted or has changed their password |
| `AUTH_TOKEN_EXPIRED` | 401 | Token has expired |

**Implementation File:** `internal/handler/auth.go`

---

### PUT /api/auth/password

Change current user's password. This ends all of the user's sessions; the one that asked continues
with the new token in the response.

**Auth Required:** Yes (any role)

**Request:**
```http
PUT /api/auth/password HTTP/1.1
Host: localhost:3000
Authorization: Bearer <token>
Content-Type: application/json

{
  "currentPassword": "oldPassword123",
  "newPassword": "newSecurePassword456"
}
```

**Request Schema:**

| Field | Type | Required | Validation |
|-------|------|----------|------------|
| `currentPassword` | string | Yes | Must match current |
| `newPassword` | string | Yes | Min 8 characters, max 72 bytes, no line breaks |

**Response (200 OK):**
```json
{
  "message": "Password changed successfully",
  "token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."
}
```

**Errors:**

| Code | Status | Condition |
|------|--------|-----------|
| `WRONG_PASSWORD` | 422 | Current password wrong |
| `VALIDATION_ERROR` | 400 | New password too short/long |

**Implementation File:** `internal/handler/auth.go`

---

### PUT /api/auth/email-preferences

Update email notification preferences.

**Auth Required:** Yes (any role)

**Request:**
```http
PUT /api/auth/email-preferences HTTP/1.1
Host: localhost:3000
Authorization: Bearer <token>
Content-Type: application/json

{
  "vacationUpdates": true,
  "weeklyDigest": false,
  "teamNotifications": true
}
```

**Request Schema:**

| Field | Type | Required | Default |
|-------|------|----------|---------|
| `vacationUpdates` | boolean | No | true |
| `weeklyDigest` | boolean | No | false |
| `teamNotifications` | boolean | No | true |

**Response (200 OK):**
```json
{
  "emailPreferences": {
    "vacationUpdates": true,
    "weeklyDigest": false,
    "teamNotifications": true
  }
}
```

**Implementation File:** `internal/handler/auth.go`

---

### GET /api/settings/public

Non-sensitive application settings for any signed-in user. The request form uses
`weekendPolicy` to preview the same business-day count the server stores when a
request is submitted (employees cannot read `/api/admin/settings`).

**Auth Required:** Yes

**Request:**
```http
GET /api/settings/public HTTP/1.1
Host: localhost:3000
Authorization: Bearer <token>
```

**Response (200 OK):**
```json
{
  "defaultVacationDays": 25,
  "vacationResetMonth": 1,
  "weekendPolicy": {
    "excludeWeekends": true,
    "excludedDays": [0, 6]
  }
}
```

| Field | Type | Description |
|-------|------|-------------|
| `defaultVacationDays` | number | Balance given to new employees |
| `vacationResetMonth` | number | Month (1-12) in which an admin wants to reset the balances. Only a note: nothing happens by itself |
| `weekendPolicy.excludeWeekends` | boolean | Whether `excludedDays` are skipped when counting days |
| `weekendPolicy.excludedDays` | number[] | Weekdays not counted (0 = Sunday … 6 = Saturday) |

**Implementation File:** `internal/handler/settings.go`

---

## Employee Endpoints

> Require `Authorization: Bearer <token>` with `employee` or `admin` role

### POST /api/vacation/request

Submit a new vacation request.

**Auth Required:** Yes (Employee or Admin)

**Request:**
```http
POST /api/vacation/request HTTP/1.1
Host: localhost:3000
Authorization: Bearer <token>
Content-Type: application/json

{
  "startDate": "15/01/2024",
  "endDate": "19/01/2024",
  "reason": "Family vacation"
}
```

**Request Schema:**

| Field | Type | Required | Format | Validation |
|-------|------|----------|--------|------------|
| `startDate` | string | Yes | DD/MM/YYYY | Today or later (server timezone, see `TZ`) |
| `endDate` | string | Yes | DD/MM/YYYY | Must be >= startDate |
| `reason` | string | No | Text | Max 200 chars |

**Response (201 Created):**
```json
{
  "id": "660e8400-e29b-41d4-a716-446655440001",
  "userId": "550e8400-e29b-41d4-a716-446655440000",
  "startDate": "2024-01-15",
  "endDate": "2024-01-19",
  "totalDays": 5,
  "reason": "Family vacation",
  "status": "pending",
  "createdAt": "2024-01-10T14:30:00Z",
  "updatedAt": "2024-01-10T14:30:00Z"
}
```

**Response Schema:**

| Field | Type | Description |
|-------|------|-------------|
| `id` | string (UUID) | Request unique identifier |
| `userId` | string (UUID) | Requesting user's ID |
| `startDate` | string (date) | Start date (YYYY-MM-DD) |
| `endDate` | string (date) | End date (YYYY-MM-DD) |
| `totalDays` | number | Business days count |
| `reason` | string | Request reason (nullable) |
| `status` | string | `pending`, `approved`, `rejected` |
| `createdAt` | string (datetime) | ISO 8601 timestamp |
| `updatedAt` | string (datetime) | ISO 8601 timestamp |

**Business Rules:**
- `totalDays` calculated as business days (excludes weekends if `excludeWeekends` setting is true)
- Cannot request dates in the past
- Cannot exceed vacation balance
- Cannot overlap another `pending` or `approved` request of the same user
- A `pending` request does not reserve days: the balance is checked again on approval
- Requests from admins are approved immediately and deducted from their balance

**Errors:**

| Code | Status | Condition |
|------|--------|-----------|
| `INSUFFICIENT_BALANCE` | 422 | Not enough vacation days |
| `OVERLAPPING_REQUEST` | 409 | Overlaps another pending or approved request |
| `INVALID_DATE_RANGE` | 400 | End date before start date |
| `DATE_IN_PAST` | 400 | Start date is in the past |
| `VALIDATION_ERROR` | 400 | Invalid date format, or no business days in the range |

**Implementation File:** `internal/handler/vacation.go`

---

### GET /api/vacation/requests

Get the current user's vacation requests, with optional filtering, and the days they have left.

**Auth Required:** Yes (Employee or Admin)

**Query Parameters:**

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `status` | string | No | Filter by status: `pending`, `approved`, `rejected` |
| `year` | number | No | Filter by the year of the start date (default: all years) |

**Request:**
```http
GET /api/vacation/requests?status=approved&year=2024 HTTP/1.1
Host: localhost:3000
Authorization: Bearer <token>
```

**Response (200 OK):**
```json
{
  "requests": [
    {
      "id": "660e8400-e29b-41d4-a716-446655440001",
      "userId": "550e8400-e29b-41d4-a716-446655440000",
      "startDate": "2024-01-15",
      "endDate": "2024-01-19",
      "totalDays": 5,
      "reason": "Family vacation",
      "status": "approved",
      "reviewedBy": "770e8400-e29b-41d4-a716-446655440002",
      "reviewedAt": "2024-01-11T09:00:00Z",
      "createdAt": "2024-01-10T14:30:00Z",
      "updatedAt": "2024-01-11T09:00:00Z"
    }
  ],
  "total": 1,
  "vacationBalance": 15
}
```

`vacationBalance` does not depend on the filters. It is read in the same transaction as the requests, because an approval changes both.

**Errors:**

| Code | Status | Condition |
|------|--------|-----------|
| `USER_NOT_FOUND` | 404 | The account has been deleted |
| `VALIDATION_ERROR` | 400 | Invalid status or year |

**Implementation File:** `internal/handler/vacation.go`

---

### GET /api/vacation/requests/:id

Get a specific vacation request by ID.

**Auth Required:** Yes (Employee - own requests only, Admin - any request)

**Request:**
```http
GET /api/vacation/requests/660e8400-e29b-41d4-a716-446655440001 HTTP/1.1
Host: localhost:3000
Authorization: Bearer <token>
```

**Response (200 OK):**
```json
{
  "id": "660e8400-e29b-41d4-a716-446655440001",
  "userId": "550e8400-e29b-41d4-a716-446655440000",
  "userName": "John Doe",
  "startDate": "2024-01-15",
  "endDate": "2024-01-19",
  "totalDays": 5,
  "reason": "Family vacation",
  "status": "pending",
  "createdAt": "2024-01-10T14:30:00Z",
  "updatedAt": "2024-01-10T14:30:00Z"
}
```

**Errors:**

| Code | Status | Condition |
|------|--------|-----------|
| `REQUEST_NOT_FOUND` | 404 | Request doesn't exist |
| `FORBIDDEN` | 403 | Employee accessing another's request |

**Implementation File:** `internal/handler/vacation.go`

---

### DELETE /api/vacation/requests/:id

Cancel a pending vacation request.

**Auth Required:** Yes (own requests only, also for admins)

**Request:**
```http
DELETE /api/vacation/requests/660e8400-e29b-41d4-a716-446655440001 HTTP/1.1
Host: localhost:3000
Authorization: Bearer <token>
```

**Response (200 OK):**
```json
{
  "message": "Vacation request cancelled successfully"
}
```

**Business Rules:**
- Only `pending` requests can be cancelled; cancelling deletes the request
- Only the request owner can cancel. Admins reject other people's requests instead

**Errors:**

| Code | Status | Condition |
|------|--------|-----------|
| `REQUEST_NOT_FOUND` | 404 | Request doesn't exist |
| `CANNOT_CANCEL_APPROVED` | 409 | Request already approved |
| `CANNOT_CANCEL_REJECTED` | 409 | Request already rejected |
| `FORBIDDEN` | 403 | Not the request owner |

**Implementation File:** `internal/handler/vacation.go`

---

### GET /api/vacation/team

Get team vacation calendar (approved requests visible to all employees).

**Auth Required:** Yes (Employee or Admin)

**Query Parameters:**

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `month` | number | No | Month (1-12), default: current |
| `year` | number | No | Year, default: current |

**Request:**
```http
GET /api/vacation/team?month=1&year=2024 HTTP/1.1
Host: localhost:3000
Authorization: Bearer <token>
```

**Response (200 OK):**
```json
{
  "vacations": [
    {
      "id": "660e8400-e29b-41d4-a716-446655440001",
      "userId": "550e8400-e29b-41d4-a716-446655440000",
      "userName": "John Doe",
      "startDate": "2024-01-15",
      "endDate": "2024-01-19",
      "totalDays": 5
    },
    {
      "id": "660e8400-e29b-41d4-a716-446655440002",
      "userId": "550e8400-e29b-41d4-a716-446655440003",
      "userName": "Jane Smith",
      "startDate": "2024-01-22",
      "endDate": "2024-01-26",
      "totalDays": 5
    }
  ],
  "month": 1,
  "year": 2024
}
```

**Note:** Only `approved` vacations are returned. Sensitive fields (`reason`, reviewer info) are excluded.

**Implementation File:** `internal/handler/vacation.go`

---

## Admin Endpoints

> Require `Authorization: Bearer <token>` with `admin` role

### GET /api/admin/users

List all users with pagination and filtering.

**Auth Required:** Yes (Admin only)

**Query Parameters:**

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `page` | number | No | Page number (default: 1) |
| `limit` | number | No | Items per page (default: 20, max: 100) |
| `role` | string | No | Filter by role: `admin`, `employee` |
| `search` | string | No | Search by name or email |

**Request:**
```http
GET /api/admin/users?page=1&limit=20&role=employee HTTP/1.1
Host: localhost:3000
Authorization: Bearer <token>
```

**Response (200 OK):**
```json
{
  "users": [
    {
      "id": "550e8400-e29b-41d4-a716-446655440000",
      "email": "john@company.com",
      "name": "John Doe",
      "role": "employee",
      "vacationBalance": 25,
      "startDate": "2023-01-15",
      "createdAt": "2023-01-15T10:00:00Z"
    }
  ],
  "pagination": {
    "page": 1,
    "limit": 20,
    "total": 45,
    "totalPages": 3
  },
  "totalBalance": 812
}
```

`pagination.total` and `totalBalance` (the sum of `vacationBalance`) cover all matching users, not only this page. A `page` after the last one returns an empty list.

**Implementation File:** `internal/handler/admin.go`

---

### POST /api/admin/users

Create a new user (employee or admin).

**Auth Required:** Yes (Admin only)

**Request:**
```http
POST /api/admin/users HTTP/1.1
Host: localhost:3000
Authorization: Bearer <token>
Content-Type: application/json

{
  "email": "newuser@company.com",
  "password": "temporaryPassword123",
  "name": "New User",
  "role": "employee",
  "vacationBalance": 25,
  "startDate": "2024-01-15"
}
```

**Request Schema:**

| Field | Type | Required | Validation |
|-------|------|----------|------------|
| `email` | string | Yes | Valid email that browsers accept in the login form, so without quotes or letters outside ASCII; unique |
| `password` | string | Yes | Min 8 characters, max 72 bytes, no line breaks |
| `name` | string | Yes | Min 1, max 100 chars |
| `role` | string | Yes | `admin` or `employee` |
| `vacationBalance` | number | No | Whole number, 0-365. Default: the `defaultVacationDays` setting |
| `startDate` | string | No | YYYY-MM-DD |

**Response (201 Created):**
```json
{
  "id": "880e8400-e29b-41d4-a716-446655440004",
  "email": "newuser@company.com",
  "name": "New User",
  "role": "employee",
  "vacationBalance": 25,
  "startDate": "2024-01-15",
  "createdAt": "2024-01-10T15:00:00Z"
}
```

**Errors:**

| Code | Status | Condition |
|------|--------|-----------|
| `ALREADY_EXISTS` | 409 | Email already registered |
| `VALIDATION_ERROR` | 400 | Invalid field values |

**Implementation File:** `internal/handler/admin.go`

---

### GET /api/admin/users/:id

Get a specific user's details.

**Auth Required:** Yes (Admin only)

**Request:**
```http
GET /api/admin/users/550e8400-e29b-41d4-a716-446655440000 HTTP/1.1
Host: localhost:3000
Authorization: Bearer <token>
```

**Response (200 OK):**
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "email": "john@company.com",
  "name": "John Doe",
  "role": "employee",
  "vacationBalance": 25,
  "startDate": "2023-01-15",
  "emailPreferences": {
    "vacationUpdates": true,
    "weeklyDigest": false,
    "teamNotifications": true
  },
  "createdAt": "2023-01-15T10:00:00Z",
  "updatedAt": "2024-01-10T14:00:00Z"
}
```

**Errors:**

| Code | Status | Condition |
|------|--------|-----------|
| `USER_NOT_FOUND` | 404 | User doesn't exist |

**Implementation File:** `internal/handler/admin.go`

---

### PUT /api/admin/users/:id

Update a user's information.

**Auth Required:** Yes (Admin only)

**Request:**
```http
PUT /api/admin/users/550e8400-e29b-41d4-a716-446655440000 HTTP/1.1
Host: localhost:3000
Authorization: Bearer <token>
Content-Type: application/json

{
  "name": "John Updated",
  "role": "admin",
  "vacationBalance": 30
}
```

**Request Schema (all fields optional):** Send only what should change. Everything else could take back what another admin has changed in the meantime.

| Field | Type | Validation |
|-------|------|------------|
| `email` | string | As in [POST /api/admin/users](#post-apiadminusers) |
| `name` | string | Min 1, max 100 chars |
| `role` | string | `admin` or `employee` |
| `vacationBalance` | number | Whole number, 0-365. Leave it out unless it should change |
| `expectedBalance` | number | Only together with `vacationBalance`; see [PUT /api/admin/users/:id/balance](#put-apiadminusersidbalance) |
| `startDate` | string | YYYY-MM-DD, or empty to remove the date |

**Response (200 OK):**
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "email": "john@company.com",
  "name": "John Updated",
  "role": "admin",
  "vacationBalance": 30,
  "startDate": "2023-01-15",
  "updatedAt": "2024-01-10T16:00:00Z"
}
```

**Business Rules:**
- Cannot demote the last admin
- Cannot modify own role (prevents lockout)

**Errors:**

| Code | Status | Condition |
|------|--------|-----------|
| `USER_NOT_FOUND` | 404 | User doesn't exist |
| `ALREADY_EXISTS` | 409 | New email already taken |
| `BALANCE_CHANGED` | 409 | The balance is not `expectedBalance` (nothing is saved) |
| `FORBIDDEN` | 403 | Would leave no admins, or changes the caller's own role |

**Implementation File:** `internal/handler/admin.go`

---

### DELETE /api/admin/users/:id

Delete a user account.

**Auth Required:** Yes (Admin only)

**Request:**
```http
DELETE /api/admin/users/550e8400-e29b-41d4-a716-446655440000 HTTP/1.1
Host: localhost:3000
Authorization: Bearer <token>
```

**Response (200 OK):**
```json
{
  "message": "User deleted successfully"
}
```

**Business Rules:**
- Cannot delete yourself
- Cannot delete the last admin
- Deleting a user deletes their vacation requests (CASCADE)

**Errors:**

| Code | Status | Condition |
|------|--------|-----------|
| `USER_NOT_FOUND` | 404 | User doesn't exist |
| `FORBIDDEN` | 403 | Own account, or would leave no admins |

**Implementation File:** `internal/handler/admin.go`

---

### PUT /api/admin/users/:id/password

Give another user a new password, for example because they forgot theirs. This ends all of their sessions. They get an email with the password if email is configured.

**Auth Required:** Yes (Admin only)

**Request:**
```http
PUT /api/admin/users/550e8400-e29b-41d4-a716-446655440000/password HTTP/1.1
Host: localhost:3000
Authorization: Bearer <token>
Content-Type: application/json

{
  "password": "temporaryPassword123"
}
```

**Request Schema:**

| Field | Type | Required | Validation |
|-------|------|----------|------------|
| `password` | string | Yes | Min 8 characters, max 72 bytes, no line breaks |

**Response (200 OK):**
```json
{
  "message": "Password changed successfully"
}
```

**Errors:**

| Code | Status | Condition |
|------|--------|-----------|
| `USER_NOT_FOUND` | 404 | User doesn't exist |
| `VALIDATION_ERROR` | 400 | Password too short/long |
| `FORBIDDEN` | 403 | Own account: use [PUT /api/auth/password](#put-apiauthpassword) |
| `PASSWORD_CHANGED` | 409 | Somebody else changed it at the same time (nothing is saved, no email is sent) |

**Implementation File:** `internal/handler/admin.go`

---

### PUT /api/admin/users/:id/balance

Set a user's remaining vacation days (admin correction).

**Auth Required:** Yes (Admin only)

**Request:**
```http
PUT /api/admin/users/550e8400-e29b-41d4-a716-446655440000/balance HTTP/1.1
Host: localhost:3000
Authorization: Bearer <token>
Content-Type: application/json

{
  "vacationBalance": 18,
  "expectedBalance": 15
}
```

**Request Schema:**

| Field | Type | Required | Validation |
|-------|------|----------|------------|
| `vacationBalance` | number | Yes | Whole number, 0-365 |
| `expectedBalance` | number | No | The balance the new one is based on |

**Business Rules:**
- The balance is set to an absolute value, which takes back every approval since the caller read it. Send the balance that was read as `expectedBalance` to have the update refused if the current balance is a different one. Without it the balance is replaced whatever it is

**Response (200 OK):** the updated user, as in `GET /api/admin/users/:id`

**Errors:**

| Code | Status | Condition |
|------|--------|-----------|
| `USER_NOT_FOUND` | 404 | User doesn't exist |
| `VALIDATION_ERROR` | 400 | Missing or out-of-range balance |
| `BALANCE_CHANGED` | 409 | The balance is not `expectedBalance` (`details`: `current`) |

**Implementation File:** `internal/handler/admin.go`

---

### POST /api/admin/users/reset-balances

Set every employee's balance to the `defaultVacationDays` setting.

**Auth Required:** Yes (Admin only)

**Request:**
```json
{
  "expectedDefault": 25
}
```

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `expectedDefault` | number | Yes | The `defaultVacationDays` the admin has seen |

**Response (200 OK):**
```json
{
  "success": true,
  "usersUpdated": 12,
  "newBalance": 25,
  "message": "Reset vacation balance to 25 days for 12 employees"
}
```

**Business Rules:**
- The balance is overwritten, not topped up: unused days do not carry over
- Vacations approved before the reset but taken after it are **not** deducted again
- Admins keep their balance
- Only this endpoint resets balances. The `vacationResetMonth` setting does not trigger it
- A reset cannot be undone, so it is refused if the setting is not the number the admin has seen

**Error Responses:**

| Code | HTTP Status | Condition |
|------|-------------|-----------|
| `DEFAULT_CHANGED` | 409 | `defaultVacationDays` is not `expectedDefault` (`details`: `current`) |

**Implementation File:** `internal/handler/admin.go`

---

### GET /api/admin/vacation/pending

Get all pending vacation requests for review.

**Auth Required:** Yes (Admin only)

**Request:**
```http
GET /api/admin/vacation/pending HTTP/1.1
Host: localhost:3000
Authorization: Bearer <token>
```

**Response (200 OK):**
```json
{
  "requests": [
    {
      "id": "660e8400-e29b-41d4-a716-446655440001",
      "userId": "550e8400-e29b-41d4-a716-446655440000",
      "userName": "John Doe",
      "userEmail": "john@company.com",
      "startDate": "2024-01-15",
      "endDate": "2024-01-19",
      "totalDays": 5,
      "reason": "Family vacation",
      "status": "pending",
      "createdAt": "2024-01-10T14:30:00Z"
    }
  ],
  "total": 1
}
```

**Implementation File:** `internal/handler/admin.go`

---

### PUT /api/admin/vacation/:id/review

Approve or reject a pending vacation request.

**Auth Required:** Yes (Admin only)

**Request:**
```http
PUT /api/admin/vacation/660e8400-e29b-41d4-a716-446655440001/review HTTP/1.1
Host: localhost:3000
Authorization: Bearer <token>
Content-Type: application/json

{
  "status": "rejected",
  "reason": "Insufficient coverage during that period"
}
```

**Request Schema:**

| Field | Type | Required | Validation |
|-------|------|----------|------------|
| `status` | string | Yes | `approved` or `rejected` |
| `reason` | string | No | Rejection reason (shown to user), max 200 chars. Ignored on approval |

**Response (200 OK):** the reviewed request, as in `GET /api/vacation/requests/:id`
```json
{
  "id": "660e8400-e29b-41d4-a716-446655440001",
  "status": "rejected",
  "rejectionReason": "Insufficient coverage during that period",
  "reviewedBy": "770e8400-e29b-41d4-a716-446655440002",
  "reviewedAt": "2024-01-11T09:00:00Z"
}
```

**Side Effects:**
- On approval, the user's `vacationBalance` is decremented by `totalDays` in the same transaction
- Email notification sent to user (if enabled)

**Errors:**

| Code | Status | Condition |
|------|--------|-----------|
| `REQUEST_NOT_FOUND` | 404 | Request doesn't exist (the user may have cancelled it) |
| `REQUEST_ALREADY_PROCESSED` | 409 | Not in pending status |
| `OVERLAPPING_REQUEST` | 409 | Approval of days that are already part of another approved vacation of the user |
| `INSUFFICIENT_BALANCE` | 422 | Approval would exceed the user's current balance |

**Implementation File:** `internal/handler/admin.go`

---

### GET /api/admin/settings

Get application settings.

**Auth Required:** Yes (Admin only)

**Request:**
```http
GET /api/admin/settings HTTP/1.1
Host: localhost:3000
Authorization: Bearer <token>
```

**Response (200 OK):**
```json
{
  "id": "settings",
  "weekendPolicy": {
    "excludeWeekends": true,
    "excludedDays": [0, 6]
  },
  "newsletter": {
    "enabled": true,
    "frequency": "monthly",
    "dayOfMonth": 1
  },
  "defaultVacationDays": 25,
  "vacationResetMonth": 1,
  "updatedAt": "2024-01-01T00:00:00Z"
}
```

**Implementation File:** `internal/handler/admin.go`

---

### PUT /api/admin/settings

Update application settings.

**Auth Required:** Yes (Admin only)

**Request:**
```http
PUT /api/admin/settings HTTP/1.1
Host: localhost:3000
Authorization: Bearer <token>
Content-Type: application/json

{
  "weekendPolicy": {
    "excludeWeekends": true,
    "excludedDays": [0, 6]
  },
  "newsletter": {
    "enabled": true,
    "frequency": "monthly",
    "dayOfMonth": 1
  },
  "defaultVacationDays": 25,
  "vacationResetMonth": 1
}
```

**Request Schema (all fields optional):** Send only what should change, as for [PUT /api/admin/users/:id](#put-apiadminusersid).

| Field | Type | Description |
|-------|------|-------------|
| `weekendPolicy.excludeWeekends` | boolean | Exclude weekends from day count |
| `weekendPolicy.excludedDays` | number[] | Up to 6 different days to exclude (0=Sun, 6=Sat) |
| `newsletter.enabled` | boolean | Enable newsletter feature |
| `newsletter.frequency` | string | `weekly` or `monthly` |
| `newsletter.dayOfMonth` | number | Day to send (1-28) |
| `defaultVacationDays` | number | Default balance for new users |
| `vacationResetMonth` | number | Month (1-12) in which an admin wants to reset the balances. Only a note: nothing happens by itself |

**Response (200 OK):**
```json
{
  "id": "settings",
  "weekendPolicy": {
    "excludeWeekends": true,
    "excludedDays": [0, 6]
  },
  "newsletter": {
    "enabled": true,
    "frequency": "monthly",
    "dayOfMonth": 1
  },
  "defaultVacationDays": 25,
  "vacationResetMonth": 1,
  "updatedAt": "2024-01-10T16:30:00Z"
}
```

**Implementation File:** `internal/handler/admin.go`

---

### GET /api/admin/newsletter/preview

Today's newsletter as the requesting admin would get it, and who is subscribed to it. Sends nothing.

**Auth Required:** Yes (Admin only)

**Response (200 OK):**
```json
{
  "frequency": "monthly",
  "subject": "VacayTracker Monthly Summary",
  "htmlBody": "<!DOCTYPE html>...",
  "textBody": "VacayTracker Monthly Summary - December 2026...",
  "recipients": ["anna@example.com"],
  "recipientCount": 1
}
```

The newsletter contains the numbers of the requests from the previous month (or week, if `frequency` is `weekly`), the approved vacations from today until the end of next month, and the reader's own balance. Admins also get a list of the employees with 5 days or fewer left.

**Implementation File:** `internal/handler/admin.go`

---

### POST /api/admin/newsletter/send

Send the newsletter now to everyone with the `weeklyDigest` email preference, whether or not its schedule is enabled. The schedule does not send another one on the same day.

**Auth Required:** Yes (Admin only)

**Request:**
```json
{
  "expectedFrequency": "monthly"
}
```

`expectedFrequency` (`weekly` or `monthly`) is the frequency that the admin has seen, in the settings or in the preview. It decides what the newsletter is about.

**Response (200 OK):**
```json
{
  "success": true,
  "recipientCount": 45,
  "message": "The newsletter is on its way to 45 recipients"
}
```

The emails are sent in the background, so the response does not tell whether they arrive. Without subscribers nothing is sent and `recipientCount` is 0.

**Errors:**

| Code | Status | Condition |
|------|--------|-----------|
| `VALIDATION_ERROR` | 400 | `expectedFrequency` is missing or unknown |
| `FREQUENCY_CHANGED` | 409 | The saved frequency is not `expectedFrequency` (`details`: `current`) |
| `EMAIL_NOT_CONFIGURED` | 422 | `RESEND_API_KEY` or `EMAIL_FROM_ADDRESS` is missing |

**Implementation File:** `internal/handler/admin.go`

---

### POST /api/admin/email/preview

An email as the requesting admin would get it, with made-up data (the newsletter with today's). Sends nothing.

**Auth Required:** Yes (Admin only)

**Request:**
```json
{
  "template": "request_approved"
}
```

`template` is one of `welcome`, `password_reset`, `request_submitted`, `request_approved`, `request_rejected`, `admin_notification` and `newsletter`.

**Response (200 OK):**
```json
{
  "template": "request_approved",
  "subject": "Vacation Request Approved!",
  "htmlBody": "<!DOCTYPE html>...",
  "textBody": "Great news, Captain!..."
}
```

**Implementation File:** `internal/handler/admin.go`

---

### POST /api/admin/email/test

Send the email of the preview to the requesting admin, and to nobody else. Unlike other emails it is sent right away, so the response tells whether Resend accepted it.

**Auth Required:** Yes (Admin only)

**Request:** as for the preview

**Response (200 OK):**
```json
{
  "success": true,
  "template": "request_approved",
  "sentTo": "admin@example.com",
  "message": "Test email sent to admin@example.com"
}
```

**Errors:**

| Code | Status | Condition |
|------|--------|-----------|
| `EMAIL_NOT_CONFIGURED` | 422 | `RESEND_API_KEY` or `EMAIL_FROM_ADDRESS` is missing |
| `EMAIL_FAILED` | 502 | Resend refused the email (the message says why) or could not be reached |

**Implementation File:** `internal/handler/admin.go`

---

## Error Code Reference

### Authentication Errors (4xx)

| Code | HTTP Status | Message |
|------|-------------|---------|
| `AUTH_TOKEN_MISSING` | 401 | Authorization token is required |
| `AUTH_TOKEN_INVALID` | 401 | Invalid or malformed token |
| `AUTH_TOKEN_EXPIRED` | 401 | Token has expired |
| `INVALID_CREDENTIALS` | 401 | Invalid email or password |
| `FORBIDDEN` | 403 | Depends on the operation |
| `ADMIN_REQUIRED` | 403 | Admin privileges required |

### Validation Errors (400)

| Code | HTTP Status | Message |
|------|-------------|---------|
| `VALIDATION_ERROR` | 400 | Depends on the field |
| `INVALID_DATE_RANGE` | 400 | End date cannot be before the start date |
| `DATE_IN_PAST` | 400 | Start date cannot be in the past |

### Resource Errors (404)

| Code | HTTP Status | Message |
|------|-------------|---------|
| `USER_NOT_FOUND` | 404 | User not found |
| `REQUEST_NOT_FOUND` | 404 | Vacation request not found |

### Conflict Errors (409)

| Code | HTTP Status | Message |
|------|-------------|---------|
| `ALREADY_EXISTS` | 409 | Duplicate resource, e.g. a registered email |
| `BALANCE_CHANGED` | 409 | The balance has changed to `current` in the meantime (`details`: `current`) |
| `DEFAULT_CHANGED` | 409 | The default has changed to `current` days in the meantime (`details`: `current`) |
| `FREQUENCY_CHANGED` | 409 | The newsletter has been changed to a `current` one in the meantime (`details`: `current`) |
| `PASSWORD_CHANGED` | 409 | The password was changed by somebody else at the same time |
| `OVERLAPPING_REQUEST` | 409 | Request overlaps with an existing vacation |
| `REQUEST_ALREADY_PROCESSED` | 409 | This request has already been processed |
| `CANNOT_CANCEL_APPROVED` | 409 | Approved requests cannot be cancelled |
| `CANNOT_CANCEL_REJECTED` | 409 | Rejected requests cannot be cancelled |

### Business Rule Errors (422)

| Code | HTTP Status | Message |
|------|-------------|---------|
| `INSUFFICIENT_BALANCE` | 422 | Insufficient vacation balance (`details`: `requested`, `available`) |
| `WRONG_PASSWORD` | 422 | Current password is incorrect |
| `EMAIL_NOT_CONFIGURED` | 422 | Email is not configured on the server |

### Rate Limiting Errors (429)

| Code | HTTP Status | Message |
|------|-------------|---------|
| `RATE_LIMIT_EXCEEDED` | 429 | Too many requests |

### Server Errors (5xx)

| Code | HTTP Status | Message |
|------|-------------|---------|
| `INTERNAL_ERROR` | 500 | An internal error occurred (the cause is only logged) |
| `EMAIL_FAILED` | 502 | Why Resend did not take a test email |

---

## Go Implementation Reference

### Handler Pattern

```go
// internal/handler/vacation.go
func (h *VacationHandler) Cancel(c *gin.Context) {
    err := h.vacationService.Cancel(c.Request.Context(), c.Param("id"), middleware.GetUserID(c))
    if err != nil {
        respondError(c, err)
        return
    }

    c.JSON(http.StatusOK, dto.MessageResponse{Message: "Vacation request cancelled successfully"})
}
```

### Error Handling Pattern

Services return `*dto.AppError` for broken business rules and pass every other error on
unchanged. `respondError` (`internal/handler/respond.go`) sends an `AppError` with its own status
and code; it logs anything else and answers `500 INTERNAL_ERROR`.

```go
// internal/dto/errors.go
func ErrRequestNotFoundError() *AppError {
    return NewAppError(ErrRequestNotFound, "Vacation request not found", http.StatusNotFound)
}
```

### Route Registration

All routes are in `internal/server/router.go`. Everything except `/health` and the login belongs to
the group that requires a signed-in user; a test fails for any other route that answers without a
token.

---

## Frontend API Client Reference

### TypeScript API Module

```typescript
// src/lib/api/client.ts
const API_BASE = '/api';

async function request<T>(
  endpoint: string,
  options: RequestInit = {}
): Promise<T> {
  const token = getAuthToken();

  const response = await fetch(`${API_BASE}${endpoint}`, {
    ...options,
    headers: {
      'Content-Type': 'application/json',
      ...(token && { Authorization: `Bearer ${token}` }),
      ...options.headers,
    },
  });

  if (!response.ok) {
    const error = await response.json();
    throw new ApiError(error.code, error.message, response.status);
  }

  return response.json();
}

// Vacation API
export const vacationApi = {
  create: (data: CreateVacationRequest) =>
    request<VacationRequest>('/vacation/request', {
      method: 'POST',
      body: JSON.stringify(data),
    }),

  list: (params?: { status?: string; year?: number }) =>
    request<VacationListResponse>(`/vacation/requests?${new URLSearchParams(params)}`),

  cancel: (id: string) =>
    request<void>(`/vacation/requests/${id}`, { method: 'DELETE' }),

  team: (month: number, year: number) =>
    request<TeamVacationResponse>(`/vacation/team?month=${month}&year=${year}`),
};
```

---

## Related Documents

- [00-architecture-overview.md](./00-architecture-overview.md) - System architecture
- [01-database-schema.md](./01-database-schema.md) - Database design
