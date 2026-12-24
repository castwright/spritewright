import { afterEach, describe, expect, it, vi } from "vitest";
import { EmoteMotions, frameAt, type MotionJob, type MotionLimits } from "./emoteMotion";

const size = { width: 1, height: 1 };

/** Everything waiting on a promise gets its turn. */
const settle = async () => {
  for (let i = 0; i < 10; i++) await Promise.resolve();
};

/** Motions whose loads the test finishes by hand. */
function setup(limits: Partial<MotionLimits> = {}) {
  const jobs = new Map<string, MotionJob<string> & { done(animated: boolean): Promise<void>; fail(): Promise<void> }>();
  const started: string[] = [];
  const destroyed: string[] = [];
  const motions = new EmoteMotions<string>(
    (url, _size, job) =>
      new Promise((resolve, reject) => {
        started.push(url);
        const after = (f: () => void) => () => (f(), settle());
        jobs.set(url, { ...job, done: (a) => after(() => resolve(a))(), fail: after(() => reject(new Error("no"))) });
        job.signal.addEventListener("abort", () => reject(new Error("aborted")));
      }),
    (f) => destroyed.push(f),
    { kept: 10, bytes: 100, loads: 2, loadTime: 1000, ...limits },
  );
  /** load holds url and decodes it to two 50 ms frames of bytes together. */
  const load = async (url: string, bytes: number) => {
    const m = motions.hold(url, size);
    const job = jobs.get(url)!;
    if (!job.reserve(bytes)) await job.fail();
    else {
      job.keep(url + "1", 50);
      job.keep(url + "2", 50);
      await job.done(true);
    }
    return m;
  };
  return { motions, jobs, started, destroyed, load };
}

afterEach(() => vi.useRealTimers());

describe("frameAt", () => {
  it("gives each frame its own time, and loops", () => {
    const ends = [100, 120, 320];
    expect([0, 99, 100, 119, 120, 319, 320, 420, 3200 + 110].map((t) => frameAt(ends, t))).toEqual([0, 0, 1, 1, 2, 2, 0, 1, 1]);
  });
  it("copes with nothing to show", () => {
    expect(frameAt([], 50)).toBe(0);
  });
});

