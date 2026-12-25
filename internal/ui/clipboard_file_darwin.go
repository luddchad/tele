//go:build darwin

package ui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const darwinClipboardFileScript = `
ObjC.import("AppKit");
const pb = $.NSPasteboard.generalPasteboard;
const items = pb.pasteboardItems;
const paths = [];
if (items) {
  for (let i = 0; i < items.count; i++) {
    const s = items.objectAtIndex(i).stringForType($.NSPasteboardTypeFileURL);
    if (s && !s.isNil()) {
      const u = $.NSURL.URLWithString(s);
      if (u && !u.isNil()) {
        const p = u.path;
        if (p && !p.isNil()) paths.push(ObjC.unwrap(p));
      }
    }
  }
}
paths.join("\n");
`

func osascriptFileListCmd(ctx context.Context) *exec.Cmd {
	return exec.CommandContext(ctx, "osascript", "-l", "JavaScript", "-e", darwinClipboardFileScript)
}

func parseDarwinClipboardFilePaths(out string) ([]string, error) {
	lines := strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n")
	paths := make([]string, 0, len(lines))
	seen := make(map[string]bool)
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.ContainsRune(line, '\x00') {
			return nil, fmt.Errorf("clipboard file path contains NUL")
		}
		clean := filepath.Clean(line)
		if seen[clean] {
			continue
		}
		seen[clean] = true
		paths = append(paths, clean)
	}
	return paths, nil
}

func readOSClipboardFiles() ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := osascriptFileListCmd(ctx).Output()
	if err != nil {
		// osascript itself failed; treat as no copied files so image/text paste still work.
		return nil, nil
	}
	candidates, err := parseDarwinClipboardFilePaths(string(out))
	if err != nil || len(candidates) == 0 {
		return nil, err
	}
	files := make([]string, 0, len(candidates))
	for _, p := range candidates {
		info, statErr := os.Stat(p)
		if statErr != nil || info.IsDir() {
			continue
		}
		files = append(files, p)
	}
	return files, nil
}
