package system

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/birdnet-team/smartfinch-pi/internal/config"
)

// Device name (hostname).
//
// The setup wizard and the settings let the operator name the device, so several
// Pis in one network are reachable as http://<name>.local:8080. Real mode
// applies the name to the OS: hostnamectl persists it (/etc/hostname), the
// 127.0.1.1 line in /etc/hosts follows (otherwise sudo and other tools stall
// on "unable to resolve host"), and avahi-daemon is restarted so mDNS
// announces the new .local name right away. Safe mode records a simulated
// hostname instead, which keeps the flow testable without touching the host.

const etcHostsPath = "/etc/hosts"

// Hostname returns the device's effective hostname: the simulated one in safe
// mode once set, otherwise the OS hostname ("" if unknown).
func (a *Adapter) Hostname() string {
	if a.mode != "real" {
		a.hostMu.Lock()
		simulated := a.safeHostname
		a.hostMu.Unlock()
		if simulated != "" {
			return simulated
		}
	}
	name, err := os.Hostname()
	if err != nil {
		return ""
	}
	return name
}

// SetHostname applies name as the device hostname. The name must already be
// normalized (config.NormalizeHostname); invalid names are rejected.
func (a *Adapter) SetHostname(ctx context.Context, name string) error {
	if err := config.ValidateHostname(name); err != nil {
		return err
	}
	if a.mode != "real" {
		a.hostMu.Lock()
		a.safeHostname = name
		a.hostMu.Unlock()
		a.logger.Printf("safe mode: hostname change to %q simulated", name)
		return nil
	}

	if current, err := os.Hostname(); err == nil && current == name {
		return nil
	}
	if out, err := exec.CommandContext(ctx, "hostnamectl", "set-hostname", name).CombinedOutput(); err != nil {
		return fmt.Errorf("set hostname: %w: %s", err, strings.TrimSpace(string(out)))
	}
	// Both follow-ups are best effort: the hostname itself is already set.
	if err := updateHostsFile(etcHostsPath, name); err != nil {
		a.logger.Printf("update %s failed (non-fatal): %v", etcHostsPath, err)
	}
	if out, err := exec.CommandContext(ctx, "systemctl", "try-restart", "avahi-daemon.service").CombinedOutput(); err != nil {
		a.logger.Printf("restart avahi-daemon failed (non-fatal): %v: %s", err, strings.TrimSpace(string(out)))
	}
	// The restart ends avahi-publish, and a web name equal to the new
	// hostname is no longer announced separately.
	a.refreshWebName()
	a.logger.Printf("hostname set to %q", name)
	return nil
}

// updateHostsFile points the 127.0.1.1 entry of the hosts file at name,
// replacing the file atomically and keeping its permissions.
func updateHostsFile(path, name string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".hosts-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(rewriteHosts(string(data), name)); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(info.Mode().Perm()); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// rewriteHosts returns hosts-file content whose 127.0.1.1 line maps to name
// (Debian/Raspberry Pi OS convention for the machine's own name). All other
// lines stay as they are; a missing entry is appended.
func rewriteHosts(content, name string) string {
	entry := "127.0.1.1\t" + name
	lines := strings.Split(content, "\n")
	replaced := false
	for i, line := range lines {
		fields := strings.Fields(line)
		if len(fields) > 0 && fields[0] == "127.0.1.1" {
			if replaced {
				lines[i] = "" // drop duplicate entries
				continue
			}
			lines[i] = entry
			replaced = true
		}
	}
	out := strings.Join(lines, "\n")
	if !replaced {
		if out != "" && !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
		out += entry + "\n"
	}
	return out
}
