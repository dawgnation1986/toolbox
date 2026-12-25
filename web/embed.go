package web

import "embed"

//go:embed index.html app.js style.css favicon.svg xterm.js xterm.css addon-fit.js monaco
var Assets embed.FS
