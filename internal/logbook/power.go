package logbook

import (
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/Mati-l33t/magirack/internal/monitor"
	"github.com/Mati-l33t/magirack/internal/pfsense"
	"github.com/Mati-l33t/magirack/internal/store"
)

const (
	keepCuts = 2 * 366 * 24 * time.Hour
	mostCuts = 200
	// blind is after how long without the UPS nobody knows what happened meanwhile.
	blind = time.Minute

	// upsProgram is the part of NUT that writes to the log of the firewall.
	upsProgram = "upsmon"
)

// Power keeps the power cuts that a UPS has noticed.
type Power struct {
	store *store.Store
	log   *slog.Logger

	mu sync.Mutex
	// open is the cut that has not ended, or nil.
	open *store.PowerCut
	// ended is when the last one ended. Two sources can tell about the same cut.
	ended int64
	// seen is when the UPS last told that it runs on battery.
	seen time.Time
}

func NewPower(database *store.Store, log *slog.Logger) (*Power, error) {
	cuts, err := database.PowerCuts(1)
	power := &Power{store: database, log: log}
	if len(cuts) > 0 {
		if cuts[0].EndedAt == nil {
			power.open = &cuts[0]
		} else {
			power.ended = *cuts[0].EndedAt
		}
	}
	return power, err
}

// Observe follows a UPS that is read from NUT. The firewall tells about its
// UPS in the log, which also knows what happened while MagiRack was off.
func (p *Power) Observe(sample *monitor.Sample) {
	ups := sample.UPS
	if ups == nil || ups.Via != monitor.ViaNUT || !sample.Answering[monitor.SourceUPS] {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	at := time.UnixMilli(int64(sample.Time * 1000))
	switch {
	case ups.OnBattery:
		p.begin(at)
		p.seen = at
	case p.open != nil:
		p.end(at, at.Sub(p.seen) > blind)
	}
}

// read follows the UPS of the firewall in new lines of its log.
func (p *Power) read(lines []pfsense.Line) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, line := range lines {
		if line.Program != upsProgram {
			continue
		}
		at := time.UnixMicro(line.Time)
		switch {
		case strings.HasSuffix(line.Text, " on battery"):
			p.begin(at)
		case strings.HasSuffix(line.Text, " on line power"):
			p.end(at, false)
		case strings.HasPrefix(line.Text, "Startup successful"):
			// It was off, so the battery did not last until the end.
			p.end(at, true)
		}
	}
}

func (p *Power) begin(at time.Time) {
	if p.open != nil || at.Unix() <= p.ended {
		return
	}
	p.open = &store.PowerCut{StartedAt: at.Unix()}
	p.save(*p.open)
	if err := p.store.DeletePowerCuts(at.Add(-keepCuts).Unix()); err != nil {
		p.log.Error("deleting old power cuts", "error", err)
	}
}

func (p *Power) end(at time.Time, off bool) {
	if p.open == nil || at.Unix() < p.open.StartedAt {
		return
	}
	cut := *p.open
	cut.EndedAt, cut.Off = new(at.Unix()), off
	p.open, p.ended = nil, at.Unix()
	p.save(cut)
}

func (p *Power) save(cut store.PowerCut) {
	if err := p.store.SavePowerCut(cut); err != nil {
		p.log.Error("saving a power cut", "error", err)
	}
}

// Cuts returns the power cuts, the newest first.
func (p *Power) Cuts() ([]store.PowerCut, error) {
	return p.store.PowerCuts(mostCuts)
}
