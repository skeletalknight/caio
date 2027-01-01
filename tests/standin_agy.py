#!/usr/bin/env python3
"""A stand-in for the Antigravity CLI in the tests. It draws what version 1.6.7 draws, reports its state to the status line
command, and keeps the same log of the conversation.

It asks whether to trust the directory, answers every message, and asks for permission if the message is "touch <file>".
"""

import json
import os
import subprocess
import sys
import time
import tty
import uuid

argv = sys.argv[1:]
if '--version' in argv:
    print('1.6.7')
    sys.exit()
report_to = json.loads(argv[argv.index('--settings') + 1])['statusLine']['command']
sid, width = '', os.get_terminal_size().columns
said, text, pictures = [], '', 0


def report(state, pending=False):
    subprocess.run(['sh', '-c', report_to], input=json.dumps({'conversation_id': sid, 'conversation_title': '', 'agent_state': state, 'tool_confirmation_pending': pending}), text=True, stdout=subprocess.DEVNULL)


def log(**line):
    folder = os.path.expanduser(f'~/.gemini/antigravity-cli/brain/{sid}/.system_generated/logs')
    os.makedirs(folder, exist_ok=True)
    with open(f'{folder}/transcript.jsonl', 'a') as f:
        f.write(json.dumps({'status': 'DONE', 'created_at': time.strftime('%Y-%m-%dT%H:%M:%SZ', time.gmtime()), **line}, ensure_ascii=False) + '\n')


def show(lines, clear='\x1b[2J\x1b[H'):
    sys.stdout.write(clear + '\r\n'.join(lines))
    sys.stdout.flush()


def box():
    rule = '\x1b[90m' + '─' * width
    above = [f'\x1b[37m  ▸ 📎 {pictures} media attached' + (' (file, 178 B, image/png)' if pictures == 1 else '') + '  (ctrl+o to expand)\x1b[39m'] if pictures else []
    show(['      Antigravity CLI 1.6.7', '', *said, '', *above, rule, '\x1b[94m>\x1b[39m ' + (text or '\x1b[90mAuto mode: edits & safe commands auto-approved (shift+tab to cycle)\x1b[39m'), rule, '? for shortcuts\x1b[39m'])


def keys():
    """What is typed and pasted, one after the other."""
    raw = os.read(0, 65536).decode()
    while raw:
        if raw.startswith('\x1b[200~'):
            pasted, _, raw = raw[6:].partition('\x1b[201~')
            yield 'paste', pasted
        else:
            name = next((n for n in ('\x1b[A', '\x1b[B', '\x1b[Z', '\x1b', '\r') if raw.startswith(n)), raw[0])
            raw = raw[len(name):]
            yield 'key', name


def menu(draw, choices):
    at = 0
    while True:
        draw([('\x1b[94m> ' if i == at else '  ') + c + '\x1b[39m' for i, c in enumerate(choices)])
        for _, key in keys():
            if key == '\r':
                return at
            at = max(0, min(len(choices) - 1, at + {'\x1b[A': -1, '\x1b[B': 1}.get(key, 0)))


tty.setraw(0)
hint = '  \x1b[1m\x1b[94m↑/↓\x1b[0m\x1b[90m navigate · \x1b[1m\x1b[94m'
if menu(lambda lines: show(['\x1b[1m\x1b[33mAccessing workspace:\x1b[0m', '', os.getcwd(), '', 'Do you trust the contents of this project?', '', 'Antigravity CLI requires permission to read, edit, and execute files here.', '', *lines, '', hint + 'enter\x1b[0m\x1b[90m confirm'], '\x1b[?1049h\x1b[2J\x1b[H'), ['Yes, I trust this folder', 'No, exit']):
    sys.exit()
sys.stdout.write('\x1b[?1049l\x1b[?2004h')  # and it tells pasted text from typed
report('idle')
while True:
    box()
    for kind, key in keys():
        if kind == 'paste' and key.strip().endswith('.png') and os.path.exists(key.strip()):
            pictures += 1
        elif kind == 'paste':
            text += key
        elif key == '\r' and (text or pictures):
            sid = sid or str(uuid.uuid4())
            log(type='USER_INPUT', content=f'<USER_REQUEST>\n{text}\n</USER_REQUEST>\n<ADDITIONAL_METADATA>\nx\n</ADDITIONAL_METADATA>', **({'media': [{'mime_type': 'image/png', 'uri': '/x.png'}] * pictures} if pictures else {}))
            said += ['\x1b[90m' + '─' * 60 + '\x1b[39m', *([f'\x1b[1m\x1b[34m> {text}\x1b[0m'] if text else []), *([f'  ▸ 📎 {pictures} image(s) (178 B)  (ctrl+o to expand)'] if pictures else []), '']
            message, text, pictures = text, '', 0
            report('working')
            box()
            answer = '收到'
            if message.startswith('touch '):
                report('tool_use', True)
                draw = lambda lines: show([*said, '\x1b[1m\x1b[33mCommand\x1b[0m', '\x1b[90m' + '─' * width, '', '\x1b[1m\x1b[37mRequesting permission for:\x1b[0m', f'\x1b[37m   {message}\x1b[39m', '', '\x1b[1mRun this command?\x1b[0m', *lines, '', hint + 'tab\x1b[0m\x1b[90m amend', '\x1b[90mesc to cancel\x1b[39m'])
                if menu(draw, ['1. Yes, run command', "2. Yes, and always allow in this conversation for commands that start with 'touch'", "3. Yes, and always allow for commands that start with 'touch' (Persist to settings.json)", '4. No, cancel']) == 3:
                    answer = '没有运行'
                else:
                    open(message[6:], 'w').close()
            log(type='PLANNER_RESPONSE', content=answer)
            said += [f'  {answer}', '']
            report('idle')
        elif key >= ' ' and kind == 'key' and len(key) == 1:
            text += key
