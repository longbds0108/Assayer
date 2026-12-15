# Assayer for coding agents (MCP)

`assayer mcp` is a Model Context Protocol server over stdio. An agent that writes a Gno realm can audit
it, measure its gas and look up the fix for a finding before it proposes a deploy. Everything the server
returns comes from the same deterministic engine as the CLI; it calls no AI service itself.

## Set it up in three steps

1. **Build the CLI** (Go 1.22 or later). For gas measurement, gno 1.8 must be on `PATH` too:

   ```bash
   git clone https://github.com/longbds0108/Assayer && cd Assayer && make build
   # optional, for gas: gno 1.8 (the same commands the CI uses)
   git clone -q --depth 1 --branch v1.8.0 https://github.com/gnolang/gno.git ~/gno
   (cd ~/gno && go install ./gnovm/cmd/gno) && export GNOROOT=~/gno
   ```

2. **Register the server** with your agent, using the absolute path of `bin/assayer`.

   Claude Code:

   ```bash
   claude mcp add assayer -- /absolute/path/to/Assayer/bin/assayer mcp
   ```

   Any client that reads an `mcpServers` JSON config (Claude Desktop, Cursor and others):

   ```json
   {
     "mcpServers": {
       "assayer": { "command": "/absolute/path/to/Assayer/bin/assayer", "args": ["mcp"] }
     }
   }
   ```

3. **Check it** by asking the agent to list the Assayer tools, or by hand:

   ```bash
   printf '%s\n' '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"explain_rule","arguments":{"rule":"AS-G04"}}}' | bin/assayer mcp
   ```

   The answer starts with `## AS-G04 · Nested loops over state (O(n²))`.

## Tools

| Tool | Arguments | Returns |
|---|---|---|
| `audit_dir` | `dir` (package directory), optional `config` (bench JSON), `gas` (`offline` or `chain`) | the markdown report and the scores: findings with file and line, and measured gas per function when a config is given |
| `audit_realm` | `pkgpath`, optional `remote` (default Onyx) | the static audit of a deployed package, fetched byte for byte |
| `estimate_gas` | `config`, optional `dir`, `mode` | gas and storage per function at each state size, the fitted class (O(1) to O(n²)) and the size at which a call stops fitting in the gas limit |
| `explain_rule` | optional `rule` (such as `AS-S01`) | the rule's risk, the attacker's view, what to check and the fix; without `rule`, the list of rules |

A bench config tells `audit_dir` and `estimate_gas` how to grow the state. `assayer init <dir>` writes a
starting one from the realm's exported functions ([GAS.md](GAS.md#starting-a-config)).

## Example prompt

> I'm about to deploy the realm in `r/guestbook`. Use the Assayer tools: run `audit_dir` on it with the
> bench config `bench/guestbook.json`. For every critical or high finding, call `explain_rule`, then fix
> the code. If any function grows O(n) or worse, rewrite it so the state is read through an `avl.Tree`
> page instead of a full walk. Run `audit_dir` again and show me the scores and the gas per function
> before and after. Do not deploy anything.

The agent's edits are its own; the scores and gas numbers in its answer come from the tools, and the same
command on the same code gives the same numbers (`assayer audit r/guestbook -config bench/guestbook.json`).
