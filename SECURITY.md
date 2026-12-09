# Security

## What max9cli can do

max9cli gives a terminal full control of a running Max. A client that reaches the socket can create and delete objects, send any Max message, run JavaScript inside Max, and read or write files through Max's own file objects. Treat access to the socket as the right to run code as you.

A patch spec (`apply`), a batch file and a recipe are programs for the same reason. Read one before you run it, as you would a shell script.

## What max9cli protects

- **Only your user can connect.** `max9cli.server` creates its Unix socket with mode 0600 and refuses a connection from another user id. The broker (`max9cli serve`) does the same on `~/.max9cli/broker.sock`, in a folder it keeps at 0700. Nothing listens on the network.
- **The CLI checks what it dials.** It connects only to a socket you own that other users cannot open, so a socket planted by someone else is refused.
- **No stale-file accidents.** A file already at a socket path is removed only when it is a socket nobody answers on. `new-patcher` never writes through an existing path or a symlink.
- **Pinned build input.** `external/build.sh` fetches Cycling '74's `max-sdk-base` at one fixed commit and stops if the checkout differs.

Any program running as you can use the socket while the agent patch is open. That is by design: close the agent patch, or quit Max, when you do not use it.

## Known limitations

- The prebuilt external `agent/max9cli.server.mxo` is signed ad hoc and not notarized. Build it yourself with `external/build.sh mac` if you prefer not to trust the binary.
- Max keeps the text of every request in its symbol table until it quits. A session with very many or very large requests makes Max's memory grow.

## Report a vulnerability

Use GitHub's private report form: the repository's **Security** tab, then **Report a vulnerability**. Do not open a public issue for it.

Include `max9cli version`, your Max and macOS versions, and the steps to reproduce.

Worth reporting: another user or a remote host reaching the socket, a hostile patch file or database that makes the CLI run code or write outside the path it was given, memory errors in the external, anything that listens on the network.

Not a vulnerability here: a client with access to the socket running code in Max. That is what the tool is for.

Only the latest release gets fixes.
