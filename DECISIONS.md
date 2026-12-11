---
format: 2
---
# Decisions

<!-- Generated from decisions/ by `agentik decisions render`; never edit this file. -->
This ledger was released at `decisions/log.jsonl:4`; its statements are in agentik-spec, and `agentik spec statements` prints them.

## In force

### Surface

#### ADR 1: The command surface

Every command-line tool built on cli-base shares one command surface, taken as built at 0.1.1. A verb whose outcome cannot be determined exits 3 and never 0, and a usage error exits 2. `--help`, `help` and `version` answer without running any verb's handler. `--json` changes no exit code. With `NO_COLOR` set and no `--color`, the output holds no color escape sequence and otherwise the same text.
