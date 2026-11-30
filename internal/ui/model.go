package ui

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/darkmastermindz/model-server-wizard/internal/wizard"
)

var (
	accent = lipgloss.Color("#8B5CF6")
	green  = lipgloss.Color("#34D399")
	amber  = lipgloss.Color("#FBBF24")
	red    = lipgloss.Color("#FB7185")
	muted  = lipgloss.Color("#94A3B8")
	ink    = lipgloss.Color("#E2E8F0")
)

type step struct {
	name string
	body string
	help string
}

type commandResult struct {
	label        string
	output       string
	err          error
	enrollmentOK bool
}

type processFinished struct {
	label string
	err   error
}

type Model struct {
	width            int
	height           int
	step             int
	steps            []step
	config           wizard.Config
	inputs           []textinput.Model
	focusedInput     int
	status           string
	statusOK         bool
	confirmAction    string
	migrationPreview map[string]bool
	sshConfigApplied bool
	preflightOK      bool
}

func NewModel(requestedRole ...string) Model {
	config := wizard.DefaultConfig()
	configPath := "~/.config/model-server-wizard/config.json"
	if loaded, err := wizard.LoadConfig(configPath); err == nil {
		config = loaded
	}
	if len(requestedRole) > 0 && requestedRole[0] != "" {
		config.Role = requestedRole[0]
	}
	if config.Role != "client" && config.Role != "server" {
		config.Role = "client"
	}
	labels := []struct {
		label string
		value string
	}{
		{"SSH alias", config.Alias},
		{"Mac mini host / IP", config.Hostname},
		{"Mini WireGuard IP (optional)", config.WireGuardMiniIP},
		{"UniFi Teleport host / IP (optional)", config.TeleportHost},
		{"Mac mini username", config.Username},
		{"Remote model root", config.RemoteRoot},
		{"SSH private key path", config.KeyPath},
		{"Local Ollama store", config.LocalOllama},
		{"Local Hugging Face cache", config.LocalHuggingFace},
	}
	inputs := make([]textinput.Model, len(labels))
	for i, item := range labels {
		input := textinput.New()
		input.Prompt = item.label + " › "
		input.CharLimit = 512
		input.SetValue(item.value)
		input.Width = 72
		inputs[i] = input
	}
	focusedInput := 0
	if config.Role == "server" {
		focusedInput = 5
	}
	inputs[focusedInput].Focus()
	return Model{
		steps: []step{
			{
				name: "Welcome",
				body: "Prepare a private model server on an M-series Mac mini without moving Ollama and llama.cpp into containers—or removing a single source model.",
				help: welcomeHelp(runtime.GOOS),
			},
			{
				name: "Client + mini",
				body: "Enter the connection and storage locations. Nothing is executed while you edit. The WireGuard IP is required only when WireGuard-over-SSH mode is selected.",
				help: "tab  next field · ctrl+s  save locally · enter  validate and continue",
			},
			{
				name: "Route + Login",
				body: "Use direct SSH, WireGuard, or UniFi Teleport as the SSH transport. VPN choice changes only how the client reaches the server; model ports still bind to loopback and use SSH forwarding.",
				help: "w  toggle transport · c  connect and accept host trust · enter  continue",
			},
			{
				name: "SSH identity",
				body: "An Apple Passwords website passkey is not an OpenSSH identity. This step requests a new SSH-specific ecdsa-sk credential using Apple’s provider. Touch ID is interactive.",
				help: "e  enroll FIDO/Secure Enclave key · enter  continue",
			},
			{
				name: "Install identity",
				body: "Copy the public key, create a managed SSH host block, and then test key-only authentication. The managed block never edits entries outside its markers.",
				help: "i  copy public key · a  preview/apply managed config · v  test alias · enter  continue",
			},
			{
				name: "Separate stores",
				body: "Ollama’s content-addressed store and Hugging Face’s cache layout are incompatible. The wizard creates sibling directories and never merges them.",
				help: "m  create remote directories · enter  continue",
			},
			{
				name: "Native engines",
				body: "Install and run Ollama and llama.cpp natively on the mini so Apple Metal is available. Containerized engines cannot directly accelerate through the host GPU in this design.",
				help: "p  probe installed engines · enter  continue",
			},
			{
				name: "Copy models",
				body: "Always preview each store first. Copies are resumable, use separate rsync destinations, and never contain --delete. Source models remain on the client until you verify and remove them yourself.",
				help: "o/h  preview Ollama/Hugging Face · O/H  copy after preview and confirmation",
			},
			{
				name: "Private tunnels",
				body: "Open loopback-only forwards. With direct SSH, WireGuard, or UniFi Teleport, only local client processes can use the ports; the server continues to bind both services to 127.0.0.1. Press Ctrl+C in the SSH process to return here.",
				help: "t  open tunnels in the foreground · enter  continue",
			},
			{
				name: "Verify",
				body: "Verify both APIs, then point supported clients at the loopback endpoints. GitHub Copilot can use them only where your version supports custom/BYOK model providers.",
				help: "v  verify both APIs · q  finish",
			},
		},
		config:           config,
		focusedInput:     focusedInput,
		inputs:           inputs,
		migrationPreview: map[string]bool{},
		status:           "No changes have been requested.",
		statusOK:         true,
	}
}

