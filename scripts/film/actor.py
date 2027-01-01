#!/usr/bin/env python3
"""Plays Claude Code, Codex or the Antigravity CLI for the films in the README.

    actor.py <cli> <the arguments caio starts it with>

It draws what the real one draws (Claude Code 2.1, Codex 0.180, Antigravity CLI 1.6) and tells caio its state in the same way,
but what it says stands in a file: ~/film/<session>.json, or ~/film/new-<cli>.json for a new conversation.

    id, title    of a new conversation
    blocks       what has been said so far; see records.py
    replies      what follows the next messages of the user, one list of steps for each
    steps        what follows the choice in a menu

A step is {"wait": seconds, "add": [blocks], "state": "busy", "idle" or "ask", "doing": text, "ask": [command, reason]}. The
director sends more of them through ~/ctl/<session>, as a JSON list.
"""

import json
import os
import re
import select
import signal
import subprocess
import sys
import termios
import time
import tty
import unicodedata

import records

CLI, argv, HOME, CWD = sys.argv[1], sys.argv[2:], os.environ['HOME'], os.getcwd()
if '--version' in argv:
    print({'claude': '2.1.358 (Claude Code)', 'codex': 'codex-cli 0.180.0', 'agy': '1.6.7'}[CLI])
    sys.exit()
SID = next((argv[argv.index(w) + 1] for w in ('--resume', 'resume', '--conversation') if w in argv), '')
part = {}
for name in (SID, f'new-{CLI}'):
    if name and os.path.exists(f'{HOME}/film/{name}.json'):
        part = json.load(open(f'{HOME}/film/{name}.json'))
        break
fresh = not SID
SID = SID or part['id']
ENGLISH = part.get('language') == 'en'

OFF, BOLD, DIM = '\x1b[0m', '\x1b[1m', '\x1b[2m'
fg = lambda r, g, b: f'\x1b[38;2;{r};{g};{b}m'
bg = lambda r, g, b: f'\x1b[48;2;{r};{g};{b}m'
ORANGE, LILAC, GREY, SOFT = fg(215, 119, 87), fg(177, 185, 249), fg(136, 136, 136), fg(153, 153, 153)
GREEN, MINT, ADDED, TAKEN = fg(78, 186, 101), fg(166, 227, 161), bg(34, 68, 40), bg(82, 36, 42)


def width(text):
    return sum(2 if unicodedata.east_asian_width(c) in 'WF' else 0 if unicodedata.combining(c) else 1 for c in text)


def wrapped(text, room, code=''):
    """Breaks a text into lines. `Code` gets a colour and **bold** is bold."""
    words, style = [], ''
    for piece in re.split(r'(`[^`]*`|\*\*[^*]*\*\*)', text):
        style = code if piece[:1] == '`' and len(piece) > 1 else BOLD if piece[:2] == '**' else ''
        for word in re.findall(r'[ ]|[⺀-鿿＀-￯。，、：；？！]|[^ ⺀-鿿＀-￯。，、：；？！]+', piece.strip('`') if style == code and code else piece.strip('*') if style else piece):
            words.append((word, style))
    lines, line, at = [], '', 0
    for word, style in words:
        n = width(word)
        if at + n > room and not (word in '。，、：；？！' and at + n <= room + 2):
            lines, line, at = [*lines, line], '', 0
            if word == ' ':
                continue
        line, at = line + (style + word + OFF if style else word), at + n
    return [*lines, line]


class Look:
    """How a CLI draws the parts of a conversation."""
    code, prompt, hint = '', '>', ''

    def __init__(self, columns):
        self.columns, self.rule = columns, '─' * columns

    def block(self, kind, *rest):
        return getattr(self, kind)(*rest)

    def say(self, text):
        out = []
        for line in text.split('\n'):
            mark = re.match(r'(#+ |- )?(.*)', line)
            body = f'**{mark[2]}**' if (mark[1] or '')[:1] == '#' else mark[2]
            lines = wrapped(body, self.columns - 6, self.code)
            bullet = self.bullet if mark[1] == '- ' else ''
            out += [(bullet if i == 0 else ' ' * 2 * bool(bullet)) + x for i, x in enumerate(lines)]
        return out

    def note(self, text):
        return ['  ' + DIM + text + OFF]


