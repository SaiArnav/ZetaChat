package core

import (
	"context"
	"slices"
	"time"
)

// Folder is a list of chats that the account's owner made in the service's
// own app.
type Folder struct {
	Name  string
	Chats []string // always in it
	Kind  []string // in it for their kind, unless one of these says no
	// Chats of a kind are left out while they are read, muted or archived.
	NoRead, NoMuted, NoArchived bool
}

// FolderSource is a service with folders.
type FolderSource interface {
	Folders(ctx context.Context) ([]Folder, error)
}

func (f Folder) Has(c Chat, now time.Time) bool {
	return slices.Contains(f.Chats, c.ID) || slices.Contains(f.Kind, c.ID) &&
		!(f.NoRead && c.UnreadCount == 0 && !c.MarkedUnread || f.NoMuted && c.Muted(now) || f.NoArchived && c.Archived)
}
