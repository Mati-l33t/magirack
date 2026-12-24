package alerts

import (
	"time"

	"github.com/Mati-l33t/magirack/internal/monitor"
)

// unnamedPause keeps images that never tell their version, and that are built
// every night, from sending a message every day.
const unnamedPause = 7 * 24 * time.Hour

// told is the last update of an app that a message was about.
type told struct {
	ID string `json:"id"`
	At int64  `json:"at"`
}

// announce sends one message about all apps that have a version nobody was told
// about yet. An app stays on the list, so that the pause between messages holds.
func (w *Watch) announce(now time.Time, list []monitor.AppUpdate) {
	if !w.options.Updates || w.options.Quiet.includes(now) {
		return
	}
	var fresh []monitor.AppUpdate
	for _, update := range list {
		last, known := w.news[update.Key]
		if known && (last.ID == update.ID || update.To == "" && now.Sub(time.Unix(last.At, 0)) < unnamedPause) {
			continue
		}
		w.news[update.Key] = told{update.ID, now.Unix()}
		fresh = append(fresh, update)
	}
	if len(fresh) == 0 {
		return
	}
	if err := w.store.SaveSetting(newsSetting, w.news); err != nil {
		w.log.Error("saving what was told about updates", "error", err)
	}
	w.sender.Send(Message{Event: EventUpdate, Updates: fresh, At: now}, w.options)
}
