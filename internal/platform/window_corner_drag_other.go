//go:build !windows

package platform

import "errors"

// InstallWindowCornerRadiusDrag is currently implemented by the Windows backend.
func InstallWindowCornerRadiusDrag(hwnd uintptr, getRadius func() int, setRadius func(int)) (func(), error) {
	return nil, errors.New("当前平台不支持拖动调整窗口圆角")
}

// InstallWindowCornerRadiusDragWithMinimum is currently implemented by the Windows backend.
func InstallWindowCornerRadiusDragWithMinimum(hwnd uintptr, getRadius func() int, setRadius func(int), minWidth, minHeight int) (func(), error) {
	return nil, errors.New("当前平台不支持拖动调整窗口圆角")
}

// InstallWindowRoundedFrame is currently implemented by the Windows backend.
func InstallWindowRoundedFrame(hwnd uintptr, getRadius func() int) (func(), error) {
	return nil, errors.New("当前平台不支持原生圆角窗口缩放")
}
