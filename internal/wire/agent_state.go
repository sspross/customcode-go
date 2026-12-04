package wire

type AgentState struct {
	TerminalID uint32 `json:"terminal_id"`
	State      string `json:"state"`
}

func (AgentState) Type() string { return "agent_state" }

func init() { register[AgentState]() }