func (m Model) Init() tea.Cmd {
	return textinput.Blink
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		inputWidth := min(72, max(30, msg.Width-34))
		for i := range m.inputs {
			m.inputs[i].Width = inputWidth
		}
		return m, nil
	case tea.MouseMsg:
		return m.handleMouse(msg)
	case commandResult:
		m.statusOK = msg.err == nil
		m.status = msg.label
		if strings.TrimSpace(msg.output) != "" {
			m.status += "\n" + limitLines(strings.TrimSpace(msg.output), 8)
		}
		if msg.err != nil {
			m.status += "\n" + msg.err.Error()
		}
		if msg.label == "Apple OpenSSH preflight" {
			m.preflightOK = msg.enrollmentOK
		}
		if msg.err == nil && (msg.label == "Ollama preview complete." || msg.label == "Hugging Face preview complete.") {
			if strings.HasPrefix(msg.label, "Ollama") {
				m.migrationPreview["ollama"] = true
			} else {
				m.migrationPreview["huggingface"] = true
			}
		}
		return m, nil
	case processFinished:
		m.statusOK = msg.err == nil
		m.status = msg.label
		if msg.err != nil {
			m.status += "\n" + msg.err.Error()
		}
		if msg.err == nil && msg.label == "Ollama preview complete." {
			m.migrationPreview["ollama"] = true
		}
		if msg.err == nil && msg.label == "Hugging Face preview complete." {
			m.migrationPreview["huggingface"] = true
		}
		return m, nil
	case tea.KeyMsg:
		key := msg.String()
		if key == "ctrl+c" {
			return m, tea.Quit
		}
		if key == "q" && m.step != 1 {
			return m, tea.Quit
		}
		if key == "ctrl+s" {
			m.syncInputs()
			return m, m.saveConfig()
		}
		if m.step == 1 {
			switch key {
			case "esc":
				m.step = m.previousStep()
				m.confirmAction = ""
				return m, nil
			case "tab", "down":
				m.focusNext()
				return m, nil
			case "shift+tab", "up":
				m.focusPrevious()
				return m, nil
			case "enter":
				m.syncInputs()
				if err := m.config.Validate(); err != nil {
					m.setStatus(false, err.Error())
					return m, nil
				}
				m.step = m.nextStep()
				m.setStatus(true, "Configuration validated locally. No connection was attempted.")
				return m, nil
			}
		} else {
			switch key {
			case "enter":
				if m.stepOrderContainsNext() && (m.step == 0 || m.canAdvance()) {
					m.step = m.nextStep()
					m.confirmAction = ""
					return m, nil
				}
			case "left", "esc":
				previous := m.previousStep()
				if previous != m.step {
					m.step = previous
					m.confirmAction = ""
				}
				return m, nil
			case "right":
				if m.stepOrderContainsNext() && (m.step == 0 || m.canAdvance()) {
					m.step = m.nextStep()
					m.confirmAction = ""
				}
				return m, nil
			}
		}
		if m.step == 1 {
			var cmd tea.Cmd
			m.inputs[m.focusedInput], cmd = m.inputs[m.focusedInput].Update(msg)
			return m, cmd
		}
		return m.handleAction(msg)
	}

	if m.step == 1 {
		var cmd tea.Cmd
		m.inputs[m.focusedInput], cmd = m.inputs[m.focusedInput].Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m Model) handleAction(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.syncInputs()
	key := msg.String()
	if m.step == 0 && key == "r" {
		if m.config.Role == "client" {
			m.config.Role = "server"
			m.step = 0
			m.inputs[m.focusedInput].Blur()
			m.focusedInput = 5
			m.inputs[m.focusedInput].Focus()
			m.setStatus(true, "Server mode selected. Setup runs locally and does not require SSH identity fields.")
		} else {
			m.config.Role = "client"
			m.inputs[m.focusedInput].Blur()
			m.focusedInput = 0
			m.inputs[m.focusedInput].Focus()
			m.setStatus(true, "Client mode selected. This workflow connects to the mini over SSH.")
		}
		return m, nil
	}
	if m.step == 0 && key == "b" {
		command, packages := wizard.PrerequisiteInstallCommand(m.config.Role)
		if len(packages) == 0 {
			m.setStatus(true, "All Homebrew-installable prerequisites are already available.")
			return m, nil
		}
		if command.Name == "" {
			m.setStatus(false, "Automatic installation is currently available only through Homebrew on macOS. Install these prerequisites with your platform package manager: "+strings.Join(packages, ", ")+".")
			return m, nil
		}
		if m.confirmAction != "install-prerequisites" {
			m.confirmAction = "install-prerequisites"
			m.setStatus(false, "Install Homebrew if missing and install: "+strings.Join(packages, ", ")+". Press b again to accept and start the interactive installation.")
			return m, nil
		}
		m.confirmAction = ""
		return m, m.execInteractive("Prerequisite installation completed. Rerun the preflight to verify.", command)
	}
	if m.step == 2 && key == "w" {
		switch m.config.Transport {
		case "direct-ssh":
			m.config.Transport = "wireguard-ssh"
			m.setStatus(false, "WireGuard-over-SSH selected. Set the mini’s WireGuard IP, bring up the client tunnel, and then press c. Model APIs remain loopback-only.")
		case "wireguard-ssh":
			m.config.Transport = "unifi-teleport-ssh"
			m.setStatus(false, "UniFi Teleport-over-SSH selected. Connect the client with UniFi Teleport and set the server's Teleport-reachable host/IP. Model APIs remain loopback-only.")
		default:
			m.config.Transport = "direct-ssh"
			m.setStatus(true, "Direct SSH selected. SSH will use the regular mini host or IP.")
		}
		return m, nil
	}
	if m.step != 0 {
		if err := m.config.Validate(); err != nil {
			m.setStatus(false, err.Error())
			return m, nil
		}
	}
	if m.config.Role == "server" {
		switch m.step {
		case 0:
			if key == "p" {
				return m, m.serverPreflight()
			}
		case 5:
			if key == "m" {
				return m, m.prepareLocalDirectories()
			}
		case 6:
			if key == "p" {
				return m, m.runCommand("Local native engine probe completed.", wizard.LocalEngineProbeCommand())
			}
		case 9:
			if key == "v" {
				return m, m.verifyEndpoints()
			}
		}
		return m, nil
	}
	switch m.step {
	case 0:
		if key == "p" {
			return m, m.preflight()
		}
	case 2:
		if key == "c" {
			return m, m.execInteractive("Host trust and connection completed.", wizard.ConnectionCommand(m.config))
		}
	case 3:
		if key == "e" {
			if !m.preflightOK {
				if runtime.GOOS != "darwin" {
					m.setStatus(false, "Automatic Apple enrollment is macOS-only. Create a platform SSH identity manually, set its path in the configuration, then continue.")
				} else {
					m.setStatus(false, "Run the Apple OpenSSH preflight on the welcome step and resolve provider errors before enrollment. Nothing was created.")
				}
				return m, nil
			}
			return m, m.execInteractive("SSH-specific FIDO identity enrollment completed.", wizard.EnrollCommand(m.config))
		}
	case 4:
		switch key {
		case "i":
			return m, m.execInteractive("Public key installation completed.", wizard.InstallPublicKeyCommand(m.config))
		case "a":
			if m.confirmAction != "apply-config" {
				m.confirmAction = "apply-config"
				m.setStatus(false, "Preview below. Press a again to replace only the marked managed block.\n"+limitLines(wizard.ManagedSSHBlock(m.config), 12))
				return m, nil
			}
			err := wizard.ApplyManagedSSHConfig(m.config, "~/.ssh/config")
			if err != nil {
				m.setStatus(false, "Could not update ~/.ssh/config: "+err.Error())
			} else {
				m.sshConfigApplied = true
				m.setStatus(true, "Managed SSH config applied atomically. Other host entries were preserved.")
			}
			m.confirmAction = ""
			return m, nil
		case "v":
			return m, m.runCommand("Key-only alias authentication succeeded.", wizard.Command{Name: wizard.ToolPath("ssh"), Args: []string{"-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes", m.config.Alias, "true"}})
		}
	case 5:
		if key == "m" {
			return m, m.runCommand("Separate remote model directories are ready.", wizard.RemoteMkdirCommand(m.config))
		}
	case 6:
		if key == "p" {
			remote := "printf 'ollama='; command -v ollama || true; printf '\\nllama-server='; command -v llama-server || true; printf '\\nlisteners:\\n'; LSOF=$(command -v lsof || printf /usr/sbin/lsof); \"$LSOF\" -nP -iTCP:11434 -iTCP:9931 -sTCP:LISTEN || true"
			return m, m.runCommand("Native engine probe completed.", wizard.Command{Name: wizard.ToolPath("ssh"), Args: []string{m.config.Alias, remote}})
		}
	case 7:
		switch key {
		case "o":
			return m, m.runCommand("Ollama preview complete.", wizard.OllamaMigration(m.config, true), true)
		case "h":
			return m, m.runCommand("Hugging Face preview complete.", wizard.HuggingFaceMigration(m.config, true), true)
		case "O":
			return m.confirmMigration("ollama", "O")
		case "H":
			return m.confirmMigration("huggingface", "H")
		}
	case 8:
		if key == "t" {
			return m, m.execInteractive("Tunnel process ended; verify local ports before starting another.", wizard.TunnelCommand(m.config))
		}
	case 9:
		if key == "v" {
			return m, m.verifyEndpoints()
		}
	}
	return m, nil
}

