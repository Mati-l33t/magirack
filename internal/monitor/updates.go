package monitor

import (
	"cmp"
	"net/url"

	"github.com/Mati-l33t/magirack/internal/omv"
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
	if s.NAS == nil {
		return list
	}
	for _, container := range s.NAS.Containers {
		update := container.Update
		if update == nil || update.Rebuild || update.Pending {
			continue
		}
		page := pageNAS + "/" + omv.KindContainer + "/" + url.PathEscape(container.Name)
		list = append(list, AppUpdate{
			Key: SourceNAS + "/" + container.Name, ID: update.ID, App: cmp.Or(container.Title, container.Name),
			From: container.Version, To: update.Version, Page: page,
		})
	}
	return list
}
