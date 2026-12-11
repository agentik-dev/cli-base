---
spec: 1
title: The command surface
status: accepted
area: Surface
date: 2026-12-09
source: the owner's answer in agentik-hq sitting 2026-12-09-1: accept as worded
adr: 1
---
# Spec record 1: The command surface

## Statements
- 1.1 A verb whose outcome cannot be determined MUST exit 3, never 0: `Exits.Grade` with unknown set gives the table's Unknown code, 3 unless an App sets another nonzero code, and `App.Run` returns the verb's code unchanged.
- 1.2 A usage error MUST exit 2: an unknown verb, a flag ahead of the verb that is no global flag, a global flag with an invalid value, `--json` with `--plain`, or no verb at all.
- 1.3 `--help`, `help` and `version` MUST answer without running any verb's handler.
- 1.4 `--json` MUST NOT change an exit code: `App.Run` returns the verb's code either way, and `EmitJSON` returns the code it is given unless the document cannot be encoded or written, which exits 1.
- 1.5 With `NO_COLOR` set and no `--color`, output MUST carry no SGR escape sequence and otherwise the same text.
