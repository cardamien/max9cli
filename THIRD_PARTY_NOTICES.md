# Third-party notices

max9cli is released under the MIT licence (`LICENSE`). This file lists the third-party work it builds on.

## Max SDK (Cycling '74)

The prebuilt external `agent/max9cli.server.mxo` is compiled against the C headers of Cycling '74's Max SDK (`max-sdk-base`, commit `c03a2922a2a8ff149165a1e2ea134e9321d6e202`). The SDK itself is not in this repository; `external/build.sh` fetches it at build time.

```
Copyright (c) 2021, Cycling '74.
All rights reserved.

The software to which this license pertains is the Max SDK that consists of the C language header files and source code examples contained within this archive.

Permission is hereby granted, free of charge, to any person obtaining a copy of this software and associated documentation files (the "Software"), to deal in the Software without restriction, including without limitation the rights to use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of the Software, and to permit persons to whom the Software is furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
```

## Go modules

The `max9cli` binary you build links these modules. Their licence texts are in each module's source (`go mod download`, then `$(go env GOMODCACHE)`). A binary release must carry them.

| Module | Licence |
|---|---|
| `github.com/spf13/cobra` | Apache-2.0 |
| `github.com/inconshreveable/mousetrap` (Windows only; not compiled on macOS) | Apache-2.0 |
| `github.com/spf13/pflag` | BSD-3-Clause |
| `github.com/google/uuid` | BSD-3-Clause |
| `github.com/remyoudompheng/bigfft` | BSD-3-Clause |
| `golang.org/x/exp`, `golang.org/x/sys` | BSD-3-Clause |
| `modernc.org/sqlite`, `modernc.org/libc`, `modernc.org/mathutil`, `modernc.org/memory` | BSD-3-Clause (`modernc.org/libc` carries further notices in its `LICENSE-3RD-PARTY.md`) |
| `github.com/dustin/go-humanize` | MIT |
| `github.com/mattn/go-isatty` | MIT |
| `github.com/ncruces/go-strftime` | MIT |

## Documentation database

`dbbuild/` reads the documentation inside your own Max.app and writes a database on your computer. No Cycling '74 documentation is in this repository; do not add any, and do not publish a built database.

## Trademarks

Max and Max for Live are trademarks of Cycling '74. Live and Push are trademarks of Ableton AG. max9cli is not affiliated with either company.
