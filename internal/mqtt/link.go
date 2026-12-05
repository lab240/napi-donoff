package mqtt

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// The network link of the board, for "link" of out/meta and out/rssi: the interface of the default route
// (the lowest metric) is "wifi" when it has /sys/class/net/<iface>/phy80211 (or is in /proc/net/wireless),
// else "ethernet"; "" = no default route. The signal: /proc/net/wireless, else "iw dev <iface> link"
// (kernels without the wireless extensions have no /proc/net/wireless, the NAPI-C one among them).

// defaultIface: the interface of the default route in /proc/net/route.
func defaultIface(route string) string {
	best, metric := "", -1
	for _, l := range strings.Split(route, "\n")[1:] {
		f := strings.Fields(l)
		if len(f) < 8 || f[1] != "00000000" || f[7] != "00000000" {
			continue
		}
		m, err := strconv.Atoi(f[6])
		if err != nil {
			continue
		}
		if metric < 0 || m < metric {
			best, metric = f[0], m
		}
	}
	return best
}

// wirelessLevel: the signal of iface in /proc/net/wireless, dBm; ok = iface is wireless.
//
//	Inter-| sta-|   Quality        |   Discarded packets
//	 face | tus | link level noise |  nwid  crypt   frag  retry   misc | beacon | 22
//	wlx6c60ebe162ef: 0000   53.  -57.  -256  ...
func wirelessLevel(wireless, iface string) (dbm int, wifi, ok bool) {
	for _, l := range strings.Split(wireless, "\n") {
		name, rest, found := strings.Cut(strings.TrimSpace(l), ":")
		if !found || name != iface {
			continue
		}
		f := strings.Fields(rest)
		if len(f) < 3 {
			return 0, true, false
		}
		v, err := strconv.ParseFloat(strings.TrimSuffix(f[2], "."), 64)
		if err != nil || v >= 0 || v < -120 {
			return 0, true, false
		}
		return int(v), true, true
	}
	return 0, false, false
}

// netLink: "ethernet" / "wifi" / "" and, for Wi-Fi, the signal in dBm (ok = known).
func netLink() (link string, dbm int, ok bool) {
	route, err := os.ReadFile("/proc/net/route")
	if err != nil {
		return "", 0, false
	}
	iface := defaultIface(string(route))
	if iface == "" {
		return "", 0, false
	}
	wireless, _ := os.ReadFile("/proc/net/wireless")
	dbm, wifi, ok := wirelessLevel(string(wireless), iface)
	if _, err := os.Stat("/sys/class/net/" + iface + "/phy80211"); err == nil {
		wifi = true
	}
	if !wifi {
		return "ethernet", 0, false
	}
	if !ok {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if out, err := exec.CommandContext(ctx, "iw", "dev", iface, "link").Output(); err == nil {
			dbm, ok = iwSignal(string(out))
		}
	}
	return "wifi", dbm, ok
}

// iwSignal: "signal: -57 dBm" of "iw dev <iface> link".
func iwSignal(out string) (int, bool) {
	for _, l := range strings.Split(out, "\n") {
		v, found := strings.CutPrefix(strings.TrimSpace(l), "signal:")
		if !found {
			continue
		}
		f := strings.Fields(v)
		if len(f) == 0 {
			return 0, false
		}
		n, err := strconv.Atoi(f[0])
		if err != nil || n >= 0 || n < -120 {
			return 0, false
		}
		return n, true
	}
	return 0, false
}
