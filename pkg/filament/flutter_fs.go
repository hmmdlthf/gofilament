package filament

import "io/fs"

// FlutterFS serves the panel's Flutter web build from fsys instead of a
// directory on disk, so it can be compiled into the binary:
//
//	//go:embed all:dist
//	var dist embed.FS
//	sub, _ := fs.Sub(dist, "dist")
//	panel.FlutterFS(sub)
//
// fsys must hold index.html at its root (the contents of build/web).
// filament:flutter-build --embed=<package dir> writes such a package.
func (p *Panel) FlutterFS(fsys fs.FS) *Panel {
	p.engine = EngineFlutter
	p.flutterFS = fsys
	return p
}
