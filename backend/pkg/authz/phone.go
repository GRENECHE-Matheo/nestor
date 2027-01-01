package authz

// MetaPhone marks the few routes a linked phone may call. Every other one is closed to it, whatever its rights: many
// routes, such as changing a profile or a password, are open to any signed-in person, and a phone is not that person.
const MetaPhone = "arcane:phone"

// PhonePermissions is the most a linked phone may ever do: see the apps and the alerts, and turn the PCs on and off. Its
// owner's own rights bound it further, at each request.
func PhonePermissions() []string {
	return []string{PermComputersRead, PermComputersControl, PermContainersList, PermProjectsList, PermImageUpdatesList}
}

// PhoneMayCall reports whether a route is open to linked phones.
func PhoneMayCall(metadata map[string]any) bool {
	open, _ := metadata[MetaPhone].(bool)
	return open
}
