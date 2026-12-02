# Factory run settings live in Project Options and are read each poll

The Factory's run settings were start-up flags: `--parallel` set how many Claim Turns it ran at once, and changing it meant restarting the Factory. Settings the human tunes while a Factory runs, starting with Parallel Turns, are now **Project settings** that the Factory reads on every poll, from the Project view it already reads. Saving one wakes the Project's Factories, so it applies with no restart.

This continues [ADR 0058](0058-the-base-is-a-project-setting-not-the-factorys.md), where the base became a Project setting, and reverses the Factory's "There is no config file; flags are its options" stance for run settings. Flags stay only for what belongs to the machine, not the Project: where the Factory runs, which harness it uses, how it reaches the service.

A retired flag is **refused**, with a pointer to Project Options. It is not kept as a fallback.

## Considered Options

- **The flag as a fallback while the Project has no value.** Rejected: it adds a Default state and a precedence rule, and the UI could show one value while the Factory ran another.
- **A total shared between a Project's Factories.** Rejected: Parallel Turns holds for each Factory, so Factories need no slot coordination.

## Consequences

- A Project stored without a value reads as the default, 3; the store keeps a value only once the human sets it.
- A Factory started with a retired flag exits at once, naming Project Options.
- A new run setting follows this: a Project field, a human-only operation to set it, the Project wake rule comparing it, and the Factory reading it each poll.

## Amendment: the Managed Factory's start options

A Managed Factory ([ADR 0082](0082-the-service-starts-and-supervises-a-managed-factory-per-project.md)) has no command line of the human's, so its start options, such as its Harness, model and Harness Args, are stored per Project and bound to the host that runs it, rather than being flags. The service passes them to the Factory as flags. Retired flags, `--parallel` and `--base`, stay retired and aren't offered among them.
