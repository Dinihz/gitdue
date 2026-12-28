# Contributing to gitdue

`make check` verifies a change: formatting, lint, tests and change size. It needs
Go and golangci-lint 2.15.0. The size check compares `origin/main` with `HEAD`,
so it only sees commits: run it again after you commit.

## Packages

Create each package only when an issue needs it.

- `cmd/gitdue` reads the flags and connects the packages. No business rules.
- `internal/scan` finds the repositories and returns their paths.
- `internal/git` is the only package that runs the `git` command.
- `internal/status` joins and sorts the data. It may import `internal/git`,
  never `scan`, `report` or `tui`.
- `internal/report` and `internal/tui` only show what `status` returns. They
  never run git.
- No `utils`, `helpers`, `common` or `models` packages.

## Code

- A function does one thing, in at most 50 lines. Separate steps become named
  functions.
- At most 4 parameters. Use a struct for more.
- Use full names. Single letters are only for method receivers and short loops.
- Return early instead of nesting. Leave a blank line between steps.
- A comment says why, in at most 3 lines. If it explains what the code does,
  improve the code.
- Errors carry context: `fmt.Errorf("read status of %s: %w", path, err)`.
- Add an interface only when there are two real implementations.
- A file covers one subject. Near 400 lines, consider splitting it.

## Tests

- One test per behavior, with a name that says what is expected.
- Use a table for variations of the same case. Do not repeat what another test
  covers.
- Use temporary git repositories, never real ones.
- There is no coverage target.

## Changes

- At most 10 files (`go.sum` and `testdata/` do not count) and 300 added lines
  of Go (tests do not count).
- Commit messages start with `feat:`, `fix:`, `docs:`, `refactor:`, `test:` or
  `chore:`.

## Examples

The code below is made up to show the style.

### A long function split into named steps

Before, one function reads, filters and sorts:

```go
func pendingRepositories(paths []string) ([]Repository, error) {
	var pending []Repository
	for _, path := range paths {
		repository, err := readRepository(path)
		if err != nil {
			return nil, fmt.Errorf("read status of %s: %w", path, err)
		}
		if repository.Uncommitted > 0 || repository.Unpushed > 0 {
			pending = append(pending, repository)
		}
	}
	slices.SortFunc(pending, func(first, second Repository) int {
		return strings.Compare(first.Path, second.Path)
	})
	return pending, nil
}
```

After, each step has a name:

```go
func pendingRepositories(paths []string) ([]Repository, error) {
	repositories, err := readRepositories(paths)
	if err != nil {
		return nil, err
	}

	pending := slices.DeleteFunc(repositories, isClean)
	sortByPath(pending)

	return pending, nil
}

func readRepositories(paths []string) ([]Repository, error) {
	repositories := make([]Repository, 0, len(paths))

	for _, path := range paths {
		repository, err := readRepository(path)
		if err != nil {
			return nil, fmt.Errorf("read status of %s: %w", path, err)
		}

		repositories = append(repositories, repository)
	}

	return repositories, nil
}

func isClean(repository Repository) bool {
	return repository.Uncommitted == 0 && repository.Unpushed == 0
}

func sortByPath(repositories []Repository) {
	slices.SortFunc(repositories, func(first, second Repository) int {
		return strings.Compare(first.Path, second.Path)
	})
}
```

### A long comment made short

Before, the comment repeats the code and hides the reason:

```go
// This function looks at the repository and checks the number of files that
// were not committed and the number of commits that were not pushed. If both
// numbers are zero it returns true, otherwise it returns false. Stashes are
// not checked, because people often keep them around on purpose, so counting
// them would make almost every repository show up as pending.
func isClean(repository Repository) bool {
	return repository.Uncommitted == 0 && repository.Unpushed == 0
}
```

After, only the reason is left:

```go
// Stashes are often kept on purpose, so they do not make a repository pending.
func isClean(repository Repository) bool {
	return repository.Uncommitted == 0 && repository.Unpushed == 0
}
```
