package outposttunnel

func HoldWork(homeDirectory string) (release func()) {
	work := workOf(homeDirectory)
	work.Lock()
	return work.Unlock
}
