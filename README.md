# go-hex-starter

[![ci](https://github.com/AndreeJait/go-hex-starter/actions/workflows/ci.yml/badge.svg)](https://github.com/AndreeJait/go-hex-starter/actions/workflows/ci.yml)
[![Docs](https://img.shields.io/badge/docs-site-blue)](https://andreejait.github.io/go-hex-starter/)
[![License: MIT](https://img.shields.io/badge/license-MIT-green.svg)](LICENSE)

A Go project template built on hexagonal architecture (ports & adapters), with DI and agent skills,
ready to grow with your service.

> **Status: early (v0).** The template is being built. See the
> [docs](https://andreejait.github.io/go-hex-starter/) for what is ready.

## Start a new service

```sh
go run golang.org/x/tools/cmd/gonew@latest github.com/AndreeJait/go-hex-starter example.com/my-service
```

Or click **Use this template** on GitHub.

## What you get

- Hexagonal layout: business code in the core, technology in adapters.
- Several entrypoints from one codebase: HTTP, gRPC/Connect, message consumers, scheduled jobs.
- Plain dependency injection: everything is wired in `main.go`, mistakes fail at compile time.
- Built on [go-corekit](https://github.com/AndreeJait/go-corekit) ports and adapters.
- `AGENTS.md` and agent skills, so AI coding agents follow the same layers you do.

## Documentation

https://andreejait.github.io/go-hex-starter/

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Security issues: see [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE)
