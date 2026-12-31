package templates

import "embed"

//go:embed index.html history.html settings.html day.html achievements.html
var FS embed.FS
