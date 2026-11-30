package wizard

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func validConfig() Config {
	return Config{
		Alias:            "model-mini",
		Transport:        "direct-ssh",
		Hostname:         "mini.local",
		Username:         "mini",
		RemoteRoot:       "/srv/ai-models",
		KeyPath:          "~/.ssh/id_ecdsa_sk_model-mini",
		LocalOllama:      "~/.ollama/models",
		LocalHuggingFace: "~/.cache/huggingface/hub",
	}
}

func TestConfigRejectsCommandInjectionAndControlCharacters(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{"alias", func(c *Config) { c.Alias = "mini;whoami" }},
		{"host", func(c *Config) { c.Hostname = "mini.local\nHost *" }},
		{"username", func(c *Config) { c.Username = "mini -f" }},
		{"remote path", func(c *Config) { c.RemoteRoot = "/srv/models;touch /tmp/x" }},
		{"local path", func(c *Config) { c.LocalOllama = "~/.ollama/models\x00bad" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			c := validConfig()
			test.mutate(&c)
			if err := c.Validate(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestConfigAcceptsIPv6HostAndPaths(t *testing.T) {
	c := validConfig()
	c.Hostname = "2001:db8::42"
	if err := c.Validate(); err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}
}

func TestServerConfigRequiresOnlyLocalStorageSettings(t *testing.T) {
	c := Config{Role: "server", RemoteRoot: t.TempDir()}
	if err := c.Validate(); err != nil {
		t.Fatalf("server config rejected valid local settings: %v", err)
	}
	c.RemoteRoot = "relative/path"
	if err := c.Validate(); err == nil {
		t.Fatal("server config accepted a relative model root")
	}
}

func TestPrepareLocalDirectoriesCreatesSeparateStores(t *testing.T) {
	c := Config{Role: "server", RemoteRoot: t.TempDir()}
	directories, err := PrepareLocalDirectories(c)
	if err != nil {
		t.Fatal(err)
	}
	if len(directories) != 2 || directories[0] == directories[1] {
		t.Fatalf("unexpected local directories: %v", directories)
	}
	for _, directory := range directories {
		info, err := os.Stat(directory)
		if err != nil {
			t.Fatal(err)
		}
		if !info.IsDir() {
			t.Fatalf("%s is not a directory", directory)
		}
	}
}

func TestServerRootValidationUsesNativePlatformPaths(t *testing.T) {
	for _, test := range []struct {
		goos  string
		path  string
		valid bool
	}{
		{"linux", "/srv/ai-models", true},
		{"darwin", "/Users/mini/ai-models", true},
		{"windows", `C:\AI Models\models`, true},
		{"windows", `\\server\share\models`, true},
		{"linux", `relative/models`, false},
		{"windows", `models`, false},
		{"windows", "C:\nmodels", false},
	} {
		if got := IsSafeServerRoot(test.path, test.goos); got != test.valid {
			t.Errorf("IsSafeServerRoot(%q, %q) = %v, want %v", test.path, test.goos, got, test.valid)
		}
	}
}

func TestWireGuardTransportUsesPeerIPForSSHOnly(t *testing.T) {
	c := validConfig()
	c.Transport = "wireguard-ssh"
	c.WireGuardMiniIP = "10.44.0.2"
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if got := ConnectionCommand(c).Args[len(ConnectionCommand(c).Args)-2]; got != "mini@10.44.0.2" {
		t.Fatalf("connection used %q instead of WireGuard peer IP", got)
	}
	if block := ManagedSSHBlock(c); !strings.Contains(block, "HostName 10.44.0.2") {
		t.Fatalf("SSH config did not use WireGuard peer IP:\n%s", block)
	}
	tunnel := TunnelCommand(c).String()
	for _, loopback := range []string{"127.0.0.1:11434:127.0.0.1:11434", "127.0.0.1:9931:127.0.0.1:9931"} {
		if !strings.Contains(tunnel, loopback) {
			t.Fatalf("WireGuard transport changed the private tunnel: %s", tunnel)
		}
	}
}

func TestWireGuardTransportRejectsDNSOrEmptyPeerIP(t *testing.T) {
	for _, value := range []string{"", "mini.example.com", "0.0.0.0"} {
		c := validConfig()
		c.Transport = "wireguard-ssh"
		c.WireGuardMiniIP = value
		if err := c.Validate(); err == nil {
			t.Fatalf("accepted WireGuard peer IP %q", value)
		}
	}
}

func TestUniFiTeleportTransportUsesReachableHostForSSHOnly(t *testing.T) {
	c := validConfig()
	c.Transport = "unifi-teleport-ssh"
	c.TeleportHost = "192.168.50.20"
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if got := ConnectionCommand(c).Args[len(ConnectionCommand(c).Args)-2]; got != "mini@192.168.50.20" {
		t.Fatalf("connection used %q instead of Teleport-reachable host", got)
	}
	if block := ManagedSSHBlock(c); !strings.Contains(block, "HostName 192.168.50.20") {
		t.Fatalf("SSH config did not use Teleport-reachable host:\n%s", block)
	}
	tunnel := TunnelCommand(c).String()
	for _, loopback := range []string{"127.0.0.1:11434:127.0.0.1:11434", "127.0.0.1:9931:127.0.0.1:9931"} {
		if !strings.Contains(tunnel, loopback) {
			t.Fatalf("Teleport transport changed private tunnels: %s", tunnel)
		}
	}
}

func TestUniFiTeleportTransportRequiresReachableHost(t *testing.T) {
	c := validConfig()
	c.Transport = "unifi-teleport-ssh"
	c.TeleportHost = ""
	if err := c.Validate(); err == nil {
		t.Fatal("accepted empty Teleport host")
	}
}

func TestManagedSSHConfigIsIsolatedAndReplaced(t *testing.T) {
	c := validConfig()
	existing := "Host personal\n  User me\n\n" + ManagedSSHBlock(c) + "Host later\n  User other\n"
	c.Hostname = "mini2.local"
	updated := UpdateManagedSSHConfig(existing, c)
	if strings.Count(updated, ManagedStart) != 1 {
		t.Fatal("managed block was duplicated")
	}
	if !strings.Contains(updated, "HostName mini2.local") {
		t.Fatal("managed block was not updated")
	}
	if !strings.Contains(updated, "Host personal") || !strings.Contains(updated, "Host later") {
		t.Fatal("unmanaged hosts were not preserved")
	}
	for _, required := range []string{"IdentitiesOnly yes", "ForwardAgent no", "SecurityKeyProvider " + AppleSecurityKeyProvider} {
		if !strings.Contains(updated, required) {
			t.Fatalf("managed block missing %q", required)
		}
	}
}

func TestApplyManagedSSHConfigPreservesPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission-bit preservation is not applicable on Windows")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config")
	if err := os.WriteFile(path, []byte("Host existing\n"), 0640); err != nil {
		t.Fatal(err)
	}
	if err := ApplyManagedSSHConfig(validConfig(), path); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0640 {
		t.Fatalf("permissions changed: %o", got)
	}
}

func TestApplyManagedSSHConfigRejectsBrokenBoundaries(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config")
	if err := os.WriteFile(path, []byte(ManagedStart+"\nHost model-mini\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := ApplyManagedSSHConfig(validConfig(), path); err == nil {
		t.Fatal("expected malformed managed block to be rejected")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "Host model-mini") {
		t.Fatal("file changed after rejected update")
	}
}

func TestTunnelIsLoopbackOnly(t *testing.T) {
	command := TunnelCommand(validConfig())
	want := map[string]string{
		"-L": "127.0.0.1",
	}
	found := 0
	for i, arg := range command.Args {
		if _, ok := want[arg]; ok {
			found++
			if i+1 >= len(command.Args) || !strings.HasPrefix(command.Args[i+1], want[arg]+":") {
				t.Fatalf("forward is not loopback-only: %q", command.Args[i+1])
			}
		}
	}
	if found != 2 {
		t.Fatalf("expected two forwards, got %d", found)
	}
}

func TestRsyncCommandsAreSeparateAndNonDestructive(t *testing.T) {
	c := validConfig()
	ollama := OllamaMigration(c, false)
	hf := HuggingFaceMigration(c, false)
	if strings.Contains(ollama.String(), c.HuggingFaceDir()) || strings.Contains(hf.String(), c.OllamaDir()) {
		t.Fatal("model stores were merged")
	}
	for _, command := range []Command{ollama, hf} {
		if strings.Contains(command.String(), "--delete") {
			t.Fatal("migration included destructive deletion")
		}
		if !strings.Contains(command.String(), "--partial") {
			t.Fatal("migration is not resumable")
		}
	}
}

func TestHuggingFaceMigrationPreservesHubLayout(t *testing.T) {
	c := validConfig()
	want := filepath.Join(c.RemoteRoot, "huggingface", "hub")
	if got := c.HuggingFaceDir(); got != want {
		t.Fatalf("Hugging Face cache destination = %q, want %q", got, want)
	}
	command := HuggingFaceMigration(c, false)
	if command.Args[len(command.Args)-1] != c.Alias+":"+want+"/" {
		t.Fatalf("rsync command does not target the hub cache: %s", HuggingFaceMigration(c, false))
	}
}

func TestShellQuoteHandlesShellMetacharacters(t *testing.T) {
	value := `models $(touch /tmp/nope) ' quoted`
	quoted := ShellQuote(value)
	if quoted != `'models $(touch /tmp/nope) '"'"' quoted'` {
		t.Fatalf("unexpected quote: %s", quoted)
	}
}
