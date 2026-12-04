// The triage inbox: on the left, a top row of the split "+ New" button
// (New requirement, with Requirement and Map in its ▾ menu) and "◎ Focus",
// then Projects and Views (the first two linking the Activity and Board views), then
// an Admin section linking CI, Usage and
// Options; the list in the middle; the selected Requirement, Map or plain
// Spec and Ticket on the right. A layout only: the data comes from live.tsx and the
// Ticket pane is shared with any later view.
import { useState } from "react";
import { projectOf } from "../api/api";
import { SearchBox } from "../search/opener";
import {
  FINISHED,
  STATES,
  type MapView,
  type ProjectRow,
  type SpecDetail,
  type TicketView,
} from "../api/types";
import { REASON_LABEL, projectItemOf, ticketOf } from "../format";
import type { InboxData, ProjectSpec } from "../live";
import { useNeedsMe } from "../needsme/context";
import { useProjectScope } from "../projectScope";
import { InboxDetail } from "./InboxDetail";
import { OptionsLink } from "../options/OptionsLink";
import { UsageLink } from "../usage/UsageLink";
import { CILink } from "../ci/CILink";
import { ActivityLink } from "../activity/ActivityLink";
import { BoardLink } from "../board/BoardLink";
import { SidebarTop, type SidebarTopProps } from "./SidebarTop";
import { NewSplit } from "../requirement/NewSplit";
import { BackBar, InboxHead } from "../phone/InboxHead";
import { usePhoneLayout } from "../phone/phoneLayout";
import { ArchivedProjects, ProjectFilter } from "./Projects";
import { AllTicketsBySpec, AllTicketsByTicket, matchesId } from "./AllTickets";
import { SpecRow } from "./SpecRow";
import { StateListBySpec } from "./StateListBySpec";
import { FilterButton } from "./FilterButton";
import { NeedsMeLink } from "./NeedsMeLink";
import { StateList } from "./StateList";
import { Drafts } from "./Drafts";
import { byCreation, requirementList, stateList } from "./lists";
import { ListToggleBar } from "./ListToggleBar";
import { storedFinished, storedGroup, storeFinished, storeGroup } from "./groupPreference";
import { clickTo, hrefFor, type UiLocation } from "../url";
import { OneProject } from "./ShortId";

export interface InboxProps {
  now: Date;
  data?: InboxData;
  loc: UiLocation;
  navigate(patch: Partial<UiLocation>): void;
  // requirement is the selected Requirement, once read.
  requirement?: SpecDetail & {
    requirement: NonNullable<SpecDetail["requirement"]>;
  };
  // map is the selected Map, once read; it shares requirement's place.
  map?: SpecDetail & { map: MapView };
  // spec is the selected plain Spec, neither a Requirement nor a Map,
  // once read; it shares requirement's place too.
  spec?: SpecDetail;
  requirementError?: string;
  ticket?: TicketView;
  ticketError?: string;
}

