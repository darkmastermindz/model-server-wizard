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
	Role             string `json:"role,omitempty"`
	Alias            string `json:"alias"`
	Transport        string `json:"transport"`
	Hostname         string `json:"hostname"`
	WireGuardMiniIP  string `json:"wireguard_mini_ip,omitempty"`
	TeleportHost     string `json:"teleport_host,omitempty"`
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
	if c.Transport == "unifi-teleport-ssh" {
		return c.TeleportHost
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
		Role:             "client",
		Alias:            "model-mini",
		Transport:        "direct-ssh",
		KeyPath:          "~/.ssh/id_ecdsa_sk_model-mini",
		LocalOllama:      "~/.ollama/models",
		LocalHuggingFace: "~/.cache/huggingface/hub",
	}
}

func (c Config) Validate() error {
	if c.Role == "" {
		c.Role = "client"
	}
	if c.Role == "server" {
		switch {
		case !IsSafeServerRoot(c.RemoteRoot, runtime.GOOS):
			return errors.New("server model root must be an absolute native path without control characters")
		default:
			return nil
		}
	}
	if c.Role != "client" {
		return errors.New("role must be client or server")
	}
	switch {
	case !aliasPattern.MatchString(c.Alias):
		return errors.New("SSH alias must be 1-63 letters, digits, dots, underscores, or hyphens")
	case c.Transport != "direct-ssh" && c.Transport != "wireguard-ssh" && c.Transport != "unifi-teleport-ssh":
		return errors.New("transport must be direct-ssh, wireguard-ssh, or unifi-teleport-ssh")
	case c.Hostname == "" || !hostPattern.MatchString(c.Hostname):
		return errors.New("mini hostname/IP contains unsupported characters")
	case c.Transport == "wireguard-ssh" && net.ParseIP(c.WireGuardMiniIP) == nil:
		return errors.New("WireGuard SSH transport requires the mini's WireGuard IP address")
	case c.Transport == "wireguard-ssh" && net.ParseIP(c.WireGuardMiniIP).IsUnspecified():
		return errors.New("WireGuard SSH transport cannot use an unspecified IP address")
	case c.Transport == "unifi-teleport-ssh" && (c.TeleportHost == "" || !hostPattern.MatchString(c.TeleportHost)):
		return errors.New("UniFi Teleport SSH transport requires the server's Teleport-reachable hostname/IP")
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

func IsSafeServerRoot(value, goos string) bool {
	if !IsSafeLocalPath(value) {
		return false
	}
	expanded := ExpandHome(value)
	if goos == "windows" {
		return regexp.MustCompile(`^[A-Za-z]:[\\/](.*)$`).MatchString(expanded) ||
			strings.HasPrefix(expanded, `\\`)
	}
	return strings.HasPrefix(expanded, "/")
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

func ToolPath(name string) string {
	path, _ := resolveTool(name)
	return path
}

func resolveTool(name string) (string, bool) {
	candidates := []string{}
	if runtime.GOOS == "windows" {
		candidates = append(candidates,
			filepath.Join(os.Getenv("ProgramFiles"), "Git", "usr", "bin", name+".exe"),
			filepath.Join(os.Getenv("ProgramFiles"), "Git", "bin", name+".exe"),
		)
	}
	candidates = append(candidates,
		"/usr/bin/"+name,
		"/usr/sbin/"+name,
		"/opt/homebrew/bin/"+name,
		"/opt/homebrew/sbin/"+name,
		"/usr/local/bin/"+name,
		"/usr/local/sbin/"+name,
	)
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() && info.Mode().Perm()&0111 != 0 {
			return candidate, true
		}
	}
	if path, err := exec.LookPath(name); err == nil {
		return path, true
	}
	return name, false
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
		Name: ToolPath("ssh"),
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
		Name: ToolPath("ssh-copy-id"),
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
	return Command{Name: ToolPath("ssh"), Args: []string{c.Alias, remote}}
}

func RsyncCommand(c Config, source, destination string, dryRun bool) Command {
	args := []string{"-aP", "--partial"}
	if dryRun {
		args = append(args, "--dry-run", "--itemize-changes")
	}
	args = append(args, strings.TrimRight(source, "/")+"/", c.Alias+":"+destination+"/")
	return Command{Name: ToolPath("rsync"), Args: args}
}

func OllamaMigration(c Config, dryRun bool) Command {
	return RsyncCommand(c, ExpandHome(c.LocalOllama), c.OllamaDir(), dryRun)
}

func HuggingFaceMigration(c Config, dryRun bool) Command {
	return RsyncCommand(c, ExpandHome(c.LocalHuggingFace), c.HuggingFaceDir(), dryRun)
}

func TunnelCommand(c Config) Command {
	return Command{
		Name: ToolPath("ssh"),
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
		{Name: ToolPath("curl"), Args: []string{"--fail", "--silent", "--show-error", "--max-time", "5", "http://127.0.0.1:11434/api/tags"}},
		{Name: ToolPath("curl"), Args: []string{"--fail", "--silent", "--show-error", "--max-time", "5", "http://127.0.0.1:9931/v1/models"}},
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
		results = append(results, CheckResult{OK: true, Message: "Using a manual or platform-native SSH identity on " + runtime.GOOS + "; Apple provider enrollment is unavailable."})
	} else {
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
	}
	for _, name := range []string{"ssh", "ssh-keygen", "ssh-copy-id", "rsync", "curl", "lsof"} {
		if path, ok := resolveTool(name); !ok {
			results = append(results, CheckResult{OK: false, Message: name + " is unavailable."})
		} else {
			results = append(results, CheckResult{OK: true, Message: name + " is available at " + path + "."})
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
	if c.Role == "" {
		c.Role = "client"
	}
	if c.Transport == "" {
		c.Transport = "direct-ssh"
	}
	if err := c.Validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}

func PrepareLocalDirectories(c Config) ([]string, error) {
	directories := []string{ExpandHome(c.OllamaDir()), ExpandHome(c.HuggingFaceDir())}
	for _, directory := range directories {
		if err := os.MkdirAll(directory, 0700); err != nil {
			return nil, fmt.Errorf("create %s: %w", directory, err)
		}
	}
	return directories, nil
}

func LocalServerPreflight(_ Config) []CheckResult {
	results := []CheckResult{}
	results = append(results, CheckResult{OK: true, Message: "Local server platform detected: " + runtime.GOOS + " " + runtime.GOARCH + "."})
	tools := []string{"curl"}
	if runtime.GOOS != "windows" {
		tools = append(tools, "lsof")
	}
	for _, name := range tools {
		if path, ok := resolveTool(name); !ok {
			results = append(results, CheckResult{OK: false, Message: name + " is unavailable."})
		} else {
			results = append(results, CheckResult{OK: true, Message: name + " is available at " + path + "."})
		}
	}
	for _, engine := range []string{"ollama", "llama-server"} {
		if path, ok := resolveTool(engine); !ok {
			results = append(results, CheckResult{OK: false, Message: engine + " was not found in PATH; install it before serving models."})
		} else {
			results = append(results, CheckResult{OK: true, Message: engine + " found at " + path + "."})
		}
	}
	return results
}

func LocalEngineProbeCommand() Command {
	if runtime.GOOS == "windows" {
		return Command{
			Name: "powershell.exe",
			Args: []string{"-NoProfile", "-Command", "Get-Command ollama,llama-server -ErrorAction SilentlyContinue | Select-Object Name,Source; Get-NetTCPConnection -State Listen -LocalPort 11434,9931 -ErrorAction SilentlyContinue | Select-Object LocalAddress,LocalPort,OwningProcess"},
		}
	}
	return Command{
		Name: "/bin/sh",
		Args: []string{
			"-c",
			"printf 'ollama='; command -v ollama || true; printf '\\nllama-server='; command -v llama-server || true; printf '\\nlisteners:\\n'; LSOF=$(command -v lsof || printf /usr/sbin/lsof); \"$LSOF\" -nP -iTCP:11434 -iTCP:9931 -sTCP:LISTEN || true",
		},
	}
}

func MissingPrerequisitePackages(role string) []string {
	tools := map[string]string{
		"rsync":       "rsync",
		"curl":        "curl",
		"lsof":        "lsof",
		"ssh":         "openssh",
		"ssh-keygen":  "openssh",
		"ssh-copy-id": "openssh",
	}
	names := []string{"ssh", "ssh-keygen", "ssh-copy-id", "rsync", "curl", "lsof"}
	if role == "server" {
		tools = map[string]string{
			"curl":         "curl",
			"lsof":         "lsof",
			"ollama":       "ollama",
			"llama-server": "llama.cpp",
		}
		names = []string{"curl", "ollama", "llama-server"}
		delete(tools, "lsof")
		if runtime.GOOS != "windows" {
			names = append(names, "lsof")
			tools["lsof"] = "lsof"
		}
	}
	packages := []string{}
	seen := map[string]bool{}
	for _, name := range names {
		if _, ok := resolveTool(name); ok {
			continue
		}
		packageName := tools[name]
		if !seen[packageName] {
			seen[packageName] = true
			packages = append(packages, packageName)
		}
	}
	return packages
}

func PrerequisiteInstallCommand(role string) (Command, []string) {
	packages := MissingPrerequisitePackages(role)
	if len(packages) == 0 {
		return Command{Name: ToolPath("true")}, packages
	}
	if runtime.GOOS != "darwin" {
		return Command{Name: ""}, packages
	}
	packageArgs := ""
	for _, packageName := range packages {
		packageArgs += " " + ShellQuote(packageName)
	}
	script := `set -e
if ! command -v brew >/dev/null 2>&1 && [ ! -x /opt/homebrew/bin/brew ] && [ ! -x /usr/local/bin/brew ]; then
  /bin/bash -c "$(/usr/bin/curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"
fi
if [ -x /opt/homebrew/bin/brew ]; then BREW=/opt/homebrew/bin/brew
elif [ -x /usr/local/bin/brew ]; then BREW=/usr/local/bin/brew
else BREW=$(command -v brew)
fi
"$BREW" install` + packageArgs
	return Command{Name: "/bin/zsh", Args: []string{"-lc", script}}, packages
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