func (m Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	order := m.stepOrder()
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		m.step = m.previousStep()
		return m, nil
	case tea.MouseButtonWheelDown:
		if m.step == 0 || m.canAdvance() {
			m.step = m.nextStep()
		}
		return m, nil
	case tea.MouseButtonLeft:
		if msg.Action != tea.MouseActionPress || msg.X > 26 || msg.Y < 2 {
			return m, nil
		}
		target := msg.Y - 2
		if target >= 0 && target < len(order) {
			return m.navigateToDisplayStep(target), nil
		}
	}
	return m, nil
}

func (m Model) navigateToDisplayStep(target int) Model {
	current := m.stepDisplayIndex()
	if target == current {
		return m
	}
	if target == current+1 {
		if current == 0 || m.canAdvance() {
			m.step = m.stepOrder()[target]
			m.confirmAction = ""
		}
		return m
	}
	if target < current {
		m.step = m.stepOrder()[target]
		m.confirmAction = ""
		return m
	}
	m.setStatus(false, "Navigate one step at a time with the sidebar, or use the keyboard to continue.")
	return m
}

func (m Model) confirmMigration(store, key string) (tea.Model, tea.Cmd) {
	if !m.migrationPreview[store] {
		m.setStatus(false, "Run a dry-run preview for this store first; nothing was copied.")
		return m, nil
	}
	if m.confirmAction != "migrate-"+store {
		m.confirmAction = "migrate-" + store
		m.setStatus(false, "Confirm "+store+" migration. Press "+key+" again to start a resumable copy. Sources will not be removed.")
		return m, nil
	}
	m.confirmAction = ""
	var command wizard.Command
	var label string
	if store == "ollama" {
		command = wizard.OllamaMigration(m.config, false)
		label = "Ollama copy completed; rerunning the command is safe and resumable."
	} else {
		command = wizard.HuggingFaceMigration(m.config, false)
		label = "Hugging Face copy completed; rerunning the command is safe and resumable."
	}
	return m, m.execInteractive(label, command)
}