export function Inbox({
  now,
  data,
  loc,
  navigate,
  requirement,
  map,
  spec,
  requirementError,
  ticket,
  ticketError,
}: InboxProps) {
  const needsMe = useNeedsMe();
  const { project: scope, sole } = useProjectScope();
  const projects = data?.projects ?? [];
  const archived = projects.filter((p) => p.archived);
  const isArchived = (id: string) =>
    archived.some((p) => p.key === projectOf(id));
  // Stage Tickets are never Needs Me rows: their Requirement's row stands in.
  const { requirements: needingReqs, groups } = needsMe.rows(scope);
  const tickets = needsMe.tickets(scope);
  const requirements = requirementList(needsMe.requirements(scope));
  // The Requirements view lists Maps among the Requirements.
  const listed = requirementList(byCreation([...requirements, ...needsMe.maps(scope)]));
  // In flight: unfinished, and nothing of it waits on the human.
  const inFlight = requirements.filter(
    (s) => !s.finished && !s.requirement?.needs.length,
  );
  const drafts = tickets.filter((t) => t.state === "Draft");
  const shownCount = needsMe.count(scope);
  const totalCount = needsMe.count();

  // Selecting a row: a Ticket row leaves any Requirement; a Requirement
  // row opens on its default Ticket.
  const go = (patch: Partial<UiLocation>) => clickTo(navigate, patch);
  const rowLink = (id: string) => ({
    href: hrefFor({ ...loc, requirement: undefined, ticket: id }),
    onClick: go({ requirement: undefined, ticket: id }),
    "data-id": id,
    "aria-current":
      !loc.requirement && loc.ticket === id ? ("true" as const) : undefined,
  });
  // specLink opens a Spec, a Requirement or Map, on its default Ticket.
  const specLink = (id: string) => ({
    href: hrefFor({ ...loc, requirement: id, ticket: undefined }),
    onClick: go({ requirement: id, ticket: undefined }),
  });
  const requirementLink = (id: string) => ({
    ...specLink(id),
    "data-id": id,
    "aria-current": loc.requirement === id ? ("true" as const) : undefined,
  });
  // specRow is a Spec's row in the Requirements view and Needs Me, opening
  // on all of its Tickets.
  const specRow = (s: ProjectSpec, { quietWhenIdle = false } = {}) => (
    <SpecRow
      key={s.id}
      id={s.id}
      spec={s}
      all={needsMe.ticketsOf(s.id)}
      now={now}
      link={requirementLink(s.id)}
      ticketLink={rowLink}
      selectedTicket={loc.ticket}
      quietWhenIdle={quietWhenIdle}
    />
  );

  const showFinished = loc.finished ?? storedFinished();
  const chooseFinished = (on: boolean) => {
    storeFinished(on);
    navigate({ finished: on ? true : undefined });
  };
  // The ID search is page-only. While it is not empty it overrides Show
  // finished; By Spec also takes every Ticket of a Spec whose own ID matches.
  const [search, setSearch] = useState("");
  const query = search.trim();
  const listedTickets = query
    ? tickets.filter((t) => matchesId(t.id, query))
    : showFinished
      ? tickets
      : tickets.filter((t) => !FINISHED.includes(t.state));
  const specSearchTickets = tickets.filter((t) => matchesId(t.id, query) || matchesId(t.spec, query));
  // The grouping in effect: the URL's, else this browser's last pick.
  const grouping = loc.group ?? storedGroup();
  const chooseGroup = (g: "spec" | "ticket") => {
    storeGroup(g);
    navigate({ group: g === "spec" ? "spec" : undefined });
  };
  const toggleBar = (
    <ListToggleBar
      tickets={loc.list === "tickets"}
      search={search}
      onSearch={setSearch}
      grouping={grouping}
      onGroup={chooseGroup}
      showFinished={showFinished}
      onShowFinished={chooseFinished}
    />
  );

  // Only an active Project has a Project Options link: an Archived one takes no writes.
  const projectFilter = (p: ProjectRow) => (
    <ProjectFilter
      key={p.key}
      project={p}
      now={now}
      on={scope === p.key}
      onSelect={() => navigate({ project: p.key })}
      projectOptions={
        p.archived
          ? undefined
          : {
              href: hrefFor({ view: "project-options", project: p.key }),
              onClick: go({ view: "project-options", project: p.key }),
            }
      }
    />
  );

  const newProps: SidebarTopProps["newProps"] = {
    projects: projects.filter((p) => !p.archived),
    project: scope,
    onSubmitted: (r) =>
      navigate(
        "ticket" in r
          ? { requirement: undefined, ticket: r.ticket.id }
          : { list: "requirements", state: undefined, requirement: r.spec.id, ticket: undefined },
      ),
  };
  const projectFilters = (
    <>
      {!sole && (
        <FilterButton
          on={!scope}
          label="All Projects"
          count={totalCount}
          loud
          onClick={() => navigate({ project: undefined })}
        />
      )}
      {projects.filter((p) => !p.archived).map(projectFilter)}
    </>
  );
  const listFilters = (
    <>
      <FilterButton
        on={!loc.state && !loc.list}
        label="Needs Me"
        count={shownCount}
        loud
        onClick={() => navigate({ state: undefined, list: undefined })}
      />
      <FilterButton
        on={loc.list === "tickets"}
        label="All Tickets"
        count={tickets.filter((t) => !FINISHED.includes(t.state)).length}
        onClick={() => navigate({ list: "tickets", state: undefined })}
      />
      {STATES.map((s) => (
        <FilterButton
          key={s}
          sub
          station={s}
          on={loc.state === s}
          label={s}
          count={tickets.filter((t) => t.state === s && !t.stage).length}
          onClick={() => navigate({ state: s, list: undefined })}
        />
      ))}
    </>
  );
  // On a phone an open Ticket or Spec takes the screen, under a Back bar.
  const onPhone = usePhoneLayout();
  const open = !!(loc.ticket || loc.requirement);

  return (
    <OneProject.Provider value={!!scope}>
    <div className="inbox">
      {onPhone ? (
        open ? (
          <BackBar onBack={() => navigate({ ticket: undefined, requirement: undefined })} />
        ) : (
          <InboxHead
            newButton={<NewSplit variant="primary" {...newProps} />}
            projects={projectFilters}
            lists={
              <>
                {listFilters}
                <FilterButton
                  on={loc.list === "requirements"}
                  label="Specs"
                  count={listed.length}
                  onClick={() => navigate({ list: "requirements", state: undefined })}
                />
              </>
            }
          />
        )
      ) : (
      <nav aria-label="Filters" className="inbox-nav">
        <div className="inbox-title">
          <h1>Code Central</h1>
          <SearchBox />
        </div>
        <SidebarTop newProps={newProps} onFocusMode={() => navigate({ view: "focus" })} />
        <h2>Projects</h2>
        {projectFilters}
        <h2>View</h2>
        <ActivityLink loc={loc} navigate={navigate} className="filter" />
        <BoardLink loc={loc} navigate={navigate} className="filter" />
        {listFilters}
        <h2>Admin</h2>
        <CILink loc={loc} navigate={navigate} className="filter" />
        <UsageLink loc={loc} navigate={navigate} className="filter" />
        <OptionsLink loc={loc} navigate={navigate} className="filter" />
        <ArchivedProjects count={archived.length}>
          {archived.map(projectFilter)}
        </ArchivedProjects>
      </nav>
      )}

      {!(onPhone && open) && <main aria-label="Tickets" className="inbox-list">
        {!data ? (
          <p className="empty">Loading…</p>
        ) : loc.list === "requirements" ? (
          <>
            {listed.length === 0 && (
              <p className="empty">No Requirements yet.</p>
            )}
            <div className="spec-rows">
              {listed.map((s) => specRow(s, { quietWhenIdle: true }))}
            </div>
          </>
        ) : loc.list === "tickets" ? (
          <>
            {toggleBar}
            {grouping === "spec" ? (
              <AllTicketsBySpec
                tickets={query ? specSearchTickets : listedTickets}
                search={query}
                showFinished={showFinished}
                specs={new Map((data.specs ?? []).map((s) => [s.id, s]))}
                ticketsOf={needsMe.ticketsOf}
                now={now}
                link={rowLink}
                specLink={requirementLink}
                selectedTicket={loc.ticket}
              />
            ) : (
              <AllTicketsByTicket
                tickets={listedTickets}
                search={query}
                showFinished={showFinished}
                specs={new Map((data.specs ?? []).map((s) => [s.id, s]))}
                link={rowLink}
              />
            )}
          </>
        ) : loc.state ? (
          <>
            {toggleBar}
            {grouping === "spec" ? (
              <StateListBySpec
                key={loc.state}
                state={loc.state}
                tickets={stateList(tickets, loc.state)}
                specs={new Map((data.specs ?? []).map((s) => [s.id, s]))}
                ticketsOf={needsMe.ticketsOf}
                now={now}
                link={rowLink}
                specLink={requirementLink}
                selectedTicket={loc.ticket}
              />
            ) : (
              <StateList
                tickets={stateList(tickets, loc.state)}
                now={now}
                link={rowLink}
              />
            )}
          </>
        ) : (
          <>
            {shownCount === 0 && <p className="empty">Nothing needs you.</p>}
            {needingReqs.length > 0 && (
              <section
                aria-label="Requirements"
                className="reason-requirements"
              >
                <h3 className="group-head">
                  Requirements <span>{needingReqs.length}</span>
                </h3>
                {needingReqs.map((s) => specRow(s))}
              </section>
            )}
            {groups.map((g) => (
              <section
                key={g.reason}
                aria-label={REASON_LABEL[g.reason]}
                className={`line-group reason-${g.reason}`}
              >
                <h3 className="group-head" data-reason={g.reason}>
                  {REASON_LABEL[g.reason]} <span>{g.tickets.length}</span>
                </h3>
                {g.tickets.map((r) => (
                  <NeedsMeLink
                    key={r.id || `${r.project} ${r.reason} ${projectItemOf(r)}`}
                    row={r}
                    now={now}
                    link={rowLink(ticketOf(r))}
                  />
                ))}
              </section>
            ))}
            {inFlight.length > 0 && (
              <details className="quiet-group">
                <summary>
                  Requirements in flight ({inFlight.length}): not waiting on you
                </summary>
                {inFlight.map((s) => specRow(s))}
              </details>
            )}
            {drafts.length > 0 && <Drafts drafts={drafts} link={rowLink} />}
          </>
        )}
      </main>}

      {!(onPhone && !open) && (
        <InboxDetail
          now={now}
          loc={loc}
          navigate={navigate}
          requirement={requirement}
          map={map}
          spec={spec}
          requirementError={requirementError}
          ticket={ticket}
          ticketError={ticketError}
          projects={projects}
          isArchived={isArchived}
          specLink={specLink}
        />
      )}
    </div>
    </OneProject.Provider>
  );
}

