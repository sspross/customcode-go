package wire

type HelloOK struct {
	MachineID     int64  `json:"machine_id"`
	Name          string `json:"name"`
	ServerVersion string `json:"server_version"`
}

func (HelloOK) Type() string { return "hello_ok" }

func init() { register[HelloOK]() }
