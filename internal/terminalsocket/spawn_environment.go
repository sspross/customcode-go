package terminalsocket

func spawnEnvironment() map[string]string {
	return map[string]string{
		"CLAUDE_CODE_DISABLE_MOUSE_CLICKS": "1",
		"TERM":                             "xterm-256color",
	}
}