describe("EmoteMotions", () => {
  it("shows nothing until every frame's in, then starts from the first", async () => {
    const { motions, jobs } = setup();
    const m = motions.hold("a", size);
    const job = jobs.get("a")!;
    expect(job.reserve(10)).toBe(true);
    job.keep("a1", 50);
    expect(m.frame(1000)).toBeNull();
    job.keep("a2", 100);
    await job.done(true);
    expect([1030, 1079, 1080, 1179, 1180].map((t) => m.frame(t))).toEqual(["a1", "a1", "a2", "a2", "a1"]);
  });

  it("loads an emote once for everyone, and remembers a still one", async () => {
    const { motions, jobs, started } = setup();
    const m = motions.hold("a", size);
    expect(motions.hold("a", size)).toBe(m);
    await jobs.get("a")!.done(false);
    motions.release(m);
    motions.release(m);
    expect(motions.hold("a", size).frame(0)).toBeNull();
    expect(started).toEqual(["a"]);
  });

  it("tries a failed load again next time, and destroys what it had", async () => {
    const { motions, jobs, started, destroyed } = setup();
    const m = motions.hold("a", size);
    jobs.get("a")!.keep("a1", 50);
    await jobs.get("a")!.fail();
    expect(m.frame(0)).toBeNull();
    expect(destroyed).toEqual(["a1"]);
    motions.hold("a", size);
    expect(started).toEqual(["a", "a"]);
  });

  it("destroys the frames of a load that gave up part way", async () => {
    const { motions, jobs, destroyed, load } = setup();
    motions.hold("a", size);
    const job = jobs.get("a")!;
    job.reserve(100);
    job.keep("a1", 50);
    await job.done(false);
    expect(destroyed).toEqual(["a1"]);
    expect((await load("b", 100)).frame(0)).toBe("b1"); // the room's free again
  });

  it("makes room by forgetting what was used longest ago", async () => {
    const { motions, destroyed, load } = setup();
    const a = await load("a", 40);
    const b = await load("b", 40);
    motions.release(a);
    motions.release(b);
    motions.release(motions.hold("a", size)); // so b is now the oldest
    const c = await load("c", 40);
    expect(destroyed).toEqual(["b1", "b2"]);
    expect([a.frame(0), b.frame(0), c.frame(0)]).toEqual(["a1", null, "c1"]);
  });

  it("never takes frames that are held, and leaves the rest alone when that's not enough", async () => {
    const { motions, destroyed, load } = setup();
    const a = await load("a", 60);
    const b = await load("b", 30);
    motions.release(b);
    const c = await load("c", 50);
    expect(destroyed).toEqual([]);
    expect([a.frame(0), b.frame(0), c.frame(0)]).toEqual(["a1", "b1", null]);
    motions.release(a);
    expect((await load("c", 50)).frame(0)).toBe("c1"); // there's room for it now
  });

  it("counts emotes that are still decoding", () => {
    const { motions, jobs } = setup();
    motions.hold("a", size);
    motions.hold("b", size);
    expect(jobs.get("a")!.reserve(60)).toBe(true);
    expect(jobs.get("b")!.reserve(60)).toBe(false);
  });

  it("remembers only so many", async () => {
    const { motions, destroyed, load } = setup({ kept: 2 });
    for (const url of ["a", "b", "c"]) motions.release(await load(url, 1));
    expect(destroyed).toEqual(["a1", "a2"]);
  });

  it("loads a few at a time, and skips those whose effect ended", async () => {
    const { motions, jobs, started } = setup();
    motions.hold("a", size);
    motions.hold("b", size);
    motions.release(motions.hold("c", size));
    motions.hold("d", size);
    expect(started).toEqual(["a", "b"]);
    await jobs.get("a")!.done(false);
    expect(started).toEqual(["a", "b", "d"]);
  });

  it("drops an emote that's playing", async () => {
    const { motions, destroyed, load } = setup();
    const a = await load("a", 40);
    const b = await load("b", 40);
    motions.drop(["a", "elsewhere"]);
    expect(destroyed).toEqual(["a1", "a2"]);
    expect([a.frame(0), b.frame(0)]).toEqual([null, "b1"]);
    motions.release(a); // its effect ends later, and that's fine
    expect((await load("c", 60)).frame(0)).toBe("c1"); // the room's free again
  });

  it("drops an emote that's decoding, and destroys frames that turn up late", async () => {
    const { motions, jobs, destroyed } = setup();
    const m = motions.hold("a", size);
    const job = jobs.get("a")!;
    job.reserve(40);
    job.keep("a1", 50);
    motions.drop(["a"]);
    expect(job.signal.aborted).toBe(true);
    job.keep("a2", 50);
    expect(job.reserve(1)).toBe(false);
    await job.done(true);
    expect(destroyed).toEqual(["a1", "a2"]);
    expect(m.frame(0)).toBeNull();
  });

  it("drops everything, the ones waiting to load too", async () => {
    const { motions, started, destroyed, load } = setup({ loads: 1 });
    await load("a", 40);
    motions.hold("b", size);
    motions.hold("c", size);
    motions.drop();
    await settle();
    expect(started).toEqual(["a", "b"]);
    expect(destroyed).toEqual(["a1", "a2"]);
  });

  it("gives up on a load that hangs, so the next gets its turn", async () => {
    vi.useFakeTimers();
    const { motions, jobs, started } = setup({ loads: 1 });
    motions.hold("a", size);
    motions.hold("b", size);
    vi.advanceTimersByTime(1000);
    await settle();
    expect(jobs.get("a")!.signal.aborted).toBe(true);
    expect(started).toEqual(["a", "b"]);
  });
});
