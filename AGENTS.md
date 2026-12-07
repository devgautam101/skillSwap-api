# AGENTS.md — SkillSwap Go Backend API Master Engineering Guide

You are building the **SkillSwap Backend API** in Go. Follow this specification strictly and develop **feature-by-feature** in the exact order defined in Section 6. Do not move to the next feature until the current feature compiles (`go build ./...`), passes `go vet ./...`, and satisfies its verification checklist.

---

## 1. Tech Stack & Non-Negotiable Rules

| Component | Package / Tool | Strict Rule |
| :--- | :--- | :--- |
| **Language** | Go 1.23+ | Idiomatic Go, `context.Context` propagated everywhere |
| **Web Framework** | Fiber v3 (`github.com/gofiber/fiber/v3`) | **CRITICAL:** Handlers MUST use `fiber.Ctx` (interface, NOT `*fiber.Ctx`), `c.Bind().Body(&dto)`, `c.Bind().Query(&dto)`, `c.Params("id")`, `c.FormFile("file")`, `c.MultipartForm()`. Never use Fiber v2 APIs (`BodyParser`, `QueryParser`). |
| **Database** | PostgreSQL 14+ (`github.com/jackc/pgx/v5/pgxpool`) | Use existing schema in `db/migrations/` (users, profiles, email_otps, refresh_tokens, skill_categories, skills, user_offered_skills, user_wanted_skills, posts, post_images, post_likes, skill_requests, wallets, credit_transactions, ratings, admin_audit_logs) |
| **SQL Layer** | `sqlc` (`internal/db/sqlc`) | **Zero raw SQL** in handlers or services. Add queries to `db/queries/*.sql` and run `pnpm sqlc:gen` (`sqlc generate`). Never manually edit generated files. |
| **Migrations** | Goose v3 (`github.com/pressly/goose/v3`) | Embedded via `db/embed.go` and auto-executed on startup via `stdlib.OpenDBFromPool(pool)` |
| **Password Hash** | **Argon2id** (`golang.org/x/crypto/argon2`) | **MUST use Argon2id** (PHC string format). Do NOT use bcrypt or SHA-256 for passwords. |
| **Auth Tokens** | `github.com/golang-jwt/jwt/v5` + Opaque Refresh Tokens | Short-lived JWT Access Token (15m) + Rotating Refresh Token (SHA-256 hashed in DB) with family reuse detection |
| **Email Service** | Resend (`github.com/resend/resend-go/v2`) | All OTPs (verify email, forgot password) & cron warning emails sent via Resend |
| **Object Storage** | Self-Hosted MinIO S3 (`github.com/minio/minio-go/v7`) | Upload, Fetch (URL + optional proxy/presigned), Replace, and Delete for user avatars & post images |
| **Validation** | `github.com/go-playground/validator/v10` | Every request body and query DTO MUST be validated with field-level error reporting |
| **Scheduler** | `github.com/robfig/cron/v3` | Runs nightly at `0 2 * * *` in `Asia/Kathmandu` timezone |

---

## 2. Layered Architecture (Handler → Service → Repository)

### 2.1 Request Flow & Strict Boundaries
```text
HTTP Request
  └── Middleware (CORS, RateLimit, RequireAuth, RequireAdmin)
        └── Handler (Parse DTO, Validate via validator/v10, Call Service, Return ApiResponse)
              └── Service (Business Logic, Algorithms, Argon2, JWT, OTP, Resend, MinIO Orchestration)
                    └── Repository (Interface over sqlc.Queries + ExecTx, PG Error Translation)
                          └── PostgreSQL (pgxpool + Stored Functions & Triggers)
```

### 2.2 Interface Contract Rule
Every Repository, Service, Mailer, and Storage client MUST define a Go `interface` and a concrete unexported struct returned by a constructor:
```go
type AuthRepository interface { ... }
type authRepository struct { store *db.Store }
func NewAuthRepository(store *db.Store) AuthRepository { return &authRepository{store: store} }
```
- **Handlers** depend ONLY on Service interfaces + `validator` + `response`. Never import `sqlc`, `pgx`, `minio`, or `resend` in handlers.
- **Services** depend ONLY on Repository interfaces + `Mailer` + `ObjectStorage` + `security` utilities. Never import `fiber` in services.
- **Repositories** depend ONLY on `*db.Store` (`sqlc.Queries` + `ExecTx`) and `domain/errors.go`. Never hash passwords, call MinIO, or send emails inside repositories.

