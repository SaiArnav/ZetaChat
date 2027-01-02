package update

import (
	"context"
	"os"
)

// App is what the interface uses: GitHub on one side, this program on the
// other.
type App struct {
	Source
	Store
}

// Get downloads and checks a release and puts it in place. It counts from the
// next start on.
func (a App) Get(ctx context.Context, r *Release, tell func(done, all int64)) error {
	if len(a.Keys) == 0 {
		return ErrNoKey
	}
	dir, err := a.Folder()
	if err != nil {
		return err
	}
	fresh, err := a.Fetch(ctx, r, dir, tell)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		_ = os.Remove(fresh)
		return err
	}
	return a.Install(fresh, a.Current, r.Version)
}
