package upgrade

// takeOwner does nothing: on Windows a new file gets its rights from its folder.
func takeOwner(path, like string) error {
	return nil
}
