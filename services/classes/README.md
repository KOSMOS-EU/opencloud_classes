# OpenCloud Classes Service

Assignment distribution service for OpenCloud. Allows instructors to share assignments with students by creating individual writable share links.

## Features

- **CLASS.md parsing**: Define students with one ID per line
- **Automatic folder duplication**: Creates individual folders for each student
- **Writable share links**: Each student gets their own share link with password
- **SHARES.md generation**: Records all share links in a file
- **Student portal**: Web interface for students to view their assignments

## Quick Start

### Option A: Docker (Recommended)

```bash
# From repository root
cd /path/to/opencloud_classes

# Copy and edit environment
cp .env.example .env
# Edit .env with your settings

# Standalone (for testing)
docker compose -f docker-compose.standalone.yml up --build

# With existing OpenCloud deployment
docker compose up --build
```

### Option B: Local Development

#### Prerequisites

- Go 1.23+
- Node.js 18+ (for portal)
- OpenCloud instance (for full functionality)

#### Build

```bash
# Build everything
make all

# Or build individually
make build      # Go service
make portal     # Vue.js portal
```

#### Run

```bash
# Set required environment variables
export CLASSES_PORTAL_JWT_SECRET="your-secret-key"
export CLASSES_PUBLIC_URL="https://your-opencloud.example.com"

# Run the service
make run
```

### Configuration

| Environment Variable | Description | Default |
|---------------------|-------------|---------|
| `CLASSES_HTTP_ADDR` | HTTP server address | `127.0.0.1:9181` |
| `CLASSES_DEBUG_ADDR` | Debug server address | `127.0.0.1:9180` |
| `CLASSES_GATEWAY_ADDR` | OpenCloud gateway address | `127.0.0.1:9142` |
| `CLASSES_MACHINE_AUTH_KEY` | Machine auth API key for Reva token exchange | (required) |
| `CLASSES_DB_DSN` | SQLite database path | `./classes.db` |
| `CLASSES_PUBLIC_URL` | Public URL for share links | `https://localhost:9200` |
| `CLASSES_PORTAL_JWT_SECRET` | JWT secret for portal auth | (required) |
| `CLASSES_PORTAL_ASSET_PATH` | Path to portal assets | `./portal/dist` |
| `CLASSES_DEFAULT_SHARE_EXPIRATION` | Share expiration in hours | `24` |
| `CLASSES_PASSWORD_LENGTH` | Generated password length | `12` |
| `CLASSES_CORS_ORIGINS` | Allowed CORS origins (comma-separated) | `*` |
| `CLASSES_ADMIN_GROUP` | OpenCloud group for admin access | (optional) |

**Important:** `CLASSES_MACHINE_AUTH_KEY` must match `OC_MACHINE_AUTH_API_KEY` from your OpenCloud deployment. This key is used to exchange browser OIDC tokens for Reva JWT tokens when accessing files on behalf of the logged-in user.

**Admin Group:** If `CLASSES_ADMIN_GROUP` is set (e.g., `classes`), users who are members of that OpenCloud group automatically have admin access. Create the group in OpenCloud under Settings > Groups and add teachers/admins to it.

### OpenCloud Configuration

The following settings must be configured in your OpenCloud deployment (`opencloud.yml`):

```yaml
environment:
  # Allow public shares without password (required for classes service)
  OC_SHARING_PUBLIC_SHARE_MUST_HAVE_PASSWORD: "false"
```

Without this setting, OpenCloud enforces password protection on all public links and the classes service cannot create password-free share links for students.

After changing the configuration, recreate the container:
```bash
docker compose up -d opencloud
```

## Usage

### Creating a Class Distribution

1. Create a folder with assignment materials
2. Add a `CLASS.md` file with student IDs (one per line):
   ```
   student001
   student002
   student003
   ```
3. Call the API:
   ```bash
   curl -X POST http://localhost:9181/api/v1/classes/share \
     -H "Content-Type: application/json" \
     -d '{"resource_path": "/path/to/assignment/folder"}'
   ```
4. The service will:
   - Create a subfolder for each student
   - Copy assignment files to each subfolder
   - Generate share links with passwords
   - Write links to `SHARES.md`

### Student Portal

Students can access their assignments at:
```
http://localhost:9181/portal/
```

Login with the student ID and the password from the share.

## API Endpoints

### Teacher API

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/api/v1/classes/share` | Create class distribution |
| GET | `/api/v1/classes/{id}/shares` | List shares for distribution |
| DELETE | `/api/v1/classes/{id}/shares` | Revoke all shares |

### Portal API

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/portal/login` | Student login |
| POST | `/portal/logout` | Student logout |
| GET | `/portal/api/assignments` | Get student's assignments |

## Development

```bash
# Run Go service in dev mode
make dev

# Run portal dev server (separate terminal)
make portal-dev
```

## Project Structure

```
services/classes/
├── cmd/classes/          # Entry point
├── pkg/
│   ├── command/          # CLI commands
│   ├── config/           # Configuration
│   ├── logging/          # Logging setup
│   ├── server/           # HTTP/debug servers
│   └── service/v0/       # Service implementation
│       └── db/           # Database layer
├── portal/               # Vue.js frontend
│   └── src/
│       ├── components/   # Vue components
│       ├── views/        # Page views
│       ├── stores/       # Pinia stores
│       └── api/          # API client
└── Makefile
```

## License

Apache 2.0
