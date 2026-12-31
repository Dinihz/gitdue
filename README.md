# gitdue

gitdue shows what is left uncommitted or unpushed in the Git repositories under a
folder.

It opens a terminal UI with the totals, or prints a plain-text report.

## Install

You need Go 1.27 or newer and `git` on your `PATH`. gitdue was tested with git
2.56.1.

```sh
go install github.com/Dinihz/gitdue/cmd/gitdue@latest
```

Go puts the program in `$(go env GOPATH)/bin`, or in `GOBIN` if you set it.

## Usage

```sh
gitdue                   # open the terminal UI for the current folder
gitdue ~/projects        # or for another folder
gitdue --once            # report the repositories under the current folder
gitdue --once ~/projects # or under another folder
gitdue --version         # print the version
```

gitdue looks for folders with a `.git` entry. It skips `node_modules` and does
not follow links found inside the folder.

The terminal UI shows how many repositories are pending, partial, in error and
clean, and how many folders it could not open. A repository both pending and
partly read counts in both.

Each repository shows as soon as it is read, and until all are, the header says
how many were, as in `reading 5 of 8`.

Below the totals, it lists the repositories, marked `*` pending, `~` partly read,
`*~` both, `!` not read and `.` clean. Below the list, it shows the details of
the selected one: path, branch and upstream, files by type, unpushed work,
stashes, last commit, last fetch, and the error or warnings. When they do not
fit, the last line says how many are left out.

Press `/` and type or paste to list only the repositories whose path inside the
folder or branch contains the text, ignoring case: Enter keeps the filter and Esc
clears it. While you type, letters are not shortcuts. `f` changes the scope: all,
pending and problems (not read or partly read), only problems. The header shows
the scope and the filter, and its totals always count every repository.

The list or the details has the focus, shown by `*` in its title: Tab or Enter
switches, `h` goes to the list and `l` to the details. Esc goes from the details
to the list, and in the list clears the filter. The arrows or `j`/`k`, `g`/`G`
or Home/End, PgUp/PgDn and Ctrl+d/Ctrl+u move in the focused one, and `+` gives
it the whole height or gives it back. Press `q` or Ctrl+C to quit.

The focused pane is orange and the selected row is highlighted; set `NO_COLOR`
to any non-empty value to turn both off.

`r` searches and reads again, without `git fetch`: the old list stays until the
new one is complete, and is marked `OLD DATA` if the search fails. `?` lists every
key and `u` the folders that could not be opened; Esc closes them.

It needs a terminal of at least 40x10, and below 80x24 shows one pane at a time
(`Enter` opens the details, `Esc` returns). When the input or output is
redirected, use `--once`.

Exit codes:

- `0`: it printed what you asked for, or you quit the terminal UI with `q` or
  Ctrl+C, even if there is pending work, some repositories could not be read or
  the screen showed a failed search.
- `1`: `--once` could not search the folder or write the report, the terminal UI
  could not run, or a signal interrupted gitdue, including an interrupted
  `--once`.
- `2`: wrong flags or arguments.

## Example

```text
REPOSITORY    BRANCH  CHANGED  AHEAD  BEHIND  UNPUSHED             STASHES  LAST COMMIT  LAST FETCH
bakery-site   main    2        1      0       1 branch             0        2026-12-22   2026-12-29
garden-notes  main    0        -      -       no remote, 1 branch  0        2026-11-30   -
recipe-api    main    0        0      2       0                    1        2026-12-02   2026-12-29
photo-sorter  main    0        0      0       0                    0        2026-10-07   -
```

A repository has pending work when it has changed files, any branch counted under
`UNPUSHED`, commits on a detached HEAD, no remote, or stashes. Being behind is
not pending. Pending repositories come first, then those not fully read, then the
rest.

## Columns

- `REPOSITORY`: the folder of the repository.
- `BRANCH`: the checked out branch, or `(detached)`.
- `CHANGED`: entries `git status` reports as changed, added, deleted, renamed,
  copied, conflicted or untracked. An untracked folder counts as one. Files
  ignored by Git (`.gitignore`) are not counted. Git settings that hide new files
  or submodules do not change this, except for a submodule inside another
  submodule: its work may show only in the rows of those submodules. If some
  files could not be read, `1+` means at least one, and `-` means none were found
  but the count is unknown.
- `AHEAD`, `BEHIND`: commits only the current branch has, and commits only its
  upstream has. `-` means unknown: no upstream, a deleted upstream, no commits
  yet or a detached HEAD.
- `UNPUSHED`: `0` when none of the following applies.
  - `no remote`: the repository has no remote.
  - `N branches`: local branches that have no upstream, are ahead of it, or
    whose upstream was deleted.
  - `N detached commits`: commits on a detached HEAD that no branch, remote
    branch or tag holds.
- `STASHES`: the number of stashes.
- `LAST COMMIT`: the date of the commit at HEAD, or `-` if there is none.
- `LAST FETCH`: the date of the last fetch or pull. `-` means there was none,
  as in a new clone, or the last one failed.

## Below the table

- **Could not read**: repositories that gitdue failed to read, with the error.
  They are not in the table, so a missing row does not mean there is no work.
- **Partly read, work may be missing**: repositories in the table where Git
  could not open some files or folders.
- **Folders not searched for repositories**: folders skipped for lack of
  permission. They may hide repositories.

## Warnings

- Each repository has 10 seconds to be read. A slower one appears under
  **Could not read**.
- Commits kept after `git submodule deinit` are not shown.
- `BEHIND` is only as current as the last fetch. gitdue never fetches, on
  purpose.
- Run gitdue only on repositories you trust. A repository's own configuration
  can make `git` run programs when the repository is read.
- Edits to files marked with `git update-index --assume-unchanged` or
  `--skip-worktree` are not shown: Git does not report them.

## License

[MIT](LICENSE)
