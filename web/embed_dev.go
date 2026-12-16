//go:build dev

package web

import "io/fs"

// Assets returns no SPA in dev builds: Vite serves the frontend, so web/dist
// does not have to exist.
func Assets() (fs.FS, error) {
	return nil, nil
}
