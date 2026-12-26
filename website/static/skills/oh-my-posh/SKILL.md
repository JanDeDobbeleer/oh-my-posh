---
name: oh-my-posh
description: "Install, configure, or troubleshoot Oh My Posh/ohmyposh: shell init, themes, segments, Nerd Font icons, and prompt setup on PowerShell, zsh, bash, or fish."
---

# Oh My Posh

> Oh My Posh is a cross-shell, cross-platform prompt theme engine. It displays Git status,
> language versions, cloud context, system metrics and more in a beautifully themed
> terminal prompt.

## How to use this skill

1. **Identify the user's OS** → follow the matching installation guide:
   - [Windows installation](installation/windows.md)
   - [macOS installation](installation/macos.md)
   - [Linux installation](installation/linux.md)

2. **Identify the user's shell** → follow the matching shell setup guide:
   - [PowerShell](shell/powershell.md)
   - [Bash](shell/bash.md)
   - [Zsh](shell/zsh.md)
   - [Fish](shell/fish.md)
   - [Nu / Nushell](shell/nu.md)
   - [Cmd (via Clink)](shell/cmd.md)
   - [Elvish](shell/elvish.md)
   - [Xonsh](shell/xonsh.md)
   - [Yash](shell/yash.md)

3. **Install a Nerd Font** — required for icons and glyphs:

   ```bash
   oh-my-posh font install meslo
   ```

   `oh-my-posh font list` lists catalog font names. Recommended: **Meslo LGM NF**.
   Set it in the terminal emulator's font settings after installing.

4. **Customize the prompt** → see [configuration](configuration.md)

## Detect the current shell

If the user is unsure which shell they are using (requires oh-my-posh to be installed first):

```bash
oh-my-posh get shell
```

## Troubleshooting

- **Icons show as boxes** — install a Nerd Font and set it in the terminal emulator.
- **`oh-my-posh` not found after install** — restart the terminal or add the install path to `$PATH`.
- **Slow prompt** -- in PowerShell, Bash, Zsh, or Fish, set top-level `"async": true` to defer prompt initialization.

Full documentation: <https://ohmyposh.dev/docs>
FAQ: <https://ohmyposh.dev/docs/faq>
