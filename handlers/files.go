package handlers

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type FileHandler struct {
	RootDir string
}

type FileInfo struct {
	Name        string    `json:"name"`
	Path        string    `json:"path"` // Path relative to storage root
	Size        int64     `json:"size"`
	IsDir       bool      `json:"is_dir"`
	ModTime     time.Time `json:"mod_time"`
	ModTimeUnix int64     `json:"mod_time_unix"`
}

type RenameRequest struct {
	OldPath string `json:"old_path" binding:"required"`
	NewPath string `json:"new_path" binding:"required"`
}

// NewFileHandler initializes the file handler and ensures the root storage directory exists.
func NewFileHandler(rootDir string) *FileHandler {
	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		panic(fmt.Sprintf("Failed to resolve absolute path of storage root: %v", err))
	}
	if err := os.MkdirAll(absRoot, 0755); err != nil {
		panic(fmt.Sprintf("Failed to create storage root directory: %v", err))
	}
	return &FileHandler{RootDir: absRoot}
}

// safePath validates that a user-supplied targetPath resides within rootDir.
// It returns the absolute path on success, or an error if a path traversal is attempted.
func safePath(rootDir, targetPath string) (string, error) {
	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		return "", fmt.Errorf("internal server error resolving root path")
	}

	// Join combines the path and cleans it (resolves '.', '..')
	joinedPath := filepath.Join(absRoot, targetPath)
	absTarget, err := filepath.Abs(joinedPath)
	if err != nil {
		return "", fmt.Errorf("invalid path: failed to resolve")
	}

	// Compute relative path from absRoot to absTarget
	rel, err := filepath.Rel(absRoot, absTarget)
	if err != nil {
		return "", fmt.Errorf("invalid path: failed to compute relative path")
	}

	// If the relative path starts with '..' or is outside, it means it escaped rootDir
	if strings.HasPrefix(rel, "..") || strings.HasPrefix(rel, "/") {
		return "", fmt.Errorf("access denied: path '%s' is outside the storage directory", targetPath)
	}

	return absTarget, nil
}

// ListFiles lists all files/directories in the directory specified by the 'path' query parameter.
func (h *FileHandler) ListFiles(c *gin.Context) {
	relPath := c.Query("path")
	fullPath, err := safePath(h.RootDir, relPath)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	info, err := os.Stat(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Directory not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to inspect directory: " + err.Error()})
		return
	}

	if !info.IsDir() {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Requested path is a file, not a directory"})
		return
	}

	entries, err := os.ReadDir(fullPath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to read directory: " + err.Error()})
		return
	}

	files := make([]FileInfo, 0)
	for _, entry := range entries {
		entryInfo, err := entry.Info()
		if err != nil {
			continue // Skip files with read permission or metadata issues
		}

		entryFullPath := filepath.Join(fullPath, entry.Name())
		relToRoot, err := filepath.Rel(h.RootDir, entryFullPath)
		if err != nil {
			relToRoot = entry.Name()
		}

		files = append(files, FileInfo{
			Name:        entry.Name(),
			Path:        relToRoot,
			Size:        entryInfo.Size(),
			IsDir:       entry.IsDir(),
			ModTime:     entryInfo.ModTime(),
			ModTimeUnix: entryInfo.ModTime().Unix(),
		})
	}

	c.JSON(http.StatusOK, files)
}

// DownloadFile streams a file to the client specified by the 'path' query parameter.
func (h *FileHandler) DownloadFile(c *gin.Context) {
	relPath := c.Query("path")
	if relPath == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Query parameter 'path' is required"})
		return
	}

	fullPath, err := safePath(h.RootDir, relPath)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	info, err := os.Stat(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			c.JSON(http.StatusNotFound, gin.H{"error": "File not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to inspect file: " + err.Error()})
		return
	}

	if info.IsDir() {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Cannot download a directory"})
		return
	}

	c.Header("Content-Description", "File Transfer")
	c.Header("Content-Transfer-Encoding", "binary")
	c.Header("Expires", "0")
	c.Header("Cache-Control", "must-revalidate")
	c.Header("Pragma", "public")
	c.FileAttachment(fullPath, filepath.Base(fullPath))
}

// UploadFile handles multipart file uploads to the directory specified by 'path'.
func (h *FileHandler) UploadFile(c *gin.Context) {
	relPath := c.PostForm("path")
	destDir, err := safePath(h.RootDir, relPath)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := os.MkdirAll(destDir, 0755); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create target directory: " + err.Error()})
		return
	}

	file, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "File is required in multipart form 'file'"})
		return
	}

	safeFilePath, err := safePath(h.RootDir, filepath.Join(relPath, file.Filename))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid upload file destination: " + err.Error()})
		return
	}

	if err := c.SaveUploadedFile(file, safeFilePath); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save uploaded file: " + err.Error()})
		return
	}

	relToRoot, _ := filepath.Rel(h.RootDir, safeFilePath)
	c.JSON(http.StatusOK, gin.H{
		"message":  "File uploaded successfully",
		"filename": file.Filename,
		"path":     relToRoot,
	})
}

// RemoveFile deletes a file or directory recursively specified by 'path'.
func (h *FileHandler) RemoveFile(c *gin.Context) {
	relPath := c.Query("path")
	if relPath == "" || relPath == "." || relPath == "/" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Query parameter 'path' is required and cannot be the root storage directory"})
		return
	}

	fullPath, err := safePath(h.RootDir, relPath)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if fullPath == h.RootDir {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Cannot delete the root storage directory"})
		return
	}

	if _, err := os.Stat(fullPath); os.IsNotExist(err) {
		c.JSON(http.StatusNotFound, gin.H{"error": "File or directory not found"})
		return
	}

	if err := os.RemoveAll(fullPath); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete file/directory: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "File or directory deleted successfully"})
}

// RenameFile renames or moves a file or directory.
func (h *FileHandler) RenameFile(c *gin.Context) {
	var req RenameRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body: " + err.Error()})
		return
	}

	fullOldPath, err := safePath(h.RootDir, req.OldPath)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid old_path: " + err.Error()})
		return
	}

	fullNewPath, err := safePath(h.RootDir, req.NewPath)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid new_path: " + err.Error()})
		return
	}

	if fullOldPath == h.RootDir || fullNewPath == h.RootDir {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Cannot rename or overwrite the storage root directory"})
		return
	}

	if _, err := os.Stat(fullOldPath); os.IsNotExist(err) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Source file or directory not found"})
		return
	}

	parentDir := filepath.Dir(fullNewPath)
	if err := os.MkdirAll(parentDir, 0755); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create destination parent folder: " + err.Error()})
		return
	}

	if err := os.Rename(fullOldPath, fullNewPath); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to rename: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "File or directory renamed successfully"})
}