func (m Model) preflight() tea.Cmd {
	m.setStatus(false, "Running Apple OpenSSH/provider preflight…")
	return func() tea.Msg {
		results := wizard.AppleProviderPreflight()
		lines := make([]string, 0, len(results))
		ok := true
		for _, result := range results {
			prefix := "✓"
			if !result.OK {
				prefix = "!"
				ok = false
			}
			lines = append(lines, prefix+" "+result.Message)
		}
		label := "Apple OpenSSH preflight"
		if runtime.GOOS != "darwin" {
			label = "Client OpenSSH preflight"
		}
		return commandResult{
			label:        label,
			output:       strings.Join(lines, "\n"),
			enrollmentOK: wizard.AppleEnrollmentSupported(),
			err: func() error {
				if ok {
					return nil
				}
				return fmt.Errorf("resolve the marked prerequisites before enrollment")
			}(),
		}
	}
}

func (m Model) serverPreflight() tea.Cmd {
	m.setStatus(false, "Running local server preflight…")
	return func() tea.Msg {
		results := wizard.LocalServerPreflight(m.config)
		lines := make([]string, 0, len(results))
		ok := true
		for _, result := range results {
			prefix := "✓"
			if !result.OK {
				prefix = "!"
				ok = false
			}
			lines = append(lines, prefix+" "+result.Message)
		}
		var err error
		if !ok {
			err = fmt.Errorf("resolve the marked local server prerequisites")
		}
		return commandResult{label: "Local server preflight", output: strings.Join(lines, "\n"), err: err}
	}
}

