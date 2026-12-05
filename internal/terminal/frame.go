package terminal

import (
	"encoding/json"
	"fmt"
)

type Frame struct {
	IsControl bool
	Data      []byte
}

type exitFrame struct {
	Type     string `json:"type"`
	ExitCode *int   `json:"exitCode"`
}

type spawnErrorFrame struct {
	Type  string `json:"type"`
	Error string `json:"error"`
}

type bareFrame struct {
	Type string `json:"type"`
}

func control(body any) Frame {
	encoded, err := json.Marshal(body)
	if err != nil {
		panic(fmt.Sprintf("terminal: encode a control frame: %v", err))
	}
	return Frame{IsControl: true, Data: encoded}
}

func exited(exitCode *int) Frame {
	return control(exitFrame{Type: "exit", ExitCode: exitCode})
}

func spawnFailed(reason string) Frame {
	return control(spawnErrorFrame{Type: "spawn_error", Error: reason})
}

func bare(typeName string) Frame {
	return control(bareFrame{Type: typeName})
}
