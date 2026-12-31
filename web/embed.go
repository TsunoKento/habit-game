// Package web は、React で作った画面のビルド結果を Go に埋め込む。
package web

import (
	"embed"
	"io/fs"
)

// all: がないと、ビルド前に唯一ある .gitkeep が対象から外れ、コンパイルできない。
//
//go:embed all:dist
var embedded embed.FS

// Dist は dist フォルダの中身を返す。
func Dist() fs.FS {
	dist, err := fs.Sub(embedded, "dist")
	if err != nil {
		panic(err)
	}
	return dist
}
