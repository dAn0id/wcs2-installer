# Build and verification

See [the Linux workflow](.github/workflows/build.yml) for the pinned build environment and the [AlliedModders Metamod sample](https://github.com/alliedmodders/metamod-source/tree/551efc551e811a88370d7d77e9199bc8dbfcde2a/samples/s2_sample_mm) used during compilation. Run `go test ./...` for local tests. Set `WCS_INTEGRATION=1` for a temporary installation with verified upstream downloads. CI also extracts the release and exercises the helper as a non-root user. A CS2 server is required to verify live command registration, Workshop mounting and gameplay.

For maintainers, regenerate pins with `python3 pins.py ../wcs2/setup.py` from the reviewed SSH installer, inspect the diff, run CI and publish the verified ZIP and checksum together.
