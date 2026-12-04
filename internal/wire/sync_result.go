package wire

type SyncResult struct {
	SyncID  string `json:"sync_id"`
	Harness string `json:"harness"`
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
}

func (SyncResult) Type() string { return "sync_result" }

func init() { register[SyncResult]() }
