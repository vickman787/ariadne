package ariadne

// Render() routes are built in milestone 2. For milestone 1 we expose a
// minimal placeholder so the realm has a Render for gnoweb while the
// data model is being exercised through the JSON reads.
func Render(path string) string {
	if path == "" {
		return "# Ariadne\n\nMilestone 1 realm. Render() routes land in M2.\n\n" +
			"Use the vm/qeval endpoint on GetPackage / Check / Stats /\n" +
			"ImportedBy / NewVersions / MostImported for now."
	}
	return "# Ariadne\n\nUnknown route: `" + path + "`. Routes land in M2."
}
