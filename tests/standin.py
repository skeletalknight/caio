#!/usr/bin/env python3
"""A stand-in for Claude Code in the tests. It keeps the same records as the real one and shows what is typed.

Files in ~/ctl control it: <session id> holds commands, one per line, and is deleted once they have been carried out.
"""

import json
import os
import select
import signal
import subprocess
import sys
import termios
import time
import tty
import uuid

HOME = os.environ['HOME']
argv = sys.argv[1:]
if argv[:1] == ['attach']:  # shows a background session, and has no records of its own
    print('attached', argv[1], flush=True)
    while os.path.exists(f'{HOME}/ctl'):
        time.sleep(0.1)
    sys.exit()
if '--version' in argv:
    print('1.2.3 (stand-in)')
    sys.exit()
cwd = os.getcwd()
if os.path.exists('.fail'):
    print('the stand-in fails here')
    sys.exit(3)
script = '-p' in argv
background = json.loads(argv[argv.index('--bg') + 1]) if '--bg' in argv else None  # what its record says about it
sid = background['sessionId'] if background else argv[argv.index('--resume') + 1] if '--resume' in argv else str(uuid.uuid4())
if '--fork-session' in argv:
    sid = str(uuid.uuid4())
folder = ''.join(c if c.isascii() and c.isalnum() else '-' for c in cwd)
transcript = f'{HOME}/.claude/projects/{folder}/{sid}.jsonl'
control = f'{HOME}/ctl/{sid}'
started = subprocess.run(['ps', '-o', 'lstart=', '-p', str(os.getpid())], capture_output=True, text=True, env={**os.environ, 'LC_ALL': 'C', 'TZ': 'UTC0'}).stdout.strip()
if sys.platform == 'linux':
    started = open('/proc/self/stat').read().rsplit(')', 1)[1].split()[19]
state = {'pid': os.getpid(), 'sessionId': sid, 'cwd': cwd, 'kind': 'interactive', 'entrypoint': 'sdk-cli' if script else 'cli', 'nameSource': 'auto',
         # ps writes the days 1 to 9 with two spaces, and so does the real one.
         'procStart': started.replace(' ', '  '), 'startedAt': int(time.time() * 1000), **(background or {})}
record = f'{HOME}/.claude/sessions/{os.getpid()}.json'


def report(status=None, waiting=''):
    if status:
        state.update(status=status, waitingFor=waiting, statusUpdatedAt=int(time.time() * 1000))
    with open(record + '.tmp', 'w') as f:
        json.dump(state, f)
    os.rename(record + '.tmp', record)


def write(**line):
    os.makedirs(os.path.dirname(transcript), exist_ok=True)
    with open(transcript, 'a') as f:
        f.write(json.dumps({'sessionId': sid, 'timestamp': time.strftime('%Y-%m-%dT%H:%M:%S.000Z', time.gmtime()), 'cwd': cwd, 'entrypoint': state['entrypoint'], **line}, ensure_ascii=False, separators=(',', ':')) + '\n')


def leave(code):
    os.path.exists(record) and os.remove(record)
    sys.exit(code)


def start_background(sid, **more):
    """Its processes belong to a service and not to the terminal. The home directory in the command lets the test find them."""
    record = json.dumps({'sessionId': sid, 'jobId': sid[:8], 'kind': 'bg', 'name': sid[:8], 'home': HOME + '/', **more})
    subprocess.run(['sh', '-c', '"$@" > /dev/null 2>&1 &', 'sh', sys.executable, __file__, '--bg', record], start_new_session=True)


if script:
    report('busy')
    time.sleep(float(argv[-1]))
    leave(0)

if not background:
    tty.setraw(0, termios.TCSANOW)
out = lambda s: (sys.stdout.write(s.replace('\n', '\r\n')), sys.stdout.flush())
if os.path.exists('.trust'):
    out('Do you trust this folder?\n❯ 1. Yes\n')
    while os.read(0, 1) != b'\r':
        pass
    out('\x1b[2J\x1b[H')
if os.path.exists('.slow'):
    time.sleep(3)
if os.path.exists('.menu'):  # an offer to update, which ignores pasted text
    out('Update available!\n❯ 1. Update now\n  2. Skip\n')
    while os.read(0, 4096) != b'\r':
        pass
    out('\x1b[2J\x1b[H')


