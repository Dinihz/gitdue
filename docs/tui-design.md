# gitdue TUI Design (M3)

Read-only TUI for M3 (`gitdue [folder]` opens the TUI; `--once` stays
unchanged). Uses existing `internal/status` data
and keeps M4 write keys (`c`, `p`/`P`, `F`, `Space`) unblocked. Targets Bubble
Tea v2 (`charm.land/bubbletea/v2`: `tea.View` with `AltScreen`/`Cursor`,
`KeyPressMsg`, `PasteMsg`, `WindowSizeMsg`, `Tick`, `WithContext`,
`WithoutSignalHandler`).

## Option A: Stacked Table + Inspector (80x24, chosen)

```text
gitdue ~/work | 3 pending, 1 partial, 1 error, 1 clean | ! 1 unopened      [All]
┌─ *[1] Repositories (6) ──────────────────────────────────────────────────────┐
│  ST REPOSITORY        BRANCH    CHG  A/B   UNPUSHED              STASHES     │
│> *  bakery-site       main      2    +1/0  1 branch              0           │
│  *  garden-notes      main      0    -/-   no remote, 1 branch   0           │
│  *  recipe-api        main      0    0/-2  0                     1           │
│  ~  draft-blog        main      -    0/0   0                     0           │
│  !  old-archive       -         -    -     could not read        -           │
│  .  photo-sorter      main      0    0/0   0                     0           │
└──────────────────────────────────────────────────────────────────────────────┘
┌─ [2] Details: bakery-site ───────────────────────────────────────────────────┐
│ Path:     ~/work/bakery-site                                                 │
│ Branch:   main -> origin/main (+1 ahead, 0 behind)                           │
│ Files:    2 total (1 changed, 0 renamed, 0 conflicted, 1 untracked)          │
│ Unpushed: main (+1 ahead)                                                    │
│ Activity: 0 stashes | last commit 2026-12-22 | last fetch 2026-12-29         │
│ Warnings: none                                                               │
└──────────────────────────────────────────────────────────────────────────────┘
j/k move  Tab pane  / filter  f scope  + full  u dirs  r reload  ? help  q quit
```

- **Pros:** Matches `--once` scannability at 80 cols without moving the cursor;
  full detail stays visible below.
- **Cons:** Fewer simultaneous list rows in 24 lines (~8-10); long unpushed
  lists or warnings need scrolling Details or `+`.

## Option B: Side-by-Side Split (80x24, not chosen)

```text
gitdue ~/work | 3 pend, 1 part, 1 err, 1 clean | ! 1 unopened              [All]
┌─ *[1] Repos (6) ───────────────┐┌─ [2] Details: bakery-site ─────────────────┐
│> *  bakery-site  2c +1         ││ Path:     ~/work/bakery-site               │
│  *  garden-notes no remote     ││ Branch:   main -> origin/main              │
│  *  recipe-api   1 stash       ││ Sync:     +1 ahead, 0 behind               │
│  ~  draft-blog   partial       ││ Files:    2 (1 changed, 0 renamed,         │
│  !  old-archive  could not read││              0 conflicted, 1 untracked)    │
│  .  photo-sorter clean         ││ Unpushed: main (+1 ahead)                  │
│                                ││ Stashes:  0                                │
│                                ││ Commit:   2026-12-22 | Fetch: 2026-12-29   │
│                                ││ Warnings: none                             │
│                                ││ Unopened folders (1):                      │
│                                ││   ~/work/locked-dir                        │
└────────────────────────────────┘└────────────────────────────────────────────┘
j/k move  Tab pane  / filter  f scope  + full  u dirs  r reload  ? help  q quit
```

- **Pros:** Shows ~18 repos at once in 24 lines; tall inspector fits long
  unpushed lists, errors, or unopened folders without scrolling.
- **Cons:** Narrow list hides branch and full reasons; requires stepping across
  rows to see what `--once` shows in one look.

## Keybindings

Normal and Filter modes are strictly separated (lazygit/lazydocker style).

| Key | Mode | Action |
|---|---|---|
| `j`/`k`, `Down`/`Up`, `PgUp`/`PgDn` | Normal | Move list or scroll details / open overlay |
| `g`/`G`, `Home`/`End` | Normal | Jump top / bottom of active view |
| `Tab`, `Enter` | Normal | Switch focus between list and details |
| `f` | Normal | Cycle scope: `All` -> `Pending+Issues` -> `Issues` |
| `/` | Normal | Open footer filter; active filter stays in header |
| `Esc` | Normal | Close overlay; else focus list; else clear filter |
| `+` | Normal | Toggle normal / full-height focused pane |
| `u` / `?` | Normal | Toggle unopened folders / keybindings overlay |
| `r` | Normal | Reload (ignored if busy; keeps old data + `Reading...`) |
| `q`, `Ctrl+C` | Normal | Return `tea.Quit` |
| Printable, paste, `Backspace` | Filter | Edit live filter (matches path or branch) |
| `Enter` / `Esc` / `Ctrl+C` | Filter | Keep filter & exit / Clear & exit / `tea.Quit` |

