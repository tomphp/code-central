// The one API module: everything the UI reads, every human action and the
// live feed go through an Api. createHttpApi (http.ts) is the real one,
// which tests and stories run on the WASM Core (core/core.ts). contract/
// pins createHttpApi on the WASM Core and against the real service.
import type {
  AutoAccept,
  ChangeEvent,
  CIOverviewFilter,
  CIOverview,
  FindSpecsFilter,
  FindTicketsFilter,
  HeldSessionEvent,
  CIRuleChange,
  AutoFixChange,
  CITrackingChange,
  RepositoryCIChange,
  LandingInput,
  LinkedRow,
  ManagedFactorySettings,
  NeedsMeView,
  Options,
  PhoneView,
  ProjectRow,
  ProjectView,
  SpecAcknowledgement,
  SpecDetail,
  SpecQuestions,
  SpecRow,
  SearchResult,
  SubmitMapResult,
  SubmitRequirementResult,
  FactoryLogLine,
  TicketAcknowledgement,
  TicketRow,
  TicketView,
  Transcript,
  UsageFilter,
  SessionUsageFilter,
  SessionUsageView,
  SetPushSubscriptionInput,
  StorageView,
  TargetView,
  ChatItem,
  ChatMessage,
  ChatOutcome,
  Conversation,
  UsageView, GitHubIssuesChange, AzureBoardsChange, ModelsChange, NeedsMeReason,
  RepositoryAdd,
  RepositoryChange,
} from "./types";

// TicketActions maps each human action on one Ticket to its request body
// and result. Every one is `POST /api/p/{key}/tickets/{n}/{action}` with
// that body, so adding an action needs no new Api method: a panel's
// ticket declares its action by merging into this interface from its own
// file under ./actions/ (actions/move.ts is the example).
//
//   declare module "../api" {
//     interface TicketActions { answer: { body: { question: number; answer: string }; result: TicketView } }
//   }
// eslint-disable-next-line @typescript-eslint/no-empty-object-type -- empty until a module augments it, as above
export interface TicketActions {}
export type TicketAction = keyof TicketActions;

export interface EventHandlers {
  onEvent(e: ChangeEvent): void;
  // onOpen is called each time the feed is live: first with
  // reconnect=false, then reconnect=true after every reconnect, when
  // notices may have been missed and everything should be refetched.
  onOpen?(info: { reconnect: boolean }): void;
}

export interface TranscriptHandlers {
  // onEvent is called once for each Session Event, oldest first: the held
  // ones, then each new one. A reconnect resumes after the last one, so
  // none is repeated or missed.
  onEvent(e: HeldSessionEvent): void;
  // onTail is called before events that follow a gap: ones dropped (or
  // lost to a restart) before they could be sent, so the follower holds
  // only the tail of the session.
  onTail?(): void;
  // onHost is called, in place of any event, when another service on a
  // Shared Store holds the Transcript, with its host: the stream has
  // ended, and stopping the subscription releases it.
  onHost?(host: string): void;
  // onOpen is called each time the stream is live: first with
  // reconnect=false, then reconnect=true after every reconnect.
  onOpen?(info: { reconnect: boolean }): void;
}

export interface FactoryLogHandlers {
  // onLine is called once for each line, oldest first: the held ones, then
  // each new one. A reconnect resumes after the last one, so none is
  // repeated or missed.
  onLine(l: FactoryLogLine): void;
  // onHost is called, in place of any line, when another service holds the
  // Factory Log, with its host: the stream has ended, and stopping the
  // subscription releases it.
  onHost?(host: string): void;
  // onOpen is called each time the stream is live: first with
  // reconnect=false, then reconnect=true after every reconnect.
  onOpen?(info: { reconnect: boolean }): void;
}

