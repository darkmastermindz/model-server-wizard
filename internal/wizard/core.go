package wizard

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	AppleSecurityKeyProvider = "/usr/lib/ssh-keychain.dylib"
	ManagedStart             = "# BEGIN model-server-wizard managed block"
	ManagedEnd               = "# END model-server-wizard managed block"
)

var (
	aliasPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`)
	userPattern  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9._-]{0,31}$`)
	hostPattern  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-:]{0,251}$`)
)

type Config struct {
	Alias            string `json:"alias"`
	Transport        string `json:"transport"`
	Hostname         string `json:"hostname"`
	WireGuardMiniIP  string `json:"wireguard_mini_ip,omitempty"`
	Username         string `json:"username"`
	RemoteRoot       string `json:"remote_root"`
	KeyPath          string `json:"key_path"`
	LocalOllama      string `json:"local_ollama"`
	LocalHuggingFace string `json:"local_hugging_face"`
}

func (c Config) EffectiveHost() string {
	if c.Transport == "wireguard-ssh" {
		return c.WireGuardMiniIP
	}
	return c.Hostname
}

func (c Config) OllamaDir() string {
	return filepath.Join(c.RemoteRoot, "ollama")
}

func (c Config) HuggingFaceDir() string {
	return filepath.Join(c.RemoteRoot, "huggingface", "hub")
}

func DefaultConfig() Config {
	return Config{
		Alias:            "model-mini",
		Transport:        "direct-ssh",
		KeyPath:          "~/.ssh/id_ecdsa_sk_model-mini",
		LocalOllama:      "~/.ollama/models",
		LocalHuggingFace: "~/.cache/huggingface/hub",
	}
}

func (c Config) Validate() error {
	switch {
	case !aliasPattern.MatchString(c.Alias):
		return errors.New("SSH alias must be 1-63 letters, digits, dots, underscores, or hyphens")
	case c.Transport != "direct-ssh" && c.Transport != "wireguard-ssh":
		return errors.New("transport must be direct-ssh or wireguard-ssh")
	case c.Hostname == "" || !hostPattern.MatchString(c.Hostname):
		return errors.New("mini hostname/IP contains unsupported characters")
	case c.Transport == "wireguard-ssh" && net.ParseIP(c.WireGuardMiniIP) == nil:
		return errors.New("WireGuard SSH transport requires the mini's WireGuard IP address")
	case c.Transport == "wireguard-ssh" && net.ParseIP(c.WireGuardMiniIP).IsUnspecified():
		return errors.New("WireGuard SSH transport cannot use an unspecified IP address")
	case !userPattern.MatchString(c.Username):
		return errors.New("mini username must use a simple macOS account name")
	case !IsSafeRemotePath(c.RemoteRoot):
		return errors.New("remote model root must be an absolute path using letters, digits, slash, dot, underscore, plus, hyphen, or tilde")
	case !IsSafeLocalPath(c.KeyPath):
		return errors.New("key path is empty or contains control characters")
	case !IsSafeLocalPath(c.LocalOllama):
		return errors.New("local Ollama path is empty or contains control characters")
	case !IsSafeLocalPath(c.LocalHuggingFace):
		return errors.New("local Hugging Face path is empty or contains control characters")
	case CleanComparablePath(c.LocalOllama) == CleanComparablePath(c.LocalHuggingFace):
		return errors.New("Ollama and Hugging Face source paths must be different")
	}
	return nil
}

func IsSafeLocalPath(value string) bool {
	return value != "" && !strings.ContainsRune(value, '\x00') && !hasControl(value)
}

func IsSafeRemotePath(value string) bool {
	if value == "" || hasControl(value) || !strings.HasPrefix(value, "/") || strings.Contains(value, ":") {
		return false
	}
	return strings.IndexFunc(value, func(r rune) bool {
		return !(unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("/._~+-", r))
	}) == -1
}

func hasControl(value string) bool {
	return strings.IndexFunc(value, unicode.IsControl) >= 0
}

func CleanComparablePath(value string) string {
	return filepath.Clean(ExpandHome(value))
}

func ExpandHome(value string) string {
	if value != "~" && !strings.HasPrefix(value, "~/") {
		return value
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return value
	}
	if value == "~" {
		return home
	}
	return filepath.Join(home, strings.TrimPrefix(value, "~/"))
}

func ShellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

type Command struct {
	Name string
	Args []string
}

func (c Command) String() string {
	parts := append([]string{c.Name}, c.Args...)
	for i := range parts {
		parts[i] = ShellQuote(parts[i])
	}
	return strings.Join(parts, " ")
}

func ConnectionCommand(c Config) Command {
	return Command{
		Name: "/usr/bin/ssh",
		Args: []string{
			"-o", "StrictHostKeyChecking=ask",
			"-o", "ConnectionAttempts=1",
			"-o", "ConnectTimeout=15",
			c.Username + "@" + c.EffectiveHost(),
			"true",
		},
	}
}

func EnrollCommand(c Config) Command {
	return Command{
		Name: "/usr/bin/ssh-keygen",
		Args: []string{
			"-t", "ecdsa-sk",
			"-f", ExpandHome(c.KeyPath),
			"-C", c.Alias,
			"-O", "resident",
			"-O", "application=ssh:" + c.Alias,
			"-O", "provider=" + AppleSecurityKeyProvider,
		},
	}
}

func InstallPublicKeyCommand(c Config) Command {
	return Command{
		Name: "/usr/bin/ssh-copy-id",
		Args: []string{
			"-i", ExpandHome(c.KeyPath) + ".pub",
			"-o", "StrictHostKeyChecking=yes",
			c.Username + "@" + c.EffectiveHost(),
		},
	}
}

func ManagedSSHBlock(c Config) string {
	return strings.Join([]string{
		ManagedStart,
		"Host " + c.Alias,
		"  HostName " + c.EffectiveHost(),
		"  User " + c.Username,
		"  IdentityFile " + sshConfigQuote(ExpandHome(c.KeyPath)),
		"  IdentitiesOnly yes",
		"  ForwardAgent no",
		"  ServerAliveInterval 30",
		"  ServerAliveCountMax 6",
		"  SecurityKeyProvider " + AppleSecurityKeyProvider,
		ManagedEnd,
	}, "\n") + "\n"
}

func sshConfigQuote(value string) string {
	if !strings.ContainsAny(value, " \t\"\\") {
		return value
	}
	return strconv.Quote(value)
}

func UpdateManagedSSHConfig(existing string, c Config) string {
	start := strings.Index(existing, ManagedStart)
	end := strings.Index(existing, ManagedEnd)
	block := ManagedSSHBlock(c)
	if start >= 0 && end >= start {
		afterEnd := end + len(ManagedEnd)
		if afterEnd < len(existing) && existing[afterEnd] == '\r' {
			afterEnd++
		}
		if afterEnd < len(existing) && existing[afterEnd] == '\n' {
			afterEnd++
		}
		return strings.TrimRight(existing[:start], "\r\n") + "\n\n" + block + existing[afterEnd:]
	}
	return strings.TrimRight(existing, "\r\n") + "\n\n" + block
}

func ApplyManagedSSHConfig(c Config, configPath string) error {
	configPath = ExpandHome(configPath)
	existing, err := os.ReadFile(configPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read SSH config: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(configPath), 0700); err != nil {
		return fmt.Errorf("create SSH directory: %w", err)
	}
	startCount := strings.Count(string(existing), ManagedStart)
	endCount := strings.Count(string(existing), ManagedEnd)
	if startCount != endCount || startCount > 1 ||
		(startCount == 1 && strings.Index(string(existing), ManagedStart) > strings.Index(string(existing), ManagedEnd)) {
		return errors.New("SSH config contains an incomplete or duplicate managed block; repair its boundary markers manually")
	}
	updated := UpdateManagedSSHConfig(string(existing), c)
	mode := os.FileMode(0600)
	if info, statErr := os.Stat(configPath); statErr == nil {
		mode = info.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(configPath), ".model-server-wizard-*")
	if err != nil {
		return fmt.Errorf("create temporary SSH config: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.WriteString(updated); err != nil {
		tmp.Close()
		return fmt.Errorf("write temporary SSH config: %w", err)
	}
	if err := tmp.Chmod(mode & 0777); err != nil {
		tmp.Close()
		return fmt.Errorf("set SSH config permissions: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary SSH config: %w", err)
	}
	if err := os.Rename(tmpName, configPath); err != nil {
		return fmt.Errorf("replace SSH config: %w", err)
	}
	return nil
}

func RemoteMkdirCommand(c Config) Command {
	remote := "umask 077 && mkdir -p -- " + ShellQuote(c.OllamaDir()) + " " + ShellQuote(c.HuggingFaceDir())
	return Command{Name: "/usr/bin/ssh", Args: []string{c.Alias, remote}}
}

func RsyncCommand(c Config, source, destination string, dryRun bool) Command {
	args := []string{"-aP", "--partial"}
	if dryRun {
		args = append(args, "--dry-run", "--itemize-changes")
	}
	args = append(args, strings.TrimRight(source, "/")+"/", c.Alias+":"+destination+"/")
	return Command{Name: "/usr/bin/rsync", Args: args}
}

func OllamaMigration(c Config, dryRun bool) Command {
	return RsyncCommand(c, ExpandHome(c.LocalOllama), c.OllamaDir(), dryRun)
}

func HuggingFaceMigration(c Config, dryRun bool) Command {
	return RsyncCommand(c, ExpandHome(c.LocalHuggingFace), c.HuggingFaceDir(), dryRun)
}

func TunnelCommand(c Config) Command {
	return Command{
		Name: "/usr/bin/ssh",
		Args: []string{
			"-N", "-T",
			"-o", "ExitOnForwardFailure=yes",
			"-L", "127.0.0.1:11434:127.0.0.1:11434",
			"-L", "127.0.0.1:9931:127.0.0.1:9931",
			c.Alias,
		},
	}
}

func APIProbeCommands() []Command {
	return []Command{
		{Name: "/usr/bin/curl", Args: []string{"--fail", "--silent", "--show-error", "--max-time", "5", "http://127.0.0.1:11434/api/tags"}},
		{Name: "/usr/bin/curl", Args: []string{"--fail", "--silent", "--show-error", "--max-time", "5", "http://127.0.0.1:9931/v1/models"}},
	}
}

type CheckResult struct {
	OK      bool
	Message string
}

func RunCommand(command Command) (string, error) {
	cmd := exec.Command(command.Name, command.Args...)
	data, err := cmd.CombinedOutput()
	return string(data), err
}

func AppleProviderPreflight() []CheckResult {
	results := []CheckResult{}
	if runtime.GOOS != "darwin" {
		return []CheckResult{{OK: false, Message: "Apple SSH provider enrollment is available only on macOS."}}
	}
	version, err := exec.Command("/usr/bin/sw_vers", "-productVersion").Output()
	parsed := strings.TrimSpace(string(version))
	major, majorErr := parseMajorVersion(parsed)
	switch {
	case err != nil || majorErr != nil:
		results = append(results, CheckResult{OK: false, Message: "Could not determine the macOS version."})
	case major < 26:
		results = append(results, CheckResult{OK: false, Message: fmt.Sprintf("macOS %s is unsupported for automatic Apple-provider enrollment; use a manual FIDO key workflow.", parsed)})
	default:
		results = append(results, CheckResult{OK: true, Message: fmt.Sprintf("macOS %s meets the documented provider target.", parsed)})
	}
	if info, err := os.Stat(AppleSecurityKeyProvider); err != nil || info.IsDir() {
		results = append(results, CheckResult{OK: false, Message: "Apple SecurityKeyProvider was not found at " + AppleSecurityKeyProvider + "."})
	} else {
		results = append(results, CheckResult{OK: true, Message: "Apple SecurityKeyProvider exists at " + AppleSecurityKeyProvider + "."})
	}
	for _, name := range []string{"/usr/bin/ssh", "/usr/bin/ssh-keygen", "/usr/bin/ssh-copy-id", "/usr/bin/rsync", "/usr/bin/curl", "/usr/sbin/lsof"} {
		if _, err := os.Stat(name); err != nil {
			results = append(results, CheckResult{OK: false, Message: name + " is unavailable."})
		} else {
			results = append(results, CheckResult{OK: true, Message: name + " is available."})
		}
	}
	return results
}

func AppleEnrollmentSupported() bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	version, err := exec.Command("/usr/bin/sw_vers", "-productVersion").Output()
	if err != nil {
		return false
	}
	major, err := parseMajorVersion(strings.TrimSpace(string(version)))
	if err != nil || major < 26 {
		return false
	}
	info, err := os.Stat(AppleSecurityKeyProvider)
	if err != nil || info.IsDir() {
		return false
	}
	for _, name := range []string{"/usr/bin/ssh", "/usr/bin/ssh-keygen"} {
		if _, err := os.Stat(name); err != nil {
			return false
		}
	}
	return true
}

func parseMajorVersion(value string) (int, error) {
	part, _, _ := strings.Cut(value, ".")
	return strconv.Atoi(part)
}

func SaveConfig(c Config, path string) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	path = ExpandHome(path)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		return err
	}
	return os.Chmod(path, 0600)
}

func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(ExpandHome(path))
	if err != nil {
		return Config{}, err
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}
	if c.Transport == "" {
		c.Transport = "direct-ssh"
	}
	if err := c.Validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}

func ProbeHTTP(rawURL string) (string, error) {
	parsedHost, err := urlLoopbackHost(rawURL)
	if err != nil {
		return "", err
	}
	transport := &http.Transport{
		Proxy:       nil,
		DialContext: (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
	}
	client := &http.Client{Timeout: 5 * time.Second, Transport: transport}
	request, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	request.Host = parsedHost
	response, err := client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", fmt.Errorf("endpoint returned %s", response.Status)
	}
	return response.Status, nil
}

func urlLoopbackHost(rawURL string) (string, error) {
	switch {
	case rawURL == "http://127.0.0.1:11434/api/tags":
		return "127.0.0.1:11434", nil
	case rawURL == "http://127.0.0.1:9931/v1/models":
		return "127.0.0.1:9931", nil
	default:
		return "", errors.New("refusing to probe a non-approved loopback endpoint")
	}
}
