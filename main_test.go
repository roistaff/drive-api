package main

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/vmyu/drive-api/handlers"
	"github.com/vmyu/drive-api/middleware"
)

func TestFilesystemAPI(t *testing.T) {
	// 1. Setup a temp storage directory
	tempDir, err := os.MkdirTemp("", "drive-api-test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	// Create test files
	file1 := filepath.Join(tempDir, "test1.txt")
	if err := os.WriteFile(file1, []byte("hello world"), 0644); err != nil {
		t.Fatalf("Failed to write test file: %v", err)
	}

	subDir := filepath.Join(tempDir, "subdir")
	if err := os.MkdirAll(subDir, 0755); err != nil {
		t.Fatalf("Failed to create subdir: %v", err)
	}

	file2 := filepath.Join(subDir, "test2.txt")
	if err := os.WriteFile(file2, []byte("golang gin fileserver"), 0644); err != nil {
		t.Fatalf("Failed to write nested test file: %v", err)
	}

	// 2. Setup router
	gin.SetMode(gin.TestMode)
	r := gin.Default()
	fileHandler := handlers.NewFileHandler(tempDir)
	token := "test-secret-token"

	api := r.Group("/api")
	api.Use(middleware.AuthMiddleware(token))
	{
		api.GET("/files", fileHandler.ListFiles)
		api.GET("/files/download", fileHandler.DownloadFile)
		api.POST("/files/upload", fileHandler.UploadFile)
		api.DELETE("/files", fileHandler.RemoveFile)
		api.POST("/files/rename", fileHandler.RenameFile)
	}

	// Helper to send requests
	performRequest := func(method, url string, body io.Reader, headers map[string]string) *httptest.ResponseRecorder {
		req, _ := http.NewRequest(method, url, body)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}

	// --- TEST AUTHENTICATION ---
	t.Run("Auth - Missing Token", func(t *testing.T) {
		w := performRequest("GET", "/api/files", nil, nil)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("Expected status 401, got %d", w.Code)
		}
	})

	t.Run("Auth - Invalid Token", func(t *testing.T) {
		headers := map[string]string{"Authorization": "Bearer wrong-token"}
		w := performRequest("GET", "/api/files", nil, headers)
		if w.Code != http.StatusUnauthorized {
			t.Errorf("Expected status 401, got %d", w.Code)
		}
	})

	t.Run("Auth - Valid Bearer Token", func(t *testing.T) {
		headers := map[string]string{"Authorization": "Bearer " + token}
		w := performRequest("GET", "/api/files", nil, headers)
		if w.Code != http.StatusOK {
			t.Errorf("Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
		}
	})

	t.Run("Auth - Valid Query Param Token", func(t *testing.T) {
		w := performRequest("GET", "/api/files?token="+token, nil, nil)
		if w.Code != http.StatusOK {
			t.Errorf("Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
		}
	})

	// --- TEST LIST FILES ---
	t.Run("List Files - Root", func(t *testing.T) {
		w := performRequest("GET", "/api/files?token="+token, nil, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", w.Code)
		}

		var files []handlers.FileInfo
		if err := json.Unmarshal(w.Body.Bytes(), &files); err != nil {
			t.Fatalf("Failed to unmarshal response: %v", err)
		}

		if len(files) != 2 {
			t.Errorf("Expected 2 files/dirs, got %d", len(files))
		}

		foundFile := false
		foundDir := false
		for _, f := range files {
			if f.Name == "test1.txt" {
				foundFile = true
				if f.IsDir {
					t.Error("test1.txt should not be a directory")
				}
				if f.Size != 11 {
					t.Errorf("test1.txt size should be 11, got %d", f.Size)
				}
				if f.Path != "test1.txt" {
					t.Errorf("test1.txt path should be 'test1.txt', got '%s'", f.Path)
				}
				if f.ModTimeUnix == 0 {
					t.Error("test1.txt mod_time_unix should not be zero")
				}
			} else if f.Name == "subdir" {
				foundDir = true
				if !f.IsDir {
					t.Error("subdir should be a directory")
				}
				if f.Path != "subdir" {
					t.Errorf("subdir path should be 'subdir', got '%s'", f.Path)
				}
			}
		}

		if !foundFile || !foundDir {
			t.Error("Did not find expected file or directory in listing")
		}
	})

	t.Run("List Files - Subdir", func(t *testing.T) {
		w := performRequest("GET", "/api/files?token="+token+"&path=subdir", nil, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", w.Code)
		}

		var files []handlers.FileInfo
		if err := json.Unmarshal(w.Body.Bytes(), &files); err != nil {
			t.Fatalf("Failed to unmarshal response: %v", err)
		}

		if len(files) != 1 {
			t.Errorf("Expected 1 file in subdir, got %d", len(files))
		}

		f := files[0]
		if f.Name != "test2.txt" || f.Path != "subdir/test2.txt" || f.IsDir {
			t.Errorf("Unexpected file in subdir listing: %+v", f)
		}
	})

	// --- TEST DOWNLOAD ---
	t.Run("Download File", func(t *testing.T) {
		w := performRequest("GET", "/api/files/download?token="+token+"&path=test1.txt", nil, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", w.Code)
		}

		if w.Body.String() != "hello world" {
			t.Errorf("Expected 'hello world', got '%s'", w.Body.String())
		}

		disp := w.Header().Get("Content-Disposition")
		if disp != `attachment; filename="test1.txt"` {
			t.Errorf("Unexpected Content-Disposition: %s", disp)
		}
	})

	// --- TEST PATH TRAVERSAL ATTEMPT ---
	t.Run("Security - Path Traversal Blocked", func(t *testing.T) {
		w := performRequest("GET", "/api/files/download?token="+token+"&path=../main.go", nil, nil)
		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status 400 for path traversal, got %d", w.Code)
		}
	})

	// --- TEST UPLOAD ---
	t.Run("Upload File", func(t *testing.T) {
		body := &bytes.Buffer{}
		writer := multipart.NewWriter(body)
		part, err := writer.CreateFormFile("file", "upload.txt")
		if err != nil {
			t.Fatalf("Failed to create form file: %v", err)
		}
		part.Write([]byte("uploaded content"))
		writer.WriteField("path", "subdir")
		writer.Close()

		headers := map[string]string{
			"Authorization": "Bearer " + token,
			"Content-Type":  writer.FormDataContentType(),
		}

		w := performRequest("POST", "/api/files/upload", body, headers)
		if w.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
		}

		// Verify file was written
		filePath := filepath.Join(tempDir, "subdir", "upload.txt")
		content, err := os.ReadFile(filePath)
		if err != nil {
			t.Fatalf("Uploaded file not found on disk: %v", err)
		}
		if string(content) != "uploaded content" {
			t.Errorf("Expected file content 'uploaded content', got '%s'", string(content))
		}
	})

	// --- TEST RENAME ---
	t.Run("Rename File", func(t *testing.T) {
		reqBody, _ := json.Marshal(handlers.RenameRequest{
			OldPath: "test1.txt",
			NewPath: "test1_renamed.txt",
		})
		headers := map[string]string{
			"Authorization": "Bearer " + token,
			"Content-Type":  "application/json",
		}

		w := performRequest("POST", "/api/files/rename", bytes.NewBuffer(reqBody), headers)
		if w.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
		}

		// Verify renaming on disk
		if _, err := os.Stat(filepath.Join(tempDir, "test1_renamed.txt")); os.IsNotExist(err) {
			t.Error("Renamed file does not exist")
		}
		if _, err := os.Stat(filepath.Join(tempDir, "test1.txt")); !os.IsNotExist(err) {
			t.Error("Old file still exists after rename")
		}
	})

	// --- TEST REMOVE ---
	t.Run("Remove File", func(t *testing.T) {
		w := performRequest("DELETE", "/api/files?token="+token+"&path=subdir/test2.txt", nil, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d. Body: %s", w.Code, w.Body.String())
		}

		// Verify deletion on disk
		if _, err := os.Stat(filepath.Join(tempDir, "subdir", "test2.txt")); !os.IsNotExist(err) {
			t.Error("File still exists after deletion")
		}
	})
}
