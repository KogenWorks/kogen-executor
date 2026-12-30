# Keep a keychain sign-in working with Antigravity

Slug: keychain-sign-in-works-with-antigravity
Model: not applicable — the request is the whole contract
Acceptance:

## Feasibility

- none

## Source comparison

- addressed: the request below is the whole contract, quoted unchanged.

## Request

### Keep a keychain sign-in working with Antigravity

Slug: keychain-sign-in-works-with-antigravity

### Problem
A person on a Mac who signed in to agy the ordinary way, so that the sign-in is kept in the keychain, runs a Kogen Build with Antigravity roles and it fails with "authentication failed". agy itself works in their terminal. Kogen tells agy to use the sign-in file unless AGY_CLI_FORCE_FILE_TOKEN_STORAGE is already set, and this person has no sign-in file. Nothing says that setting AGY_CLI_FORCE_FILE_TOKEN_STORAGE=0 makes it work.

### Need
Antigravity rounds use the sign-in the person has, with nothing to set. agy's saved sign-in file is ~/.gemini/antigravity-cli/antigravity-oauth-token in the home of the person running Kogen. When AGY_CLI_FORCE_FILE_TOKEN_STORAGE is unset and that file exists, the round sets it to 1 as today, so a scheduled run (cron, launchd) on a Mac keeps working. A value the caller set is still passed on unchanged. Kogen never opens, prints or copies the file; it only looks whether it is there.

### Acceptance
1. With no file at that path and the variable unset, an Antigravity round starts agy without AGY_CLI_FORCE_FILE_TOKEN_STORAGE, so a keychain sign-in is used.
