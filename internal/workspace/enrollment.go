package workspace

import "github.com/sspross/customcode-go/internal/api"

func enrollmentOf(machineID int, name string) api.MachineEnrollmentOut {
	return api.MachineEnrollmentOut{MachineID: machineID, Name: name}
}
