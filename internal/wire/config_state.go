package wire

type ConfigState struct {
	Hash  *string `json:"hash"`
	Error *string `json:"error"`
}

type ConfigStates map[string]ConfigState
