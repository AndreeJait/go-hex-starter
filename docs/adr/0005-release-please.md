# 0005 — Releases with release-please

**Status:** Accepted · **Date:** 2026-12-10

Releases are automated with release-please, the same setup as go-corekit
([go-corekit ADR 0002](https://andreejait.github.io/go-corekit/adr/0002-release-please/)).
The test showed two required settings: `"initial-version": "0.1.0"` (otherwise the first release is
v1.0.0) and the repository setting that lets GitHub Actions open pull requests.

Each release's CHANGELOG has **upgrade notes** for services generated from older versions.
