package monitor

import (
	"cmp"
	"net/url"

	"github.com/Mati-l33t/magirack/internal/nas"
)

// AppUpdate is an app that has a newer version.
type AppUpdate struct {
	// Key stays the same for an app, and ID for its newer version.
	Key string
	ID  string
	App string
	// From and To are versions. Each is empty when the image does not tell it.
	From string
	To   string
	// Page is where the browser shows it.
	Page string
}

// AppUpdates lists the apps with a newer version. The same version that was
// only built once more is left out, and so is one whose version is still looked up.
func (s Sample) AppUpdates() []AppUpdate {
	var list []AppUpdate
	if s.NAS != nil {
		list = appUpdates(SourceNAS, pageNAS, s.NAS.Containers)
	}
	for _, server := range s.Dockers {
		list = append(list, appUpdates(server.Source(), server.page(), server.Containers)...)
	}
	return list
}

func appUpdates(source, server string, containers []Container) []AppUpdate {
	var list []AppUpdate
	for _, container := range containers {
		update := container.Update
		if update == nil || update.Rebuild || update.Pending {
			continue
		}
		page := server + "/" + nas.KindContainer + "/" + url.PathEscape(container.Name)
		list = append(list, AppUpdate{
			Key: source + "/" + container.Name, ID: update.ID, App: cmp.Or(container.Title, container.Name),
			From: container.Version, To: update.Version, Page: page,
		})
	}
	return list
}
