package main

import "github.com/sspross/customcode-go/internal/harnessdoc"

func init() {
	register("README.md", harnessdoc.ReplaceDocBlock)
}
