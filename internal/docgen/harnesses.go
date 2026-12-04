package main

import "github.com/sspross/customcode-go/internal/harnessdoc"

func init() {
	register("docs/harnesses.md", harnessdoc.ReplaceDocBlock)
}
