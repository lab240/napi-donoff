package mqtt

import "testing"

func TestDefaultIface(t *testing.T) {
	route := "Iface\tDestination\tGateway \tFlags\tRefCnt\tUse\tMetric\tMask\t\tMTU\tWindow\tIRTT\n" +
		"wlx6c\t00000000\t0101A8C0\t0003\t0\t0\t600\t00000000\t0\t0\t0\n" +
		"end0\t00000000\t0101A8C0\t0003\t0\t0\t100\t00000000\t0\t0\t0\n" +
		"end0\t0001A8C0\t00000000\t0001\t0\t0\t100\t00FFFFFF\t0\t0\t0\n"
	if got := defaultIface(route); got != "end0" {
		t.Errorf("got %q", got)
	}
	if got := defaultIface("Iface\tDestination\n"); got != "" {
		t.Errorf("no route: %q", got)
	}
}

func TestWirelessLevel(t *testing.T) {
	w := "Inter-| sta-|   Quality        |   Discarded packets               | Missed | WE\n" +
		" face | tus | link level noise |  nwid  crypt   frag  retry   misc | beacon | 22\n" +
		"wlx6c: 0000   53.  -57.  -256        0      0      0      0      0        0\n"
	if dbm, wifi, ok := wirelessLevel(w, "wlx6c"); dbm != -57 || !wifi || !ok {
		t.Errorf("wlx6c: %d %v %v", dbm, wifi, ok)
	}
	if _, wifi, _ := wirelessLevel(w, "end0"); wifi {
		t.Error("end0 is not wireless")
	}
}

func TestIwSignal(t *testing.T) {
	out := "Connected to 6c:60:eb:e1:62:ef (on wlx6c)\n\tSSID: topwaynew1\n\tfreq: 2437\n\tsignal: -34 dBm\n\ttx bitrate: 65.0 MBit/s\n"
	if n, ok := iwSignal(out); n != -34 || !ok {
		t.Errorf("%d %v", n, ok)
	}
	if _, ok := iwSignal("Not connected.\n"); ok {
		t.Error("not connected")
	}
}
