// The Permissions every Turn is given (Spec code-central-1357): the
// Project's, as the Factory last read them, with its Check Commands
// allowed.

package factory

import (
	"strings"
	"sync"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
)

// permissions are the Project's Permissions as last read, with a shell rule
// for each Check Command on the allow list: the defaults until the Project
// is read.
type permissions struct {
	mu      sync.Mutex
	project domain.Permissions
	// leftOutSaid is whether the deny rules the Harness left out of these
	// Permissions have been logged.
	leftOutSaid bool
}

func newPermissions() *permissions {
	return &permissions{project: domain.DefaultPermissions()}
}

// read takes the Permissions and Check Commands from p, a Project read,
// keeping the last for a rule that doesn't parse.
func (ps *permissions) read(p api.ProjectView) error {
	project, err := domain.ParsePermissions(p.Permissions.Allow, p.Permissions.Deny)
	if err != nil {
		return err
	}
	for _, command := range checkCommands(p) {
		if r, err := domain.ParsePermissionRule("shell(" + command + ")"); err == nil {
			project = project.Allowing(r)
		}
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if !ps.project.Equal(project) {
		ps.project, ps.leftOutSaid = project, false
	}
	return nil
}

func checkCommands(p api.ProjectView) []string {
	commands := []string{p.CheckCommand}
	for _, r := range p.Repositories {
		commands = append(commands, r.CheckCommand)
	}
	var out []string
	for _, c := range commands {
		if c = strings.TrimSpace(c); c != "" {
			out = append(out, c)
		}
	}
	return out
}

// forTurn is what a Turn is given: the Project's Permissions, then the
// rules allowed for its Claim.
func (ps *permissions) forTurn(allowed []domain.PermissionRule) domain.Permissions {
	ps.mu.Lock()
	p := ps.project
	ps.mu.Unlock()
	for _, r := range allowed {
		p = p.Allowing(r)
	}
	return p
}

// denyLeftOut logs the deny rules the Harness left out of a Turn: once
// for each change of the Permissions read.
func (f *factory) denyLeftOut(rules []domain.PermissionRule) {
	ps := f.permissions
	ps.mu.Lock()
	said := ps.leftOutSaid
	ps.leftOutSaid = true
	ps.mu.Unlock()
	if !said {
		f.printf("%s can't express the deny rules %s, so they are left out of its Turns", f.harness.Name(), strings.Join(domain.RuleTexts(rules), ", "))
	}
}
