<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/logo-dark.svg">
    <img src="docs/images/logo-light.svg" width="290" alt="caio">
  </picture>
</p>

<h3 align="center">CLI Agents in One</h3>

<p align="center">
  All your Claude Code, Codex and Antigravity CLI sessions, on every machine, in one terminal window.<br>
  And on your phone when you are away.
</p>

<p align="center">
  <a href="#install">Install</a> ·
  <a href="#features">Features</a> ·
  <a href="#on-your-phone">Phone</a> ·
  <a href="#keys">Keys</a> ·
  <a href="docs/guide.md">Guide</a> (Chinese) ·
  <a href="README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <a href="https://github.com/skeletalknight/caio/actions/workflows/ci.yml"><img src="https://github.com/skeletalknight/caio/actions/workflows/ci.yml/badge.svg" alt="Tests"></a>
  <img src="https://img.shields.io/badge/macOS%20%7C%20Linux-333" alt="For macOS and Linux">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-333" alt="License: Apache 2.0"></a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-reduced-motion: reduce)" srcset="docs/images/en/hero.jpg">
    <source type="image/avif" srcset="docs/images/en/hero.avif">
    <img src="docs/images/en/hero.jpg" alt="Sessions of Claude Code, Codex and agy in one list: switching between them, approving a command, finding an old session by a word that was said in it, handing a session over to Codex, and approving and looking at a chart on a phone">
  </picture>
  <br><sub>caio is really running here. The sessions are made up, and scripts play the three CLIs the way they look.</sub>
</p>

## Why

Each of these CLIs is good on its own. It gets hard with several of them, many sessions, and more than one machine.

| | Only the CLIs | With caio |
| --- | --- | --- |
| **Find an old session** | One list for each CLI and each machine; `claude --resume` starts with the current directory | One list for everything, and a search through whole conversations |
| **Go on with it** | `cd` to its project first | `Enter`. It opens in its own directory |
| **Switch** | Another tab, or quit one CLI and start the other | `⌥↑` `⌥↓` |
| **See who waits for you** | Look through all the tabs | It is marked `!` in the list, and `⌥W` takes you there |
| **Run out of quota** | Explain everything again to another CLI | `t` hands the session over, with your requests, the changed files and the last answer |
| **Close the terminal, lose SSH** | What was running ends | It goes on in the background |
| **Leave your desk** | One remote control for each CLI | One page on your phone for all of them, encrypted end to end, through your own server |

caio does not replace the CLIs, it runs them: the right side is the official interface itself. It does not read your credentials, does not change the settings of the CLIs, and has no service of its own that your conversations could go to.

## Features

### Remember one word, find the session

`⌥/` searches whole conversations: all three CLIs, all directories, all machines. `Tab` shows you a session without starting its CLI, and `Enter` goes on with it.

<picture>
  <source media="(prefers-reduced-motion: reduce)" srcset="docs/images/en/find.jpg">
  <source type="image/avif" srcset="docs/images/en/find.avif">
  <img src="docs/images/en/find.jpg" alt="A search for a word finds three sessions of three CLIs. They are looked at one by one, and one of them goes on">
</picture>

### Switch with one key, and know who waits

`⌥↑` and `⌥↓` go through the active sessions, `⌥W` takes you to the one that waits for an answer, and `⌥H` hides the list. Slash commands, `!` commands and the CLI's own shortcuts work as you know them.

<picture>
  <source media="(prefers-reduced-motion: reduce)" srcset="docs/images/en/switch.jpg">
  <source type="image/avif" srcset="docs/images/en/switch.avif">
  <img src="docs/images/en/switch.jpg" alt="With the list hidden, a small window in the corner shows the sessions while you switch. The last line tells that one is waiting, and one key leads to it">
</picture>

### Out of quota? Let another one take over

`t` hands a session over to another CLI. Your requests, the changed files and the last answer go into a document, and the message that asks to read it is ready in the prompt box for you to send.

<picture>
  <source media="(prefers-reduced-motion: reduce)" srcset="docs/images/en/takeover.jpg">
  <source type="image/avif" srcset="docs/images/en/takeover.avif">
  <img src="docs/images/en/takeover.jpg" alt="Codex has run out of quota. Claude Code reads the handover and finishes the job">
</picture>

### Your servers are in the same list

`caio machine add` takes a server from `~/.ssh/config`. All it needs there is tmux. Sessions run in the background, so they survive a closed window and a lost connection, and on a server they go on while your laptop sleeps.

