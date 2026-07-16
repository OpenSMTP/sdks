<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/OpenSMTP/.github/main/assets/logo-wordmark-ondark.png">
  <img alt="OpenSMTP" src="https://raw.githubusercontent.com/OpenSMTP/.github/main/assets/logo-wordmark-onlight.png" width="380">
</picture>

# SDKs

**Official client libraries for [OpenSMTP](https://github.com/OpenSMTP)** - a self-hosted mail
delivery engine for developers who want the reliability of modern email infrastructure without
relying on third-party email platforms.

[![License: MIT](https://img.shields.io/badge/License-MIT-00D68F.svg?style=flat-square)](./python/LICENSE)
[![PyPI](https://img.shields.io/badge/PyPI-opensmtp-00D68F.svg?style=flat-square&logo=pypi&logoColor=white)](https://pypi.org/project/opensmtp/)
[![npm](https://img.shields.io/badge/npm-opensmtp-00ADD8.svg?style=flat-square&logo=npm&logoColor=white)](https://www.npmjs.com/package/opensmtp)
[![Go Reference](https://img.shields.io/badge/pkg.go.dev-opensmtp-00ADD8.svg?style=flat-square&logo=go&logoColor=white)](https://pkg.go.dev/github.com/opensmtp/opensmtp)

</div>

This is the monorepo for the three official SDKs and the shared wire protocol they implement.
Each SDK bundles or downloads the [OpenSMTP engine](https://github.com/OpenSMTP/core), runs it
as a local subprocess, and gives you a simple, idiomatic API for sending mail. Nothing leaves
your machine until the engine connects to the recipient's mail server.

## The SDKs

| Language | Package | Install | Guide |
| :--- | :--- | :--- | :--- |
| **Python** | `opensmtp` | `pip install opensmtp` | [python/README.md](./python/README.md) |
| **JavaScript / TypeScript** | `opensmtp` | `npm install opensmtp` | [node/README.md](./node/README.md) |
| **Go** | `github.com/opensmtp/opensmtp` | `go get github.com/opensmtp/opensmtp` | [go/README.md](./go/README.md) |

The same three-line send, in each:

<table>
<tr><th>Python</th><th>JavaScript / TypeScript</th><th>Go</th></tr>
<tr>
<td>

```python
from opensmtp import OpenSMTP

with OpenSMTP() as mail:
    mail.send(
        to="ada@example.com",
        subject="Welcome",
        html_body="<h1>Hi Ada</h1>",
    )
```

</td>
<td>

```ts
import { OpenSMTP } from "opensmtp";

const mail = new OpenSMTP();
await mail.send({
  to: "ada@example.com",
  subject: "Welcome",
  htmlBody: "<h1>Hi Ada</h1>",
});
```

</td>
<td>

```go
client, _ := opensmtp.New()
defer client.Close()

client.Send(ctx, opensmtp.Message{
    To:       []string{"ada@example.com"},
    Subject:  "Welcome",
    HTMLBody: "<h1>Hi Ada</h1>",
})
```

</td>
</tr>
</table>

## Repository layout

```
sdks/
  python/   The Python SDK (pip install opensmtp)
  node/     The JavaScript / TypeScript SDK (npm install opensmtp)
  go/       The Go SDK (github.com/opensmtp/opensmtp)
  shared/   The wire protocol every SDK implements, plus JSON schemas
  Makefile  Build/test/check all SDKs, or one at a time
```

### `shared/` - the wire contract

[`shared/PROTOCOL.md`](./shared/PROTOCOL.md) is the single source of truth: the local HTTP
protocol between the engine and every SDK (handshake, endpoints, request/response shapes, error
codes, configuration, and behavior). The three SDKs are independent implementations of that one
spec - if a client disagrees with it, the client is wrong. The JSON schemas
(`send-request`, `send-response`, `error`) are the machine-readable form used to validate
payloads.

If you use a language without an SDK, implement `PROTOCOL.md` directly - it is complete enough
to build a client from scratch.

## Consistency across SDKs

All three expose the same capabilities, adapted to each language's idioms:

- Send (sync), send async (returns a job), send batch, and render (build without sending).
- Job inspection: look up, list, and cancel spooled jobs.
- The local hard-bounce suppression list, health, and version.
- Typed errors mapped from the protocol's error codes, so you branch on a type/code, never on a
  message string.
- Automatic engine lifecycle: the SDK starts the engine on first send and cleans it up on exit.

## Working in this repo

```bash
make check          # build + test every SDK
make python-test    # run one SDK's tests (also node-*, go-*)
make build          # build all three
```

Each SDK also has its own `Makefile` with the same verbs. See
[CONTRIBUTING](https://github.com/OpenSMTP/.github/blob/main/CONTRIBUTING.md) for the workflow,
and [`RELEASING.md`](./RELEASING.md) for how the SDKs are published.

## The rest of OpenSMTP

| Repo | What it is |
| :--- | :--- |
| **[core](https://github.com/OpenSMTP/core)** | The engine binary these SDKs run. |
| **[site](https://github.com/OpenSMTP/site)** | Website and documentation. |
| **[.github](https://github.com/OpenSMTP/.github)** | Org profile and community health files. |

## License

MIT. Every SDK is open source, with no per-message cost and no vendor lock-in.
