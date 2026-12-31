//go:build windows

package platform

import (
	"context"
	"encoding/base64"
	"errors"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// Speak reads text aloud with Windows' built-in SAPI voice. The text is sent
// as Base64-encoded UTF-8 so neither the console code page nor PowerShell's
// stdin decoding can garble non-ASCII text. Base64 only contains characters
// that are inert inside a PowerShell single-quoted string, so notification
// content cannot become script code. The child console window is hidden so
// speaking does not flash a PowerShell window.
func Speak(ctx context.Context, text string) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	encoded := base64.StdEncoding.EncodeToString([]byte(text))
	script := `$text = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('` + encoded + `'))
Add-Type -AssemblyName System.Speech
$voice = New-Object System.Speech.Synthesis.SpeechSynthesizer
try {
    $voice.SetOutputToDefaultAudioDevice()
    $voice.Speak($text)
} finally {
    $voice.Dispose()
}`
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	// CREATE_NO_WINDOW: run PowerShell without allocating a console window.
	const createNoWindow = 0x08000000
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	if err := cmd.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return errors.New("语音播报超时")
		}
		return err
	}
	return nil
}
