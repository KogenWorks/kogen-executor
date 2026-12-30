# Drop removed providers from kogen-executor

Slug: kogen-executor-only-three-providers
Model: not applicable — the request is the whole contract
Acceptance:

## Feasibility

- none

## Source comparison

- addressed: the request below is the whole contract, quoted unchanged.

## Request

### Drop removed providers from kogen-executor

Slug: kogen-executor-only-three-providers

### Problem

Only ChatGPT, Claude and Gemini are supported, but kogen-executor can still tell a person to run "kogen provider login openai-compatible" and forwards a role base address.

### Need

No message suggests signing in to a removed provider (supergrok, openai-compatible, messages-compatible), no base address is forwarded, and no removed provider is named or tested. Tests that used a removed provider as a stand-in use a supported one through the existing loopback test settings.

ChatGPT, Claude and Gemini behave as before. This runs against the current pinned components; it moves no pin. Earlier accepted behaviour that names a removed provider is replaced by this request.

### Acceptance

- No kogen-executor message names a removed provider.
- Outside earlier Intent records, the repository names no removed provider.
- All checks pass.
