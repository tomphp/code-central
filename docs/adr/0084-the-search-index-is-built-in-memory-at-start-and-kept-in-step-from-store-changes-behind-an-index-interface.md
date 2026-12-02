# The Search Index is built in memory at start and kept in step from Store Changes, behind an Index interface

The human and agents need to find a Spec or Ticket by its ID, its title or any text it holds, in a Project that grows by thousands of records (Spec code-central-1387). Each Store Kind could answer in a different way, so the search had to choose where its index lives.

## Decision

- **An in-memory Search Index, built at start.** Each service builds one Search Index per Project in the background when it starts, reading every Project, Archived ones too, through the Store's View, and serves at once while it builds. A `search` made before the build ends waits up to 5 s, then fails with `index_building`. When the build ends the service logs one line per Project and a total:

  ```text
  code-central serve: search index: acme: 3 records (2 Tickets, 1 Spec) in 0ms
  code-central serve: search index: 3 records in 1 Project in 0ms
  ```

- **Kept in step from Store Changes.** The Indexer is a core area ([ADR 0074](0074-the-core-is-split-into-areas-over-a-shared-foundation-and-a-guard-keeps-them-apart.md)). The notifying Store wrapper calls it for each Change it delivers, beside the Bus publish and the wake. It does not subscribe to the Bus, which drops notices for a subscriber that falls behind: a dropped notice would leave the Search Index wrong until the next restart. A `project.changed` that reaches the wrapper (a new Project, an Import, or the Postgres Store after its `LISTEN` connection was lost, [ADR 0068](0068-several-services-may-share-a-postgres-store.md)) re-indexes the whole Project.
- **Each service holds its own.** Services sharing a Store each build and keep their own Search Index, fed by the Changes the Store delivers to them, so no service reads another's.
- **Behind an `Index` interface.** The pure `search` package holds the interface, the in-memory implementation and the query parser, tokenizer and stemmer another implementation may reuse. It has `Put` and `Search` only. `Reset` and `Remove` are left out because nothing is deleted: numbers are never reused and Archived Projects stay readable. A disk index adds whatever its checkpoint needs.
- **The WebAssembly fake gets search through the real core** ([ADR 0060](0060-the-uis-fake-is-the-real-core-built-to-webassembly.md)): `search` is pure Go, so its Indexer builds in the background there as it does in the service.

## Considered Options

- **A. In memory, built at start (chosen).** It works the same on every Store Kind, needs no Migration, can't drift from the Store because it is rebuilt from it, and works on a Shared Store.
- **B. A persistent index on disk.** Rejected for now: it needs a checkpoint, a Migration and a way to find and repair drift, and a Shared Store would need each service's copy kept honest. The logged build time is the evidence that would justify it: when a service's build takes long enough that waiting for it is felt, move to B behind the same interface.
- **C. The database's full text.** Rejected: SQLite, Postgres and the file Store differ in what they offer, the file Store has none, and ranking, stemming and typo tolerance would differ by Store Kind.

## Consequences

- A restart rebuilds the Search Index, so there is no rebuild command. Bring one back with a disk index.
- Memory use grows with the text of all Projects' work.
- Searching is within one Project, beyond a full ID that names another Project's record.