class Screen:
    """The interface of a real CLI as far as a phone uses it: a prompt box between two rules, and menus."""

    def __init__(self):
        self.head, self.said, self.text, self.menu, self.at, self.trap, self.panel = f'stand-in {sid[:8]}', [], '', None, 0, None, False
        self.width = os.get_terminal_size().columns

    def draw(self):
        rule = '─' * (self.width - 1)
        lines = [self.head, *self.said, ''] if self.head != f'stand-in {sid[:8]}' else [self.head, *self.said[-10:], '']
        if self.panel:
            lines += [' Settings:  Status   Config   Usage', '', ' Version: 1', '', ' Esc to close']
        elif self.menu:
            question, choices = self.menu
            lines += [f'\x1b[38;5;153m{rule}\x1b[39m', *[f' {line}' for line in question.split('|')], '']
            lines += [f' \x1b[38;5;153m{"❯" if i == self.at else " "}\x1b[39m ' + (f'   {c}' if c == 'Submit' else f'{i + 1}. {c}') for i, c in enumerate(choices)]
            lines += ['', ' ↑/↓ to navigate · space to toggle · esc to cancel' if 'Submit' in choices else ' tab to amend · esc to cancel']
        else:
            # The real one draws the cursor itself, on the first letter of its hints.
            hint = 'Press up to edit queued messages' if state.get('status') == 'busy' else 'Try "fix the tests"'
            text = self.text.replace('\n', '\n  ') or f'\x1b[7m{hint[0]}\x1b[0;2m{hint[1:]}\x1b[0m'
            lines += [rule, f'❯\u00a0{text}', rule, '  ? for shortcuts']
        out('\x1b[2J\x1b[H' + '\n'.join(lines))

    def key(self, raw):
        text = raw.decode(errors='replace')
        while text:
            for name in ('\x1b[200~', '\x1b[A', '\x1b[B', '\x1b[C', '\x1b', '\r', ''):
                if text.startswith(name):
                    break
            if name == '\x1b[200~':
                pasted, _, text = text[6:].partition('\x1b[201~')
                if not self.menu:  # the path of a picture becomes the picture
                    self.text += '[Image #1] ' if pasted.endswith(('.png ', '.jpg ')) and os.path.exists(pasted.strip()) else pasted.replace('\r', '\n')
                if self.trap:  # a question opens just before Enter arrives
                    self.draw()
                    time.sleep(0.12)
                    self.menu, self.at, self.trap = self.trap, 0, None
                    report('waiting', 'permission prompt')
                continue
            text = text[len(name) or 1:] if name else text
            if self.menu and name in ('\x1b[A', '\x1b[B'):
                self.at = max(0, min(len(self.menu[1]) - 1, self.at + (1 if name[-1] == 'B' else -1)))
            elif self.menu and text[:1] == ' ' and not name:
                text, choices = text[1:], self.menu[1]
                if choices[self.at][:1] == '[':
                    choices[self.at] = ('[ ]' if choices[self.at][1] != ' ' else '[✔]') + choices[self.at][3:]
            elif self.menu and name == '\r':
                with open(f'{HOME}/chosen-{sid}', 'a') as f:
                    f.write(' '.join([c for c in self.menu[1] if c.startswith('[✔]')] + [self.menu[1][self.at]]) + '\n')
                self.menu = None
                report('idle')
            elif name == '\r' and self.text == '/status':  # has the whole screen and no prompt box
                self.text, self.panel = '', True
            elif name == '\r' and self.text:
                self.said.append('> ' + self.text)
                write(type='user', message={'role': 'user', 'content': self.text})
                self.text = ''
                report('busy')
            elif name == '\x1b':
                self.menu, self.panel = None, False
                report('idle')
            elif not name:
                self.text, text = self.text + text[0], text[1:]
        self.draw()


report('idle')
screen = Screen() if os.path.exists('.box') and not background else None
if screen:
    out('\x1b[?2004h')
    screen.draw()
else:
    out(f'stand-in {sid[:8]}\n❯ ')
typed = b''
while True:
    if background:
        time.sleep(0.05)
    elif select.select([0], [], [], 0.05)[0]:
        key = os.read(0, 4096)
        if not key:
            leave(0)
        typed += key
        with open(f'{HOME}/typed-{sid}', 'ab') as f:
            f.write(key)
        if b'\x1a' in key or b'\x1b[122;5u' in key:  # Ctrl+Z
            os.kill(0, signal.SIGTSTP)
        if screen:
            screen.key(key)
        else:
            out(key.decode(errors='replace').replace('\x1b', '^').replace('\r', '\n❯ '))
    if not os.path.exists(control):
        continue
    asked = control
    for command in open(control).read().splitlines():
        name, _, rest = command.partition(' ')
        if name in ('idle', 'busy'):
            report(name)
        elif name == 'wait':
            report('waiting', 'permission prompt')
        elif name == 'say':
            write(type='user', message={'role': 'user', 'content': rest})
        elif name == 'reply':
            write(type='assistant', message={'role': 'assistant', 'content': [{'type': 'text', 'text': rest.replace('\\n', '\n')}]})
        elif name == 'tool':
            tool, _, text = rest.partition(' ')
            write(type='assistant', message={'role': 'assistant', 'content': [{'type': 'tool_use', 'name': tool, 'input': {'command': text}}]})
        elif name == 'ask':  # question;choice;choice
            question, *choices = rest.split(';')
            screen.menu, screen.at = (question, choices), 0
            report('waiting', 'permission prompt')
            screen.draw()
        elif name == 'show':  # a title and lines, for pictures
            screen.width = os.get_terminal_size().columns
            screen.head, *screen.said = rest.replace('\\e', '\x1b').split('|')
            screen.draw()
        elif name == 'trap':
            question, *choices = rest.split(';')
            screen.trap = (question, choices)
        elif name == 'focus':  # all three CLIs ask for these events
            out('\x1b[?1004h')
        elif name == 'title':
            write(type='ai-title', aiTitle=rest)
        elif name == 'print':
            out('\n'.join(f'{rest} {i}' for i in range(200)) + '\n❯ ')
        elif name == 'clear':  # a new conversation in the same process
            state['sessionId'] = sid = rest
            transcript, control = f'{HOME}/.claude/projects/{folder}/{sid}.jsonl', f'{HOME}/ctl/{sid}'
            report('idle')
        elif name == 'background':  # the left arrow in an empty prompt box: this process shows the new one from now on
            new, _, called = rest.partition(' ')
            write(type='continued-in', continuedInSessionId=new)
            state['parkedJobId'] = new[:8]
            report()
            start_background(new, name=called)
            start_background(str(uuid.uuid4()), spare=True)
        elif name == 'script':  # what its Bash tool does with "claude -p"
            subprocess.Popen([sys.executable, __file__, '-p', *rest.split()], stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL)
        elif name == 'exit':
            os.remove(asked)
            leave(int(rest or 0))
    os.remove(asked)
