# Alpha distribution

Dou remains experimental; a passing compatibility inventory is not a full
TypeScript or ECMAScript conformance claim. The native frontend remains a
separate executable from Dou, pinned independently of the upstream mirror.

## Release owner checklist

1. Merge the release PR into `main` after review and green CI.
2. In [Actions → package-alpha](https://github.com/dfc-coder/dou/actions/workflows/package-alpha.yml),
   select `main` and enter a new alpha version, for example `v0.1.0-alpha.1`.
   The workflow creates the tag only after the gates pass. Leaving the version
   empty builds artifacts without publishing. Alternatively, create and push a
   new annotated alpha tag from a reviewed commit on `main`:

   ```sh
   git checkout main
   git pull --ff-only
   git tag -a v0.1.0-alpha.1 -m "Dou v0.1.0-alpha.1"
   git push origin v0.1.0-alpha.1
   ```

3. The `package-alpha` workflow builds and smoke-tests the extracted archive
   for each of the three OS runners, validates the embedded version and checksums,
   and runs the Go and differential regression suites using the packaged Linux
   compiler. The publish job runs only after those gates and creates a
   GitHub prerelease. Pull requests, non-main dispatches and manual builds
   without a version never publish.
4. Verify the [Releases page](https://github.com/dfc-coder/dou/releases) and
   download the matching archive and checksum. Do not retag an existing
   release; fix bugs with the next alpha version instead.

## Install

For Windows, extract the downloaded `.tar.gz` with `tar -xzf <archive>`.
On Linux/macOS run `sha256sum -c <archive>.sha256` (or on macOS
`shasum -a 256 -c <archive>.sha256`) in the directory containing the archive.
On Windows compare the SHA-256 returned by
`Get-FileHash <archive> -Algorithm SHA256` with the accompanying checksum.

Keep `dou` and `dou-tsc` (both `.exe` on Windows) together in one directory.
Add that directory to PATH if desired. Neither Node nor Go is required for
the packaged release.

```sh
dou --version
dou run main.ts
```

For the actual set of supported semantics, consult [COMPATIBILITY.md](COMPATIBILITY.md).
