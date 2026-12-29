// Package web embeds the compiled frontend. The Docker build fills dist/.
package web

import "embed"

//go:embed all:dist
var Dist embed.FS