// ChatHandlers hear the Conversation stream. A reconnect resumes after the
// last event, so none is repeated or missed.
export interface ChatHandlers {
  // onConversation is called with the Conversation as it stands: first on
  // opening, and again when the events a reconnect missed are no longer held
  // or a new Conversation starts (after onReplaced). The client replaces
  // what it holds.
  onConversation(c: Conversation): void;
  // onMessage is a new Chat Message: the human's, or the Claude one a reply
  // fills.
  onMessage?(m: ChatMessage): void;
  // onItem is a new item of the running reply.
  onItem?(item: ChatItem): void;
  // onOutcome is the end of the running reply.
  onOutcome?(o: { outcome: ChatOutcome; error?: string }): void;
  // onSession is the session ID and Resume Command the Factory reported.
  onSession?(s: { session_id: string; resume_command: string }): void;
  // onReplaced says the Conversation was replaced; the new one follows as
  // onConversation.
  onReplaced?(): void;
  onOpen?(info: { reconnect: boolean }): void;
}

export interface Api {
  listProjects(): Promise<ProjectRow[]>;
  needsMe(): Promise<NeedsMeView>;
  // findTickets leaves out Done and Cancelled Tickets unless the filter names them.
  findTickets(project: string, filter?: FindTicketsFilter): Promise<TicketRow[]>;
  getTicket(project: string, id: string): Promise<TicketView>;
  getSpec(project: string, spec: string): Promise<SpecDetail>;
  // findSpecs leaves out finished Specs unless the filter asks for them.
  findSpecs(project: string, filter?: FindSpecsFilter): Promise<SpecRow[]>;
  // submitRequirement creates a Requirement from the human's text: its
  // Spec and three Stage Tickets, Grilling ready for a Factory. With map,
  // a finished Map, it writes the Spec from that Map: only the Spec and
  // Tickets Stages, Spec ready, and the Spec's map Tag names the Map. With
  // skipGrilling (Straight to Spec) it makes only those two Stages, from the
  // text alone, and no map Tag; it can't be given with map. With draft (not
  // with map) every Ticket is saved as Draft, not Ready.
  submitRequirement(project: string, text: string, map?: string, skipGrilling?: boolean, draft?: boolean): Promise<SubmitRequirementResult>;
  // submitMap creates a Map from the human's text: its Spec, with the
  // Map's empty sections, and a Charting Ticket ready for a Factory.
  submitMap(project: string, text: string, draft?: boolean): Promise<SubmitMapResult>;
  // submitPrototype asks for a Prototype on any Spec from the human's
  // text: a Ready prototype Ticket titled by its first line.
  submitPrototype(project: string, spec: string, text: string): Promise<TicketAcknowledgement>;
  // submitRetro asks for a Retro on finished work, a Done or Cancelled
  // Ticket or a Finished Spec, with the human's optional note: a Ready retro
  // Ticket on the Project's Retros Spec.
  submitRetro(project: string, target: string, note?: string): Promise<TicketAcknowledgement>;
  // submitSmallChange opens a Ready Ticket on the Project's Small Changes
  // Spec from the human's text, titled by its first line.
  submitSmallChange(project: string, text: string, draft?: boolean): Promise<TicketAcknowledgement>;
  // submitBug files a Ready Bug on the Project's Bugs Spec from the human's
  // text, titled by its first line.
  submitBug(project: string, text: string, draft?: boolean): Promise<TicketAcknowledgement>;
  // newTicket opens a Ready Ticket on spec from the human's text, titled
  // by its first line: New Ticket, offered where the Spec is ticketable.
  newTicket(project: string, spec: string, text: string, draft?: boolean): Promise<TicketAcknowledgement>;
  // specQuestions rolls up a Spec's Questions: its Tickets' Rounds.
  specQuestions(project: string, spec: string): Promise<SpecQuestions>;
  // search finds the Project's Specs and Tickets by Exact ID or ranked
  // words, Exact Hits first; it refuses with index_building while the
  // Search Index is still building.
  search(project: string, query: string): Promise<SearchResult>;
  act<A extends TicketAction>(
    project: string,
    id: string,
    action: A,
    body: TicketActions[A]["body"],
  ): Promise<TicketActions[A]["result"]>;
  // editSpec changes a Spec's title or body, sending only what changed
  // (edit_spec). The text it replaces is kept in the Spec's edits; a
  // change that changes nothing writes nothing, and an empty title is
  // refused as invalid. A Spec in any State takes it: the UI decides
  // where to offer it.
  editSpec(project: string, spec: string, change: { title?: string; body?: string }): Promise<SpecAcknowledgement>;
  // archiveProject puts away a Project whose Tickets are all finished;
  // an Archived Project refuses every write until unarchiveProject.
  archiveProject(project: string): Promise<ProjectView>;
  unarchiveProject(project: string): Promise<ProjectView>;
  // renameProject changes a Project's display name, never its key.
  renameProject(project: string, displayName: string): Promise<ProjectView>;
  // setLandingMethod sets how the Project's accepted work lands. The
  // remote is trimmed; under Push it can't be empty, and without Push an
  // empty one is stored as origin.
  setLandingMethod(project: string, landing: LandingInput): Promise<ProjectView>;
  // setCITracking sets the Project's CI settings: CI Tracking, the PAT
  // environment variable and the Ignored workflows, trimmed, with blanks
  // and repeats dropped. Turning CI Tracking on checks each watched
  // Repository's CI entry.
  setCITracking(project: string, ci: CITrackingChange): Promise<ProjectView>;
  // setAutoFix sets the Project's Auto-fix: on or off, the Fix instructions
  // and the limit (1 to 10). It can't be turned on while CI Tracking is
  // off, and the Fix instructions can't be empty.
  setAutoFix(project: string, autoFix: AutoFixChange): Promise<ProjectView>;
  // setRepositoryCI sets a Repository's CI entry, the Home's included:
  // Not watched, or its CI Provider and what it watches, which, while CI
  // Tracking is on, must pass the CI Watcher's check.
  setRepositoryCI(project: string, name: string, ci: RepositoryCIChange): Promise<ProjectView>;
  // setGitHubIssues sets the Project's GitHub Issues settings. The
  // repository and label are trimmed; turning it on needs a repository as
  // owner/name and a passing Issues check, and the first time creates the
  // Issues Spec, titled like "GitHub Issues: acme/web", which follows a
  // changed repository unless the human retitled it.
  setGitHubIssues(project: string, settings: GitHubIssuesChange): Promise<ProjectView>;
  // setAzureBoards sets the Project's Azure Boards settings. Each mode's
  // settings are trimmed, URLs tidied, and kept; turning it on needs the
  // chosen mode's and a passing Azure Boards check, as does changing
  // what it runs while on. The first turn-on creates the Azure Boards
  // Spec, titled like "Azure Boards: contoso/web", which follows the
  // chosen mode's project unless the human retitled it.
  setAzureBoards(project: string, settings: AzureBoardsChange): Promise<ProjectView>;
  // setModels replaces the Project's Models rows whole: a kind left out
  // is set to Default, and so is the Chat row. A model is trimmed and
  // can't be blank or span lines; an effort must be one of the valid
  // levels.
  setModels(project: string, models: ModelsChange): Promise<ProjectView>;
  // setSubagentExploration turns on or off the implementation guide's
  // subagent line, from the next Claim and the next get_stage_guide.
  setSubagentExploration(project: string, on: boolean): Promise<ProjectView>;
  // setModelAssignment turns on or off the tickets guide's model and effort
  // assignment (human-only), off to begin with.
  setModelAssignment(project: string, on: boolean): Promise<ProjectView>;
  // setAutoAccept turns the Project's Auto-accept setting on or off per
  // kind (human-only), all off to begin with; a kind left out keeps its
  // value.
  setAutoAccept(project: string, kinds: Partial<AutoAccept>): Promise<ProjectView>;
  // setParallelTurns sets the most Claim Turns each of the Project's Factories
  // runs at once (human-only), 1 to 20; it refuses a value outside that.
  setParallelTurns(project: string, n: number): Promise<ProjectView>;
  // setMergeCheck turns on or off running the Check Command on a merge the
  // Factory made before it advances the Base (human-only), off to begin with.
  setMergeCheck(project: string, on: boolean): Promise<ProjectView>;
  // setManagedFactory saves the Project's Managed Factory settings whole,
  // keeping its marks (human-only). It refuses a clone path the service
  // can't use, naming the field in the error.
  setManagedFactory(project: string, settings: ManagedFactorySettings): Promise<ProjectView>;
  // removeManagedFactory takes the Managed Factory's settings away (human-only);
  // it refuses while the Managed Factory is running or draining.
  removeManagedFactory(project: string): Promise<ProjectView>;
  // startManagedFactory has the service on the Managed Factory's host start
  // it, clearing its Stop mark and Failure (human-only); it refuses while
  // it is running or draining, or no service is on its host.
  startManagedFactory(project: string): Promise<ProjectView>;
  // drainManagedFactory has the Managed Factory finish its Turns and exit,
  // or not start (human-only).
  drainManagedFactory(project: string): Promise<ProjectView>;
  // forceStopManagedFactory has the Managed Factory end its Turns at once,
  // Claims kept, or not start (human-only); after a drain it makes it a force
  // stop.
  forceStopManagedFactory(project: string): Promise<ProjectView>;
  // setPermissions saves the Project's allow and deny Permission Rules whole
  // (human-only), or with useDefaults clears them so the defaults apply. It
  // refuses a rule it can't parse, naming the list in the error's field.
  setPermissions(project: string, change: { allow: string[]; deny: string[] } | { useDefaults: true }): Promise<ProjectView>;
  // setFocusKinds replaces the Project's list of Needs Me reasons that are
  // off whole, keeping them in group order with duplicates collapsed. It
  // refuses anything that isn't a Needs Me reason.
  setFocusKinds(project: string, off: NeedsMeReason[]): Promise<ProjectView>;
  // setCheckCommand sets the Project's Check Command (human-only), the
  // default for each Repository without its own: trimmed, empty for none,
  // refused when it holds a line break.
  setCheckCommand(project: string, command: string): Promise<ProjectView>;
  // addCIRule adds a CI Rule and creates its Spec, titled like "CI: ci.yml
  // on main"; editCIRule changes the rule on Spec spec, and
  // removeCIRule removes it, leaving its Spec as the record. Workflow and
  // branch are trimmed; two rules can't watch the same workflow and branch.
  addCIRule(project: string, rule: CIRuleChange): Promise<ProjectView>;
  editCIRule(project: string, spec: string, rule: CIRuleChange): Promise<ProjectView>;
  removeCIRule(project: string, spec: string): Promise<ProjectView>;
  // addRepository adds a Repository at the end of the landing order, its
  // Base main unless named; editRepository changes the named one's Clone
  // URL, Base or local path, never its name, and never the Home
  // Repository's; removeRepository removes one no unfinished Ticket has
  // changed, never the Home Repository; setLandingOrder takes every
  // Repository Name once, in the new order. Each refusal gives a fix.
  addRepository(project: string, repository: RepositoryAdd): Promise<ProjectView>;
  editRepository(project: string, name: string, change: RepositoryChange): Promise<ProjectView>;
  removeRepository(project: string, name: string): Promise<ProjectView>;
  setLandingOrder(project: string, names: string[]): Promise<ProjectView>;
  // unlink detaches a Spec's or Ticket's Link (ticket 42). It isn't a
  // TicketAction: its target, a Spec or a Ticket, goes in the body.
  unlink(project: string, target: string): Promise<LinkedRow>;
  // setTags merges tags into a Spec's or Ticket's Tags, overwriting only
  // the keys it names; removeTags removes the keys named.
  setTags(project: string, target: string, tags: Record<string, string>): Promise<TargetView>;
  removeTags(project: string, target: string, keys: string[]): Promise<TargetView>;
  // addLabels adds Labels to a Spec or Ticket, each once; removeLabels
  // removes those named. Only the human may add or remove auto-accept, and
  // adding it accepts the In Review Tickets it now covers in the same
  // write; removing it undoes nothing.
  addLabels(project: string, target: string, labels: string[]): Promise<TargetView>;
  removeLabels(project: string, target: string, labels: string[]): Promise<TargetView>;
  // options reads the human's Options; setOptions changes those given and
  // answers with them all as they now stand. An unknown Option or a value
  // outside its set is refused as invalid, naming it, and nothing changes.
  options(): Promise<Options>;
  setOptions(change: Partial<Options>): Promise<Options>;
  // phone reads the Tailnet State and the Push Subscription; setting and
  // clearing the Push Subscription answer with them as they now stand.
  phone(): Promise<PhoneView>;
  setPushSubscription(input: SetPushSubscriptionInput): Promise<PhoneView>;
  clearPushSubscription(): Promise<PhoneView>;
  // usage reads Usage: the Code Central calls agents made in one Project,
  // or all of them, over the last 7 (the default), 30 or 90 local days.
  // An unknown Project is not_found.
  usage(filter?: UsageFilter): Promise<UsageView>;
  // ciOverview reads the CI view (code-central-258): one Project's CI Runs, or
  // every active Project's with CI Tracking on, and their CI Watchers.
  // An unknown Project is not_found.
  ciOverview(filter?: CIOverviewFilter): Promise<CIOverview>;
  // sessionUsage reads one session's responses, oldest first, each with
  // its Context Size, for its line chart. An unknown Project is not_found;
  // an unknown session has none.
  sessionUsage(filter: SessionUsageFilter): Promise<SessionUsageView>;
  // storage reads the Storage tab (Spec code-central-1032): where the
  // Store is and its size, each Project's counts, or project's alone, the
  // process's memory and the services registered on the Store. An unknown
  // Project is not_found.
  storage(project?: string): Promise<StorageView>;
  // subscribe opens the live feed and returns a function that closes it.
  subscribe(handlers: EventHandlers): () => void;
  // transcript reads Claim number claim's Transcript (ticket 110).
  transcript(project: string, id: string, claim: number): Promise<Transcript>;
  // subscribeTranscript follows Claim number claim's Transcript, even
  // after the Claim ends, and returns a function that stops it.
  subscribeTranscript(project: string, id: string, claim: number, handlers: TranscriptHandlers): () => void;
  // getChat reads the Project's current Conversation; with none its
  // availability is "none". The writes answer with the Conversation as it
  // then stands. startConversation replaces the current one, an empty model
  // or effort taking the Chat row's default. sendChatMessage with no
  // Conversation starts one with the Chat row's defaults; it is refused
  // while a reply runs and while the Conversation is unavailable.
  // stopChatReply does nothing when no reply runs.
  getChat(project: string): Promise<Conversation>;
  startConversation(project: string, pick: { model: string; effort: string }): Promise<Conversation>;
  sendChatMessage(project: string, text: string): Promise<Conversation>;
  stopChatReply(project: string): Promise<Conversation>;
  // subscribeChat follows the Project's current Conversation (Spec
  // code-central-633) and returns a function that stops it.
  subscribeChat(project: string, handlers: ChatHandlers): () => void;
  // subscribeFactoryLog follows the Project's Factory Log (Spec
  // code-central-1368) and returns a function that stops it.
  subscribeFactoryLog(project: string, handlers: FactoryLogHandlers): () => void;
}

// projectOf is a display ID's Project Key: everything before the last "-".
export function projectOf(id: string): string {
  const i = id.lastIndexOf("-");
  return i < 0 ? "" : id.slice(0, i);
}

// numberOf is a display ID's number: everything after the last "-".
export function numberOf(id: string): string {
  return id.slice(id.lastIndexOf("-") + 1);
}
