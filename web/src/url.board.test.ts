// The Board view's address:
// ?view=board&project=<key>&group=spec&hide=<States>&popup=<id>&back=<query>,
// where hide tells "absent" (the browser's pick, else the default) from an
// empty hide= (every column shown), and popup is the Spec or Ticket whose
// popup is open.
import { describe, expect, it } from "vitest";
import { hrefFor, readLocation } from "./url";

describe("the Board view's address", () => {
  it("reads and writes its Project, grouping, hidden columns and the Inbox location it returns to", () => {
    const back = readLocation("?view=inbox&project=acme&list=tickets");
    const href = "?view=board&project=acme&group=spec&hide=Draft%2CDone&back=view%3Dinbox%26project%3Dacme%26list%3Dtickets";
    expect(readLocation(href)).toEqual({ view: "board", project: "acme", group: "spec", hide: ["Draft", "Done"], back });
    expect(hrefFor({ view: "board", project: "acme", group: "spec", hide: ["Draft", "Done"], back })).toBe(href);
  });

  it("means All Projects, By Ticket, no hidden columns of its own and no back when it names none", () => {
    expect(readLocation("?view=board")).toEqual({
      view: "board",
      project: undefined,
      group: undefined,
      hide: undefined,
      needs: undefined,
      popup: undefined,
      back: undefined,
    });
    expect(hrefFor({ view: "board" })).toBe("?view=board");
  });

  it("reads and writes the popup open, alongside its other parameters and back", () => {
    const back = readLocation("?view=inbox&project=acme");
    const href = "?view=board&project=acme&group=spec&hide=Done&popup=acme-7&back=view%3Dinbox%26project%3Dacme";
    expect(readLocation(href)).toEqual({ view: "board", project: "acme", group: "spec", hide: ["Done"], popup: "acme-7", back });
    expect(hrefFor({ view: "board", project: "acme", group: "spec", hide: ["Done"], popup: "acme-7", back })).toBe(href);
  });

  it("ignores popup on any other view", () => {
    expect(readLocation("?view=inbox&popup=acme-7").popup).toBeUndefined();
    expect(readLocation("?view=activity&popup=acme-7").popup).toBeUndefined();
    expect(hrefFor({ view: "inbox", popup: "acme-7" })).toBe("?view=inbox");
    expect(hrefFor({ view: "activity", popup: "acme-7" })).toBe("?view=activity");
  });

  it("keeps an empty hide=, every column shown, apart from no hide at all", () => {
    expect(readLocation("?view=board&hide=").hide).toEqual([]);
    expect(hrefFor({ view: "board", hide: [] })).toBe("?view=board&hide=");
  });

  it("reads only the States it knows, in workflow order", () => {
    expect(readLocation("?view=board&hide=Cancelled,Bogus,In%20Progress,Ready").hide).toEqual(["Ready", "In Progress", "Cancelled"]);
  });

  it("has no back when back names any other view", () => {
    expect(readLocation("?view=board&back=view%3Dusage").back).toBeUndefined();
  });

  it("keeps a back that is Needs Me", () => {
    const href = "?view=board&back=view%3Dinbox";
    expect(readLocation(href).back).toEqual(readLocation("?view=inbox"));
    expect(hrefFor(readLocation(href))).toBe(href);
  });

  it("reads and writes needs=1, needs=0 and none beside hide and popup", () => {
    expect(readLocation("?view=board&needs=1").needs).toBe(true);
    expect(readLocation("?view=board&needs=0").needs).toBe(false);
    expect(readLocation("?view=board").needs).toBeUndefined();
    expect(hrefFor({ view: "board", hide: ["Done"], needs: true, popup: "acme-7" })).toBe("?view=board&hide=Done&needs=1&popup=acme-7");
    expect(hrefFor({ view: "board", needs: false })).toBe("?view=board&needs=0");
    expect(hrefFor({ view: "board" })).toBe("?view=board");
  });
});
