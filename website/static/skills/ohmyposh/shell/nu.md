# Oh My Posh — Nu / Nushell Setup

> **Requires Nushell v0.117.0 or later.**

## Configure

Add this as the **last line** of the Nushell config file (path: `$nu.config-path`):

```bash
$env.config.hooks.pre_prompt ++= [(oh-my-posh init nu --eval)]
```

Reload the config to apply:

```bash
source $nu.config-path
```

Replace an existing `oh-my-posh init nu` line without `--eval`, which is deprecated, and keep its other flags.

## Next step

→ [Customize your prompt](/skills/ohmyposh/configuration.md)
