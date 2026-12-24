package monitor

import "github.com/Mati-l33t/magirack/internal/proxmox"

type trafficSample struct {
	in, out, uptime float64
	received, sent  *float64
}

// trafficMeter turns the byte counters of guests into Mbit/s. The counters
// change only every few seconds, together with the uptime of the guest, so the
// uptime gives the exact time between two readings.
type trafficMeter map[int]trafficSample

// measure returns nil until there are two readings to compare.
func (t trafficMeter) measure(resource proxmox.Resource) (received, sent *float64) {
	next := trafficSample{
		in:     resource.NetworkIn.Value,
		out:    resource.NetworkOut.Value,
		uptime: resource.Uptime.Value,
	}
	last, known := t[resource.VMID]
	elapsed := next.uptime - last.uptime
	switch {
	case !known || elapsed < 0:
	case elapsed == 0:
		return last.received, last.sent
	default:
		next.received = perSecond(next.in-last.in, elapsed)
		next.sent = perSecond(next.out-last.out, elapsed)
	}
	t[resource.VMID] = next
	return next.received, next.sent
}

// keep drops guests that stopped or no longer exist.
func (t trafficMeter) keep(running map[int]bool) {
	for id := range t {
		if !running[id] {
			delete(t, id)
		}
	}
}

func perSecond(bytes, seconds float64) *float64 {
	rate := megabits(bytes) / seconds
	return &rate
}

func megabits(bytes float64) float64 {
	return max(0, bytes) * 8 / 1e6
}
