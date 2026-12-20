# Changelog

## 0.9.11 — 2026-12-20

- Manage Bank Account, Driver's License and Passport items (Bitwarden types 6, 7 and 8) in the desktop app and `gv` CLI. All three round-trip through JSON backups (#34, #44).
- Spot expired cards in the item list and see a weak-password hint in login details (#43).

## 0.9.10 — 2026-12-20

- Find vault search above the item list, next to a new sort menu button. Keyboard navigation, accessibility labels and the layout in narrow panes are improved (#41, #36).
- Drag one item or a selection onto a sidebar folder to move it. Cancelling a drag leaves items in place, and touch scrolling no longer starts a drag (#42, #37).

## 0.9.9 — 2026-12-20

- Set match detection separately for each URI in the login editor (#48, #47).
- Review Bitwarden CSV imports in the desktop app. Strict CSV validation catches malformed input, and imports only create new items, never overwriting existing ones (#38, #39, #31).

## 0.9.8 — 2026-12-20

- Upgrade to NSGo v0.7.0. Its built-in signed updater replaces Sparkle and WinSparkle. GoVault 0.9.7 can still update automatically through the existing appcasts.
- Keep Lock available in dialogs. Save works in the vault editor and its password and username generators, but no longer saves a draft behind an unrelated dialog.
- Update the Linux AppStream metadata test to expect the MITNC-1.0 license.

## 0.9.7 — 2026-12-09

- Add localized hover tooltips and stateful accessibility labels to the item header favorite, archive/unarchive, and clone icon buttons across all 10 locales (#29).

## 0.9.6 — 2026-12-07

- Automatically prompt for biometric unlock when the SSH agent opens or raises a locked vault with Prompt automatically enabled, while keeping Master Password / App Password fallback available if biometrics are cancelled or fail (#28).

## 0.9.5 — 2026-12-05

- Upgrade the desktop UI to NSGo v0.5.0. Icons and vault panes retain their widths, and the password generator’s scroll area can shrink when space is limited.
