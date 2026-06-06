# Go Gin Fileserver REST API

A secure REST API fileserver in Go using the **Gin** web framework. It supports directory listing, file downloading, uploading, removing, and renaming, all fully secured with token authentication and path traversal protection.

---

## 🛠️ Configuration

The server configuration is loaded from [config.yaml](file:///home/vmyu/drive-api/config.yaml):

```yaml
server:
  port: 8080
  host: "0.0.0.0"

auth:
  token: "my-secure-token-12345"

storage:
  root_dir: "./storage"
```

---

## 🔑 Authentication

All endpoints require authentication. The server inspects the following, in order:
1. `Authorization` header (`Authorization: Bearer <your-token>`)
2. `X-Auth-Token` header (`X-Auth-Token: <your-token>`)
3. `token` query parameter (`?token=<your-token>`)

---

## 🚀 Installation & Running the Server

### 📦 1. Installation (No Go Requirement)
To install the pre-compiled `drive-api` binary, set up the systemd service, and configure autostart, run:

```bash
sudo ./install.sh
```

This will:
* Copy the precompiled `drive-api` binary to `/usr/local/bin/drive-api`.
* Create the default configuration file in `~/.config/drive-api/config.yaml`.
* Set up a systemd service file at `/etc/systemd/system/drive-api.service`.
* Enable and start the daemon to run automatically as the installing user.

### ⚙️ 2. CLI Tool Usage
Once installed, the `drive-api` binary is globally available:

* **Start server manually**:
  ```bash
  drive-api start
  ```
  *(Options: `--config /path/to/custom-config.yaml`)*

* **Initialize a default template**:
  ```bash
  drive-api init
  ```
  *(Creates a default config in `~/.config/drive-api/config.yaml`)*

### 🔄 3. Systemd Commands
Manage the background server service with:
```bash
# Check service status
sudo systemctl status drive-api

# Restart the service (e.g. after editing configuration)
sudo systemctl restart drive-api

# View live system logs
journalctl -u drive-api -f
```

### 🧪 4. Run Development Tests
```bash
go test -v ./...
```

---

## 🛰️ API Reference & curl Examples

Assume your API is running at `http://localhost:8080` and the configured token is `my-secure-token-12345`.

### 1. Upload a File (`POST /api/files/upload`)
Uploads a file to a specific path relative to the storage root.

**Request:**
```bash
curl -X POST http://localhost:8080/api/files/upload \
  -H "Authorization: Bearer my-secure-token-12345" \
  -F "file=@/path/to/local/photo.jpg" \
  -F "path=images/vacation"
```

**Response (200 OK):**
```json
{
  "message": "File uploaded successfully",
  "filename": "photo.jpg",
  "path": "images/vacation/photo.jpg"
}
```

---

### 2. List Files (`GET /api/files`)
Lists files and directories inside a specified path. If `path` is omitted, it defaults to the storage root.

#### How to enter a directory:
To navigate or "enter" a subdirectory, pass its relative path in the `path` query parameter. For example, if the root listing returns a directory with `"path": "images/vacation"`, you can "enter" it by requesting `?path=images/vacation`.

**Request:**
```bash
curl -X GET "http://localhost:8080/api/files?path=images/vacation" \
  -H "Authorization: Bearer my-secure-token-12345"
```

**Response (200 OK):**
```json
[
  {
    "name": "photo.jpg",
    "path": "images/vacation/photo.jpg",
    "size": 204800,
    "is_dir": false,
    "mod_time": "2026-06-06T20:50:00+09:00",
    "mod_time_unix": 1780775400
  }
]
```

---

### 3. Download a File (`GET /api/files/download`)
Downloads a file relative to the storage root. 

**Request (Bearer Token):**
```bash
curl -o downloaded_photo.jpg http://localhost:8080/api/files/download?path=images/vacation/photo.jpg \
  -H "Authorization: Bearer my-secure-token-12345"
```

**Request (Query Param Token - useful for browsers):**
```bash
curl -o downloaded_photo.jpg "http://localhost:8080/api/files/download?path=images/vacation/photo.jpg&token=my-secure-token-12345"
```

---

### 4. Rename or Move File/Directory (`POST /api/files/rename`)
Renames or moves a file or directory. The parent folders will be created automatically if they do not exist.

**Request:**
```bash
curl -X POST http://localhost:8080/api/files/rename \
  -H "Authorization: Bearer my-secure-token-12345" \
  -H "Content-Type: application/json" \
  -d '{
    "old_path": "images/vacation/photo.jpg",
    "new_path": "images/archive/photo_old.jpg"
  }'
```

**Response (200 OK):**
```json
{
  "message": "File or directory renamed successfully"
}
```

---

### 5. Delete File or Directory (`DELETE /api/files`)
Removes a file or directory recursively.

**Request:**
```bash
curl -X DELETE "http://localhost:8080/api/files?path=images/archive/photo_old.jpg" \
  -H "Authorization: Bearer my-secure-token-12345"
```

**Response (200 OK):**
```json
{
  "message": "File or directory deleted successfully"
}
```

---

## 🔒 Security Features
- **Path Traversal Prevention**: The path resolution logic blocks any inputs containing directory traversal segments (e.g., `../../`) that resolve outside the storage root. Any such requests return `400 Bad Request` and block disk access.
