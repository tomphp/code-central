package ops

import "github.com/tomoram/code-central/api"

// The Managed Factory (Spec code-central-1368): the human's alone, over
// HTTP only.

// SetManagedFactory is set_managed_factory.
var SetManagedFactory = &Definition[api.SetManagedFactoryInput, api.Written[api.ProjectView]]{
	Name: "set_managed_factory", Audience: HumanOnly, Write: true,
	HTTP: "POST /api/p/{key}/set_managed_factory",
	Doc:  "Set the Project's Managed Factory whole: the host and clone its service runs it from, and its options. A running Managed Factory takes them at its next start.",
}

// RemoveManagedFactory is remove_managed_factory.
var RemoveManagedFactory = &Definition[api.ManagedFactoryInput, api.Written[api.ProjectView]]{
	Name: "remove_managed_factory", Audience: HumanOnly, Write: true,
	HTTP: "POST /api/p/{key}/remove_managed_factory",
	Doc:  "Remove the Project's Managed Factory; refused while it is running or draining.",
}

// StartManagedFactory is start_managed_factory.
var StartManagedFactory = &Definition[api.ManagedFactoryInput, api.Written[api.ProjectView]]{
	Name: "start_managed_factory", Audience: HumanOnly, Write: true,
	HTTP: "POST /api/p/{key}/start_managed_factory",
	Doc:  "Start the Project's Managed Factory: clear its Stop mark and Failure and have a service on its host run it; refused while it is running or draining.",
}

// DrainManagedFactory is drain_managed_factory.
var DrainManagedFactory = &Definition[api.ManagedFactoryInput, api.Written[api.ProjectView]]{
	Name: "drain_managed_factory", Audience: HumanOnly, Write: true,
	HTTP: "POST /api/p/{key}/drain_managed_factory",
	Doc:  "Drain the Project's Managed Factory: it finishes its Turns and exits, and stays stopped until started.",
}

// ForceStopManagedFactory is force_stop_managed_factory.
var ForceStopManagedFactory = &Definition[api.ManagedFactoryInput, api.Written[api.ProjectView]]{
	Name: "force_stop_managed_factory", Audience: HumanOnly, Write: true,
	HTTP: "POST /api/p/{key}/force_stop_managed_factory",
	Doc:  "Force stop the Project's Managed Factory: it ends its Turns at once, and stays stopped until started.",
}
