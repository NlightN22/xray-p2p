# CLI docs generation

Generate a Markdown command reference from the current `xp2p` build:

```console
xp2p docs --dir <path>
```

## Published documentation and OpenWrt feed

The Pages deployment combines the current MkDocs output with signed OpenWrt
feeds. It preserves the declared OpenWrt release URLs and retains only the
current package for each supported architecture. Historical packages remain
available from versioned GitHub Releases and local rollback backups.

Packages are stored once in `pool/<arch>/`; the signed index of every release
refers to them by a relative path, so adding a release does not copy binaries.
Package files no longer have a URL under the release directory itself.

Duplicating five package versions across all release URLs exceeds GitHub
Pages' 1 GB site limit. The deployment checks the generated content size
before upload, prunes unsupported architecture directories and waits for
artifact metadata before asking Pages to deploy it. A combined docs/feed
deployment rebuilds the generated site without downloading an old baseline.

The incorrectly labeled MIPS64LE-to-MIPS24KC IPK is excluded until its SDK
mapping is corrected. Existing release artifacts and recovery backups are
retained; incompatible packages must not be relabeled to bypass this check.