func (m Model) prepareLocalDirectories() tea.Cmd {
	return func() tea.Msg {
		directories, err := wizard.PrepareLocalDirectories(m.config)
		return commandResult{
			label:  "Local Ollama and Hugging Face directories are ready.",
			output: strings.Join(directories, "\n"),
			err:    err,
		}
	}
}

func (m Model) saveConfig() tea.Cmd {
	return func() tea.Msg {
		err := wizard.SaveConfig(m.config, "~/.config/model-server-wizard/config.json")
		return commandResult{label: "Configuration saved with mode 0600 in ~/.config/model-server-wizard/config.json.", err: err}
	}
}

func (m Model) execInteractive(label string, command wizard.Command) tea.Cmd {
	m.setStatus(true, "Running: "+command.String())
	cmd := exec.Command(command.Name, command.Args...)
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		return processFinished{label: label, err: err}
	})
}

func (m Model) runCommand(label string, command wizard.Command, interactive ...bool) tea.Cmd {
	m.setStatus(true, "Running: "+command.String())
	if len(interactive) > 0 && interactive[0] {
		return m.execInteractive(label, command)
	}
	return func() tea.Msg {
		output, err := wizard.RunCommand(command)
		return commandResult{label: label, output: output, err: err}
	}
}

func (m Model) verifyEndpoints() tea.Cmd {
	return func() tea.Msg {
		lines := []string{}
		ok := true
		for name, url := range map[string]string{
			"Ollama":    "http://127.0.0.1:11434/api/tags",
			"llama.cpp": "http://127.0.0.1:9931/v1/models",
		} {
			status, err := wizard.ProbeHTTP(url)
			if err != nil {
				ok = false
				lines = append(lines, "! "+name+": "+err.Error())
			} else {
				lines = append(lines, "✓ "+name+": "+status+" · "+url)
			}
		}
		var err error
		if !ok {
			err = fmt.Errorf("one or both loopback APIs are unavailable")
		}
		return commandResult{label: "Local endpoint verification", output: strings.Join(lines, "\n"), err: err}
	}
}

func (m *Model) canAdvance() bool {
	if err := m.config.Validate(); err != nil {
		m.setStatus(false, err.Error())
		return false
	}
	return true
}

func (m Model) stepOrder() []int {
	if m.config.Role == "server" {
		return []int{0, 1, 5, 6, 9}
	}
	return []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}
}

