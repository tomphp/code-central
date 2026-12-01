package api

// PermissionsView is a Project's Permissions as they apply: each list's
// Permission Rules as the human writes them, in order.
type PermissionsView struct {
	Allow []string `json:"allow"`
	Deny  []string `json:"deny"`
	// Defaults is whether the Project has none saved, so the defaults
	// apply.
	Defaults bool `json:"defaults"`
}

// SetPermissionsInput is the human's set_permissions(allow, deny,
// use_defaults?, full?): both lists whole, or use_defaults to clear them.
type SetPermissionsInput struct {
	Allow []string `json:"allow,omitempty" desc:"The Permission Rules to allow, such as write or shell(make test), in order."`
	Deny  []string `json:"deny,omitempty" desc:"The Permission Rules to deny, such as shell(git push:*), in order."`
	// UseDefaults clears the saved Permissions so the defaults apply;
	// no rule may come with it.
	UseDefaults bool `json:"use_defaults,omitempty" desc:"Clear the saved Permissions so the defaults apply; give no rules with it."`
	// Full asks for the Project in place of the Acknowledgement.
	Full bool `json:"full,omitempty"`
}

// AllowPermissionRuleInput is the Factory's allow_permission_rule(rule,
// full?): one rule for the Project's allow list.
type AllowPermissionRuleInput struct {
	Rule string `json:"rule" required:"true" desc:"The Permission Rule to add to the Project's allow list."`
	// Full asks for the Project in place of the Acknowledgement.
	Full bool `json:"full,omitempty"`
}
