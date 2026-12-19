package jarscan

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// MatchMode controls how archive entry names are compared with a pattern.
type MatchMode int

const (
	Exact MatchMode = iota
	FilenameContains
	PathSegmentContains
)

// Scan searches the direct zip/jar files in root, including nested archives.
// It returns the number of top-level archives inspected and each matching path chain.
func Scan(root, pattern string, mode MatchMode, maxDepth int, diagnostics io.Writer) (int, [][]string, error) {
	if maxDepth < 1 {
		return 0, nil, fmt.Errorf("maximum scan depth must be at least 1")
	}
	info, err := os.Stat(root)
	if err != nil {
		return 0, nil, fmt.Errorf("cannot access scan directory %q: %w", root, err)
	}
	if !info.IsDir() {
		return 0, nil, fmt.Errorf("scan path is not a directory: %q", root)
	}

	entries, err := os.ReadDir(root)
	if err != nil {
		return 0, nil, fmt.Errorf("cannot read directory %q: %w", root, err)
	}
	var archives []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		lower := strings.ToLower(entry.Name())
		if strings.HasSuffix(lower, ".jar") || strings.HasSuffix(lower, ".zip") {
			archives = append(archives, entry.Name())
		}
	}

	var results [][]string
	depthWarningShown := false
	for _, name := range archives {
		zr, err := zip.OpenReader(filepath.Join(root, name))
		if err != nil {
			fmt.Fprintf(diagnostics, "[!] 不是有效的 zip/jar 或读取失败 %s: %v\n", name, err)
			continue
		}
		results = append(results, searchZip(&zr.Reader, []string{name}, 0, pattern, mode, maxDepth, &depthWarningShown, diagnostics)...)
		_ = zr.Close()
	}
	return len(archives), results, nil
}

func searchZip(zr *zip.Reader, chain []string, baseDepth int, pattern string, mode MatchMode, maxDepth int, depthWarningShown *bool, diagnostics io.Writer) [][]string {
	var results [][]string
	for _, file := range zr.File {
		if file.FileInfo().IsDir() {
			continue
		}
		name := file.Name
		entryDepth := baseDepth + pathDepth(name)
		if entryDepth > maxDepth {
			if !*depthWarningShown {
				fmt.Fprintf(diagnostics, "[!] 已达到最大扫描深度 %d，后续更深条目将被跳过\n", maxDepth)
				*depthWarningShown = true
			}
			continue
		}
		if matches(name, chain, pattern, mode) {
			results = append(results, appendCopy(chain, name))
		}

		lower := strings.ToLower(name)
		if !strings.HasSuffix(lower, ".jar") && !strings.HasSuffix(lower, ".zip") {
			continue
		}
		nestedChain := appendCopy(chain, name)
		rc, err := file.Open()
		if err != nil {
			fmt.Fprintf(diagnostics, "[!] 无法读取嵌套 jar %s: %v\n", strings.Join(nestedChain, " -> "), err)
			continue
		}
		data, readErr := io.ReadAll(rc)
		closeErr := rc.Close()
		if readErr != nil || closeErr != nil {
			if readErr == nil {
				readErr = closeErr
			}
			fmt.Fprintf(diagnostics, "[!] 无法读取嵌套 jar %s: %v\n", strings.Join(nestedChain, " -> "), readErr)
			continue
		}
		nested, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			fmt.Fprintf(diagnostics, "[!] 无法读取嵌套 jar %s: %v\n", strings.Join(nestedChain, " -> "), err)
			continue
		}
		results = append(results, searchZip(nested, nestedChain, entryDepth, pattern, mode, maxDepth, depthWarningShown, diagnostics)...)
	}
	return results
}

func matches(name string, chain []string, pattern string, mode MatchMode) bool {
	switch mode {
	case Exact:
		return name == pattern
	case FilenameContains:
		return strings.Contains(path.Base(name), pattern)
	case PathSegmentContains:
		for _, part := range appendCopy(chain, name) {
			for _, segment := range strings.Split(strings.ReplaceAll(part, "\\", "/"), "/") {
				if strings.Contains(segment, pattern) {
					return true
				}
			}
		}
	}
	return false
}

func pathDepth(name string) int {
	depth := 0
	for _, segment := range strings.Split(strings.ReplaceAll(name, "\\", "/"), "/") {
		if segment != "" && segment != "." {
			depth++
		}
	}
	return depth
}

func appendCopy(parts []string, value string) []string {
	out := make([]string, len(parts)+1)
	copy(out, parts)
	out[len(parts)] = value
	return out
}