Reload (`r`) preserves selection by path, drops canceled results, and on scan
failure shows the error while marking existing data as stale.

## States, Signals, and Rules

- **Entry & signals:** Non-TTY stdout returns an error pointing to `--once`.
  `q`/`Ctrl+C` return `tea.Quit`. `SIGINT`, `SIGTERM`, `SIGHUP`, and `SIGQUIT`
  cancel `git.NotifyInterrupt` context passed via `tea.WithContext`, with
  `tea.WithoutSignalHandler`. After `Run` returns in any case, gitdue cancels
  active reads and waits for them to finish before exiting.
- **Loading & scan error:** Shows a `tea.Tick` spinner immediately. An initial
  folder scan error displays the error with `r`/`q`, never an empty state.
- **Empty & header counts:** Header counts always reflect totals, never the
  filtered subset, and any active filter remains visible in the header.
  `All N repositories clean` appears only when pending, errors, warnings, and
  unopened folders are all zero; an empty scope otherwise shows `No repositories
  in this scope`. Filter miss shows `No repositories match "<query>"`; no repos
  shows `No git repositories found under <folder>` (still listing unopened dirs).
- **Order, Error & Partial:** Order is pending, then errors and partial reads
  together by path, then clean. Pending + partial uses `*~`, stays in pending,
  and counts in both `pending` and `partial` (counts may exceed total). Error
  rows (`Err != nil`) show `!`, `could not read` in the list, `-` in all other
  columns including `BRANCH`, and full error in Details (e.g. `took longer than
  10 seconds`). Partial rows (`Warning != ""`) show `~` (or `*~`), file total as
  `N+` or `-`, and each zero file-type count in Details as `-`, never `0`.
  Unpushed lists all reasons (`no upstream`, `N ahead`, `upstream gone`,
  `no remote`, `N detached commits`); unknown divergence is `-`, never `0`.
  Unopened folders keep `! N unopened` in the header and open via `u`.

## Terminal Size, Escaping, and `NO_COLOR`

- **Small (<80x24):** Single-pane mode (`Enter` opens Details, `Esc` returns).
  Option A drops `A/B` first, then `STASHES` (stashes make a repo pending;
  behind does not, and ahead is in `UNPUSHED`). Header truncates the folder path
  first, never `! N unopened`. Footer keeps at least `? help  q quit`. Below
  40x10, show `Terminal too small (WxH, min 40x10)`.
- **Wide (>80 cols):** Option A widens `REPOSITORY`/`UNPUSHED` and adds
  `LAST COMMIT`/`LAST FETCH`; Option B caps the left pane at 44 cols.
- **Escaping & truncation:** Run `report.Escape` BEFORE measuring or truncating
  on path, branch, upstream, unpushed branches, error, each warning line,
  unopened folders, initial folder, and typed or pasted filter text. Lists
  truncate keeping the repo tail (`.../nested/bakery-site`); Details wraps text.
- **`NO_COLOR`:** Markers (`*`, `*~`, `~`, `!`, `.`), cursor `>`, and focus
  `*[1]`/`*[2]` never rely on color alone. Because `colorprofile` v0.4.3 only
  honors boolean `NO_COLOR` (`1` works, `yes` does not), gitdue treats any
  non-empty `NO_COLOR` value as no color.

## Data Costs, Streaming, and Dependencies

- **New data:** Neither option needs changed file names; adding them later
  requires extending `internal/git.Status` to keep and truncate porcelain paths.
- **Streaming (M3):** First issue uses batch `status.Collect` (8 parallel, 10s
  cap). Progressive streaming enters M3 in its own follow-up issue via
  `tea.Program.Send` showing `reading 5 of 8`, so incomplete data never looks
  clean.
- **Dependencies:** Approved set is `charm.land/bubbletea/v2` and
  `github.com/charmbracelet/x/ansi` (already indirect; display width/truncation
  for wide chars). Borders, scrolling, and filter are small in-house code;
  `lipgloss` and `bubbles` are not needed.

## Decision

**Option A (Stacked Table + Inspector)** is chosen: it delivers `--once`-level
scannability at 80x24 without stepping through rows, keeps full details and
errors visible below, and leaves modal space ready for M4.
