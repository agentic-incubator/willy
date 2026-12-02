//go:build !windows

package secret

import "errors"

var errNotWindows = errors.New("the Windows Credential Manager exists only on Windows")

func credWrite(string, string, []byte) error { return errNotWindows }
func credRead(string) ([]byte, error)        { return nil, errNotWindows }
func credDelete(string) error                { return errNotWindows }
