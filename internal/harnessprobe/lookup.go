package harnessprobe

func FindOnPath(binary, path string) (string, bool) {
	return lookUp(binary, path)
}

func EnvironmentWithPath(environment []string, path string) []string {
	return withPath(environment, path)
}
