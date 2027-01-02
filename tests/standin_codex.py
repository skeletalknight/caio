#!/usr/bin/env python3
"""A stand-in for Codex in the tests. It draws what version 0.180.0 draws on a terminal that tells its colours: the prompt box,
the questions and the messages of the past have a background of their own instead of rules.

It writes every message to the file "heard", and asks for permission if the message is "touch <file>". With a file ".light" the
terminal is a light one.
"""

import os
import sys
import tty

if '--version' in sys.argv:
    print('codex-cli 0.180.0')
    sys.exit()
light = os.path.exists('.light')
ink, paper, marked = ('32;32;32', '244;244;244', '9;105;218') if light else ('255;255;255', '72;39;62', '99;168;248')
plain, shade = '\x1b[0m', f'\x1b[38;2;{ink}m\x1b[48;2;{paper}m'
line = lambda s='': shade + s + '\x1b[K' + plain  # up to the edge
said, text = [], ''


def show(lines):
    rows = os.get_terminal_size().lines
    sys.stdout.write('\x1b[2J\x1b[H' + '\r\n'.join(lines[-rows:]))
    sys.stdout.flush()


def above():
    return ['  >_ OpenAI Codex (v0.180.0)', f'     {os.getcwd()}', '', *said, '']


def box():
    first, *more = text.split('\n') if text else ['\x1b[2mAsk Codex to do anything\x1b[22m']
    hints = [] if text else ['  \x1b[38;2;246;226;183mGPT\x1b[38;2;172;157;167m · ' + os.getcwd() + plain, '  \x1b[1m?\x1b[0m\x1b[38;2;172;157;167m for shortcuts' + plain]
    show([*above(), line(), line(f'\x1b[1m›\x1b[0m{shade} {first}'), *[line('  ' + m) for m in more], line(), *hints])


def keys():
    """What is typed and pasted, one after the other."""
    raw = os.read(0, 65536).decode()
    while raw:
        if raw.startswith('\x1b[200~'):
            pasted, _, raw = raw[6:].partition('\x1b[201~')
            yield pasted.replace('\r', '\n')
        else:
            name = next((n for n in ('\x1b[A', '\x1b[B', '\x1b') if raw.startswith(n)), raw[0])
            raw = raw[len(name):]
            yield name


def ask(command):
    choices, at = ['Yes, proceed (y)', f"Yes, and don't ask again for commands that start with `{command}` (p)", 'No, and tell Codex what to do differently (esc)'], 0
    while True:
        menu = [(f'\x1b[1m\x1b[38;2;0;0;46m\x1b[48;2;{marked}m› ' if i == at else shade + '  ') + f'{i + 1}. {c}\x1b[K' + plain for i, c in enumerate(choices)]
        show([*above(), '', line(), line('  \x1b[1mWould you like to run the following command?\x1b[22m'), line(), line(f'  $ {command}'), line(), line(), *menu, line(), '  \x1b[2mPress enter to confirm or esc to cancel' + plain])
        for key in keys():
            if key == '\r':
                return at == 0
            at = max(0, min(2, at + {'\x1b[A': -1, '\x1b[B': 1}.get(key, 0)))


tty.setraw(0)
sys.stdout.write('\x1b[?1049h\x1b[?2004h')
while True:
    box()
    for key in keys():
        if key != '\r':
            text += key
        elif text:
            with open('heard', 'a') as f:
                f.write(text + '\0')
            said += [line(), *[line(('\x1b[1m›\x1b[22m ' if i == 0 else '  ') + t) for i, t in enumerate(text.split('\n'))], line(), '']
            message, text = text, ''
            if message.startswith('touch ') and ask(message):
                open(message[6:], 'w').close()
            said += ['• 收到', '']
