package alerts

import (
	"testing"
	"time"

	"github.com/Mati-l33t/magirack/internal/images"
	"github.com/Mati-l33t/magirack/internal/monitor"
)

func (b *bench) see(containers ...monitor.Container) {
	b.now = b.now.Add(10 * time.Second)
	b.watch.Observe(&monitor.Sample{Answering: b.answering, NAS: []monitor.NASServer{{NAS: monitor.NAS{Containers: containers}}}})
}

func outdated(name, from, to, id string) monitor.Container {
	return monitor.Container{Name: name, Version: from, Update: &images.Update{ID: id, Version: to}}
}

func TestNewsAboutUpdates(t *testing.T) {
	b := newBench(t)
	b.see(outdated("media", "1.2", "1.3", "a"), monitor.Container{Name: "other"})
	b.expect("one", "media 1.3 is available", "")
	b.see(outdated("media", "1.2", "1.3", "a"))
	b.expect("again", "", "")
	b.see(outdated("media", "1.2", "1.4", "b"), outdated("silent", "", "", "c"))
	b.expect("two", "2 apps have a newer version", "")
	b.see(outdated("silent", "", "", "d"))
	b.expect("an unnamed one the next day", "", "")
	b.now = b.now.Add(unnamedPause)
	b.see(outdated("silent", "", "", "d"))
	b.expect("an unnamed one a week later", "silent has a newer version", "")

	b.restart()
	b.see(outdated("silent", "", "", "d"))
	b.expect("after a restart", "", "")

	b.watch.options.Quiet = Quiet{On: true, From: 0, To: minutesOfDay - 1, Zone: "UTC"}
	b.see(outdated("media", "1.2", "1.5", "e"))
	b.expect("in the quiet hours", "", "")
	b.watch.options.Quiet.On = false
	b.watch.options.Updates = false
	b.see(outdated("media", "1.2", "1.5", "e"))
	b.expect("turned off", "", "")
	b.watch.options.Updates = true
	b.see(outdated("media", "1.2", "1.5", "e"))
	b.expect("afterwards", "media 1.5 is available", "")
}

func TestUpdateMessage(t *testing.T) {
	message := Message{Event: EventUpdate, link: "https://rack.example", Updates: []monitor.AppUpdate{
		{App: "Media", From: "1.2", To: "1.3", Page: "/storage/container/media"}, {App: "Photos", To: "4.0"}, {App: "Notes"},
	}}
	if got, want := message.text(), "• Media: 1.2 → 1.3\n• Photos: 4.0\n• Notes"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
	if message.address() != "https://rack.example/#/storage" || message.level() != levelOK {
		t.Errorf("link = %q, level = %q", message.address(), message.level())
	}
	message.Updates = message.Updates[:1]
	if message.text() != "You use version 1.2." || message.address() != "https://rack.example/#/storage/container/media" {
		t.Errorf("one: %q, %q", message.text(), message.address())
	}
}