func (m Model) stepOrderContainsNext() bool {
	order := m.stepOrder()
	return order[len(order)-1] != m.step
}

func (m Model) nextStep() int {
	order := m.stepOrder()
	for i, current := range order {
		if current == m.step && i+1 < len(order) {
			return order[i+1]
		}
	}
	return m.step
}

func (m Model) previousStep() int {
	order := m.stepOrder()
	for i, current := range order {
		if current == m.step && i > 0 {
			return order[i-1]
		}
	}
	return m.step
}

func (m Model) activeInputIndices() []int {
	if m.config.Role == "server" {
		return []int{5}
	}
	indices := make([]int, len(m.inputs))
	for i := range indices {
		indices[i] = i
	}
	return indices
}

func (m *Model) focusNext() {
	m.inputs[m.focusedInput].Blur()
	indices := m.activeInputIndices()
	for i, index := range indices {
		if index == m.focusedInput {
			m.focusedInput = indices[(i+1)%len(indices)]
			break
		}
	}
	m.inputs[m.focusedInput].Focus()
}

func (m *Model) focusPrevious() {
	m.inputs[m.focusedInput].Blur()
	indices := m.activeInputIndices()
	for i, index := range indices {
		if index == m.focusedInput {
			m.focusedInput = indices[(i-1+len(indices))%len(indices)]
			break
		}
	}
	m.inputs[m.focusedInput].Focus()
}

func (m *Model) syncInputs() {
	m.config.Alias = strings.TrimSpace(m.inputs[0].Value())
	m.config.Hostname = strings.TrimSpace(m.inputs[1].Value())
	m.config.WireGuardMiniIP = strings.TrimSpace(m.inputs[2].Value())
	m.config.TeleportHost = strings.TrimSpace(m.inputs[3].Value())
	m.config.Username = strings.TrimSpace(m.inputs[4].Value())
	m.config.RemoteRoot = strings.TrimSpace(m.inputs[5].Value())
	m.config.KeyPath = strings.TrimSpace(m.inputs[6].Value())
	m.config.LocalOllama = strings.TrimSpace(m.inputs[7].Value())
	m.config.LocalHuggingFace = strings.TrimSpace(m.inputs[8].Value())
}

func (m *Model) setStatus(ok bool, text string) {
	m.statusOK = ok
	m.status = text
}

func (m Model) stepDisplayIndex() int {
	for i, index := range m.stepOrder() {
		if index == m.step {
			return i
		}
	}
	return 0
}

func (m Model) displayStep(index int) step {
	if m.config.Role != "server" {
		displayed := m.steps[index]
		if runtime.GOOS != "darwin" {
			switch index {
			case 0:
				displayed.help = welcomeHelp(runtime.GOOS)
			case 3:
				displayed.body = "Automatic Apple Secure Enclave enrollment is unavailable on " + hostPlatform() + ". Create or select an OpenSSH identity with your platform's ssh-keygen, set its path on the configuration step, then continue."
				displayed.help = "enter  continue after setting the SSH identity path"
			}
		}
		return displayed
	}
	serverSteps := map[int]step{
		0: {
			name: "Welcome",
			body: "Run this wizard locally on " + hostPlatform() + " to prepare native Ollama and llama.cpp stores, inspect listeners, and verify both APIs. Press r to switch back to client mode.",
			help: welcomeHelp(runtime.GOOS),
		},
		1: {
			name: "Server storage",
			body: "Enter an absolute native path for model data on this " + hostPlatform() + " host. Ollama and Hugging Face stores are created as separate children; client-only SSH and migration fields are hidden.",
			help: "ctrl+s  save locally · enter  validate and continue",
		},
		5: {
			name: "Separate stores",
			body: "Create separate local Ollama and Hugging Face directories. Existing files are preserved.",
			help: "m  create local directories · enter  continue",
		},
		6: {
			name: "Native engines",
			body: "Install and start Ollama and llama.cpp natively with both services bound to 127.0.0.1. The probe checks commands in PATH and platform-native loopback listeners.",
			help: "p  probe installed engines · enter  continue",
		},
		9: {
			name: "Verify APIs",
			body: "Verify both local loopback APIs. Client Macs connect to these services through SSH port forwards; the server does not expose an additional model-service listener.",
			help: "v  verify both APIs · q  finish",
		},
	}
	return serverSteps[index]
}

