# The service starts and supervises a Managed Factory per Project

The Factory is a program the human starts in a terminal and keeps running ([ADR 0005](0005-the-local-factory-is-plain-code-starting-one-session-per-claim.md)): when the terminal closes or the machine restarts, nothing works the Project's Tickets until the human starts it again. The service already starts and supervises a Project's Watchers ([ADR 0018](0018-the-service-starts-and-supervises-a-ci-watcher-per-project.md), [ADR 0020](0020-an-integration-runs-as-a-watcher-supervised-by-the-service.md)). This refines ADR 0005 the same way: the service can start, supervise and stop a **Managed Factory** for a Project (Spec code-central-1368). A Factory started by hand still works as before.

## Decision

- **A child of the service.** The service runs `code-central-factory` from beside its own executable, with `--managed`, in the clone the Project's settings name, with `CODE_CENTRAL_URL` naming this service and `CODE_CENTRAL_PROJECT` the Project.
- **One per Project, on a named host and path.** The Project's settings name the host and the clone. Only a service on that host may run it, and only the one holding the Project's **Factory Lease**, held, renewed and lapsed as the Watcher Lease is ([ADR 0068](0068-several-services-may-share-a-postgres-store.md)).
- **Force-stopped when the service stops.** The service writes `stop` to the Factory's stdin, closes it, and kills what is left after a stop limit. Claims are kept, and the next start resumes them. A killed service's pipe closes, and the Factory force-stops on that ([ADR 0083](0083-a-managed-factory-is-controlled-over-its-stdin-not-by-signals.md)).
- **Crashes are restarted, refusals are not.** Any exit nobody asked for is a crash, restarted with the Watchers' backoff. An exit with the human-needed code is **Failed**, and isn't restarted until the human's Start.
- **Stops, Failures and Starts are kept in the Store.** The human's Drain, Force stop and Start are Store writes, never calls to a process, so each works from any service sharing the Store and survives restarts.

## Considered Options

- **A separate launcher**, such as a launchd or systemd unit per Project. Rejected: one per OS, set up outside Code Central, and invisible to the UI and to the other services sharing the Store.
- **Draining when the service stops.** Rejected: a service restart would wait on the longest running Turn. Claims are kept, so a Force stop loses no work.
- **Letting the Factory outlive the service.** Rejected: its Heartbeats, Session Events and Chat replies go to the service, and a restarted service would start a second Factory beside it.

## Consequences

- `code-central-factory` must be installed beside the service's executable. A missing one is a Failure.
- The Factory's single-Factory lock stays: a Factory started by hand on the host makes the Managed Factory refuse, and it goes Failed.
- The Factory's output goes to the Factory Log, on the service that runs it, in place of a terminal.