class Claude(Look):
    code, bullet = LILAC, '- '

    def head(self):
        return [f'{ORANGE} ✻{OFF} {BOLD}Claude Code{OFF} {SOFT}v2.1.358{OFF}', f'   {SOFT}{place()}{OFF}', '']

    def user(self, text):
        lines = wrapped(text, self.columns - 3)
        return [f'{bg(55, 55, 55)}{SOFT}{"❯ " if i == 0 else "  "}{fg(255, 255, 255)}{x}{" " * (self.columns - 2 - width(x))}{OFF}' for i, x in enumerate(lines)] + ['']

    def say(self, text):
        return [(f'{fg(255, 255, 255)}⏺{OFF} ' if i == 0 else '  ') + x for i, x in enumerate(super().say(text))] + ['']

    def tool(self, name, argument, result=''):
        return [f'{GREEN}⏺{OFF} {BOLD}{name}{OFF}({argument})', *([f'  {SOFT}⎿{OFF}  {result}'] if result else []), '']

    def edit(self, file, lines):
        count = lambda c: sum(x[:1] == c for x in lines)
        out = [f'{GREEN}⏺{OFF} {BOLD}Update{OFF}({file})', f'  {SOFT}⎿{OFF}  Added {BOLD}{count("+")}{OFF} lines, removed {BOLD}{count("-")}{OFF}']
        for n, x in enumerate(lines, 12):
            out.append(f'      {ADDED if x[:1] == "+" else TAKEN if x[:1] == "-" else ""}{GREY}{n} {OFF if x[:1] == " " else fg(230, 230, 230)}{x}{" " * max(0, self.columns - 12 - width(x))}{OFF}')
        return out + ['']

    def note(self, text):
        return [f'  {SOFT}⎿{OFF}  {fg(255, 107, 128)}{text}{OFF}', '']

    def busy(self, doing):
        return [f'{ORANGE}✻ {doing}{OFF}', '']

    def box(self, text, busy):
        typed = text.replace('\n', '\n  ') + '\x1b[7m \x1b[27m' if text else '\x1b[7m \x1b[27m'
        return [GREY + self.rule + OFF, f'❯\u00a0{typed}', GREY + self.rule + OFF, f'  {SOFT}{"esc to interrupt" if busy else "? for shortcuts"}{OFF}']

    def ask(self, command, reason, at):
        choices = ['Yes', f'Yes, and don’t ask again for: {" ".join(command.split()[:2])}', 'No']
        return [LILAC + self.rule + OFF, f' {BOLD}{LILAC}Bash command{OFF}', '', f'   {command}', f'   {SOFT}{reason}{OFF}', '', ' Do you want to proceed?',
                *[f' {LILAC}❯ {i + 1}. {c}{OFF}' if i == at else f'   {i + 1}. {c}' for i, c in enumerate(choices)], '', f' {SOFT}Esc to cancel · Tab to amend{OFF}']


class Codex(Look):
    code, bullet = MINT, fg(148, 226, 213) + '• ' + OFF

    def head(self):
        return ['', f'  {fg(99, 168, 248)}>_ {OFF}{BOLD}OpenAI Codex{OFF}{DIM} (v0.180.0){OFF}', f'     {DIM}{place()}{OFF}', '']

    def user(self, text):
        on, full = fg(238, 238, 238) + bg(68, 68, 68), lambda x: x + ' ' * (self.columns - width(x))
        return [on + full('') + OFF, *[on + full(('› ' if i == 0 else '  ') + x) + OFF for i, x in enumerate(wrapped(text, self.columns - 4))], on + full('') + OFF, '']

    def say(self, text):
        return [(f'{DIM}• {OFF}' if i == 0 else '  ') + x for i, x in enumerate(super().say(text))] + ['']

    def tool(self, name, argument, result=''):
        return [f'{DIM}• {OFF}{BOLD}{name}{OFF} {argument}', *([f'  {DIM}└ {result}{OFF}'] if result else []), '']

    def edit(self, file, lines):
        count = lambda c: sum(x[:1] == c for x in lines)
        return [f'{DIM}• {OFF}{BOLD}Edited{OFF} {file} ({fg(166, 227, 161)}+{count("+")}{OFF} {fg(243, 139, 168)}-{count("-")}{OFF})',
                *[f'    {ADDED if x[:1] == "+" else TAKEN if x[:1] == "-" else ""}{DIM}{n:>3}{OFF}{ADDED if x[:1] == "+" else TAKEN if x[:1] == "-" else ""} {x}{" " * max(0, self.columns - 9 - width(x))}{OFF}' for n, x in enumerate(lines, 8)], '']

    def busy(self, doing):
        return [f'{DIM}• {doing} ({OFF}{BOLD}esc{OFF}{DIM} to interrupt){OFF}', '']

    def box(self, text, busy):
        typed = text.replace('\n', '\n  ') + '\x1b[7m \x1b[27m' if text else f'\x1b[7mA\x1b[27m{DIM}sk Codex to do anything{OFF}'
        return [GREY + self.rule + OFF, f'{BOLD}›{OFF} {typed}', GREY + self.rule + OFF, f'  {fg(246, 226, 183)}GPT-6.3 high{OFF} · {fg(171, 223, 167)}{place()}{OFF}']

    def ask(self, command, reason, at):
        choices = ['Yes, proceed (y)', f'Yes, and don’t ask again for commands that start with `{" ".join(command.split()[:2])}` (p)', 'No, and tell Codex what to do differently (esc)']
        return [GREY + self.rule + OFF, '', f'  {BOLD}Would you like to run the following command?{OFF}', '', f'  {DIM}{reason}{OFF}', '', f'  $ {MINT}{command}{OFF}', '',
                *[f'{BOLD}{fg(99, 168, 248)}› {i + 1}. {c}{OFF}' if i == at else f'  {i + 1}. {c}' for i, c in enumerate(choices)], '', f'  {DIM}Press enter to confirm or esc to cancel{OFF}']


