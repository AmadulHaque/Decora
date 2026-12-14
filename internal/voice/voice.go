package voice

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"daystack/internal/apperr"
	"daystack/internal/settings"
)

const (
	KeyCLIPath  = "voice_cli_path"
	KeyModel    = "voice_model_path"
	KeyLanguage = "voice_language"
	KeyCloud    = "voice_cloud"

	maxAudioBytes = 40 * 1024 * 1024
)

type Status struct {
	Ready        bool   `json:"ready"`
	Engine       string `json:"engine"`
	CLIPath      string `json:"cliPath"`
	ModelPath    string `json:"modelPath"`
	Language     string `json:"language"`
	CloudEnabled bool   `json:"cloudEnabled"`
	Message      string `json:"message"`
	ModelsDir    string `json:"modelsDir"`
}

type Result struct {
	Text       string `json:"text"`
	Language   string `json:"language"`
	DurationMS int64  `json:"durationMs"`
	Engine     string `json:"engine"`
}

type Service struct {
	settings *settings.Service
	dataDir  string
}

func New(settingsSvc *settings.Service, dataDir string) *Service {
	return &Service{settings: settingsSvc, dataDir: dataDir}
}

// Status reports whether a local whisper.cpp program and model are available.
func (s *Service) Status(ctx context.Context) (Status, error) {
	modelsDir := filepath.Join(s.dataDir, "models")
	out := Status{Engine: "whisper.cpp", ModelsDir: modelsDir}
	out.CLIPath = strings.TrimSpace(s.setting(ctx, KeyCLIPath))
	if out.CLIPath == "" {
		out.CLIPath = findCLI()
	}
	out.ModelPath = strings.TrimSpace(s.setting(ctx, KeyModel))
	if out.ModelPath == "" {
		out.ModelPath = findModel(modelsDir)
	}
	out.Language = strings.TrimSpace(s.setting(ctx, KeyLanguage))
	if out.Language == "" {
		out.Language = "auto"
	}
	out.CloudEnabled = s.setting(ctx, KeyCloud) == "true"
	out.Ready = isFile(out.CLIPath) && isFile(out.ModelPath)
	switch {
	case out.CLIPath == "":
		out.Message = "Install whisper.cpp and choose the program in Voice settings."
	case !isFile(out.CLIPath):
		out.Message = "The configured whisper.cpp program was not found."
	case out.ModelPath == "":
		out.Message = "Choose a GGML model (for example ggml-small.bin) in Voice settings."
	case !isFile(out.ModelPath):
		out.Message = "The configured GGML model was not found."
	default:
		out.Message = "Ready — audio is transcribed locally on this device."
	}
	return out, nil
}

func (s *Service) Set(ctx context.Context, key, value string) error {
	value = strings.TrimSpace(value)
	switch key {
	case KeyCLIPath, KeyModel:
		if value != "" && !isFile(value) {
			return apperr.New("voice_path_not_found", "that file was not found")
		}
	case KeyLanguage:
		if value != "" && value != "auto" && value != "en" && value != "bn" {
			return apperr.New("voice_language_invalid", "language must be auto, en or bn")
		}
	case KeyCloud:
		if value == "true" {
			return apperr.New("voice_cloud_unavailable",
				"cloud transcription is not available yet; audio stays on this device")
		}
		value = "false"
	default:
		return apperr.New("voice_setting_invalid", "unknown voice setting")
	}
	return s.settings.Set(ctx, key, value)
}

// Transcribe runs whisper.cpp on a 16 kHz mono WAV and returns the text. The
// audio is written to a private temp file and removed immediately afterwards.
func (s *Service) Transcribe(ctx context.Context, audioBase64, language string) (Result, error) {
	status, err := s.Status(ctx)
	if err != nil {
		return Result{}, err
	}
	if !status.Ready {
		return Result{}, apperr.New("voice_not_configured", status.Message)
	}
	if language == "" {
		language = status.Language
	}
	if language != "auto" && language != "en" && language != "bn" {
		language = "auto"
	}

	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(audioBase64))
	if err != nil || len(raw) == 0 {
		return Result{}, apperr.New("voice_audio_invalid", "the recording could not be read")
	}
	if len(raw) > maxAudioBytes {
		return Result{}, apperr.New("voice_audio_too_large", "the recording is too long")
	}
	info, err := inspectWAV(raw)
	if err != nil {
		return Result{}, apperr.New("voice_audio_invalid", err.Error())
	}

	tempDir := filepath.Join(s.dataDir, "voice")
	if err := os.MkdirAll(tempDir, 0o700); err != nil {
		return Result{}, err
	}
	file, err := os.CreateTemp(tempDir, "voice-*.wav")
	if err != nil {
		return Result{}, err
	}
	name := file.Name()
	if _, err := file.Write(raw); err != nil {
		file.Close()
		os.Remove(name)
		return Result{}, err
	}
	file.Close()
	defer os.Remove(name)

	runCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	args := commandArgs(status.ModelPath, name, language)
	cmd := exec.CommandContext(runCtx, status.CLIPath, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	if runCtx.Err() == context.DeadlineExceeded {
		return Result{}, apperr.New("voice_timeout", "transcription took too long; try a shorter recording")
	}
	if runErr != nil {
		detail := tail(strings.TrimSpace(stderr.String()), 240)
		message := "whisper.cpp could not transcribe this recording"
		if detail != "" {
			message += ": " + detail
		}
		return Result{}, apperr.New("voice_engine_failed", message)
	}

	text := cleanTranscript(stdout.String())
	if text == "" {
		return Result{}, apperr.New("voice_no_speech",
			"no speech was recognized; try again closer to the microphone")
	}
	return Result{
		Text:       text,
		Language:   language,
		DurationMS: info.durationMS,
		Engine:     "whisper.cpp",
	}, nil
}

