package terminal

type SpawnRequest struct {
	Dir             string
	Env             map[string]string
	Cols            int
	Rows            int
	ScrollbackBytes int
}

type RemotePTY interface {
	Spawn(request SpawnRequest)
	Write(data []byte)
	Resize(cols, rows int)
	PauseReading()
	ResumeReading()
	Kill()
}