func welcomeHelp(_ string) string {
	return "r  switch role · p  preflight · b  install/list missing tools · enter  continue"
}

func serviceManagerName() string {
	switch runtime.GOOS {
	case "windows":
		return "Windows Service Manager"
	case "linux":
		return "systemd or your distribution's service manager"
	default:
		return "launchd"
	}
}

func hostPlatform() string {
	return hostPlatformFor(runtime.GOOS, runtime.GOARCH)
}

func hostPlatformFor(goos, goarch string) string {
	names := map[string]string{
		"darwin":  "macOS",
		"linux":   "Linux",
		"windows": "Windows",
	}
	name := names[goos]
	if name == "" {
		name = goos
	}
	return name + " " + goarch
}

func (m Model) View() string {
	sideWidth := 24
	usableWidth := max(50, m.width-2)
	mainWidth := max(34, usableWidth-sideWidth-2)
	header := lipgloss.NewStyle().
		Foreground(ink).
		Background(accent).
		Bold(true).
		Padding(0, 1).
		Width(usableWidth).
		Render("  Model server wizard  ·  " + hostPlatform() + "  ·  " + m.config.Role + " mode")

	order := m.stepOrder()
	side := make([]string, 0, len(order))
	for displayIndex, index := range order {
		item := m.displayStep(index)
		prefix := "  "
		style := lipgloss.NewStyle().Foreground(muted)
		if index == m.step {
			prefix = "› "
			style = style.Foreground(accent).Bold(true)
		} else if displayIndex < m.stepDisplayIndex() {
			prefix = "✓ "
			style = style.Foreground(green)
		}
		side = append(side, style.Render(fmt.Sprintf("%s%d %s", prefix, displayIndex+1, item.name)))
	}
	sideView := lipgloss.NewStyle().
		Width(sideWidth).
		BorderStyle(lipgloss.NormalBorder()).
		BorderRight(true).
		BorderForeground(lipgloss.Color("#334155")).
		Padding(1, 1).
		Render(strings.Join(side, "\n"))

	content := lipgloss.NewStyle().
		Width(mainWidth).
		Padding(1, 2).
		Render(m.stepContent(mainWidth))

	body := lipgloss.JoinHorizontal(lipgloss.Top, sideView, content)
	footer := lipgloss.NewStyle().
		Foreground(muted).
		Width(usableWidth).
		Padding(0, 1).
		Render(m.navigationHelp())
	return lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
}

func (m Model) navigationHelp() string {
	if m.step == 1 {
		return "click steps  ·  esc back  ·  " + m.displayStep(m.step).help + "  ·  q enters text · ctrl+c quit"
	}
	return "click steps  ·  ←/esc back  ·  → next  ·  " + m.displayStep(m.step).help + "  ·  q/ctrl+c quit"
}

func (m Model) stepContent(width int) string {
	titleStyle := lipgloss.NewStyle().Foreground(ink).Bold(true)
	bodyStyle := lipgloss.NewStyle().Foreground(muted).Width(max(30, width-4))
	displayStep := m.displayStep(m.step)
	title := titleStyle.Render(fmt.Sprintf("%02d  %s", m.stepDisplayIndex()+1, displayStep.name))
	body := bodyStyle.Render(displayStep.body)
	extra := m.stepExtra()
	statusColor := green
	if !m.statusOK {
		statusColor = red
	}
	status := lipgloss.NewStyle().
		Foreground(statusColor).
		BorderStyle(lipgloss.RoundedBorder()).
		BorderForeground(statusColor).
		Padding(0, 1).
		Width(max(30, width-6)).
		Render(limitLines(m.status, 14))
	sections := []string{title, body}
	if extra != "" {
		sections = append(sections, extra)
	}
	return strings.Join(append(sections, status), "\n\n")
}

