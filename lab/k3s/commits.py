# Watches a database through a power cut. Phase "write": commits the numbers 1, 2, 3... one by one, and keeps the last one that Postgres confirmed.
# writer.json beside the state file says when the last commit was, and why the writer stopped if nobody told it to. A writer that died early proves nothing.
# Phase "check": every confirmed number must still be there, without holes, and nothing may be there twice. A database that went back in time fails.
# Every file carries the number of the run, from KS_RUN: those of another run on the same node would look just as good.
# usage: commits.py write <host> <state file> <stop file> | commits.py check <host> <state file> [result.json]
import json, os, struct, sys, time
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import clients
def judge(confirmed, rows):
    "rows: the numbers found in the table, in order"
    if confirmed < 20: return f"only {confirmed} commits before the cut, that proves nothing"
    if rows[:confirmed] != list(range(1, confirmed + 1)): return f"confirmed {confirmed}, but the table holds {len(rows)} rows ending in {rows[-3:]}"
    if rows != list(range(1, len(rows) + 1)): return f"rows after the last confirmed one are odd: {rows[confirmed:][:5]}"
    if len(rows) > confirmed + 1: return f"{len(rows) - confirmed} rows more than were ever sent"   # one may be committed but not yet confirmed
    return "ok"
def sql(host, wait):
    ask = clients.postgres(host, wait, bare=True); return ask
if __name__ == "__main__":
    what, host, state = sys.argv[1:4]; run = os.environ.get("KS_RUN")
    if what == "write":
        n, last, why = 0, None, os.path.join(os.path.dirname(state), "writer.json")
        def note(path, value):                       # whole at any moment: cut.sh kills this program when it likes
            with open(path + ".new", "w") as h: json.dump(value, h)
            os.replace(path + ".new", path)
        def tell(stopped=""): note(why, dict(run=run, confirmed=n, last=last, stopped=stopped, at=time.time()))   # by this computer's clock, as the cut
        try:
            q = sql(host, 200)                       # longer than a swap: the same connection must go on afterwards
            q("drop table if exists cut"); q("create table cut(n int primary key)"); tell()
            while not os.path.exists(sys.argv[4]):
                q(f"insert into cut values ({n + 1})"); n += 1; last = time.time()
                note(state, dict(confirmed=n, run=run)); tell(); time.sleep(.02)
        except Exception as e: tell(f"{type(e).__name__}: {e}"[:200]); print("writer stopped at", n, type(e).__name__)
    else:
        with open(state) as h: confirmed = json.load(h)["confirmed"]
        end = time.time() + 60
        while True:
            try: rows = [int(x) for x in sql(host, 10)("select n from cut order by n")]; break
            except Exception as e:
                if time.time() > end: sys.exit(f"cannot read the table: {e}")
                time.sleep(1)
        r = judge(confirmed, rows)
        if len(sys.argv) > 4:
            with open(sys.argv[4], "w") as h: json.dump(dict(run=run, confirmed=confirmed, found=len(rows), result=r), h)
        print("confirmed", confirmed, "found", len(rows), r); sys.exit(r != "ok")
