# Testing

This guide covers the automated checks and the manual API smoke tests for the SkillSwap API.

## Prerequisites

- Go version from `go.mod`
- Node.js and pnpm (the project specifies pnpm in `package.json`)
- PostgreSQL for migration and database-backed checks
- Goose and sqlc available on `PATH` when using the database and SQLC scripts
- MinIO and valid application configuration for running the full API

For local development, create `.env` from `.env.example` and set values for your local services. Use a disposable test database; database reset commands remove data.

## Automated checks

Run these from the API project root.

### Regenerate database bindings

After changing SQL queries or migrations, regenerate the sqlc code:

```powershell
pnpm sqlc:gen
```

Optionally validate SQLC queries without regenerating:

```powershell
pnpm sqlc:verify
```

### Run unit tests

```powershell
go test ./...
```

For verbose test names and output:

```powershell
go test -v ./...
```

The existing unit tests cover areas including security utilities, request validation, health handling, feed pagination/cursors, post behavior, MinIO helpers, and scheduler behavior. They do not replace testing against real PostgreSQL, MinIO, or email-provider services.

The pnpm test script runs the same Go test suite:

```powershell
pnpm test
```

### Run static checks and build

```powershell
go vet ./...
go build ./cmd/api
```

## Database setup

Set `DB_URL`, `GOOSE_DRIVER`, `GOOSE_DBSTRING`, `GOOSE_MIGRATION_DIR`, and `GOOSE_TABLE` in `.env` for your local PostgreSQL instance. Apply migrations with:

```powershell
pnpm db:up
```

Check migration status with:

```powershell
pnpm db:status
```

The API also applies migrations on startup. Avoid `pnpm db:reset` unless you intend to reset the configured database.

## Manual API endpoint testing

Start the API with PostgreSQL and MinIO available:

```powershell
pnpm dev
```

