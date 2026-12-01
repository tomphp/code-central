# A Managed Factory is controlled over its stdin, not by signals

A Factory in a terminal stops on signals: the first Ctrl-C drains, and a second Ctrl-C, SIGTERM or SIGHUP force-stops. The service that runs a Managed Factory ([ADR 0082](0082-the-service-starts-and-supervises-a-managed-factory-per-project.md)) needs both stops on every OS, and needs to tell an exit only the human can fix from a crash it should restart (Spec code-central-1368).

## Decision

- **Control lines on stdin.** A Factory started with `--managed` reads its stdin a line at a time: `drain` does what a first Ctrl-C does, and `stop` what a second does. It prints and ignores any other line.
- **The end of stdin is a stop.** When stdin closes, as it does when the service dies, the Factory force-stops, so none outlives the service. Its Claims are kept.
- **Signals still work.** A Managed Factory still takes Ctrl-C, SIGTERM and SIGHUP. A Factory without `--managed` ignores its stdin.
- **One exit code for the human: `78`** (`EX_CONFIG`). Every refusal to start and every stop only the human can fix, such as an expired login, exits `78`, for a Factory started by hand too. It is apart from Go's own exits, 2 for a panic and 1 for a fatal log, which the service treats as crashes. The Factory still says why on stderr, in a `refusing to start:` or `stopped:` line.
- **The Heartbeat says `managed`,** so the UI can mark a Managed Factory.

## Considered Options

- **SIGINT and SIGTERM**, as a terminal sends. Rejected: Go can't send either to a child process on Windows.
- **Keeping exit 1 for a refusal and 2 for a stop.** Rejected: a panic exits 2 and a fatal log 1, so the service couldn't tell a Factory that needs the human from one that crashed.

## Consequences

- A script that checked for exit 1 or 2 from the Factory must check for 78.
- The supervisor takes a Failure's reason from the last `refusing to start:` or `stopped:` line on stderr.
