@milestone-0
Feature: The command surface of an App built on cli-base

  Each scenario drives a small cli.App named "demo", built in process with the
  verbs "status", "flags" and "paint", on a fake terminal whose stdout and stdin
  are TTYs, with TERM "xterm-256color" and LANG "en_US.UTF-8" unless a step
  says otherwise. Each step states the exit code and the output it reads.

  Background:
    Given an App named "demo" with the verbs "status", "flags" and "paint"

  @adr-1.1
  Rule: An outcome that cannot be determined exits 3, never 0

    Scenario Outline: The status verb grades what it found
      Given the status verb finds fail <fail> and unknown <unknown>
      When I run "demo status"
      Then the exit code is <code>

      Examples:
        | fail  | unknown | code |
        | false | false   | 0    |
        | false | true    | 3    |
        | true  | true    | 1    |
        | true  | false   | 1    |

    Scenario: An exit table that leaves every code at 0 still grades unknown as 3
      Given the App's exit table is all zeros
      And the status verb finds fail false and unknown true
      When I run "demo status"
      Then the exit code is 3

  @adr-1.2
  Rule: A usage error exits 2

    Scenario Outline: The dispatch frame refuses a usage error before any verb runs
      When I run "<command>"
      Then the exit code is 2
      And stderr holds "<message>"
      And no verb ran

      Examples:
        | command                    | message                                  |
        | demo                       | Usage:                                   |
        | demo bogus                 | unknown command "bogus"                  |
        | demo --bogus status        | unknown command "--bogus"                |
        | demo --json=maybe status   | invalid boolean value "maybe" for --json |
        | demo --json --plain status | --json and --plain are two surfaces      |
        | demo help bogus            | unknown command "bogus"                  |

    Scenario: A verb refuses a flag it does not define
      When I run "demo flags --wide"
      Then the exit code is 2
      And stderr holds "flag provided but not defined: -wide"

  @adr-1.3
  Rule: Help and version answer without running a verb

    Scenario Outline: A help or version request answers alone
      When I run "<command>"
      Then the exit code is 0
      And stdout holds "<text>"
      And no verb ran

      Examples:
        | command             | text                        |
        | demo --help         | demo <command> [flags]      |
        | demo help           | Global Flags:               |
        | demo status --help  | demo status [flags]         |
        | demo help status    | demo status: Grade          |
        | demo paint -h       | demo paint [flags]          |
        | demo version        | demo dev (unknown, go       |
        | demo --version      | demo dev (unknown, go       |
        | demo version --json | "schema": "demo-version/v1" |
        | demo version --help | demo version [flags]        |

  @adr-1.4
  Rule: --json keeps the exit code

    Scenario Outline: One outcome exits the same with and without --json
      Given the status verb finds fail <fail> and unknown <unknown>
      When I run "demo status"
      Then the exit code is <code>
      When I run "demo status --json"
      Then the exit code is <code>
      And stdout is one JSON document

      Examples:
        | fail  | unknown | code |
        | false | false   | 0    |
        | false | true    | 3    |
        | true  | false   | 1    |

    Scenario: A usage error under --json still exits 2
      When I run "demo bogus --json"
      Then the exit code is 2

    Scenario Outline: EmitJSON returns the code it is given unless it cannot write
      When EmitJSON writes <document> with code <code>
      Then EmitJSON returns <returned>

      Examples:
        | document                     | code | returned |
        | an object                    | 0    | 0        |
        | an object                    | 3    | 3        |
        | an object                    | 2    | 2        |
        | a value with no encoding     | 0    | 1        |
        | an object to a closed writer | 3    | 1        |

  @adr-1.5
  Rule: NO_COLOR drops SGR and keeps the text

    Scenario Outline: The paint verb with and without NO_COLOR
      Given the terminal's TERM is "<term>" and its COLORTERM is "<colorterm>"
      When I run "demo paint"
      Then the exit code is 0
      And stdout carries an SGR escape sequence
      When NO_COLOR is set to "1"
      And I run "demo paint"
      Then the exit code is 0
      And stdout carries no SGR escape sequence
      And stdout is the previous run's stdout with its SGR removed

      Examples:
        | term           | colorterm |
        | xterm          |           |
        | xterm-256color |           |
        | xterm-256color | truecolor |

    Scenario: --color outranks NO_COLOR, so the statement holds only without it
      Given NO_COLOR is set to "1"
      When I run "demo paint --color"
      Then the exit code is 0
      And stdout carries an SGR escape sequence