With `DEBUG=true`, open Swagger UI at [http://localhost:7080/swagger](http://localhost:7080/swagger). The OpenAPI document is served at [http://localhost:7080/openapi.yaml](http://localhost:7080/openapi.yaml). Swagger UI assets load from a CDN, so the browser needs internet access.

Click **Authorize** and paste the access token only; Swagger UI supplies the `Bearer` prefix. Public endpoints are marked without authentication. Authorization is not persisted after closing or reloading the page.

Set the base URL and bearer-token header in PowerShell:

```powershell
$baseUrl = 'http://localhost:7080'
$accessToken = '<ACCESS_TOKEN>'
$headers = @{ Authorization = "Bearer $accessToken" }
```

All `/api/v1` routes marked **Bearer** require `Authorization: Bearer <access_token>`. Admin routes also require an active admin account. JSON endpoints use `Content-Type: application/json`; image upload endpoints use `multipart/form-data`. Responses use the API response envelope except streamed media.

### Health and media

| Method | Endpoint | Access | Manual test |
|---|---|---|---|
| `GET` | `/health` | Public | Expect `200` when PostgreSQL and MinIO are reachable; otherwise expect `503`. |
| `GET` | `/api/v1/media/*` | Public | Stream an image using the object key after `/api/v1/media/`, for example `posts/<post-id>/<file>.jpg`. |

### Authentication

Public authentication routes are rate-limited. Use an inbox you control for OTP tests. Login and refresh responses include `expires_at` for the access token and `refresh_expires_at` for the refresh token. A successful refresh rotates both tokens; always save and use the newly returned `refresh_token`, since the previous one is revoked.

If registration or resend returns `EMAIL_DELIVERY_FAILED`, check the API log for the underlying mail-provider error and verify that `RESEND_API_KEY` is valid and `RESEND_FROM_EMAIL` belongs to a verified sender/domain. Registration creates the user and OTP before attempting delivery; after fixing mail configuration, call `/api/v1/auth/resend-otp` rather than registering the same email again. A resend is limited to one request per 60 seconds and three requests per 10 minutes. A failed resend no longer invalidates a previously delivered code; a successfully delivered newer code replaces it.

| Method | Endpoint | Access | Query/body |
|---|---|---|---|
| `GET` | `/api/v1/auth/check-availability` | Public | Query `email` and/or `username`. |
| `POST` | `/api/v1/auth/register` | Public | `{"email":"...","username":"...","full_name":"...","password":"..."}` |
| `POST` | `/api/v1/auth/resend-otp` | Public | `{"email":"...","purpose":"email_verification"}`; purpose may be `password_reset`. |
| `POST` | `/api/v1/auth/verify-email` | Public | `{"email":"...","otp":"<6-digit-code>"}` |
| `POST` | `/api/v1/auth/login` | Public | `{"email":"...","password":"..."}`; save both returned tokens. |
| `POST` | `/api/v1/auth/refresh` | Public | `{"refresh_token":"<refresh-token>"}`; save the rotated tokens. |
| `POST` | `/api/v1/auth/forgot-password` | Public | `{"email":"..."}` |
| `POST` | `/api/v1/auth/reset-password` | Public | `{"email":"...","otp":"<6-digit-code>","new_password":"..."}` |
| `POST` | `/api/v1/auth/logout` | Bearer | `{"refresh_token":"<refresh-token>"}` |
| `POST` | `/api/v1/auth/logout-all` | Bearer | No body. |
| `POST` | `/api/v1/auth/change-password` | Bearer | `{"current_password":"...","new_password":"..."}` |
| `DELETE` | `/api/v1/auth/account` | Bearer | No body; requests account deletion. |

### Profile

| Method | Endpoint | Access | Query/body |
|---|---|---|---|
| `GET` | `/api/v1/me` | Bearer | Load the signed-in user's profile. |
| `PATCH` | `/api/v1/me` | Bearer | Optional fields: `full_name`, `bio`, `city`, `country`, `timezone`. |

| `PUT` | `/api/v1/me/avatar` | Bearer | Multipart file field `avatar`. |
| `GET` | `/api/v1/me/avatar` | Bearer | Load the signed-in user's avatar URL. |
| `DELETE` | `/api/v1/me/avatar` | Bearer | Remove the signed-in user's avatar. |
| `GET` | `/api/v1/users/:id` | Bearer | Replace `:id` with a user's UUID to load their public profile. |

### Skills

| Method | Endpoint | Access | Query/body |
|---|---|---|---|
| `GET` | `/api/v1/skills/categories` | Public | Load categories, skill levels, and post types. |
| `GET` | `/api/v1/skills/autocomplete?q=<text>` | Public | Search skill names. |
| `POST` | `/api/v1/skills/suggest` | Bearer | `{"category_id":1,"name":"Pottery"}` |
| `GET` | `/api/v1/me/skills/form` | Bearer | Load the signed-in user's offered and wanted skills. |
| `PUT` | `/api/v1/me/skills/offered` | Bearer | `{"skill_id":1,"level":"intermediate","years_experience":2,"description":"..."}` |
| `DELETE` | `/api/v1/me/skills/offered/:skillId` | Bearer | Replace `:skillId` with a positive integer. |
| `PUT` | `/api/v1/me/skills/wanted` | Bearer | `{"skill_id":1,"note":"..."}` |
| `DELETE` | `/api/v1/me/skills/wanted/:skillId` | Bearer | Replace `:skillId` with a positive integer. |

Manual skill workflow:

1. Call `GET /api/v1/skills/categories` and choose a skill ID from the returned catalog.
2. Call `GET /api/v1/skills/autocomplete?q=pot` to check search results.
3. With a Bearer access token, `PUT /api/v1/me/skills/offered` using `{"skill_id":1,"level":"intermediate","years_experience":2,"description":"I can teach this skill"}`.
4. Call `PUT /api/v1/me/skills/wanted` using `{"skill_id":1,"note":"Looking for a mentor"}`.
5. Call `GET /api/v1/me/skills/form` and confirm that skill has both `i_share: true` and `i_want: true`.
6. Remove selections with `DELETE /api/v1/me/skills/offered/1` and `DELETE /api/v1/me/skills/wanted/1`.
7. Test `POST /api/v1/skills/suggest` with `{"category_id":1,"name":"Pottery"}` and confirm the response says `approved: false`. Use a valid category ID from the catalog.

### Posts, images, likes, and search

`POST /api/v1/posts` uses multipart fields `skill_id`, `type` (`offer` or `request`), `description`, and zero to five optional `images` files. Image upload routes accept the multipart field name `images`.

| Method | Endpoint | Access | Query/body |
|---|---|---|---|
| `POST` | `/api/v1/posts` | Bearer | Create a post; multipart form as described above. |
| `GET` | `/api/v1/posts/search?q=<text>&limit=20&offset=0` | Bearer | Search posts; `q` is required. |
| `GET` | `/api/v1/users/:id/posts?limit=20&offset=0` | Bearer | List a user's posts by UUID. |
| `GET` | `/api/v1/posts/:id/likes?limit=20&offset=0` | Bearer | List users who liked a post. |
| `POST` | `/api/v1/posts/:id/images` | Bearer | Add one or more multipart `images` files. |
| `DELETE` | `/api/v1/posts/:id/images/:imageId` | Bearer | Delete an image from the caller's post. |
| `PATCH` | `/api/v1/posts/:id` | Bearer | `{"description":"Updated post description"}` |
| `DELETE` | `/api/v1/posts/:id?purge_media=false` | Bearer | Archive the caller's post; set `purge_media=true` to delete its stored images too. |
| `POST` | `/api/v1/posts/:id/like` | Bearer | Like a post. |
| `DELETE` | `/api/v1/posts/:id/like` | Bearer | Remove the caller's like. |
| `GET` | `/api/v1/posts/:id` | Bearer | Load a post by UUID. |

### Feed and matches

| Method | Endpoint | Access | Query |
|---|---|---|---|
| `GET` | `/api/v1/feed?limit=20` | Bearer | Optional `cursor`, `skill_id`, and `type` filters. Use the returned `next_cursor` for the next page. |
| `GET` | `/api/v1/matches?limit=20&offset=0` | Bearer | List mutual skill matches. |

### Wallet, requests, and ratings

| Method | Endpoint | Access | Query/body |
|---|---|---|---|
| `GET` | `/api/v1/wallet` | Bearer | Load balance and held credits. |
| `GET` | `/api/v1/wallet/transactions?limit=25&offset=0` | Bearer | List wallet transactions. |
| `POST` | `/api/v1/requests` | Bearer | `{"skill_id":1,"post_id":"<optional-post-uuid>","message":"..."}` |
| `GET` | `/api/v1/requests/mine` | Bearer | List requests created by the caller. |
| `GET` | `/api/v1/requests/teaching` | Bearer | List requests accepted by the caller as provider. |
| `GET` | `/api/v1/requests/open` | Bearer | Find open requests for skills the caller offers. |
| `GET` | `/api/v1/requests/:id/candidates?limit=20&offset=0` | Bearer | List eligible providers for an open request. |
| `POST` | `/api/v1/requests/:id/accept` | Bearer | Accept an open request as an eligible provider; no body. |
| `POST` | `/api/v1/requests/:id/complete` | Bearer | Complete a matched request as its requester; no body. |
| `POST` | `/api/v1/requests/:id/cancel` | Bearer | Cancel an eligible request; no body. |
| `POST` | `/api/v1/ratings` | Bearer | `{"request_id":"<uuid>","ratee_id":"<uuid>","score":5,"comment":"..."}` |
| `GET` | `/api/v1/ratings/pending` | Bearer | List completed sessions the caller can rate. |
| `GET` | `/api/v1/users/:id/reviews?limit=20&offset=0` | Bearer | List reviews for a user's UUID. |

### Admin

Use an admin account's access token. Verify that a regular user's token receives `403` for these routes.

| Method | Endpoint | Access | Query/body |
|---|---|---|---|
| `GET` | `/api/v1/admin/stats` | Admin | Load dashboard counts. |
| `GET` | `/api/v1/admin/users?limit=25&offset=0` | Admin | Optional filters: `search`, `status`, `role`. |
| `GET` | `/api/v1/admin/users/:id` | Admin | Load user detail by UUID. |
| `PATCH` | `/api/v1/admin/users/:id` | Admin | Optional fields: `role`, `status`, `is_email_verified`, `full_name`, `city`, `country`. |
| `POST` | `/api/v1/admin/users/:id/credits` | Admin | `{"delta":10,"note":"Test adjustment"}`; delta must be nonzero. |
| `DELETE` | `/api/v1/admin/users/:id` | Admin | Delete a test user and confirm their media is cleaned up. |
| `POST` | `/api/v1/admin/categories` | Admin | `{"name":"Music"}`; creates a category visible in the public skill catalog. |
| `GET` | `/api/v1/admin/skills` | Admin | List skills and approval statistics. |
| `PATCH` | `/api/v1/admin/skills/:id/approve` | Admin | Approve a pending skill suggestion. |
| `DELETE` | `/api/v1/admin/skills/:id` | Admin | Reject/delete a pending skill suggestion. |
| `GET` | `/api/v1/admin/posts?limit=25&offset=0` | Admin | List posts for moderation. |
| `DELETE` | `/api/v1/admin/posts/:id` | Admin | Remove a post by UUID. |
| `GET` | `/api/v1/admin/leaderboard?limit=10` | Admin | Load teacher and learner leaderboards. |
| `GET` | `/api/v1/admin/audit-logs?limit=50&offset=0` | Admin | List admin actions. |

### Suggested end-to-end order

1. Call `GET /health`, then `GET /api/v1/skills/categories`.
2. Register two test users, verify both OTPs, and log them in. Save each access and refresh token.
3. Use one user to offer a skill and the other to request it. Create a post and upload an image if testing media.
4. Accept the request as the provider, then complete it as the requester. Submit a rating from each participant and check pending ratings and reviews.
5. Test token refresh, logout, and access denial after logout. Try protected routes without a token (`401`).
6. Log in as an admin and test moderation. Try an admin route with a normal user's token (`403`).

Use disposable accounts, posts, and credits. Replace every placeholder UUID, skill ID, OTP, and token with values returned by your test environment. Do not put production credentials or real user data in test fixtures or documentation.

## Recommended verification sequence

For changes that touch SQL or database-backed behavior:

```powershell
pnpm sqlc:gen
go test ./...
go vet ./...
go build ./cmd/api
```
