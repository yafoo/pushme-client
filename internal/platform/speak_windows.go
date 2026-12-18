//go:build windows

package platform

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"
)

// Speak reads text aloud with Windows' built-in SAPI voice. The text is sent
// over stdin, never interpolated into the PowerShell program, so notification
// content cannot become script code.
func Speak(ctx context.Context, text string) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	const script = `$text = [Console]::In.ReadToEnd()
Add-Type -AssemblyName System.Speech
$voice = New-Object System.Speech.Synthesis.SpeechSynthesizer
try {
    $voice.SetOutputToDefaultAudioDevice()
    $voice.Speak($text)
} finally {
    $voice.Dispose()
}`
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Stdin = strings.NewReader(text)
	if err := cmd.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return errors.New("语音播报超时")
		}
		return err
	}
	return nil
}
