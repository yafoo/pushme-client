//go:build !windows

package platform

import "errors"

// SetWindowCornerRadius is currently implemented by the Windows backend.
func SetWindowCornerRadius(hwnd uintptr, radius int) error {
	return errors.New("当前平台不支持调整窗口圆角")
}
