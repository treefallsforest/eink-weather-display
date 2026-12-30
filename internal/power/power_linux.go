//go:build linux

package power

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"time"
)

const sysPowerState = "/sys/power/state"

// WifiDown stops wpa_supplicant and brings wlan0 down to save battery between updates.
func WifiDown() {
	if err := exec.Command("systemctl", "stop", "wpa_supplicant").Run(); err != nil {
		log.Printf("power: stop wpa_supplicant: %v", err)
	}
	if err := exec.Command("/sbin/ip", "link", "set", "wlan0", "down").Run(); err != nil {
		log.Printf("power: wlan0 down: %v", err)
	}
}

// WifiUp brings wlan0 up, starts wpa_supplicant + systemd-networkd, and waits up to timeout for an IPv4 address.
func WifiUp(ctx context.Context, timeout time.Duration) error {
	_ = exec.Command("/sbin/ip", "link", "set", "wlan0", "up").Run()
	_ = exec.Command("systemctl", "start", "wpa_supplicant").Run()
	_ = exec.Command("systemctl", "restart", "systemd-networkd").Run()
	return WaitForWifi(ctx, timeout)
}

// WaitForWifi waits until wlan0 has a non-loopback IPv4 address.
func WaitForWifi(ctx context.Context, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if hasWlanIPv4() {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(500 * time.Millisecond):
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	return fmt.Errorf("wlan0 did not acquire IPv4 within %v", timeout)
}

func hasWlanIPv4() bool {
	iface, err := net.InterfaceByName("wlan0")
	if err != nil {
		return false
	}
	addrs, err := iface.Addrs()
	if err != nil {
		return false
	}
	for _, a := range addrs {
		if ipNet, ok := a.(*net.IPNet); ok && ipNet.IP.To4() != nil && !ipNet.IP.IsLoopback() {
			return true
		}
	}
	return false
}

// EnterDeepSleep puts the device into Linux suspend-to-RAM ("mem") until a hardware button wakes it.
func EnterDeepSleep() error {
	log.Printf("power: entering mem deep sleep (press physical button to wake)")
	if err := os.WriteFile(sysPowerState, []byte("mem\n"), 0644); err != nil {
		return fmt.Errorf("write %s: %w", sysPowerState, err)
	}
	log.Printf("power: woke up from mem deep sleep at %s", time.Now().Format("15:04:05"))
	return nil
}
