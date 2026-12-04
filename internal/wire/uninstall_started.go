package wire

type UninstallStarted struct{}

func (UninstallStarted) Type() string { return "uninstall_started" }

func init() { register[UninstallStarted]() }
