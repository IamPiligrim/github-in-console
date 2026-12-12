# gitcon

A fun little utility for checking your GitHub activity right in the terminal.

```sh
gitcon torvalds          # calendar and the 10 latest actions
gitcon torvalds -n 30    # more actions
gitcon torvalds -ru      # output in Russian
```

Output is in English by default. `-ru` switches it to Russian and `-en` back to
English; if both are given, the last one wins.

## Installation

Requires Go 1.25 or newer.

Run the build from the repository root (the folder with `go.mod`), otherwise Go
fails with `go.mod file not found`:

```sh
cd path/to/git-console
go build -o ~/.local/bin/gitcon .
```

Make sure `~/.local/bin` is in your `PATH`.

## Uninstalling

`gitcon` is a single binary. It installs nothing else and stores nothing
(the token comes from the environment or from `gh`). To remove the command:

```sh
rm ~/.local/bin/gitcon
hash -r    # clear the command cache in the current shell
```

If you don't need the sources either, delete the repository folder.

## Token

GitHub only serves the contribution calendar with a token. `gitcon` takes it
from `GH_TOKEN` or `GITHUB_TOKEN`, and if neither is set, from
[gh](https://cli.github.com): run `gh auth login` once and you're done.

## Things to know

- If the terminal is narrow, only the most recent weeks that fit are shown. A
  full year needs about 110 columns.
- GitHub's event feed doesn't include commit messages or pull request titles,
  so the repository, branch and number are shown instead.
- Identical consecutive actions are collapsed into one line (`×5`).
- For your own account, private activity shows up in the feed too.
- Without color (when writing to a file or with `NO_COLOR=1`) activity levels
  are shown with the characters `· ░ ▒ ▓ █`.
