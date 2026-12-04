package main

import "github.com/sspross/customcode-go/internal/outbound"

func init() {
	register("docs/what-leaves-your-machines.md", outbound.ReplaceDocBlock)
}