### 2.3 Folder Structure
```text
skillswap-api/
├── AGENTS.md
├── .env / .env.example
├── package.json
├── sqlc.yaml
├── cmd/api/main.go
├── db/
│   ├── embed.go
│   ├── migrations/
│   │   ├── 00001_init_schema.sql
│   │   └── 00002_admin_dashboard.sql
│   └── queries/
│       ├── auth.sql
│       ├── profile_skills.sql
│       ├── posts_feed.sql
│       ├── requests_ratings.sql
│       ├── admin.sql
│       └── extra.sql
└── internal/
    ├── config/config.go
    ├── db/
    │   ├── db.go
    │   └── sqlc/               # auto-generated
    ├── domain/errors.go
    ├── dto/                    # request & response structs with `validate:"..."` tags
    │   ├── auth_dto.go
    │   ├── profile_dto.go
    │   ├── skill_dto.go
    │   ├── post_dto.go
    │   ├── feed_dto.go
    │   ├── request_dto.go
    │   ├── rating_dto.go
    │   └── admin_dto.go
    ├── pkg/
    │   ├── response/api_response.go
    │   ├── validator/validator.go
    │   ├── security/
    │   │   ├── argon2.go
    │   │   ├── jwt.go
    │   │   └── otp.go
    │   ├── mailer/
    │   │   ├── mailer.go
    │   │   ├── resend.go
    │   │   └── templates.go
    │   └── storage/
    │       ├── storage.go
    │       └── minio.go
    ├── middleware/
    │   ├── auth.go
    │   ├── admin.go
    │   ├── cors.go
    │   ├── ratelimit.go
    │   └── error_handler.go
    ├── repository/
    │   ├── auth_repo.go
    │   ├── profile_repo.go
    │   ├── skill_repo.go
    │   ├── post_repo.go
    │   ├── feed_repo.go
    │   ├── request_repo.go
    │   ├── rating_repo.go
    │   └── admin_repo.go
    ├── service/
    │   ├── auth_service.go
    │   ├── profile_service.go
    │   ├── skill_service.go
    │   ├── post_service.go
    │   ├── feed_service.go
    │   ├── request_service.go
    │   ├── rating_service.go
    │   └── admin_service.go
    ├── handler/
    │   ├── router.go
    │   ├── health_handler.go
    │   ├── auth_handler.go
    │   ├── profile_handler.go
    │   ├── skill_handler.go
    │   ├── post_handler.go
    │   ├── feed_handler.go
    │   ├── request_handler.go
    │   ├── rating_handler.go
    │   └── admin_handler.go
    └── cron/scheduler.go
```

---

## 3. Global Contracts: `.env`, `ApiResponse`, Validation & Error Mapping

### 3.1 Required Environment Variables (`.env`)
```env
APP_ENV=development
PORT=7080
DEBUG=true
ALLOWED_ORIGINS=http://localhost:3000,http://localhost:8081

# Database & Goose
DB_URL=postgres://user:pass@localhost:5432/skilldbtest?sslmode=disable
GOOSE_DRIVER=postgres
GOOSE_DBSTRING=postgres://user:pass@localhost:5432/skilldbtest?sslmode=disable
GOOSE_MIGRATION_DIR=./db/migrations
GOOSE_TABLE=goose_db_version

# JWT, Refresh Token & OTP
JWT_ACCESS_SECRET=change-this-to-at-least-32-random-characters
JWT_ACCESS_TTL=15m
JWT_ISSUER=skillswap-api
REFRESH_TOKEN_TTL=720h
OTP_PEPPER=change-this-to-at-least-32-random-characters
OTP_TTL=10m

# Resend Email
RESEND_API_KEY=re_xxxxxxxxxxxxx
RESEND_FROM_EMAIL=SkillSwap <no-reply@yourdomain.com>

# MinIO Self-Hosted S3
MINIO_ENDPOINT=localhost:9000
MINIO_ACCESS_KEY=minioadmin
MINIO_SECRET_KEY=minioadmin
MINIO_USE_SSL=false
MINIO_BUCKET=skillswap
MINIO_PUBLIC_BASE_URL=http://localhost:9000/skillswap
MAX_IMAGE_SIZE_BYTES=5242880

# Cron
CRON_TIMEZONE=Asia/Kathmandu
CRON_NIGHTLY_SCHEDULE=0 2 * * *
```

### 3.2 Uniform `ApiResponse` Contract (`internal/pkg/response/api_response.go`)
**Every single API endpoint** MUST respond using this exact JSON structure:

