package voice

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"daystack/internal/apperr"
	"daystack/internal/settings"
	"daystack/internal/store"
)

func newService(t *testing.T) (*Service, *settings.Service, func()) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "voice.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	settingsSvc := settings.New(st.DB)
	dataDir := t.TempDir()
	return New(settingsSvc, dataDir), settingsSvc, func() { st.Close() }
}

func fakeCLI(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "whisper-cli")
	script := "#!/bin/sh\n" + body + "\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func fakeModel(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ggml-small.bin")
	if err := os.WriteFile(path, []byte("model"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func testWAV(seconds int) []byte {
	dataSize := 16000 * 2 * seconds
	data := make([]byte, 44+dataSize)
	copy(data[0:4], "RIFF")
	binary.LittleEndian.PutUint32(data[4:8], uint32(36+dataSize))
	copy(data[8:12], "WAVE")
	copy(data[12:16], "fmt ")
	binary.LittleEndian.PutUint32(data[16:20], 16)
	binary.LittleEndian.PutUint16(data[20:22], 1)
	binary.LittleEndian.PutUint16(data[22:24], 1)
	binary.LittleEndian.PutUint32(data[24:28], 16000)
	binary.LittleEndian.PutUint32(data[28:32], 32000)
	binary.LittleEndian.PutUint16(data[32:34], 2)
	binary.LittleEndian.PutUint16(data[34:36], 16)
	copy(data[36:40], "data")
	binary.LittleEndian.PutUint32(data[40:44], uint32(dataSize))
	return data
}

func codeOf(err error) string {
	var target *apperr.Error
	if errors.As(err, &target) {
		return target.Code
	}
	return ""
}

func configure(t *testing.T, settingsSvc *settings.Service, cli, model string) {
	t.Helper()
	ctx := context.Background()
	if err := settingsSvc.Set(ctx, KeyCLIPath, cli); err != nil {
		t.Fatal(err)
	}
	if err := settingsSvc.Set(ctx, KeyModel, model); err != nil {
		t.Fatal(err)
	}
	if err := settingsSvc.Set(ctx, KeyLanguage, "auto"); err != nil {
		t.Fatal(err)
	}
}

func TestStatusAndTranscribe(t *testing.T) {
	svc, settingsSvc, closeStore := newService(t)
	defer closeStore()
	ctx := context.Background()

	cli := fakeCLI(t, `printf '%s\n' '[00:00:00.000 --> 00:00:01.200] ৫০০ টাকা বাজার খরচ'`)
	model := fakeModel(t)
	configure(t, settingsSvc, cli, model)

	status, err := svc.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !status.Ready || status.CLIPath != cli || status.ModelPath != model {
		t.Fatalf("status = %+v", status)
	}
	if status.Language != "auto" || status.CloudEnabled {
		t.Errorf("defaults = language %q cloud %v", status.Language, status.CloudEnabled)
	}

	audio := base64.StdEncoding.EncodeToString(testWAV(1))
	result, err := svc.Transcribe(ctx, audio, "")
	if err != nil {
		t.Fatalf("transcribe: %v", err)
	}
	if result.Text != "৫০০ টাকা বাজার খরচ" {
		t.Errorf("text = %q", result.Text)
	}
	if result.DurationMS != 1000 {
		t.Errorf("duration = %d, want 1000", result.DurationMS)
	}
	if result.Language != "auto" || result.Engine != "whisper.cpp" {
		t.Errorf("result = %+v", result)
	}

	entries, err := os.ReadDir(filepath.Join(svc.dataDir, "voice"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("temporary audio was not removed: %d files", len(entries))
	}
}

func TestTranscribeNoSpeechAndEngineFailure(t *testing.T) {
	svc, settingsSvc, closeStore := newService(t)
	defer closeStore()
	ctx := context.Background()
	model := fakeModel(t)
	audio := base64.StdEncoding.EncodeToString(testWAV(1))

	configure(t, settingsSvc, fakeCLI(t, `printf '%s\n' '[BLANK_AUDIO]'`), model)
	if _, err := svc.Transcribe(ctx, audio, "en"); codeOf(err) != "voice_no_speech" {
		t.Fatalf("no speech code = %q, err = %v", codeOf(err), err)
	}

	configure(t, settingsSvc, fakeCLI(t, `echo "model load failed" >&2; exit 1`), model)
	if _, err := svc.Transcribe(ctx, audio, "en"); codeOf(err) != "voice_engine_failed" {
		t.Fatalf("engine failure code = %q, err = %v", codeOf(err), err)
	}
}

func TestTranscribeNotConfiguredAndBadAudio(t *testing.T) {
	svc, settingsSvc, closeStore := newService(t)
	defer closeStore()
	ctx := context.Background()

	if _, err := svc.Transcribe(ctx, base64.StdEncoding.EncodeToString(testWAV(1)), ""); codeOf(err) != "voice_not_configured" {
		t.Fatalf("not configured code = %q, err = %v", codeOf(err), err)
	}

	configure(t, settingsSvc, fakeCLI(t, `printf '%s\n' hello`), fakeModel(t))
	bad := base64.StdEncoding.EncodeToString([]byte("not a wav"))
	if _, err := svc.Transcribe(ctx, bad, "en"); codeOf(err) != "voice_audio_invalid" {
		t.Fatalf("bad audio code = %q, err = %v", codeOf(err), err)
	}
	if _, err := svc.Transcribe(ctx, "@@@", "en"); codeOf(err) != "voice_audio_invalid" {
		t.Fatalf("bad base64 code = %q, err = %v", codeOf(err), err)
	}
}

func TestSetValidation(t *testing.T) {
	svc, _, closeStore := newService(t)
	defer closeStore()
	ctx := context.Background()

	if err := svc.Set(ctx, KeyLanguage, "fr"); codeOf(err) != "voice_language_invalid" {
		t.Fatalf("language code = %q", codeOf(err))
	}
	if err := svc.Set(ctx, KeyCloud, "true"); codeOf(err) != "voice_cloud_unavailable" {
		t.Fatalf("cloud code = %q", codeOf(err))
	}
	if err := svc.Set(ctx, KeyCLIPath, "/does/not/exist"); codeOf(err) != "voice_path_not_found" {
		t.Fatalf("path code = %q", codeOf(err))
	}
	if err := svc.Set(ctx, KeyLanguage, "bn"); err != nil {
		t.Fatalf("valid language: %v", err)
	}
}

func TestCleanTranscript(t *testing.T) {
	output := "[00:00:00.000 --> 00:00:01.000]  ৫০০ টাকা\n[00:00:01.000 --> 00:00:02.000]  বাজার খরচ\n[BLANK_AUDIO]\n\n"
	if got := cleanTranscript(output); got != "৫০০ টাকা বাজার খরচ" {
		t.Fatalf("clean = %q", got)
	}
}

func TestInspectWAVRejectsWrongFormat(t *testing.T) {
	if _, err := inspectWAV(testWAV(1)); err != nil {
		t.Fatalf("valid wav: %v", err)
	}
	bad := testWAV(1)
	binary.LittleEndian.PutUint16(bad[22:24], 2) // stereo
	if _, err := inspectWAV(bad); err == nil {
		t.Fatal("stereo WAV should be rejected")
	}
	binary.LittleEndian.PutUint16(bad[22:24], 1)
	binary.LittleEndian.PutUint32(bad[24:28], 8000)
	if _, err := inspectWAV(bad); err == nil {
		t.Fatal("8 kHz WAV should be rejected")
	}
}

func TestCommandArgs(t *testing.T) {
	args := commandArgs("/models/ggml-small.bin", "/tmp/audio.wav", "bn")
	joined := strings.Join(args, " ")
	if joined != "-m /models/ggml-small.bin -f /tmp/audio.wav -l bn -nt" {
		t.Fatalf("args = %q", joined)
	}
}

func TestFindModelPreference(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ggml-base.bin"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ggml-small.bin"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := findModel(dir); filepath.Base(got) != "ggml-small.bin" {
		t.Fatalf("model = %q, want ggml-small.bin", got)
	}
}
