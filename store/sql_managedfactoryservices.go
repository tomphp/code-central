//go:build !js

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/tomoram/code-central/domain"
)

// HoldFactoryLease writes id's Lease when id holds it, or when id's
// Registration names host and no other service's is there unexpired, in
// one statement the engine runs atomically against another service's,
// then reads what is there.
func (v sqlServices) HoldFactoryLease(project, id, host string, now time.Time) (Lease, error) {
	if err := v.exec(`INSERT INTO factory_leases (project, holder, expires) SELECT ?, ?, ?
		WHERE EXISTS (SELECT 1 FROM registrations WHERE id = ? AND host = ? AND host <> '')
			OR EXISTS (SELECT 1 FROM factory_leases WHERE project = ? AND holder = ?)
		ON CONFLICT (project) DO UPDATE SET holder = excluded.holder, expires = excluded.expires
		WHERE factory_leases.holder = excluded.holder OR factory_leases.expires <= ?`,
		project, id, unixNanos(now.Add(ServiceLife)), id, host, project, id, unixNanos(now)); err != nil {
		return Lease{}, fmt.Errorf("%s: holding %s's factory lease: %w", v.s.path, project, err)
	}
	l := Lease{Project: project}
	var expires int64
	err := v.s.db.QueryRowContext(context.Background(), v.s.d.rebind(`SELECT l.holder, COALESCE(r.host, ''), l.expires
		FROM factory_leases l LEFT JOIN registrations r ON r.id = l.holder WHERE l.project = ?`), project).Scan(&l.Holder, &l.Host, &expires)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return l, nil
	case err != nil:
		return Lease{}, fmt.Errorf("%s: reading %s's factory lease: %w", v.s.path, project, err)
	}
	l.Expires = fromUnixNanos(expires)
	return l, nil
}

// The settings a Managed Factory started with are kept as the JSON
// document of the Project record's Managed Factory, with no marks.

func (v sqlServices) PutManagedFactoryRun(r ManagedFactoryRun) error {
	started, err := jsonDoc(encodeManagedFactory(&domain.ManagedFactory{ManagedFactorySettings: r.Started}))
	if err == nil {
		err = v.exec(`INSERT INTO managed_factory_runs (project, service, service_host, started, restarts, last_line, next_start, expires) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (project) DO UPDATE SET service = excluded.service, service_host = excluded.service_host, started = excluded.started,
				restarts = excluded.restarts, last_line = excluded.last_line, next_start = excluded.next_start, expires = excluded.expires`,
			r.Project, r.Service, r.ServiceHost, string(started), r.Restarts, r.LastLine, unixNanos(r.NextStart), unixNanos(r.Expires))
	}
	if err != nil {
		return fmt.Errorf("%s: writing %s's managed factory run: %w", v.s.path, r.Project, err)
	}
	return nil
}

func (v sqlServices) ManagedFactoryRuns() ([]ManagedFactoryRun, error) {
	out, err := queryRows(v, `SELECT project, service, service_host, started, restarts, last_line, next_start, expires FROM managed_factory_runs`,
		func(rows *sql.Rows) (ManagedFactoryRun, error) {
			var r ManagedFactoryRun
			var started string
			var nextStart, expires int64
			if err := rows.Scan(&r.Project, &r.Service, &r.ServiceHost, &started, &r.Restarts, &r.LastLine, &nextStart, &expires); err != nil {
				return r, err
			}
			var f managedFactoryFile
			if field, err := fromJSONDoc([]byte(started), &f); err != nil {
				return r, fmt.Errorf("%s's started settings: %s: %w", r.Project, field, err)
			}
			r.Started, r.NextStart, r.Expires = f.settings(), timeOrZero(nextStart), fromUnixNanos(expires)
			return r, nil
		})
	if err != nil {
		return nil, fmt.Errorf("%s: reading the managed factory runs: %w", v.s.path, err)
	}
	slices.SortFunc(out, byRunProject)
	return out, nil
}

func (v sqlServices) DeleteManagedFactoryRun(project, service string) error {
	if err := v.exec(`DELETE FROM managed_factory_runs WHERE project = ? AND service = ?`, project, service); err != nil {
		return fmt.Errorf("%s: deleting %s's managed factory run: %w", v.s.path, project, err)
	}
	return nil
}

func (v sqlServices) PruneManagedFactoryRuns(now time.Time) error {
	if err := v.exec(`DELETE FROM managed_factory_runs WHERE expires <= ?`, unixNanos(now)); err != nil {
		return fmt.Errorf("%s: pruning the managed factory runs: %w", v.s.path, err)
	}
	return nil
}

// timeOrZero is the time a column unixNanos wrote holds, the zero time
// for 0.
func timeOrZero(n int64) time.Time {
	if n == 0 {
		return time.Time{}
	}
	return fromUnixNanos(n)
}
