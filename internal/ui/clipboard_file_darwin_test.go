//go:build darwin

package ui

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseDarwinClipboardFilePaths(t *testing.T) {
	paths, err := parseDarwinClipboardFilePaths("/tmp/one file.pdf\r\n\n/tmp/two.mp4\n/tmp/one file.pdf\n/tmp/a/../b.txt\n")
	require.NoError(t, err)
	assert.Equal(t, []string{"/tmp/one file.pdf", "/tmp/two.mp4", "/tmp/b.txt"}, paths)
}

func TestParseDarwinClipboardFilePaths_Empty(t *testing.T) {
	paths, err := parseDarwinClipboardFilePaths("  \n\r\n ")
	require.NoError(t, err)
	assert.Empty(t, paths)
}

func TestParseDarwinClipboardFilePaths_RejectsNUL(t *testing.T) {
	_, err := parseDarwinClipboardFilePaths("/tmp/bad\x00name.txt\n")
	assert.Error(t, err)
}

func TestOsascriptFileListCmdArgv(t *testing.T) {
	cmd := osascriptFileListCmd(context.Background())
	assert.Equal(t, "osascript", cmd.Args[0])
	assert.Equal(t, "-l", cmd.Args[1])
	assert.Equal(t, "JavaScript", cmd.Args[2])
	assert.Equal(t, "-e", cmd.Args[3])
}
