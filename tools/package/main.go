package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

const (
	defaultOutDir = "dist"
	exeName       = "tren.exe"
	zipTimeYear   = 2020
)

var fixedModTime = time.Date(zipTimeYear, time.January, 1, 0, 0, 0, 0, time.UTC)

func main() {
	version := flag.String("version", "", "release tag or version, e.g. v0.1.0")
	outDir := flag.String("out", defaultOutDir, "output directory")
	flag.Parse()

	if *version == "" {
		fmt.Fprintln(os.Stderr, "package: -version is required (e.g. v0.1.0)")
		os.Exit(1)
	}

	if err := run(*version, *outDir); err != nil {
		fmt.Fprintln(os.Stderr, "package:", err)
		os.Exit(1)
	}
}

func run(version, outDir string) error {
	root, err := repoRoot()
	if err != nil {
		return err
	}

	absOut, err := filepath.Abs(outDir)
	if err != nil {
		return fmt.Errorf("resolve output dir: %w", err)
	}

	if err := os.MkdirAll(absOut, 0o755); err != nil {
		return fmt.Errorf("create output dir: %w", err)
	}

	exePath := filepath.Join(absOut, exeName)
	if err := buildWindows(root, exePath); err != nil {
		return err
	}

	zipName := fmt.Sprintf("tren-%s-windows-amd64.zip", version)
	zipPath := filepath.Join(absOut, zipName)
	if err := writeZip(exePath, zipPath); err != nil {
		return err
	}

	digest, err := sha256File(zipPath)
	if err != nil {
		return err
	}

	shaPath := zipPath + ".sha256"
	if err := os.WriteFile(shaPath, []byte(digest+"\n"), 0o644); err != nil {
		return fmt.Errorf("write checksum: %w", err)
	}

	fmt.Printf("built %s\n", zipPath)
	fmt.Printf("sha256 %s\n", digest)

	return nil
}

func repoRoot() (string, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "", fmt.Errorf("resolve source path")
	}

	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		return "", fmt.Errorf("module root not found at %s: %w", root, err)
	}

	return root, nil
}

func buildWindows(root, exePath string) error {
	cmd := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-ldflags", "-s -w -buildid=", "-o", exePath, ".")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=windows", "GOARCH=amd64")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go build: %w", err)
	}

	return nil
}

func writeZip(exePath, zipPath string) error {
	payload, err := os.ReadFile(exePath)
	if err != nil {
		return fmt.Errorf("read %s: %w", exePath, err)
	}

	file, err := os.Create(zipPath)
	if err != nil {
		return fmt.Errorf("create %s: %w", zipPath, err)
	}

	archive := zip.NewWriter(file)

	header := &zip.FileHeader{
		Name:     exeName,
		Method:   zip.Store,
		Modified: fixedModTime,
	}
	header.SetMode(0o755)

	entry, err := archive.CreateHeader(header)
	if err == nil {
		_, err = entry.Write(payload)
	}

	if closeErr := archive.Close(); err == nil {
		err = closeErr
	}

	if closeErr := file.Close(); err == nil {
		err = closeErr
	}

	if err != nil {
		_ = os.Remove(zipPath)
		return fmt.Errorf("write %s: %w", zipPath, err)
	}

	return nil
}

func sha256File(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}

	sum := sha256.Sum256(data)

	return hex.EncodeToString(sum[:]), nil
}
