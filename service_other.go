//go:build !windows

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
)

const unitPath = "/etc/systemd/system/" + serviceName + ".service"

func installService(args []string) error {
	if runtime.GOOS != "linux" {
		return errors.New("-install supports Windows and Linux (systemd); on other systems start netwatch with your own service manager")
	}
	if _, err := os.Stat(unitPath); err == nil {
		return errors.New("NetWatch is already installed: run netwatch -uninstall first")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.WriteFile(unitPath, []byte(systemdUnit(exe, args)), 0o644); err != nil {
		return fmt.Errorf("%v: run with sudo", err)
	}
	if err := systemctl("daemon-reload"); err != nil {
		return err
	}
	return systemctl("enable", "--now", serviceName)
}

func uninstallService() error {
	if _, err := os.Stat(unitPath); err != nil {
		return errors.New("NetWatch is not installed as a service")
	}
	_ = exec.Command("systemctl", "disable", "--now", serviceName).Run()
	if err := os.Remove(unitPath); err != nil {
		return fmt.Errorf("%v: run with sudo", err)
	}
	return systemctl("daemon-reload")
}

func systemctl(args ...string) error {
	if out, err := exec.Command("systemctl", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("systemctl %v: %v: %s", args, err, out)
	}
	return nil
}

func runAsService(string, func(context.Context) error) bool { return false }
