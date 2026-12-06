package label

func Name(name string) string {
	if name != "" {
		return name
	}
	return "anonymous"
}