func commandArgs(model, wav, language string) []string {
	return []string{"-m", model, "-f", wav, "-l", language, "-nt"}
}

func (s *Service) setting(ctx context.Context, key string) string {
	value, ok, err := s.settings.Get(ctx, key)
	if err != nil || !ok {
		return ""
	}
	return value
}

func findCLI() string {
	for _, name := range []string{"whisper-cli", "whisper-cpp", "whisper"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	for _, path := range []string{
		"/opt/homebrew/bin/whisper-cli",
		"/usr/local/bin/whisper-cli",
		"/opt/homebrew/bin/whisper-cpp",
		"/usr/local/bin/whisper-cpp",
	} {
		if isFile(path) {
			return path
		}
	}
	return ""
}

func findModel(modelsDir string) string {
	for _, name := range []string{"ggml-small.bin", "ggml-base.bin", "ggml-tiny.bin", "ggml-medium.bin"} {
		path := filepath.Join(modelsDir, name)
		if isFile(path) {
			return path
		}
	}
	entries, err := os.ReadDir(modelsDir)
	if err != nil {
		return ""
	}
	var matches []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, "ggml-") && strings.HasSuffix(name, ".bin") {
			matches = append(matches, filepath.Join(modelsDir, name))
		}
	}
	sort.Strings(matches)
	if len(matches) > 0 {
		return matches[0]
	}
	return ""
}

func isFile(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

var timestampPrefix = regexp.MustCompile(`^\s*\[[0-9:.]+\s*-->\s*[0-9:.]+\]\s*`)

// cleanTranscript keeps speech lines and drops timestamps and blank markers.
func cleanTranscript(output string) string {
	var parts []string
	for _, line := range strings.Split(output, "\n") {
		line = timestampPrefix.ReplaceAllString(line, "")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)
		if strings.Contains(lower, "blank_audio") || lower == "(music)" || lower == "[music]" {
			continue
		}
		if strings.HasPrefix(lower, "whisper_") || strings.HasPrefix(lower, "system_info") ||
			strings.HasPrefix(lower, "error:") {
			continue
		}
		parts = append(parts, line)
	}
	return strings.Join(parts, " ")
}

type wavInfo struct {
	SampleRate int
	Channels   int
	Bits       int
	durationMS int64
}

// inspectWAV validates the PCM format used by the recorder and returns its
// duration. Only 16-bit mono PCM at 16 kHz is accepted.
func inspectWAV(data []byte) (wavInfo, error) {
	var info wavInfo
	if len(data) < 44 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return info, errors.New("the recording is not a WAV file")
	}
	format, channels, rate, bits := 0, 0, 0, 0
	dataSize := -1
	pos := 12
	for pos+8 <= len(data) {
		id := string(data[pos : pos+4])
		size := int(binary.LittleEndian.Uint32(data[pos+4 : pos+8]))
		body := pos + 8
		if size < 0 || body+size > len(data) {
			size = len(data) - body
		}
		switch id {
		case "fmt ":
			if size < 16 {
				return info, errors.New("the WAV format chunk is too short")
			}
			format = int(binary.LittleEndian.Uint16(data[body : body+2]))
			channels = int(binary.LittleEndian.Uint16(data[body+2 : body+4]))
			rate = int(binary.LittleEndian.Uint32(data[body+4 : body+8]))
			bits = int(binary.LittleEndian.Uint16(data[body+14 : body+16]))
		case "data":
			dataSize = size
		}
		pos = body + size
		if size%2 == 1 {
			pos++
		}
		if dataSize >= 0 && format != 0 {
			break
		}
	}
	if format != 1 || channels != 1 || rate != 16000 || bits != 16 {
		return info, errors.New("recordings must be 16 kHz mono 16-bit PCM")
	}
	if dataSize <= 0 {
		return info, errors.New("the recording is empty")
	}
	info = wavInfo{
		SampleRate: rate,
		Channels:   channels,
		Bits:       bits,
		durationMS: int64(dataSize) * 1000 / int64(rate*channels*2),
	}
	return info, nil
}

func tail(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return "…" + value[len(value)-max:]
}
