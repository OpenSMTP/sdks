# Releasing the SDKs

Three SDKs, three ecosystems, three publish mechanisms. All ship version `1.0.0` today and
should move in lockstep with each other and with the core engine they wrap.

- **Python** -> PyPI (`pip install opensmtp`)
- **Node** -> npm (`npm install opensmtp`)
- **Go** -> a git tag (`go get github.com/opensmtp/opensmtp`)

Version numbers live in `python/pyproject.toml`, `node/package.json`, and the git tag for
Go. Keep all three equal to each other and to the core release they bundle. The universal
`make bump-version VERSION=1.2.0` target rewrites the two files at once.

Before any publish: the engine binaries the SDKs download must already exist as a
`core` GitHub Release of the matching version (see `../core/RELEASING.md`).

---

## Python -> PyPI

The package is `opensmtp`, built with hatchling. Runtime has zero dependencies.

```bash
cd python
rm -rf dist
python -m build                      # builds sdist + wheel into dist/
twine check dist/*                   # validates metadata and the long description
twine upload dist/*                  # prompts for credentials
```

**Credentials.** Use a PyPI API token, not a password. Put it in `~/.pypirc` or the
environment:

```bash
export TWINE_USERNAME=__token__
export TWINE_PASSWORD=pypi-AgEIcHl...   # your token
```

**Dry run first.** Publish to TestPyPI and install from it before the real thing:

```bash
twine upload --repository testpypi dist/*
pip install --index-url https://test.pypi.org/simple/ opensmtp
```

**Bundled binaries.** The wheel ships with an empty `opensmtp/_bin/` placeholder; the SDK
downloads the correct engine binary from the `core` release on first use (verifying the
checksum). If you instead want to ship binaries inside the wheel, populate `_bin/<os>-<arch>/`
before `python -m build` and build one wheel per platform tag.

---

## Node -> npm

The package is `opensmtp`, published as a dual ESM+CJS build. `prepublishOnly` runs the
build, so `dist/` is always fresh.

```bash
cd node
npm publish                          # runs prepublishOnly (build) then publishes
```

**Credentials.** `npm login` once, or set a token in CI:

```bash
echo "//registry.npmjs.org/:_authToken=${NPM_TOKEN}" > ~/.npmrc
```

**Dry run first.** See exactly which files ship without publishing:

```bash
npm publish --dry-run
npm pack                             # writes opensmtp-1.2.0.tgz to inspect
```

The name `opensmtp` is unscoped, so no `--access public` flag is needed. The `postinstall`
hook fetches the engine binary; it is best-effort and never fails an install
(`OPENSMTP_SKIP_DOWNLOAD=1` opts out).

---

## Go -> a tag (needs a dedicated repo)

Go modules are published by tagging a repository, with no registry upload:
`pkg.go.dev` indexes the tag on first request. But there is a structural catch worth
understanding before the first Go release.

**The module path must match the repository URL.** This module declares
`module github.com/opensmtp/opensmtp`, so `go get github.com/opensmtp/opensmtp` fetches the
repository at `github.com/opensmtp/opensmtp` - **not** this `sdks` monorepo. Go cannot import
`github.com/opensmtp/opensmtp` from a subdirectory of a repo named `sdks`.

Pick one of these before releasing Go (this is a one-time decision):

1. **Dedicated repo (recommended, matches the advertised import path).** Publish `go/`'s
   contents to a standalone `github.com/opensmtp/opensmtp` repo and tag there. Keep editing
   here in the monorepo and mirror on release with `git subtree`:

   ```bash
   # from the sdks repo root, once per release:
   git subtree push --prefix=go https://github.com/opensmtp/opensmtp.git main
   # then tag the dedicated repo:
   git clone https://github.com/opensmtp/opensmtp.git /tmp/opensmtp-go
   cd /tmp/opensmtp-go && git tag v1.2.0 && git push origin v1.2.0
   ```

2. **Monorepo subdirectory module.** Change the module path to
   `github.com/opensmtp/sdks/go` and tag as `go/v1.2.0`. Then the import path becomes
   `go get github.com/opensmtp/sdks/go` - simpler operationally, but it is not the path the
   blueprint and READMEs advertise, so those would need updating too.

3. **Vanity import path.** Serve a `go-import` meta tag from the docs domain so
   `go get opensmtp.dev/go` redirects to the real repo. Cleanest import path, most setup.

Until this is decided, the Go SDK builds and tests locally but is not `go get`-able.

**Verify a Go release:**

```bash
GOPROXY=proxy.golang.org go install github.com/opensmtp/opensmtp@v1.2.0
# then open https://pkg.go.dev/github.com/opensmtp/opensmtp@v1.2.0
```

---

## Release order

1. Release `core` first - the SDKs download its binaries.
2. `make bump-version VERSION=1.2.0` to align Python + Node (+ core source default).
3. Commit the version bump, open a PR, merge.
4. Publish Python, then Node, then tag Go.
5. Verify each from a clean machine: `pip install`, `npm install`, `go install`.

## Prerequisites checklist

- PyPI API token (and a TestPyPI token for dry runs).
- npm account with publish rights to `opensmtp`, or an `NPM_TOKEN`.
- Push access to the Go release repo (see the decision above).
- The matching `core` release already published.
- Working tree clean, on `main`, all SDK test suites green.