class Agy(Look):
    code, bullet = '\x1b[94m', '• '

    def head(self):
        return ['', f'  {BOLD}\x1b[94mAntigravity CLI 1.6.7{OFF}', f'  \x1b[90m{place()}{OFF}', '']

    def user(self, text):
        return ['\x1b[90m' + '─' * 60 + OFF, *[f'{BOLD}\x1b[34m{"> " if i == 0 else "  "}{x}{OFF}' for i, x in enumerate(wrapped(text, self.columns - 4))], '']

    def say(self, text):
        return ['  ' + x for x in super().say(text)] + ['']

    def tool(self, name, argument, result=''):
        return [f'\x1b[32m●{OFF} {BOLD}\x1b[33m{name}{OFF} \x1b[37m({argument}){OFF}' + (f' \x1b[90m{result}{OFF}' if result else ''), '']

    def edit(self, file, lines):
        return self.tool('Edited', file)

    def busy(self, doing):
        return [f'⣷ \x1b[90m{doing}\x1b[94m...{OFF}', '']

    def box(self, text, busy):
        typed = text.replace('\n', '\n  ') + '\x1b[7m \x1b[27m'
        return ['\x1b[90m' + self.rule + OFF, f'\x1b[94m>{OFF} {typed}', '\x1b[90m' + self.rule + OFF, f'\x1b[90m{"esc to cancel  " if busy else "? for shortcuts"}{OFF}' + ' ' * (self.columns - 35) + f'\x1b[33mauto\x1b[2m\x1b[39m · Gemini Neon{OFF}']

    def ask(self, command, reason, at):
        choices = ['1. Yes, run command', '2. Yes, and always allow in this conversation', '3. No, cancel']
        return [f'{BOLD}\x1b[33mCommand{OFF}', '\x1b[90m' + self.rule + OFF, '', f'{BOLD}Requesting permission for:{OFF}', f'   {command}', '', f'{BOLD}Run this command?{OFF}',
                *[f'\x1b[94m> {c}{OFF}' if i == at else f'  {c}' for i, c in enumerate(choices)], '', '\x1b[90mesc to cancel' + OFF]


def place():
    return CWD.replace(HOME, '~', 1)


