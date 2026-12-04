package wire

type OSUpdates struct {
	PendingCount           int      `json:"pending_count"`
	RebootRequired         bool     `json:"reboot_required"`
	RebootRequiredPackages []string `json:"reboot_required_packages"`
}

func (OSUpdates) Type() string { return "os_updates" }

func init() { register[OSUpdates]() }
