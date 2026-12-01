# CLI design guidelines

These are the rules for the `anti-slop` command line. Each rule names its source. They are
adapted from itos-template's `docs/CLI.md`, which took them from
[itos](https://github.com/donvargax/itos), with the owner's permission (`CONTRIBUTORS.md`). Where the
CLI does not follow a rule yet, the rule says so and names the item that will change that.

Use these rules when you add or change a command, a flag, an exit code or an output. A decision
in `docs/decisions/` can change a rule; change this document in the same commit. Rules for
configuration files are in `docs/CONFIG.md`.

## Why the codes and problems look as they do

The exit codes are [square/exit](https://github.com/square/exit)'s, Square's semantic exit
codes, which take their model from HTTP's status codes. Its two ranges play the part of HTTP's
classes: 80 to 99 are the caller's errors, as 4xx are the client's (80 a usage error, 81 an
unknown command, 82 a requirement not met), and 100 to 119 the program's, as 5xx are the
server's (100 an error nothing classified). Its 0 and 1 are success and a check that said no.
Two codes come from outside square/exit: 75 for a failure that may pass when run again
unchanged, and 130 for an interrupt, what a shell reports for a command SIGINT ended. We took
the set from itos-cc (donvargax/itos-cc), whose `docs/CLI.md` makes the same case, in decision 13.

Each problem carries a stable `rule`, a dotted lower-case id such as `flags.unknown`, and
its own `exit` code, as [RFC 9457](https://www.rfc-editor.org/rfc/rfc9457) gives each problem
detail its own `status`. Its subject, such as the `file` or the `flag`, sits beside them as a
flat key, as RFC 9457's extension members do; `rule`, `message`, `fix` and `exit` are reserved.
A script reads the rule and the code, never the words.

A run with several problems exits with the first code in the precedence order that one of them
has, not the highest: 130, 80, 81, 100, 82, 75, 1. The first says the most about why nothing
after it could be trusted: an interrupted run proves nothing, and a misused one checked nothing.
`internal/cli`'s `Precedence` holds the order and `ExitCode` applies it, and a code missing from
it is a defect of ours, exit 100. Only `internal/cli` turns problems into an exit code: a
domain's failures carry no code, rule or wording. Each slice's classifier maps them to problems
(`docs/architecture/08-crosscutting-concepts.md`).

## Sources

| Key      | Source                                                                                                                                                         |
| -------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| CLIG     | Command Line Interface Guidelines, <https://clig.dev>. The anchor after the key names the section, for example CLIG `#help`.                                   |
| GNU-CLI  | GNU Coding Standards, "Standards for Command Line Interfaces", <https://www.gnu.org/prep/standards/html_node/Command_002dLine-Interfaces.html>                 |
| GNU-VER  | GNU Coding Standards, "--version", <https://www.gnu.org/prep/standards/html_node/_002d_002dversion.html>                                                       |
| GNU-HELP | GNU Coding Standards, "--help", <https://www.gnu.org/prep/standards/html_node/_002d_002dhelp.html>                                                             |
| GNU-ERR  | GNU Coding Standards, "Formatting Error Messages", <https://www.gnu.org/prep/standards/html_node/Errors.html>                                                  |
| POSIX    | POSIX.1-2024 Base Definitions, section 12.2, "Utility Syntax Guidelines", <https://pubs.opengroup.org/onlinepubs/9799919799/basedefs/V1_chap12.html#tag_12_02> |
| COBRA    | Cobra README, "Concepts", <https://github.com/spf13/cobra/blob/main/README.md#concepts>                                                                        |
| ITOS     | itos's rule that only machine output is the contract, <https://github.com/donvargax/itos/tree/main/docs/decisions>                                             |

## The contract with scripts

Scripts can rely on two things only (ITOS):

- The exit code.
- The `--json` output, less every key named `message` or `fix`. Those keys hold the same
  sentences as the plain output.

All plain output is for people and can change in any release. A script reads `--json` and the
exit code, never the plain output and never a `message`. A change to the contract is a breaking
change, and a breaking change makes a major release, a minor one before 1.0. CI is meant to run the last release's
scenarios against the new binary. Not yet: CI's release job cuts a release on a push to `main`,
after the ci and platform jobs pass there, but no job runs the last release's scenarios against
the binary that follows it.

### Exit codes

| Code | Meaning                                                                                                   |
| ---- | --------------------------------------------------------------------------------------------------------- |
| 0    | Success.                                                                                                  |
| 1    | A check said no. No command returns it yet.                                                               |
| 75   | A temporary failure, which may pass when run again with no change. No command returns it yet.            |
| 80   | A usage or config error: the command line is wrong, a flag is bad, an argument is refused.                |
| 81   | An unknown command, or subcommand. The problem names the command meant when it can guess it.             |
| 82   | A requirement not met: the environment lacks something, such as an input that is missing or unreadable.   |
| 100  | An error nothing classified, a bug. Report it.                                                            |
| 130  | Interrupted: Ctrl-C stopped the command before it finished (rule 42).                                     |

These are itos-cc's codes (decision 13). They stay clear of 2, 3 and 70, which shells, Go and the BSD
`sysexits.h` already use, and keep 75 for `EX_TEMPFAIL`. 130 is 128 plus SIGINT's 2, what shells
report for a command Ctrl-C ended; it is the code on every system, Windows too (decision 8).

When a run has problems of several codes, it exits with the first of these it has, not the highest:
**130, 80, 81, 100, 82, 75, 1** (`cli.Precedence`). An interrupt comes first, because nothing else
in the run can be trusted after it, then the command line that was wrong, then a bug, then the
environment. A script tells failures with the same code apart by their rule IDs, such as
`flags.unknown` and `flags.repeated`.

### Problems

A failure is one or more problems. A problem has a stable, dotted, lower-case `rule` (such as
`flags.unknown`, `flags.repeated`, `interrupted`, `usage` or `internal`), a `message` and a
`fix`, which are sentences for people, and its own `exit` code. What it is about, such as the
`file` or the `flag`, is a key of its own beside them in `--json`, so a script reads it without
parsing a message. `rule`, `message`, `fix` and `exit` are reserved: no subject uses them. The
plain line keeps the fix: `anti-slop: <message>. <fix>`.

The rules a command line can fail as: `flags.unknown`, `flags.repeated`, `flags.switch-value`,
`flags.value-missing` and `flags.value-invalid` (80), `args.unexpected`, `args.missing` and
`command.missing` (80), `command.unknown` (81), and `usage` for any other failure of the line kong
reports. They are told by the types of the kong fork's parse errors (decision 12), never by text.

### New tools

Run `anti-slop new-tools --base <revision>` inside a Git repository to compare that
commit with `HEAD`. The command reports files added under `tools/` that have the Git
executable bit and a shebang, and the first added Go source path in each new `main`
package. All paths are relative to the repository root.

The command clears findings when the change adds a Markdown file under
`docs/decisions/` with both sections shown below. Set `--decisions-dir <directory>`
to use another repository-relative directory with `/` separators.

```markdown
## Upstream tools considered

- ShellCheck
- Semgrep

## Why they do not fit

ShellCheck analyzes shell code. Semgrep can match source patterns, but we need a
repository-wide comparison between added programs and added decision records.
```

Findings exit 0. Use `--json` for one object with `schema`, `ok` and a
`findings` array. Each finding has a `file`, `rule` set to `new-tools`, and a
`message`.

## Rules

### Command names and grammar

1. Keep the program name short and lowercase. (POSIX guidelines 1 and 2; CLIG `#naming`.)
2. Write a subcommand name in lowercase, with dashes between words. (CLIG `#naming`.)
3. Name a group of commands with a noun, and an action in a group with a verb in the imperative.
   (CLIG `#subcommands`; COBRA `#concepts`.)
4. Use the singular for a group name.
5. Do not give two commands similar names or overlapping meanings. (CLIG `#subcommands`.)
6. Do not name a command with an everyday verb that a request could use for a different command.
   An agent picks a command by its name before it reads the help.
7. Do not add an implicit default subcommand. With no arguments, the program prints its help on
   stdout and exits 0. (CLIG `#future-proofing`.)
8. Do not accept an abbreviation of a subcommand. Add an alias only by naming it explicitly.
   (CLIG `#future-proofing`.)

### Help and version

9. Show help for `--help`, for `<command> --help` and for `-h` in any position. Write help to
   stdout and exit 0. (CLIG `#help`; GNU-HELP.) Not yet: there is no `help <command>`, which
   exits 81 as an unknown command.
10. In the help of each command, give the shape of its `--json` output and its exit codes.
    `version --help` does both.
11. Support `--version` and `version`, printing the same. The first line is
    `anti-slop <version>`. A second line, `commit <full commit id>`, follows when the build
    knows the commit it was built from. `version --json` gives the two as one object (rule 27);
    `--version` is an action and stays plain text. (GNU-CLI; GNU-VER; CLIG `#arguments-and-flags`.)
12. For an unknown command, exit 81. If you can guess the command the person meant, name it,
    through the kong fork's `Suggest`.
    (CLIG `#help`.)
13. For a group with no subcommand, name the subcommands the group takes.
14. End the help with an example or two and the address for issue reports. (CLIG `#help`;
    GNU-HELP.) Not yet: the help has neither.

### Flags and arguments

kong declares every command's flags in one place, which gives rules 19 to 21 and 24 by
construction; check each when a flag is added. kong refuses an unknown flag by itself.
`internal/cli`'s `Flags` hold kong to the rest of rule 20 in this CLI's words. Every flag is a
switch (a bool, with its `--no-` pair) or takes one value (a string). A cumulative flag (a slice)
may repeat, but no command has one yet.

15. Give each flag a long form. Give a one-letter form only to the most common flags. (CLIG
    `#arguments-and-flags`; GNU-CLI.)
16. Use the standard name when one exists: `--json`, `-q`/`--quiet`, `-h`/`--help`, `--force`,
    `--version`. (CLIG `#arguments-and-flags`.)
17. Let a flag mean the same thing in every command. (CLIG `#subcommands`.)
18. Use a flag to change an action, never to select a different action. (COBRA `#concepts`.)
19. Accept `--flag=value` and `--flag value`. (CLIG `#arguments-and-flags`; GNU-CLI.)
20. Refuse with exit 80 an unknown flag, a flag with no value, a switch given a value, and a flag
    that is not cumulative given twice. A switch and its `--no-` pair count as one flag, so
    `--json --no-json` is refused. An environment variable is not the flag
    (decision 1). (CLIG `#robustness-guidelines`.)
21. Give an option-argument to its option only. Never read it as a global flag. (POSIX guidelines
    6 and 14.)
22. Do not make an option-argument optional. (POSIX guideline 7.) A choice that can be declined is
    a switch with its `--no-` pair (kong's negatable flags), never `--flag [yes|no]`.
23. Let `--` end the options, and let `-` mean stdin or stdout. (POSIX guidelines 10 and 13; CLIG
    `#arguments-and-flags`.)
24. Accept flags in any position. (CLIG `#arguments-and-flags`.)
25. Check each argument before you use it, and refuse a bad one with exit 80. Each input is checked
    where it enters, into a value the rest trusts (`docs/go.md`, "Secure by design"). (CLIG
    `#robustness-guidelines`.)

### Output

26. Write the main output to stdout. Write logs, progress and errors to stderr. (CLIG
    `#the-basics`.)
27. Print JSON only with `--json`. `--json` prints one object with `"schema": 1`, and a later
    release only adds keys to it. `version --json` prints `ok`, `version` and `commit`, the
    commit left out when the build knows none. (CLIG `#output`; ITOS.)
28. When the plain output looks like data, write a line on stderr telling the reader to use
    `--json` in scripts. `version`'s two short lines are not data a script scrapes, so it prints
    no hint; `version --json` is there for scripts.
29. With `--json`, print an object for every failure too, a usage error included: `"ok": false`
    and a `problems` list, each with its `rule`, `message`, `fix` and `exit`, and its subject as keys
    of their own. Print nothing on stderr then. (CLIG `#output`; ITOS.)
30. Do not use colour, and pass `NO_COLOR` on to any program the CLI runs. (CLIG `#output`,
    `#environment-variables`.)
31. Log through `log/slog` to stderr, warnings and above only. Logs are text on a terminal and
    JSON lines otherwise, so a log never mixes into the main output. (CLIG `#output`.)

### Errors and exit codes

32. Derive the exit code from the kind of error, in a classifier of its own. The domain's and
    adapters' errors are sealed sets, and each slice has one classifier, kept beside its command,
    that gives each kind its problem in one switch with no default. `cmd` hands the classifiers to
    the UI, which imports nothing of the project's. Only an error no classifier claimed, a bug, exits
    100. Read the kind of a failure of a program you run from what it says; never pass its own exit
    code through. A sealed set is annotated `//sumtype:decl`, and gochecksumtype refuses a switch
    that leaves one of its kinds out. (CLIG `#the-basics`.)
33. Start each error line with `anti-slop:`. Write it for people: say what happened and
    what to do next. Do not show a raw command line as the message. (GNU-ERR; CLIG `#errors`.)
34. Keep the help and the code in agreement on each exit code: the help of each command states
    every code it can return, and a scenario checks each code the help names.

### Environment variables

35. Start each environment variable the CLI reads with `ANTI_SLOP_`, in uppercase with
    underscores. Give one to a flag only where it is worth setting once for a shell, through
    kong's `env` tag. `version` reads `ANTI_SLOP_JSON`. (CLIG `#environment-variables`.)
36. Read settings in this order: flag, then environment variable, then configuration file. A flag
    overrides its variable: `ANTI_SLOP_JSON=1` with `--no-json` prints the plain output.
    The one configuration file is `anti-slop.yaml` (`docs/CONFIG.md`), which `init` writes, and
    `init --roles` is the flag that overrides it. (CLIG `#configuration`.)
37. Do not let a run in CI depend on the network for an update check, and give an opt-out for any
    such check. (CLIG `#future-proofing`, "Don't create a time bomb".)

### Prompts

38. Ask a question only when stdin and stdout are terminals, and give a flag for each question, so
    a script never needs a terminal. (CLIG `#interactivity`.) No command asks anything yet.

### Changing the interface

39. Renaming a command or a flag, or changing an exit code or a key of the `--json` output, is a
    breaking change. Release the breaking changes that are ready together, in one major release
    (a minor one before 1.0).
    A commit that changes the contract says so in an `Upgrading` footer.
40. Do not keep code for compatibility with an old interface: an old name exits 81, naming the new
    one. Only the previous-release check judges compatibility, against the contract above.

### Shell completion

41. `completion <shell>` prints a short completion script for `bash`, `zsh`, `fish` or
    `powershell`, and exits 80 for any other shell. The script asks the same executable for
    candidates through the hidden `__complete` command, so it carries no second copy of the
    command model. `__complete` takes the command line's words that follow it. The last word is
    the one being completed, and an empty last word means a new word. It prints one candidate per line,
    then exactly one final instruction: `:files` leaves file-name completion to the shell, and
    `:none` asks it to offer nothing more. Candidates come only from kong's command and flag
    model. The printed comments say where to install each script.

### Interrupts and cleanup

42. On an interrupt, Ctrl-C, cancel the command's context so it stops promptly, and exit 130.
    Say so in one stderr line, or with `--json` print the failure object with rule `interrupted`
    (rule 29). A second interrupt ends the process at once with 130, skipping cleanup.
    `cmd` feeds signals from `signal.Notify` to `internal/cli`'s `StopOnInterrupt`. Adapters
    stop their work when the context is done, returning a failure the UI turns into 130
    (decision 8). (CLIG
    `#robustness-guidelines`.)
43. Write a file by publishing a temporary one beside it once it is whole, so an interrupt,
    a second one included, never leaves half a file. The initializer publishes each new file
    with a hard link so a concurrent writer's file cannot be replaced. (CLIG `#robustness-guidelines`.)