```go
type ApiResponse struct {
	Success   bool        `json:"success"`
	Message   string      `json:"message,omitempty"`
	Data      any         `json:"data,omitempty"`
	Meta      *Meta       `json:"meta,omitempty"`
	Error     *ApiError   `json:"error,omitempty"`
	Timestamp time.Time   `json:"timestamp"`
}

type Meta struct {
	Limit      int    `json:"limit,omitempty"`
	Offset     int    `json:"offset,omitempty"`
	NextCursor string `json:"next_cursor,omitempty"`
	HasMore    bool   `json:"has_more,omitempty"`
}

type ApiError struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"` // populated by validator/v10
}
```
Provide helper functions: `OK(c, msg, data)`, `OKWithMeta(c, msg, data, meta)`, `Created(c, msg, data)`, `Fail(c, status, code, msg, fields)`.

### 3.3 Validator Setup (`internal/pkg/validator/validator.go`)
- Wrap `github.com/go-playground/validator/v10`.
- Register `RegisterTagNameFunc` to use the struct's `json` tag name in error responses (so errors report `"full_name"` instead of `"FullName"`).
- Register custom validation tags:
  - `username`: regex `^[a-z0-9_]{3,30}$` (matches DB `CHECK` constraint).
  - `strong_password`: min 8 chars, max 72 chars, at least 1 uppercase, 1 lowercase, 1 digit.
  - `otp_code`: exact 6 numeric digits (`^[0-9]{6}$`).
  - `skill_level`: one of `beginner`, `intermediate`, `advanced`, `expert`.
  - `post_type`: one of `offer`, `request`.
  - `account_status`: one of `active`, `suspended`, `pending_deletion`.
  - `user_role`: one of `user`, `admin`.
- Return a `ValidationError` containing `map[string]string` (e.g., `{"email": "must be a valid email address", "username": "must be 3-30 lowercase letters, numbers, or underscores"}`) mapped to HTTP `422 Unprocessable Entity` (`code: "VALIDATION_ERROR"`).

### 3.4 PostgreSQL & Domain Error Translation (`internal/domain/errors.go`)
Map all `pgconn.PgError` and `pgx.ErrNoRows` centrally in repositories and global Fiber `ErrorHandler`:
- `pgx.ErrNoRows` → `404 NOT_FOUND`
- PG `23505` unique violation:
  - `users_email_key` → `409 EMAIL_ALREADY_EXISTS`
  - `users_username_key` → `409 USERNAME_ALREADY_EXISTS`
  - `uq_req_live` → `409 LIVE_REQUEST_ALREADY_EXISTS`
  - `ratings_request_id_rater_id_key` → `409 ALREADY_RATED`
- PG `23503` FK violation → `400 INVALID_REFERENCE`
- PG `22P02` invalid UUID/enum → `400 INVALID_INPUT`
- PG `P0001` (`RAISE EXCEPTION` messages from DB functions/triggers):
  - `INSUFFICIENT_CREDITS` → `402 INSUFFICIENT_CREDITS`
  - `REQUEST_NOT_FOUND` / `USER_NOT_FOUND` → `404`
  - `REQUEST_NOT_OPEN` / `REQUEST_NOT_MATCHED` / `REQUEST_NOT_CANCELLABLE` → `409`
  - `CANNOT_ACCEPT_OWN_REQUEST` / `REQUEST_NOT_COMPLETED` / `CANNOT_DELETE_SELF` / `DELTA_CANNOT_BE_ZERO` / `USER_NOT_FOUND_OR_INSUFFICIENT_BALANCE` → `400`
  - `PROVIDER_DOES_NOT_OFFER_SKILL` / `PROVIDER_NOT_ELIGIBLE` / `RATER_NOT_PART_OF_REQUEST` / `UNAUTHORIZED_ADMIN` → `403`

---

## 4. Utilities Specification

### 4.1 Argon2id Password Hashing (`internal/pkg/security/argon2.go`)
- Parameters (OWASP recommended): `Memory: 64 * 1024` (64 MiB), `Iterations: 3`, `Parallelism: 2`, `SaltLength: 16`, `KeyLength: 32`.
- Output PHC encoded string stored in `users.password_hash`:
  `$argon2id$v=19$m=65536,t=3,p=2$<base64_salt>$<base64_hash>`
- `VerifyPassword(plain, encodedHash string) (bool, error)`:
  - Parse PHC segments (`m`, `t`, `p`, salt, hash).
  - Recompute `argon2.IDKey([]byte(plain), salt, t, m, p, keyLen)`.
  - Compare with `subtle.ConstantTimeCompare(hash, computed) == 1`.

### 4.2 JWT & Rotating Refresh Token (`internal/pkg/security/jwt.go` & `otp.go`)
- **Access Token:** JWT `HS256` with claims `sub` (User UUID), `role` (`user`/`admin`), `iss`, `iat`, `exp` (`JWT_ACCESS_TTL`).
- **Refresh Token:** 32 bytes from `crypto/rand` encoded as URL-safe base64. Hash using `hex(sha256(rawToken))` before saving or querying `refresh_tokens.token_hash`.
- **OTP:** Cryptographically secure 6-digit integer (`crypto/rand.Int` in `[0, 1000000)` formatted `%06d`). Hash with `hex(sha256(otp + ":" + OTP_PEPPER))`.

### 4.3 Resend Mailer (`internal/pkg/mailer/resend.go`)
```go
type Mailer interface {
	SendVerificationOTP(ctx context.Context, toEmail, username, otp string) error
	SendPasswordResetOTP(ctx context.Context, toEmail, username, otp string) error
	SendDeletionWarning(ctx context.Context, toEmail, username string, deleteAt time.Time) error
	SendRequestExpiringReminder(ctx context.Context, toEmail, username, skillName string, expiresAt time.Time) error
}
```
- Uses `github.com/resend/resend-go/v2`.
- In `APP_ENV=development` when `RESEND_API_KEY` is empty, log a clear warning and mock-send instead of crashing, while in production require a valid `RESEND_API_KEY`.

### 4.4 MinIO S3 Object Storage (`internal/pkg/storage/minio.go`)
```go
type UploadedObject struct {
	Key         string
	URL         string
	ContentType string
	Size        int64
}