<picture>
  <source media="(prefers-reduced-motion: reduce)" srcset="docs/images/en/machines.jpg">
  <source type="image/avif" srcset="docs/images/en/machines.avif">
  <img src="docs/images/en/machines.jpg" alt="A server is added, its training session is opened, and the window is closed. Three hours later the training is done">
</picture>

### Leave your desk

Your phone tells you when a session needs you. Approve, reply, dictate, send pictures, and open the charts, PDFs and documents the agent has made. Everything is encrypted from the phone to the computer; the server in between sees none of it.

<picture>
  <source media="(prefers-reduced-motion: reduce)" srcset="docs/images/en/phone.jpg">
  <source type="image/avif" srcset="docs/images/en/phone.avif">
  <img src="docs/images/en/phone.jpg" alt="A phone gets a notice, approves a command, opens a chart that agy has drawn, and sends an answer">
</picture>

### And more

- **A shell at hand**: `⌥C` opens one below the session, in the same directory and on the same machine. `Esc` hides it.
- **Quick questions**: choose “quick” for a new session, and you need not think about which directory it belongs to.
- **Fork, rename, bring back**: `f` makes a copy of a session, `r` renames it, `u` reopens what you closed by mistake, and `R` what a restart has interrupted.
- **Open the directory**: `⌥E` in Finder or your file manager, `o` in your editor.
- **Small things**: the mouse works everywhere, selecting copies, and it suits dark and light terminals, in English and Chinese.

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/skeletalknight/caio/main/install.sh | sh
```

It needs macOS or Linux, tmux 3.3 or newer (`brew install tmux`, `sudo apt install tmux`) and at least one of the three CLIs. It installs to `~/.local`, and the same command updates it.

On Windows it runs inside WSL 2, which is experimental: run `wsl --install` in PowerShell, then install tmux, the CLIs and caio in the Ubuntu that it sets up.

```sh
caio                   # open the window
caio .                 # open it to start a session in this directory
caio machine add gpu   # add a server
caio doctor            # check the environment
```

## On your phone

Try it in your own Wi-Fi. All you have to do is scan the code:

```sh
caio phone --lan
```

To use it from anywhere, you need a server that your phone can reach and a name for it. Your computer connects to the server by itself, so it needs no public address and opens no port:

```sh
caio phone my-server --url https://caio.example.com
```

Add the page to the home screen and unlock it with Face ID. The web server there has to pass on WebSockets; with Caddy that is one line, `reverse_proxy 127.0.0.1:7433`. To dictate, use the microphone of the keyboard, or run `caio speech` to have your own computer recognise you.

The encryption is the [Noise](https://noiseprotocol.org/) protocol (IK, P-256, AES-256-GCM), and the page does not come from that server either. [Security](SECURITY.md) (Chinese) tells what this protects against and what it does not.

## Keys

One rule: **with `⌥` (`Alt` on Linux) you talk to caio, without it to the CLI.** While the focus is in the list, `⌥` is not needed.

| Anywhere | In the list | |
| --- | --- | --- |
| `⌥↑` `⌥↓` | `↑` `↓` | previous and next active session; in the list, move the selection |
| `⌥1`–`⌥9` | `1`–`9` | the active session with this number |
| `⌥L` | `l` | switch between the list and the session |
| `⌥H` | `h` | hide or show the list |
| `⌥W` | `w` | the next session that waits for you |
| `⌥/` | `/` | search |
| `⌥N` | `n` | new session |
| `⌥C` | `c` | a shell below the session (console) |
| `⌥E` | `e` | open the directory in the file manager (explorer) |

`?` in the list shows all of them. On macOS the terminal has to use Option as the Meta key, or `⌥` with a letter does nothing; `caio doctor` says how for your terminal.

## What to expect

- This is an early version. caio learns what a session is doing from the records and the screens of the CLIs, which can change with any update of theirs; `caio doctor` says which versions it was last checked with.
- It does not create git worktrees for parallel tasks.
- On Windows there is only the way through WSL 2. The tests pass there, but nobody has used it on an everyday Windows computer yet.

Bugs and ideas are welcome as [issues](https://github.com/skeletalknight/caio/issues). [CONTRIBUTING](CONTRIBUTING.md) (Chinese) tells how it is built and tested, and the [changelog](CHANGELOG.md) (Chinese) what is new.

## License

[Apache-2.0](LICENSE), © 2026 skeletalknight. Claude Code, Codex and Antigravity are products of their respective companies. caio is not affiliated with them.
