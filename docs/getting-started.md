# Getting started

## Create your service

=== "gonew"

    ```sh
    go run golang.org/x/tools/cmd/gonew@latest github.com/AndreeJait/go-hex-starter example.com/my-service
    cd my-service
    ```

    `gonew` copies the template and renames the module path for you.

=== "GitHub"

    Click **Use this template** on the repository page, then change the module path in `go.mod`
    and in the imports.

## Requirements

- Go 1.26 or newer
- Docker (for local Postgres, Kafka… and integration tests)

!!! note
    Run, test and configuration steps will be added here when the template layout lands.
