# Changelog

## [0.6.0](https://github.com/AndreeJait/go-hex-starter/compare/v0.5.0...v0.6.0) (2026-12-29)


### Features

* field errors, order list in pages, shared rate limit and CORS ([6e1458d](https://github.com/AndreeJait/go-hex-starter/commit/6e1458dea9b1f1640216f012a13f75caa4d1089f))
* **hexgen:** generated HTTP and RPC handlers validate requests ([68eb8c8](https://github.com/AndreeJait/go-hex-starter/commit/68eb8c83fb1fef18e23e43c1d6053b237d9ef3a7))


### Bug Fixes

* make generate inside a Go workspace ([e64963a](https://github.com/AndreeJait/go-hex-starter/commit/e64963ae9c9bc50d654b774be2194a969cfb0399))

## [0.5.0](https://github.com/AndreeJait/go-hex-starter/compare/v0.4.0...v0.5.0) (2026-12-28)


### Features

* debug server, live log level and Delve targets (M10) ([#11](https://github.com/AndreeJait/go-hex-starter/issues/11)) ([39178c9](https://github.com/AndreeJait/go-hex-starter/commit/39178c934f4c4dab78f09ef10f90605f2c83c057))

## [0.4.0](https://github.com/AndreeJait/go-hex-starter/compare/v0.3.0...v0.4.0) (2026-12-24)


### Features

* add use-case spans through a core-owned tracing port ([d76e2ca](https://github.com/AndreeJait/go-hex-starter/commit/d76e2ca549a516c370f4dae37a5f71007beadcf7))
* **hexgen:** generated use cases start a span ([88e37fb](https://github.com/AndreeJait/go-hex-starter/commit/88e37fbfeeda3ba5d16da27e06533f7e4623f99c))
* metrics in Prometheus through an OpenTelemetry Collector ([44977e5](https://github.com/AndreeJait/go-hex-starter/commit/44977e5e6463ce358eae92942ddf2aad0fcef0ca))


### Bug Fixes

* **tracing:** read the tracer scope from the service package ([927ae4d](https://github.com/AndreeJait/go-hex-starter/commit/927ae4d5f16b07deae9a56c1644f4137616acd2a))

## [0.3.0](https://github.com/AndreeJait/go-hex-starter/compare/v0.2.0...v0.3.0) (2026-12-22)


### Features

* add AGENTS.md and agent skills ([#6](https://github.com/AndreeJait/go-hex-starter/issues/6)) ([2f136fe](https://github.com/AndreeJait/go-hex-starter/commit/2f136feaa75ad808aaf032b41d413168727d81a0))

## [0.2.0](https://github.com/AndreeJait/go-hex-starter/compare/v0.1.0...v0.2.0) (2026-12-21)


### Features

* add hexgen code generator ([#3](https://github.com/AndreeJait/go-hex-starter/issues/3)) ([f3fc808](https://github.com/AndreeJait/go-hex-starter/commit/f3fc80833f4a4f5f9d04130d2eca85f0ba0db0ab))

## 0.1.0 (2026-12-11)

### Upgrade notes

First release: there is nothing to upgrade. Start a service with
`go run golang.org/x/tools/cmd/gonew@latest github.com/AndreeJait/go-hex-starter@v0.1.0 example.com/my-service`
and follow [Getting started](https://andreejait.github.io/go-hex-starter/getting-started/).
`.template-version` records `0.1.0`; later releases list here what to change in services made from
an earlier version.

### Features

* add the orders example service ([#1](https://github.com/AndreeJait/go-hex-starter/issues/1)) ([849f71d](https://github.com/AndreeJait/go-hex-starter/commit/849f71d8eb90b1ab007c47df9554ecfe14546a25))
