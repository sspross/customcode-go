package main

import (
	"github.com/sspross/customcode-go/internal/agentconfig"
	"github.com/sspross/customcode-go/internal/outbound"
	"github.com/sspross/customcode-go/internal/startedprograms"
)

func init() {
	register("docs/what-leaves-your-machines.md", regenerateWhatLeavesYourMachines)
}

func regenerateWhatLeavesYourMachines(current string) (string, error) {
	page := current
	for _, replace := range []func(string) (string, error){
		outbound.ReplaceDocBlock,
		startedprograms.ReplaceDocBlock,
		agentconfig.ReplaceSeededSettingsDocBlock,
	} {
		replaced, err := replace(page)
		if err != nil {
			return "", err
		}
		page = replaced
	}
	return page, nil
}
