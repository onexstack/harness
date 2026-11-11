// Copyright 2026 Lingfei Kong <colin404@foxmail.com>. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build windows

package agent

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// materializeScript creates the helper with FILE_FLAG_DELETE_ON_CLOSE. The
// handle stays open while node reads the path, and closing it deletes the file.
// Windows has no equivalent of /dev/fd/N for a script path.
func materializeScript(content string) (string, []*os.File, func(), error) {
	path := filepath.Join(os.TempDir(), fmt.Sprintf("harness-agent-%d.mjs", os.Getpid()))
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", nil, nil, err
	}

	handle, err := windows.CreateFile(
		name,
		windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_DELETE,
		nil,
		windows.CREATE_ALWAYS,
		windows.FILE_ATTRIBUTE_TEMPORARY|windows.FILE_FLAG_DELETE_ON_CLOSE,
		0,
	)
	if err != nil {
		return "", nil, nil, err
	}

	file := os.NewFile(uintptr(handle), path)
	if _, err := file.WriteString(content); err != nil {
		_ = file.Close()
		return "", nil, nil, err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		_ = file.Close()
		return "", nil, nil, err
	}

	return path, nil, func() { _ = file.Close() }, nil
}