type ObjectStorage interface {
	EnsureBucket(ctx context.Context) error
	UploadImage(ctx context.Context, folder string, r io.Reader, size int64) (*UploadedObject, error)
	GetObject(ctx context.Context, key string) (io.ReadCloser, string, int64, error)
	GetPresignedURL(ctx context.Context, key string, expiry time.Duration) (string, error)
	DeleteByKey(ctx context.Context, key string) error
	DeleteByURL(ctx context.Context, fileURL string) error
	DeleteManyByURLs(ctx context.Context, urls []string)
	Ping(ctx context.Context) error
}
```
**Strict MinIO Rules:**
1. **Startup:** `EnsureBucket` checks `BucketExists`; if missing, calls `MakeBucket` and applies public read-only policy (`s3:GetObject` on `arn:aws:s3:::<bucket>/*`).
2. **Upload Validation:**
   - Reject if `size <= 0` or `size > cfg.MaxImageSizeBytes` (default 5 MB).
   - Read first 512 bytes and detect real MIME via `http.DetectContentType` (never trust client filename or header).
   - Allow ONLY `image/jpeg` (`.jpg`), `image/png` (`.png`), `image/webp` (`.webp`).
   - Generate collision-free key: `<folder>/<uuid>.<ext>` (e.g., `avatars/<user_id>/<uuid>.webp` or `posts/<user_id>/<post_id>/<uuid>.jpg`).
   - Upload via `PutObject` with explicit `ContentType` and `CacheControl: "public, max-age=31536000, immutable"`.
   - Return public URL: `<MINIO_PUBLIC_BASE_URL>/<key>`.
3. **Fetch:**
   - Direct public URLs stored in `profiles.avatar_url` and `post_images.url` for fast mobile/web loading.
   - Also expose `GET /api/v1/media/*` (proxy stream via `GetObject` with `Content-Type` and `Cache-Control` headers) so images work even if MinIO sits on a private Docker network behind the Go API.
4. **Delete & Rollback Safety:**
   - **Upload then DB fails:** Always call `DeleteByURL` / `DeleteManyByURLs` to prevent orphaned files in MinIO.
   - **Replace avatar:** Upload new image → update `profiles.avatar_url` in DB → best-effort delete previous avatar URL from MinIO.
   - **Delete avatar / delete post / admin delete user:** Delete associated objects from MinIO after DB mutation succeeds.

---

## 5. Core Algorithms Specification

### 5.1 Reciprocal Matching + Bayesian Rating Ranking Algorithm
Implemented in PostgreSQL (`GetReciprocalFeedPage` & `ListBestMatches`) and orchestrated in `FeedService`:
1. **Reciprocal Match Tier (`match_tier`):**
   - `they_teach_me`: `EXISTS` overlap between author's `user_offered_skills` and viewer's `user_wanted_skills`.
   - `they_want_mine`: `EXISTS` overlap between author's `user_wanted_skills` and viewer's `user_offered_skills`.
   - `match_tier = (they_teach_me ? 1 : 0) + (they_want_mine ? 1 : 0)`:
     - **`2` (Mutual Swap):** Top of feed — best reciprocal partners.
     - **`1` (One-Way Match):** Middle of feed.
     - **`0` (Discovery):** Bottom of feed as user scrolls.
2. **Bayesian Rating Score (DB Generated Column):**
   - `rating_score = (rating_sum + 17.5) / (rating_count + 5)` (prior of 5 votes at 3.5 stars — prevents a single 5-star review from outranking consistently high-rated teachers).
3. **Deterministic Ordering & Keyset Cursor Pagination:**
   - Order: `ORDER BY m.match_tier DESC, u.rating_score DESC, p.created_at DESC, p.id DESC`.
   - Fetch `limit + 1` rows. If `len(rows) > limit`, trim to `limit`, set `HasMore = true`, and base64url-encode the last row's `{tier, score, created_at, id}` into `meta.next_cursor`.
   - Never use `OFFSET` for the Home Feed.

### 5.2 Credit Escrow & Request Lifecycle Algorithm
All balance mutations are atomic via PostgreSQL row-locked functions (`fn_create_request`, `fn_accept_request`, `fn_complete_request`, `fn_cancel_request`, `fn_expire_requests`):
- **Signup:** Trigger creates `wallets(balance=3, held=0)` + `signup_bonus` ledger row.
- **Create Request (`open`):** `balance - 1`, `held + 1`, sets `expires_at = now() + 7 days`. Enforces unique live request per `(requester_id, skill_id)`.
- **Accept Request (`open → matched`):** Locks row `FOR UPDATE`, verifies not expired, not own request, provider offers the skill, provider is active & verified.
- **Complete Request (`matched → completed`):** Requester confirms → `requester.held - 1`, `provider.balance + 1`, writes `spend` + `earn` ledger rows. Unlocks mutual 1–5 ratings.
- **Cancel Request (`open → cancelled`):** Requester cancels unmatched request → `balance + 1`, `held - 1`, writes `refund` ledger row.
- **Auto-Expire (`open → expired` after 7 days):** Nightly cron calls `fn_expire_requests()` → refunds `held` back to `balance` + writes `refund` ledger row.

### 5.3 30-Day Account Deletion Lifecycle
- `DELETE /api/v1/auth/account` sets `status = 'pending_deletion'`, `deletion_requested_at = now()`, and revokes all `refresh_tokens`. User posts disappear immediately from feeds (feeds filter `status = 'active'`).
- If user logs back in within 30 days (`POST /api/v1/auth/login`), `MarkUserLoggedIn` automatically resets `status = 'active'` and clears `deletion_requested_at`.
- After >30 days of inactivity (`last_active_at < now() - 30 days`), the 2:00 AM cron job (`fn_purge_inactive_users`) re-opens any `'matched'` requests where the user was provider, then permanently deletes the user (cascading related rows).

---

## 6. Feature-Wise Development Plan (Execute Sequentially)

Build **one feature completely** (SQLC queries → DTO + Validation → Repository → Service → Handler → Route wiring → Build & Test) before starting the next.

---

### Feature 0: Foundation, Wiring & Health Check
**Goal:** Bootable Fiber v3 server connected to PostgreSQL (with auto Goose migrations) and MinIO.

- [ ] `internal/config/config.go` — load & validate `.env`.
- [ ] `internal/db/db.go` — `pgxpool` + embedded Goose `Up()` + `ExecTx()`.
- [ ] `internal/domain/errors.go` — sentinel errors + PostgreSQL error mapper.
- [ ] `internal/pkg/response/api_response.go` — uniform `ApiResponse` helpers.
- [ ] `internal/pkg/validator/validator.go` — `validator/v10` + custom tags (`username`, `strong_password`, `otp_code`, enums).
- [ ] `internal/pkg/security/argon2.go`, `jwt.go`, `otp.go`.
- [ ] `internal/pkg/mailer/mailer.go`, `resend.go`, `templates.go`.
- [ ] `internal/pkg/storage/storage.go`, `minio.go` (Upload, Fetch/GetObject, Presign, Delete).
- [ ] `internal/middleware/cors.go`, `error_handler.go`, `ratelimit.go`.
- [ ] **Endpoint:** `GET /health` → checks `Pool.Ping` + `Storage.Ping`, returns `ApiResponse`.
- [ ] **Endpoint:** `GET /api/v1/media/*` → streams MinIO object safely with `Content-Type` & `Cache-Control`.

**Verification Gate 0:** `pnpm db:up && pnpm sqlc:gen && go build ./cmd/api` passes; `GET /health` returns `200 OK`.

---

### Feature 1: Authentication, Argon2id, JWT, Rotating Refresh Token & Resend OTP
**Goal:** Complete secure auth lifecycle, middleware guards, forgot/reset/change password, and 30-day account deletion scheduling.

#### Endpoints
| Method | Route | Guard | Action |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/v1/auth/check-availability` | Public | Check if `email` / `username` is available |
| `POST` | `/api/v1/auth/register` | Public + RL | Argon2id hash + create user/profile/OTP + send Resend OTP |
| `POST` | `/api/v1/auth/resend-otp` | Public + RL | Enforce throttle (<3/10m, 60s gap) + send new OTP via Resend |
| `POST` | `/api/v1/auth/verify-email` | Public + RL | Atomic OTP verification (`max_attempts = 5`) + mark verified |
| `POST` | `/api/v1/auth/login` | Public + RL | Verify Argon2id + cancel `pending_deletion` + issue JWT + store refresh token family |
| `POST` | `/api/v1/auth/refresh` | Public | Atomic rotation; on invalid/reused token revoke entire family (`401`) |
| `POST` | `/api/v1/auth/logout` | `RequireAuth` | Revoke single refresh token |
| `POST` | `/api/v1/auth/logout-all` | `RequireAuth` | Revoke all refresh tokens for user |
| `POST` | `/api/v1/auth/forgot-password` | Public + RL | Issue `password_reset` OTP + send via Resend (always return 200 to prevent enumeration) |
| `POST` | `/api/v1/auth/reset-password` | Public + RL | Verify OTP + Argon2id hash new password + revoke all active sessions |
| `POST` | `/api/v1/auth/change-password` | `RequireAuth` | Verify `current_password` (Argon2id) + update to `new_password` |
| `DELETE` | `/api/v1/auth/account` | `RequireAuth` | Set `status = 'pending_deletion'`, `deletion_requested_at = now()`, revoke all tokens |

#### Field Validation Rules (`internal/dto/auth_dto.go`)
- `RegisterRequest`:
  - `email`: `required,email,max=255`
  - `username`: `required,username` (`^[a-z0-9_]{3,30}$`)
  - `full_name`: `required,min=2,max=100`
  - `password`: `required,strong_password` (8–72 chars, upper, lower, digit)
- `VerifyEmailRequest`: `email` (`required,email`), `otp` (`required,otp_code`)
- `ResendOTPRequest`: `email` (`required,email`), `purpose` (`omitempty,oneof=email_verification password_reset`)
- `LoginRequest`: `email` (`required,email`), `password` (`required,min=1,max=72`)
- `RefreshRequest`: `refresh_token` (`required,min=20`)
- `LogoutRequest`: `refresh_token` (`required,min=20`)
- `ForgotPasswordRequest`: `email` (`required,email`)
- `ResetPasswordRequest`: `email` (`required,email`), `otp` (`required,otp_code`), `new_password` (`required,strong_password`)
- `ChangePasswordRequest`: `current_password` (`required`), `new_password` (`required,strong_password,nefield=CurrentPassword`)

#### Middleware
- `RequireAuth`: Validates Bearer JWT + verifies user exists, `status == 'active'`, `is_email_verified == true` via `AuthRepository.GetAuthUserStatus`.
- `RequireAdmin`: Runs after `RequireAuth`, verifies `role == 'admin'` via `AdminRepository.CheckGuard`.

**Verification Gate 1:** Unit tests pass for Argon2id hash/verify, JWT sign/parse, OTP hash, and refresh-token reuse detection. Register → Verify OTP → Login → Refresh → Forgot/Reset Password work end-to-end.

---

### Feature 2: User Profile & MinIO Avatar Management (Upload / Fetch / Delete)
**Goal:** Users view/update their profile, upload/replace/delete avatars in MinIO, and inspect public profiles.

#### Endpoints
| Method | Route | Guard | Action |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/v1/me` | `RequireAuth` | Full profile + rating avg/count + wallet balance/held + offered/wanted skills + active post count |
| `PATCH` | `/api/v1/me` | `RequireAuth` | Partial update (`full_name`, `bio`, `city`, `country`, `timezone`) |
| `PUT` | `/api/v1/me/avatar` | `RequireAuth` | Multipart `avatar` file → validate MIME/size → upload MinIO (`avatars/<uid>/<uuid>.ext`) → save URL in `profiles.avatar_url` → delete previous MinIO avatar |
| `GET` | `/api/v1/me/avatar` | `RequireAuth` | Fetch current avatar metadata/URL (or stream image if `?raw=true`) |
| `DELETE` | `/api/v1/me/avatar` | `RequireAuth` | Delete avatar from MinIO + set `profiles.avatar_url = NULL` |
| `GET` | `/api/v1/users/:id` | `RequireAuth` | Public profile of active user (excludes email & wallet) + offered/wanted skills + rating + post count |

#### Field Validation Rules (`internal/dto/profile_dto.go`)
- `UpdateProfileRequest` (all pointer fields for partial update):
  - `full_name`: `omitempty,min=2,max=100`
  - `bio`: `omitempty,max=500`
  - `city`: `omitempty,max=100`
  - `country`: `omitempty,max=100`
  - `timezone`: `omitempty,max=64` (validate via `time.LoadLocation` in service)
- `UploadAvatar`: Multipart form field `avatar` required, size `<= 5MB`, sniffed MIME in `jpeg/png/webp`.

**Verification Gate 2:** Uploading avatar stores object in MinIO & saves URL in `profiles`; re-uploading deletes old MinIO file; `DELETE /me/avatar` removes file from MinIO and clears DB column.

---

### Feature 3: Skill Catalog, Autocomplete & User Offered/Wanted Skills
**Goal:** Manage skills catalog, dropdown form data, typo-tolerant search, and each user's skills to share vs. learn.

#### Endpoints
| Method | Route | Guard | Action |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/v1/skills/categories` | Public | Categories grouped with approved skills + enum dropdown values (`skill_level`, `post_type`) |
| `GET` | `/api/v1/skills/autocomplete` | Public | Query `?q=` → `pg_trgm` fuzzy autocomplete (limit 8) |
| `POST` | `/api/v1/skills/suggest` | `RequireAuth` | Suggest new skill (`is_approved = false`, auto-generated slug) |
| `GET` | `/api/v1/me/skills/form` | `RequireAuth` | Prefill form returning all approved skills flagged with `i_share`, `level`, `i_want` |
| `PUT` | `/api/v1/me/skills/offered` | `RequireAuth` | Upsert a skill the user shares (teaches) |
| `DELETE` | `/api/v1/me/skills/offered/:skillId` | `RequireAuth` | Remove an offered skill |
| `PUT` | `/api/v1/me/skills/wanted` | `RequireAuth` | Upsert a skill the user wants to learn |
| `DELETE` | `/api/v1/me/skills/wanted/:skillId` | `RequireAuth` | Remove a wanted skill |

#### Field Validation Rules (`internal/dto/skill_dto.go`)
- `SuggestSkillRequest`: `category_id` (`required,gt=0`), `name` (`required,min=2,max=80`)
- `UpsertOfferedSkillRequest`:
  - `skill_id`: `required,gt=0`
  - `level`: `required,skill_level` (`beginner|intermediate|advanced|expert`)
  - `years_experience`: `omitempty,gte=0,lte=80` (matches DB `CHECK`)
  - `description`: `omitempty,max=500`
- `UpsertWantedSkillRequest`:
  - `skill_id`: `required,gt=0`
  - `note`: `omitempty,max=500`
- `AutocompleteQuery`: `q` (`required,min=1,max=50`)

**Verification Gate 3:** Offered/wanted skill upserts, deletions, and fuzzy autocomplete pass validation and DB constraints.

---

### Feature 4: Posts, Likes & MinIO Multi-Image Lifecycle (Upload / Fetch / Delete)
**Goal:** "+" button post creation with 0–5 images in MinIO, fetching post images, editing, archiving/deleting posts (cleaning up MinIO), and liking.

#### Endpoints
| Method | Route | Guard | Action |
| :--- | :--- | :--- | :--- |
| `POST` | `/api/v1/posts` | `RequireAuth` | Multipart form (`skill_id`, `type`, `description`, 0–5 `images` files) → validate all images → upload to MinIO (`posts/<uid>/<post_id>/<uuid>.ext`) → DB Tx (`CreatePost` + `AddPostImage`) → rollback MinIO on DB failure |
| `GET` | `/api/v1/posts/search` | `RequireAuth` | `?q=&limit=20&offset=0` → search active posts by description or skill |
| `GET` | `/api/v1/posts/:id` | `RequireAuth` | Fetch single active post with ordered `images` URLs, author info, and `liked_by_me` |
| `GET` | `/api/v1/users/:id/posts` | `RequireAuth` | User profile posts grid with `cover_url` (`limit`, `offset`) |
| `PATCH` | `/api/v1/posts/:id` | `RequireAuth` | Edit post description (owner check enforced) |
| `POST` | `/api/v1/posts/:id/images` | `RequireAuth` | Add image(s) to existing post (owner only, enforce total `<= 5` images) |
| `DELETE` | `/api/v1/posts/:id/images/:imageId` | `RequireAuth` | Delete specific post image from DB & MinIO (owner only) |
| `DELETE` | `/api/v1/posts/:id` | `RequireAuth` | Archive post (owner only); if `?purge_media=true`, also remove post images from MinIO |
| `POST` | `/api/v1/posts/:id/like` | `RequireAuth` | Idempotent like (trigger increments `like_count`) |
| `DELETE` | `/api/v1/posts/:id/like` | `RequireAuth` | Unlike (trigger decrements `like_count`) |
| `GET` | `/api/v1/posts/:id/likes` | `RequireAuth` | Paginated list of users who liked a post |

#### Field Validation Rules (`internal/dto/post_dto.go`)
- `CreatePostRequest`:
  - `skill_id`: `required,gt=0`
  - `type`: `required,post_type` (`offer|request`)
  - `description`: `required,min=1,max=2000` (matches DB `CHECK`)
  - `images`: optional, max 5 files, each `<= 5MB`, sniffed MIME `jpeg/png/webp`
- `UpdatePostRequest`: `description` (`required,min=1,max=2000`)
- `SearchPostsQuery`: `q` (`required,min=1,max=100`), `limit` (`omitempty,gte=1,lte=50`), `offset` (`omitempty,gte=0`)

**Verification Gate 4:** Multi-image upload stores files in MinIO and URLs in `post_images`; invalid file type or >5 images returns `400/422` without leaving orphan files in MinIO; deleting a post image removes it from both DB and MinIO.

---

### Feature 5: Home Feed & Reciprocal Discovery Algorithm
**Goal:** Ranked home feed showing highest reciprocal matches + highest Bayesian-rated users first, smoothly paginating down to lower-rated/discovery posts via keyset cursor.

#### Endpoints
| Method | Route | Guard | Action |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/v1/feed` | `RequireAuth` | Reciprocal ranked feed with keyset `cursor`, `limit` (default 20, max 50), optional `skill_id` and `type` filters; returns `meta.next_cursor` & `meta.has_more` |
| `GET` | `/api/v1/matches` | `RequireAuth` | Mutual swap partners (`tier = 2`) ordered by `rating_score DESC` with `can_teach_me` & `wants_from_me` arrays |

#### Field Validation Rules (`internal/dto/feed_dto.go`)
- `FeedQuery`:
  - `cursor`: `omitempty,max=256` (decoded to `{tier, score, created_at, id}`; invalid base64/JSON returns `400 INVALID_CURSOR`)
  - `limit`: `omitempty,gte=1,lte=50`
  - `skill_id`: `omitempty,gt=0`
  - `type`: `omitempty,post_type`

**Verification Gate 5:** Feed returns `match_tier = 2` users above `1` and `0`; within the same tier, higher `rating_score` appears first; passing `next_cursor` returns the next page with zero duplicates.

---

### Feature 6: Skill Requests, Credit Wallet & Ratings
**Goal:** Complete credit-backed skill swap flow (`hold → match → complete/cancel/expire`) and post-session mutual ratings.

#### Endpoints
| Method | Route | Guard | Action |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/v1/wallet` | `RequireAuth` | Get spendable `balance` and `held` credits |
| `GET` | `/api/v1/wallet/transactions` | `RequireAuth` | Paginated append-only credit ledger (`limit`, `offset`) |
| `POST` | `/api/v1/requests` | `RequireAuth` | Calls `fn_create_request` (holds 1 credit, 7-day expiry) |
| `GET` | `/api/v1/requests/mine` | `RequireAuth` | Requests created by me with matched provider details & `time_left_to_match` |
| `GET` | `/api/v1/requests/teaching` | `RequireAuth` | Requests where I am the matched provider |
| `GET` | `/api/v1/requests/open` | `RequireAuth` | Open requests within 7 days for skills I offer |
| `GET` | `/api/v1/requests/:id/candidates` | `RequireAuth` | Ranked candidate providers (reciprocal first, then `rating_score DESC`) |
| `POST` | `/api/v1/requests/:id/accept` | `RequireAuth` | Calls `fn_accept_request` (`open → matched`) |
| `POST` | `/api/v1/requests/:id/complete` | `RequireAuth` | Calls `fn_complete_request` (transfers credit to provider) |
| `POST` | `/api/v1/requests/:id/cancel` | `RequireAuth` | Calls `fn_cancel_request` (refunds credit to requester) |
| `POST` | `/api/v1/ratings` | `RequireAuth` | Submit 1–5 rating + comment (trigger validates completion & updates `rating_score`) |
| `GET` | `/api/v1/ratings/pending` | `RequireAuth` | Completed sessions the user has not rated yet |
| `GET` | `/api/v1/users/:id/reviews` | `RequireAuth` | Paginated reviews received by a user |

#### Field Validation Rules (`internal/dto/request_dto.go`, `rating_dto.go`)
- `CreateSkillRequestDTO`:
  - `skill_id`: `required,gt=0`
  - `post_id`: `omitempty,uuid4`
  - `message`: `omitempty,max=1000`
- `CreateRatingDTO`:
  - `request_id`: `required,uuid4`
  - `ratee_id`: `required,uuid4`
  - `score`: `required,gte=1,lte=5`
  - `comment`: `omitempty,max=1000`

**Verification Gate 6:** Full credit cycle works (`balance` & `held` always match `SUM(credit_transactions)`), insufficient credits returns `402`, self-accept returns `400`, rating before completion returns `400`, and rating updates `users.rating_score`.

---

### Feature 7: Nightly Cron Job (2:00 AM Maintenance & Auto-Expiry)
**Goal:** Automated 2:00 AM (`Asia/Kathmandu`) cleanup, 7-day request expiry refunds, 30-day inactive account purge, and Resend warning emails.

- [ ] `internal/cron/scheduler.go`:
  1. Schedule `cfg.CronNightlySchedule` (`0 2 * * *`) in `time.LoadLocation(cfg.CronTimezone)`.
  2. Call `RunNightlyMaintenance` (`fn_nightly_maintenance()` — advisory-locked in PostgreSQL):
     - Purges `pending_deletion` accounts inactive >30 days (re-opening any matched teaching requests first).
     - Expires `open` requests past `expires_at` (7 days) and refunds held credits.
     - Deletes unverified accounts older than 3 days.
     - Cleans old OTPs (>1 day) and expired/revoked refresh tokens (>7 days).
  3. Query `ListDeletionWarnings` (accounts within 3 days of deletion) and send Resend warning emails.
  4. Query `ListExpiringRequests24h` (open requests expiring within 24h) and send Resend reminder emails.
  5. Wire graceful `cron.Stop()` in `cmd/api/main.go` on `SIGINT`/`SIGTERM`.

**Verification Gate 7:** Triggering the job function against mock data expires R5 (refunding Farah's credit), deletes Gaurav (re-opening Chirag's matched guitar request) and Hari (unverified >3 days), and logs structured counts.

---

### Feature 8: Admin Dashboard & Moderation (`/api/v1/admin`)
**Goal:** Complete admin visibility and control over users, skills, posts, credits, leaderboards, and audit logs. All routes guarded by `RequireAuth` + `RequireAdmin`.

#### Endpoints
| Method | Route | Action |
| :--- | :--- | :--- |
| `GET` | `/api/v1/admin/stats` | All KPI cards in one round-trip: total/active/suspended/pending/verified/unverified users, 7d signups, DAU, total users sharing skills, total users learning skills, approved/pending skills, active posts, open/matched/completed requests, total spendable & held credits |
| `GET` | `/api/v1/admin/users` | Paginated, searchable & filterable user table (`?search=&status=&role=&limit=25&offset=0`) with skill/post/credit counts |
| `GET` | `/api/v1/admin/users/:id` | Full user detail + offered/wanted skills + last 10 credit transactions |
| `PATCH` | `/api/v1/admin/users/:id` | Update user `role`, `status`, `is_email_verified`, and optional profile fields; auto-revokes refresh tokens if non-active; writes `admin_audit_logs` |
| `POST` | `/api/v1/admin/users/:id/credits` | Adjust user credits (`delta != 0`, `note`) via `fn_admin_adjust_credits` |
| `DELETE` | `/api/v1/admin/users/:id` | Collect user's MinIO media URLs → call `fn_admin_delete_user` (safely re-opens matched teaching requests + logs audit + deletes user) → best-effort delete MinIO objects |
| `GET` | `/api/v1/admin/skills` | Skill supply vs. demand breakdown (`users_sharing`, `users_wanting`, `completed_swaps`) |
| `PATCH` | `/api/v1/admin/skills/:id/approve` | Approve user-suggested skill |
| `DELETE` | `/api/v1/admin/skills/:id` | Reject/delete unapproved skill suggestion |
| `GET` | `/api/v1/admin/posts` | Paginated list of all posts for moderation |
| `DELETE` | `/api/v1/admin/posts/:id` | Soft-remove violating post (`status = 'removed'`) |
| `GET` | `/api/v1/admin/leaderboard` | Top teachers & learners leaderboard (`?limit=10`) |
| `GET` | `/api/v1/admin/audit-logs` | Paginated `admin_audit_logs` (`?limit=50&offset=0`) |

#### Field Validation Rules (`internal/dto/admin_dto.go`)
- `AdminListUsersQuery`: `search` (`omitempty,max=100`), `status` (`omitempty,account_status`), `role` (`omitempty,user_role`), `limit` (`omitempty,gte=1,lte=100`), `offset` (`omitempty,gte=0`)
- `AdminUpdateUserRequest`: `role` (`omitempty,user_role`), `status` (`omitempty,account_status`), `is_email_verified` (`omitempty`), `full_name` (`omitempty,min=2,max=100`), `city` (`omitempty,max=100`), `country` (`omitempty,max=100`)
- `AdminAdjustCreditsRequest`: `delta` (`required,ne=0,gte=-1000,lte=1000`), `note` (`required,min=3,max=255`)

**Verification Gate 8:** Non-admin JWT returns `403 FORBIDDEN`; admin KPIs return accurate counts; suspending a user immediately blocks their next API request; deleting a provider with a matched request succeeds and re-opens the request.

---

## 7. Final Verification & Strict Anti-Patterns

### Mandatory Commands Before Completing Each Feature
```bash
pnpm db:up
pnpm sqlc:gen
go vet ./...
go build ./cmd/api
go test -v ./...
```

### Strict Anti-Patterns (NEVER DO THESE)
1. **Never use `bcrypt` or plain SHA-256 for passwords** — always use **Argon2id** (`internal/pkg/security/argon2.go`).
2. **Never use Fiber v2 APIs** (`*fiber.Ctx`, `c.BodyParser`, `c.QueryParser`) — strictly Fiber v3 (`fiber.Ctx`, `c.Bind().Body`, `c.Bind().Query`).
3. **Never write raw SQL in Go files** — put all SQL in `db/queries/*.sql` and regenerate via `sqlc generate`.
4. **Never skip DTO validation** — every body and query struct must pass through `internal/pkg/validator`.
5. **Never return raw errors or non-standard JSON** — every response must use `ApiResponse`.
6. **Never trust client MIME headers or file extensions** — always validate bytes with `http.DetectContentType` before uploading to MinIO.
7. **Never leak secrets or private fields** — never expose `password_hash`, `otp_hash`, `token_hash`, `RESEND_API_KEY`, `JWT_ACCESS_SECRET`, `MINIO_SECRET_KEY`, or another user's email/wallet on public routes.
8. **Never leave orphan files in MinIO** — always clean up uploaded objects if a DB transaction fails, and delete superseded/removed objects on avatar replace or deletion.