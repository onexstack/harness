---
use: misc
title: Miscellaneous Conventions (Retired)
short: 'Retired: use code-quality for pointer handling, defensive checks, strings.TrimSpace, and protobuf tags'
group: Platform & Development
---

The specification documents have been processed into AI-friendly content

# Miscellaneous Conventions (Retired)

This convention is retired. Its two sections — pointer handling with
`github.com/onexstack/onexstack/pkg/ptr` and avoiding unnecessary
nil/empty-string checks — now live in:

```bash
harness convention code-quality
```

That document is the single authoritative source. Do not follow the
old anti-pattern table that suggested writing `if ptr != nil` before a
dereference; use `ptr.From` / `ptr.FromOr` instead (see `code-quality-r01`).
