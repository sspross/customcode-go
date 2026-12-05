package wire

type Uninstall struct{}

func (Uninstall) Type() string { return "uninstall" }

func init() { register[Uninstall]() }
