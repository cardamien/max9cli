# Contributing

Issues and pull requests are welcome. For a larger change, open an issue first and describe what you want to do.

## Set up

Follow the README's Installation section, then open the agent patch (README, Max-side setup). `max9cli health` must answer before you test anything against Max.

## Layout

| Path | Holds |
|---|---|
| `cmd/` | One file per command group (cobra). Ground truth for what a command does |
| `agent/dispatcher.js` | The JavaScript that runs inside Max: one handler per action |
| `agent/max-agent.maxpat`, `agent/bootstrap.maxpat` | The agent patch (the dispatcher is embedded in it) and its opener |
| `external/` | `max9cli.server`, the C external that serves the socket; its own README, tests and changelog |
| `transport/`, `broker/` | The socket client; the optional broker for several agents |
| `db/`, `dbbuild/` | The knowledge database reader; the builder that fills it from Max.app |
| `RULES.md`, `rules/`, `recipes/` | What a coding agent reads before using max9cli; tested patterns |

## Adding or changing a command

1. Add or edit the cobra command in `cmd/`.
2. If it needs Max, add the handler in `agent/dispatcher.js`.
3. Re-embed the dispatcher: `python3 agent/embed_dispatcher.py --write`. `go test` fails while the patch and the file differ.
4. Add a Go test. If the command talks to Max, add a check to `smoke_test.sh`.
5. Update the README's command table, and `RULES.md` or a file in `rules/` if an agent must know about it.
6. Add a line to `CHANGELOG.md`.

Never edit `agent/bootstrap.maxpat` or `agent/max-agent.maxpat` by hand, except through the embed script.

## Checks before a pull request

```bash
gofmt -l .                 # prints nothing
go vet ./...
go test ./...              # no Max needed
bash smoke_test.sh         # needs Max 9 with the agent open; uses its own probe patcher
```

For a change to the external, also run `external/build.sh test` and `external/build.sh mac`, then relaunch Max and run the smoke test (see `external/README.md`). Say in the pull request which Max and macOS versions you tested with, and paste the smoke test's last line.

A fix comes with a test that fails without it.

## What does not belong in the repository

- Cycling '74's documentation, help patches or SDK files, and built databases (`*.db`). `dbbuild/` reads them from the user's own Max.
- Other people's patches or devices, unless their licence allows it and the file says where it came from.
- Paths, names or notes from your own machine or private projects.

## Style

- Keep a change small and tied to one purpose. Do not reformat code you do not change.
- Error messages say what happened, whether anything ran, and what to do next.
- Documentation states what was measured, with the Max version. If you did not test a claim, do not write it.

## Security reports

Not in a public issue: see [SECURITY.md](SECURITY.md).

## Licence

By contributing you agree that your contribution is released under the MIT licence of this repository.
