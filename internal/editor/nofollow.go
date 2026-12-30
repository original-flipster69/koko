package editor

// openNoFollow returns the O_NOFOLLOW flag for the current platform, or 0
// where the flag is not defined (e.g. Windows), keeping builds cross-platform.
func openNoFollow() int {
	return noFollowFlag
}