class Actor:
    def __init__(self):
        self.blocks, self.replies, self.queue = part.get('blocks', []), part.get('replies', []), []
        self.state, self.doing, self.text, self.question, self.at, self.known = 'idle', '', '', None, 0, not fresh
        self.opening = part.get('head', True)
        self.take(part.get('begin', {}))

    def take(self, step):
        """Carries out a step."""
        if step.get('add'):
            self.blocks += step['add']
            records.write(HOME, CLI, SID, CWD, step['add'])
        self.doing = step.get('doing', self.doing)
        if 'ask' in step:
            self.question, self.at, self.after = step['ask'], 0, step.get('then', [])
            self.state = 'ask'
        self.state = step.get('state', self.state)
        if self.state != 'ask':
            self.question = None
        self.report()
        self.draw()

    def report(self):
        """Tells caio the state, as this CLI does."""
        if CLI == 'claude':
            # Its process is what caio looks for, and ps writes the days 1 to 9 with two spaces.
            began = subprocess.run(['ps', '-o', 'lstart=', '-p', str(os.getpid())], capture_output=True, text=True, env={**os.environ, 'LC_ALL': 'C', 'TZ': 'UTC0'}).stdout.strip()
            file = f'{HOME}/.claude/sessions/{os.getpid()}.json'
            os.makedirs(os.path.dirname(file), exist_ok=True)
            with open(file + '.tmp', 'w') as f:
                json.dump({'pid': os.getpid(), 'sessionId': SID, 'cwd': CWD, 'kind': 'interactive', 'entrypoint': 'cli', 'nameSource': 'auto', 'procStart': began.replace(' ', '  ') if '  ' not in began else began, 'startedAt': int(time.time() * 1000),
                           'status': {'ask': 'waiting'}.get(self.state, self.state), 'waitingFor': 'permission prompt' if self.state == 'ask' else '', 'statusUpdatedAt': int(time.time() * 1000)}, f)
            os.rename(file + '.tmp', file)
        elif CLI == 'codex':
            sys.stdout.write(f'\x1b]0;{ {"ask": "Action Required", "busy": "Working", "idle": "Ready"}[self.state]} {SID}\x07')
        else:
            command = json.loads(argv[argv.index('--settings') + 1])['statusLine']['command']
            subprocess.run(['sh', '-c', command], input=json.dumps({'conversation_id': SID if self.known else '', 'conversation_title': part.get('title', ''), 'agent_state': 'idle' if self.state == 'idle' else 'working', 'tool_confirmation_pending': self.state == 'ask'}), text=True, stdout=subprocess.DEVNULL)

    def draw(self):
        size = os.get_terminal_size()
        look = {'claude': Claude, 'codex': Codex, 'agy': Agy}[CLI](size.columns)
        lines = look.head() if self.opening else []
        for block in self.blocks:
            lines += look.block(*block)
        if self.state == 'busy':
            lines += look.busy(self.doing)
        foot = look.ask(*self.question, self.at) if self.question else look.box('\n'.join(part_of for t in [self.text] for line in t.split('\n') for part_of in wrapped(line, size.columns - 4)), self.state == 'busy')
        foot = '\n'.join(foot).split('\n')
        lines = lines[-(size.lines - len(foot)):]
        sys.stdout.write('\x1b[?25l\x1b[H' + '\r\n'.join(line + '\x1b[K' for line in [*lines, *foot]) + '\x1b[J')
        sys.stdout.flush()

    def enter(self):
        if self.question:
            self.question, self.queue = None, [[time.time() + s.get('wait', 0), s] for s in self.after]
            self.state = 'busy'
            return
        text, self.text = self.text, ''
        if not text:
            return
        records.write(HOME, CLI, SID, CWD, [['user', text]])
        if not self.known:
            records.enter(HOME, CLI, SID, CWD, part['title'])
            self.known = True
        self.blocks.append(['user', text])
        self.queue = [[time.time() + s.get('wait', 0), s] for s in (self.replies.pop(0) if self.replies else [])]
        self.state, self.doing = 'busy', part.get('doing', 'Working…')
        self.report()

    def key(self, raw):
        text = raw.decode(errors='replace')
        while text:
            if text.startswith('\x1b[200~'):
                pasted, _, text = text[6:].partition('\x1b[201~')
                self.text += pasted.replace('\r', '\n')
            elif text[:3] in ('\x1b[A', '\x1b[B'):
                self.at, text = max(0, min(2, self.at + (1 if text[2] == 'B' else -1))), text[3:]
            elif re.match(r'\x1b\[[0-9;?]*[A-Za-z~]', text):
                text = text[re.match(r'\x1b\[[0-9;?]*[A-Za-z~]', text).end():]
            elif text[0] == '\r':
                text = text[1:]
                self.enter()
            else:
                self.text, text = self.text + (text[0] if text[0] >= ' ' else ''), text[1:]
        self.draw()

    def play(self):
        control = f'{HOME}/ctl/{SID}'
        while True:
            if select.select([0], [], [], 0.03)[0]:
                raw = os.read(0, 65536)
                if not raw:
                    return
                self.key(raw)
            while self.queue and self.queue[0][0] <= time.time():
                self.take(self.queue.pop(0)[1])
            if os.path.exists(control):
                for step in json.load(open(control)):
                    self.take(step)
                os.remove(control)


tty.setraw(0, termios.TCSANOW)
sys.stdout.write('\x1b[?2004h\x1b[?1004l')
actor = Actor()
signal.signal(signal.SIGWINCH, lambda *_: actor.draw())
try:
    actor.play()
finally:
    file = f'{HOME}/.claude/sessions/{os.getpid()}.json'
    os.path.exists(file) and os.remove(file)
