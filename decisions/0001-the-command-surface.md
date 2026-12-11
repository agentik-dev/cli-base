---
adr: 1
title: The command surface
status: accepted
area: Surface
date: 2026-12-09
source: the owner's answer in agentik-hq sitting 2026-12-09-1: accept as worded
---
# ADR 1: The command surface

## Context
At 0.1.1 the README states the contract every CLI built on cli-base shares: help that runs no verb, four exit codes where unknown is never a pass, `--json` that never alters the verdict, and `NO_COLOR` that drops color without losing a fact. This ADR imports that contract as built, as milestone 0 of a product that already exists, worded to what `cli.App`, `cli.Exits`, `cli.EmitJSON` and `term.ChooseWith` do at that version.

## Decision
Every command-line tool built on cli-base shares one command surface, taken as built at 0.1.1. A verb whose outcome cannot be determined exits 3 and never 0, and a usage error exits 2. `--help`, `help` and `version` answer without running any verb's handler. `--json` changes no exit code. With `NO_COLOR` set and no `--color`, the output holds no color escape sequence and otherwise the same text.

## Consequences
A flag after the verb is the verb's argument: the verb refuses it through `ParseFlags` and returns `Exits.Usage`, so there 1.2 binds the verb's code and not the dispatch frame. `--color` overrides `NO_COLOR`, as an explicit flag outranks the environment. Each statement is cited by a scenario under `features/`, which `make acceptance` runs.
