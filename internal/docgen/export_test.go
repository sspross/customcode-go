package main

import "github.com/sspross/customcode-go/internal/cli"

type DocumentedProgram struct {
	Name     string
	Role     string
	Usage    string
	Commands []cli.Command
}

type Page struct {
	Path       string
	Regenerate func(current string) (string, error)
}

func RenderConfiguration(programs []DocumentedProgram) string {
	internal := make([]documentedProgram, 0, len(programs))
	for _, program := range programs {
		internal = append(internal, documentedProgram{name: program.Name, role: program.Role, usage: program.Usage, commands: program.Commands})
	}
	return renderConfiguration(internal)
}

func DocumentedPrograms() []DocumentedProgram {
	var programs []DocumentedProgram
	for _, program := range documentedPrograms() {
		programs = append(programs, DocumentedProgram{Name: program.name, Role: program.role, Usage: program.usage, Commands: program.commands})
	}
	return programs
}

func Pages() []Page {
	var registered []Page
	for _, each := range pages {
		registered = append(registered, Page{Path: each.path, Regenerate: each.regenerate})
	}
	return registered
}