func (m Model) stepExtra() string {
	card := lipgloss.NewStyle().
		BorderStyle(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#334155")).
		Padding(1, 1)
	switch m.step {
	case 0:
		sshBoundary := "• Uses the native macOS OpenSSH client"
		switch runtime.GOOS {
		case "linux":
			sshBoundary = "• Uses the Linux OpenSSH client from PATH"
		case "windows":
			sshBoundary = "• Uses Windows OpenSSH or Git for Windows tools"
		}
		if m.config.Role == "server" {
			sshBoundary = "• Operates locally without an SSH client requirement"
		}
		trustLines := []string{
			"• Runs only commands you preview or request",
			sshBoundary,
			"• Keeps service binds on the server at 127.0.0.1",
		}
		if m.config.Role == "client" {
			trustLines = append(trustLines, "• Copies models resumably; never deletes sources")
		} else {
			trustLines = append(trustLines, "• Creates separate local stores without deleting existing data")
		}
		return card.Render("Trust boundary\n" +
			strings.Join(trustLines, "\n") + "\n\n" +
			"Host: " + hostPlatform() + "\n" +
			"Active role: " + m.config.Role)
	case 1:
		indices := m.activeInputIndices()
		fields := make([]string, len(indices))
		for i, index := range indices {
			fields[i] = m.inputs[index].View()
		}
		return card.Render(strings.Join(fields, "\n"))
	case 2:
		return card.Render(
			"Active transport: " + m.config.Transport + "\n" +
				"SSH destination: " + m.config.EffectiveHost() + "\n\n" +
				"WireGuard and UniFi Teleport are configured separately. Bring the selected VPN connection up before testing SSH. Never paste a VPN private key, token, or invitation into this wizard.",
		)
	case 4:
		return card.Render("Transport: " + m.config.Transport + "\n\n" + wizard.ManagedSSHBlock(m.config))
	case 5:
		if m.config.Role == "server" {
			return card.Render(
				"Local Ollama:      " + m.config.OllamaDir() + "\n" +
					"Local Hugging Face: " + m.config.HuggingFaceDir(),
			)
		}
		return card.Render(
			"Ollama:      " + m.config.OllamaDir() + "\n" +
				"Hugging Face: " + m.config.HuggingFaceDir(),
		)
	case 6:
		return card.Render(
			"Ollama service environment:\n  OLLAMA_HOST=127.0.0.1:11434\n  OLLAMA_MODELS=" + m.config.OllamaDir() + "\n\n" +
				"Hugging Face client environment:\n  HF_HOME=" + filepath.Join(m.config.RemoteRoot, "huggingface") + "\n  HF_HUB_CACHE=" + m.config.HuggingFaceDir() + "\n\n" +
				"llama.cpp server:\n  bind 127.0.0.1 only on port 9931\n  use a GGUF already under " + m.config.HuggingFaceDir() + "\n\n" +
				"Make services persistent manually with " + serviceManagerName() + " after their commands work in a terminal. The wizard does not invent model files or daemon settings.",
		)
	case 7:
		return card.Render(
			"Ollama preview:      " + checked(m.migrationPreview["ollama"]) + "\n  " + wizard.OllamaMigration(m.config, true).String() + "\n\n" +
				"Hugging Face preview: " + checked(m.migrationPreview["huggingface"]) + "\n  " + wizard.HuggingFaceMigration(m.config, true).String(),
		)
	case 8:
		return card.Render(wizard.TunnelCommand(m.config).String() + "\n\n" +
			"Client bind addresses:\n  http://127.0.0.1:11434  (Ollama)\n  http://127.0.0.1:9931/v1  (llama.cpp OpenAI API)")
	case 9:
		return card.Render(
			"Ollama client base:  http://127.0.0.1:11434\n" +
				"OpenAI client base: http://127.0.0.1:9931/v1\n" +
				"GitHub Copilot:     use Custom/BYOK provider settings if available; do not expose either port publicly.",
		)
	default:
		return ""
	}
}

func checked(ok bool) string {
	if ok {
		return "complete"
	}
	return "not run"
}

func limitLines(value string, maxLines int) string {
	lines := strings.Split(value, "\n")
	if len(lines) <= maxLines {
		return value
	}
	return strings.Join(lines[:maxLines], "\n") + "\n…"
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
