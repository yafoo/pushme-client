//go:build !windows

package platform

import (
	"context"
	"errors"
)

func Speak(context.Context, string) error {
	return errors.New("当前平台暂不支持语音播报")
}
