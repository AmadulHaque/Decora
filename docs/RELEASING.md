# Releasing Decora on macOS

The app ships as a universal (Apple Silicon + Intel) `.app` inside a DMG.

## 1. Version bump

Edit `wails.json` → `info.productVersion` (e.g. `0.2.0`) and commit. The release
script reads this value by default, and the version is injected into the binary
(`main.version`) so Settings → About shows it.

## 2. Build a local DMG

```bash
make release-macos            # uses productVersion from wails.json
# or
bash scripts/release-macos.sh 0.2.0
```

Output:

```
release/Decora-0.2.0-macos-universal.dmg
release/Decora-0.2.0-macos-universal.dmg.sha256
release/Decora-0.2.0-macos-universal-public.dmg
release/Decora-0.2.0-macos-universal-public.dmg.sha256
```

`make release-macos` (or a bare `bash scripts/release-macos.sh`) builds both editions:
personal (with Finance) and public (without Finance). Pass `personal` or `public` as the
second script argument to build only one edition. The DMG contains `Decora.app` and an
`Applications` shortcut. Without signing credentials the app is **unsigned**; see
Gatekeeper below.

## 3. Apple Developer ID signing + notarization (recommended for distribution)

Requires an Apple Developer Program membership ($99/year) and a
**Developer ID Application** certificate in your login keychain.

```bash
security find-identity -v -p codesigning   # copy the "Developer ID Application: ..." name
```

Create an app-specific password at https://appleid.apple.com → Sign-In and Security,
then run:

```bash
export CODESIGN_IDENTITY="Developer ID Application: Your Name (TEAMID)"
export APPLE_ID="you@example.com"
export APPLE_TEAM_ID="TEAMID"
export APPLE_APP_PASSWORD="abcd-efgh-ijkl-mnop"

bash scripts/release-macos.sh 0.2.0
```

The script signs the app with the hardened runtime, notarizes it via
`notarytool`, staples the ticket, then signs the DMG. Users can open it without
Gatekeeper warnings.

## 4. Gatekeeper for unsigned builds

On another Mac, an unsigned app downloaded from a browser shows
“Apple cannot check it for malicious software”. Either:

- Right-click the app → **Open** → **Open** again, or
- `xattr -dr com.apple.quarantine /Applications/Decora.app`

This is only acceptable for personal/testing builds.

## 5. GitHub Actions release

`.github/workflows/release.yml` builds on every `v*` tag:

```bash
git tag v0.2.0
git push origin v0.2.0
```

It runs tests, builds both universal DMGs (personal and public), uploads them as
the `Decora-macos-universal` artifact and attaches both DMGs plus checksums to the
GitHub Release. Manual runs work too (Actions → Release macOS → Run workflow).

For signed/notarized CI builds, add these repository secrets:

| Secret | Purpose |
|---|---|
| `MACOS_CERTIFICATE_BASE64` | base64 of the exported `.p12` Developer ID certificate |
| `MACOS_CERTIFICATE_PASSWORD` | password of that `.p12` |
| `KEYCHAIN_PASSWORD` | any temporary password for the CI keychain |
| `CODESIGN_IDENTITY` | `Developer ID Application: Your Name (TEAMID)` |
| `APPLE_ID` | Apple ID email |
| `APPLE_TEAM_ID` | 10-character team ID |
| `APPLE_APP_PASSWORD` | app-specific password |

Export the certificate:

```bash
security export -k login.keychain-db -t certAndKey -f pkcs12 \
  -o DeveloperID.p12
base64 -i DeveloperID.p12 | pbcopy   # paste into MACOS_CERTIFICATE_BASE64
```

Without these secrets the workflow still produces an unsigned DMG.

## 6. Release checklist

- [ ] Bump `info.productVersion` in `wails.json`
- [ ] Replace `build/appicon.png` with a 1024×1024 icon (Wails regenerates `.icns` on build)
- [ ] `make test` passes
- [ ] `make release-macos` succeeds and DMG opens
- [ ] Launch on a clean macOS user account; verify the DB is created under
      `~/Library/Application Support/Decora/data/hisab.db`
- [ ] Tag and push (`git tag vX.Y.Z && git push origin vX.Y.Z`)
- [ ] Verify the GitHub Release assets and SHA-256
- [ ] If signed: `spctl --assess --type execute -vv Decora.app` succeeds
- [ ] Both DMGs exist: `Decora-X.Y.Z-macos-universal.dmg` (personal) and
      `Decora-X.Y.Z-macos-universal-public.dmg` (public)

## Notes

- Bundle identifier: `com.amadulhaque.daystack` is kept intentionally for now
  (set in `build/darwin/Info.plist`) to preserve macOS app identity, permissions
  and keychain prompts across the Decora rename. Changing it later is an owner
  decision and must be paired with a data-directory/keychain migration check.
- Legacy migration: `Decora/data` prefers existing Decora data; otherwise
  `Daystack/data` or `AmarHisab/data` is copied (never moved/deleted) into
  `Decora/data` after SQLite copy-verify, and `daystack.*` keychain entries are
  copied to `decora.*` without deleting the old entries. `hisab.db` is kept.
- GitHub repository name/URL stays `AmadulHaque/daystack` until the owner decides.
- Google OAuth consent-screen app name is an owner-side cosmetic change in
  Google Cloud Console; existing Client ID/secret keep working unchanged.
- Minimum macOS: 11.0 (`LSMinimumSystemVersion`).
- The app is not sandboxed; it writes only to its Application Support folder.
- Mac App Store distribution is not set up. It requires App Sandbox entitlements
  and an App Store provisioning profile.
