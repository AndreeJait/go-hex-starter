# Upgrading a generated service

A template is copied, not imported, so a new template version does not change your service
automatically.

- Every generated service has a `.template-version` file with the template version it came from
  (`0.0.0` until the first release).
- Every release has **upgrade notes** in the CHANGELOG: what changed and how to apply it.
- Most shared code lives in [go-corekit](https://github.com/AndreeJait/go-corekit), which you update
  with `go get`. Template upgrades are mostly layout and tooling.

To see what changed between your version and the latest:

```sh
git diff v0.1.0 v0.2.0   # inside a clone of go-hex-starter
```
