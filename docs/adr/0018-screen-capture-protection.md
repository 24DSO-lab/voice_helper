# ADR-0018: Exclude the application window from supported screen capture

- **Status:** In Progress
- **Date:** 2026-12-14
- **Deciders:** Project maintainers
- **Related:** ADR-0012 (provider settings persistence), Wails v3 window API

## Context

The candidate may need to keep the assistant window visible locally while sharing another application or the desktop. Windows provides a supported window display-affinity mechanism that can exclude a top-level window from compatible capture paths. The project uses Wails v3, which exposes this capability through `WebviewWindow.SetContentProtection` and the `ContentProtectionEnabled` window option.

This is best-effort content protection, not a guarantee against every capture method, remote-control tool, camera, or operating-system version. The feature must be explicit, off by default, and must not imply that interview rules or proctoring requirements can be bypassed.

## Options considered

1. **Use Wails v3 content protection** — uses the framework's platform integration and avoids direct Win32 handle management.
2. **Call SetWindowDisplayAffinity directly** — duplicates native platform logic and couples application code to HWND handling.
3. **Do nothing** — users must manually hide or minimise the assistant window.

## Decision

Use Wails v3 `SetContentProtection` for the main application window. Persist the explicit user preference in the existing local settings file. Keep the default disabled. Expose a toggle in Settings with a clear best-effort limitation notice.

## Consequences

### Positive
- The assistant remains visible locally while compatible capture flows can omit its window.
- No custom Win32 bindings or native window-handle management are required.
- The preference is stored with existing local application settings.

### Negative / trade-offs
- Support depends on the capture application, capture path, and operating-system version.
- Wails documents content protection as best effort; it is not a security boundary or a universal capture blocker.
- The user remains responsible for following the rules and disclosure requirements of a screen-sharing session or interview.

### Follow-up
- Validate behaviour on Windows 10 2004+ and Windows 11 with the actual conferencing clients used by the project owner.

## Implementation

- [x] Add an opt-in setting, disabled by default, persisted in `settings.json`.
- [x] Apply the saved setting when creating the main Wails window.
- [x] Add a Settings toggle that applies changes immediately.
- [x] Preserve the preference when provider settings are saved.
- [ ] Verify on physical Windows systems and supported screen-sharing applications.

## Acceptance criteria

- [x] The setting is off by default.
- [x] The main window receives the saved content-protection setting on startup.
- [x] Changing the toggle persists the setting and applies it to the running window.
- [x] UI explains that support is best effort and reminds the user to follow session rules.
- [ ] Screen-sharing behaviour is verified on target Windows versions and clients.

## Verification

Go tests and Windows CI are pending. Manual screen-sharing verification has not yet been performed.
