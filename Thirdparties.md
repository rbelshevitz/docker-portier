# Third-party components

This file lists libraries distributed with or linked into `docker-portier` and
their licenses. Docker Engine, Docker Compose and helper images are runtime
requirements, not libraries; operational notes belong in the main README or
deployment documentation.

## Go modules

Direct runtime dependencies:

| Module | Version | Purpose | License |
|---|---:|---|---|
| [klauspost/compress](https://github.com/klauspost/compress) | v1.20.2 | Zstandard compression | BSD-3-Clause |
| [spf13/cobra](https://github.com/spf13/cobra) | v1.10.1 | CLI commands and help | Apache-2.0 |
| [go-yaml/yaml](https://github.com/go-yaml/yaml) | v3.0.1 | Optional YAML profiles | MIT / Apache-2.0 |
| [filippo.io/age](https://filippo.io/age/) | v1.2.1 | Optional archive encryption | BSD-3-Clause |
| [golang.org/x/term](https://pkg.go.dev/golang.org/x/term) | v0.21.0 | Hidden interactive passphrase input | BSD-3-Clause |

Transitive or command-line support modules currently resolved by `go.mod` and
the module graph include:

| Module | Version | License |
|---|---:|---|
| [spf13/pflag](https://github.com/spf13/pflag) | v1.0.9 | BSD-3-Clause |
| [inconshreveable/mousetrap](https://github.com/inconshreveable/mousetrap) | v1.1.0 | Apache-2.0 |
| [cpuguy83/go-md2man](https://github.com/cpuguy83/go-md2man) | v2.0.6 | MIT |
| [russross/blackfriday](https://github.com/russross/blackfriday) | v2.1.0 | BSD-2-Clause |
| [gopkg.in/check.v1](https://github.com/go-check/check) | 20d25e2 | BSD-2-Clause |
| [golang.org/x/crypto](https://pkg.go.dev/golang.org/x/crypto) | v0.24.0 | BSD-3-Clause |
| [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys) | v0.21.0 | BSD-3-Clause |
| [c2sp.org/CCTV/age](https://github.com/C2SP/CCTV) | 3ec4d716 | BSD-1-Clause |

The exact dependency graph is defined by `go.mod` and `go.sum`. Before a
release, regenerate this inventory and ship the corresponding upstream license
texts required by the selected distribution channel.

## Runtime helper image

The default helper is `busybox:1.38.0`. BusyBox is an open-source project
distributed under GPL-2.0; the helper image is a runtime asset, not linked into
the Portier binary. Release bundles include an architecture-specific image tar
so an offline destination does not need to pull the helper.

