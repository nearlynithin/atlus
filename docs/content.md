# Adding and scheduling levels

## Two tables

- `levels` — the level itself: `level_id`, `name`, `release_time`. Levels 1–30 are
  created by migration `001`. You change this table to control **when** a level
  unlocks.
- `puzzle_versions` — the actual puzzle. Adding content means adding a row here
  for an existing `level_id`.

## Adding a puzzle version

In Directus: **Content → Puzzle Versions**.

| Field | Value |
|---|---|
| `level_id` | 1–30 (must exist in `levels`) |
| `version` | unique per level: 1, 2, 3… |
| `question_md` | the Markdown players read |
| `language` | `python` or `cpp` |
| `source_code` | the generator (below) |
| `config` | JSON, default `{}`, passed to the generator |
| `published_at` | leave empty while building, set to now to publish |

### Generator contract

One JSON line on stdin, one JSON object on stdout:

```text
{"user_id": 42, "level_id": 3, "seed": 918273, "config": {}}
→
{"input": "...", "output": "..."}
```

```python
import json
import sys

job = json.loads(sys.stdin.readline())
seed = job["seed"]

# derive the puzzle and answer from seed only
answer = ...
print(json.dumps({"input": puzzle_text, "output": str(answer)}))
```

The worker requires:

- exactly one JSON object on **stdout** (debug output goes to stderr),
- non-empty `input` and `output`,
- each at most 1 MB,
- completion within the timeout (10 s by default).

The seed is deterministic per user: `hash(github_id + puzzle_version_id)`.

### Publishing

Setting `published_at`:

1. Unpublishes any other version of the same level (one published version per level).
2. Makes the relay create an assignment for **every user** for that version, within ~5 s.
3. Makes the worker run the generator and store `input` / `expected_output`.

A version becomes immutable once it has assignments. If you find a mistake after
publishing, create `version + 1` and publish that instead.

## Daily releases

`release_time` is a `timestamptz`, read live on every request, so changes apply
immediately with no restart. Set a release per day at 8:30 pm IST:

```sql
UPDATE levels
SET release_time = TIMESTAMPTZ '2026-12-01 20:30:00+05:30' + (level_id - 1) * INTERVAL '1 day'
WHERE level_id BETWEEN 1 AND 30;
```

Directus is configured with `TZ=Asia/Kolkata`, so it displays these as IST.

Rules to keep in mind:

- The gate is `NextReleaseLevel` = the **smallest** level with `release_time > NOW()`.
  Everything from that level onward is locked, so release times must increase with
  `level_id`.
- On top of that, `level > current_level` is locked until the player beats the
  previous level. Release time is a ceiling, not a guarantee.
- A level must have a **published version before** its `release_time`; otherwise
  players get the generic error page.
- `submissions.time_taken` is computed from `levels.release_time` at submission
  time. Changing it later does not rewrite past submissions.
- Publishing many versions in advance is safe (the outbox prioritises each user's
  current level), but it pre-generates assignments for every user. A day or two
  ahead is a sane rhythm.

Example: shift the remaining schedule by a day.

```sql
UPDATE levels
SET release_time = release_time + INTERVAL '1 day'
WHERE release_time > NOW();
```

## Permissions

| Who | `levels` | `puzzle_versions` |
|---|---|---|
| Administrator | read, create, update | full |
| Content Manager | read, create, update | full |
| Public | none | none |

The grants live in `cmd/bootstrap/main.go`; the Directus policies live in
`deploy/directus-roles.sh`. Re-run both after changing them:

```bash
./deploy/ctl.sh run --rm bootstrap
./deploy/directus-roles.sh
```

## Adding a level beyond 30

Insert the level row first (visible to Content Manager/Administrator now that they
can create levels):

```sql
INSERT INTO levels (level_id, name, release_time)
VALUES (31, 'Level 31', NOW());
```

Then add and publish a puzzle version for level 31 as usual.
